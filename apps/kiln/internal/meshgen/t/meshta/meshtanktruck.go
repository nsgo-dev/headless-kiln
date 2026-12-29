package meshta

import (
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
	mtnktDefaultStyle   = "fuel"
	mtnktDefaultWidth   = 2.6
	mtnktDefaultDepth   = 10.8
	mtnktDefaultHeight  = 3.6
	mtnktDefaultHatches = 4
	mtnktDefaultLit     = true
	mtnktDefaultSeed    = int64(1)
)

var MeshtanktruckCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshtanktruck",
	Summary: "Generate procedural stainless fuel tanker semi-truck, airport jet-fuel refueler bowser and municipal water-spray tanker truck GLBs, and tank trailers without a truck: a highway semi-trailer, a towed airfield fuel bowser and a sci-fi cryo-propellant trailer",
	Define:  mtnktDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"highway-trailer", "highway"}, {"airfield-trailer", "airfield"}, {"cryo-trailer", "cryo"}},
	Command: mfltkCommand,
})

type mtnktOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Hatches int
	Lit     bool
	Seed    int64
}

type mtnktReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Hatches   int        `json:"hatches"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mtnktResult struct {
	clikit.Result
	mtnktReport
}

func mtnktDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		hatches int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtnktDefaultStyle, "tank truck `style`: fuel, aviation, or water")
	fs.Float64Var(&width, "width", mtnktDefaultWidth, "overall truck `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mtnktDefaultDepth, "overall truck `length` in meters (> 0)")
	fs.Float64Var(&height, "height", mtnktDefaultHeight, "overall truck `height` in meters (> 0)")
	fs.IntVar(&hatches, "hatches", mtnktDefaultHatches, "number of top tank dome `hatches` (2..5)")
	fs.BoolVar(&lit, "lit", mtnktDefaultLit, "enable glowing headlights, taillights, and amber warning beacons")
	fs.Int64Var(&seed, "seed", mtnktDefaultSeed, "deterministic PRNG `seed` for mechanical detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tanktruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tanktruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "fuel", "aviation", "water":
		default:
			return clikit.Usagef("-style must be fuel, aviation, or water, got %q", style)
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
		if hatches < 2 || hatches > 5 {
			return clikit.Usagef("-hatches must be in [2, 5], got %d", hatches)
		}

		opts := mtnktOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Hatches: hatches,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mtnktWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtnktResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtanktruck"},
			mtnktReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, hatches=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Hatches, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG & Vector Math
// ---------------------------------------------------------------------------

type mtnktRNG struct {
	state uint64
}

func mtnktNewRNG(seed int64) *mtnktRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mtnktRNG{state: s}
}

func (r *mtnktRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mtnktRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mtnktRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.unit()
}

type mtnktVec3 struct {
	x, y, z float64
}

func (v mtnktVec3) add(o mtnktVec3) mtnktVec3 { return mtnktVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mtnktVec3) sub(o mtnktVec3) mtnktVec3 { return mtnktVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mtnktVec3) scale(s float64) mtnktVec3 {
	return mtnktVec3{v.x * s, v.y * s, v.z * s}
}
func (v mtnktVec3) cross(o mtnktVec3) mtnktVec3 {
	return mtnktVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mtnktVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mtnktVec3) norm() mtnktVec3 {
	l := v.len()
	if l < 1e-12 {
		return mtnktVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mtnktOrthoBasis(dir mtnktVec3) (mtnktVec3, mtnktVec3) {
	d := dir.norm()
	ref := mtnktVec3{0, 1, 0}
	if math.Abs(d.y) > 0.92 {
		ref = mtnktVec3{1, 0, 0}
	}
	u := ref.cross(d).norm()
	v := d.cross(u).norm()
	return u, v
}

func mtnktRotateEuler(p mtnktVec3, yaw, pitch, roll float64) mtnktVec3 {
	cr, sr := math.Cos(roll), math.Sin(roll)
	x1 := p.x*cr - p.y*sr
	y1 := p.x*sr + p.y*cr
	z1 := p.z

	cp, sp := math.Cos(pitch), math.Sin(pitch)
	x2 := x1
	y2 := y1*cp - z1*sp
	z2 := y1*sp + z1*cp

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	return mtnktVec3{
		x: x2*cy + z2*sy,
		y: y2,
		z: -x2*sy + z2*cy,
	}
}

func mtnktCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Submesh & Geometry Primitives
// ---------------------------------------------------------------------------

type mtnktSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtnktSubmesh) addVert(p, n mtnktVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.norm()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtnktSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mtnktSubmesh) addQuad(p0, p1, p2, p3, n mtnktVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mtnktSubmesh) addBox(center, size mtnktVec3) {
	s.addOrientedBox(center, size, 0, 0, 0)
}

func (s *mtnktSubmesh) addOrientedBox(center, size mtnktVec3, yaw, pitch, roll float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	type face struct {
		pts [4]mtnktVec3
		n   mtnktVec3
		u   float64
		v   float64
	}
	faces := []face{
		{
			pts: [4]mtnktVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
			n:   mtnktVec3{0, 0, 1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mtnktVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
			n:   mtnktVec3{0, 0, -1}, u: size.x, v: size.y,
		},
		{
			pts: [4]mtnktVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
			n:   mtnktVec3{1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mtnktVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
			n:   mtnktVec3{-1, 0, 0}, u: size.z, v: size.y,
		},
		{
			pts: [4]mtnktVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
			n:   mtnktVec3{0, 1, 0}, u: size.x, v: size.z,
		},
		{
			pts: [4]mtnktVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
			n:   mtnktVec3{0, -1, 0}, u: size.x, v: size.z,
		},
	}

	for _, f := range faces {
		rn := mtnktRotateEuler(f.n, yaw, pitch, roll).norm()
		var wp [4]mtnktVec3
		for i := 0; i < 4; i++ {
			wp[i] = center.add(mtnktRotateEuler(f.pts[i], yaw, pitch, roll))
		}
		s.addQuad(wp[0], wp[1], wp[2], wp[3], rn, 0, 0, f.u, f.v)
	}
}

func (s *mtnktSubmesh) addBeam(p0, p1 mtnktVec3, w, h float64) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mtnktOrthoBasis(d)
	hw, hh := w*0.5, h*0.5

	corners := func(base mtnktVec3) [4]mtnktVec3 {
		return [4]mtnktVec3{
			base.add(u.scale(-hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(-hh)),
			base.add(u.scale(hw)).add(v.scale(hh)),
			base.add(u.scale(-hw)).add(v.scale(hh)),
		}
	}
	c0 := corners(p0)
	c1 := corners(p1)

	s.addQuad(c0[0], c0[1], c1[1], c1[0], v.scale(-1), 0, 0, w, length)
	s.addQuad(c0[1], c0[2], c1[2], c1[1], u, 0, 0, h, length)
	s.addQuad(c0[2], c0[3], c1[3], c1[2], v, 0, 0, w, length)
	s.addQuad(c0[3], c0[0], c1[0], c1[3], u.scale(-1), 0, 0, h, length)
	s.addQuad(c0[3], c0[2], c0[1], c0[0], d.scale(-1), 0, 0, w, h)
	s.addQuad(c1[0], c1[1], c1[2], c1[3], d, 0, 0, w, h)
}

func (s *mtnktSubmesh) addCylinder(p0, p1 mtnktVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.sub(p0)
	length := dir.len()
	if length < 1e-6 || segs < 3 {
		return
	}
	d := dir.scale(1.0 / length)
	u, v := mtnktOrthoBasis(d)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		n := rad.add(d.scale(slope)).norm()
		ring0[i] = s.addVert(p0.add(rad.scale(r0)), n, t, 0)
		ring1[i] = s.addVert(p1.add(rad.scale(r1)), n, t, length)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := d.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capVerts[i] = s.addVert(p0.add(rad.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := s.addVert(p1, d, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.scale(ca).add(v.scale(sa))
			capVerts[i] = s.addVert(p1.add(rad.scale(r1)), d, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func (s *mtnktSubmesh) addTorus(center, axis mtnktVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax := axis.norm()
	u, v := mtnktOrthoBasis(ax)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := u.scale(cp).add(v.scale(sp))
		ringCenter := center.add(radDir.scale(majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := radDir.scale(ct).add(ax.scale(st)).norm()
			p := ringCenter.add(n.scale(minorR))
			row[j] = s.addVert(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

func (s *mtnktSubmesh) addSphere(center mtnktVec3, radius float64, latSegs, lonSegs int) {
	if latSegs < 4 || lonSegs < 6 || radius <= 0 {
		return
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		tv := float64(i) / float64(latSegs)
		phi := tv * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			tu := float64(j) / float64(lonSegs)
			theta := tu * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			n := mtnktVec3{sp * ct, cp, sp * st}.norm()
			p := center.add(n.scale(radius))
			row[j] = s.addVert(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}
}

// addEllipticalTank builds a horizontal pressurized vessel aligned along Z
// with an elliptical cross-section (rx, ry) and smooth dished end domes.
func (s *mtnktSubmesh) addEllipticalTank(center mtnktVec3, barrelLen, rx, ry, domeDepth float64, radSegs, domeRings int) {
	if radSegs < 12 || domeRings < 2 || barrelLen <= 0 || rx <= 0 || ry <= 0 {
		return
	}
	halfL := barrelLen * 0.5

	type ringSpec struct {
		z      float64
		scaleR float64
		dz     float64 // axial normal component weight
		v      float64
	}
	rings := make([]ringSpec, 0, domeRings*2+2)

	// Rear dome (-Z) from tip to barrel start.
	for i := 0; i <= domeRings; i++ {
		t := float64(i) / float64(domeRings)
		ang := t * (math.Pi * 0.5) // 0 at pole, pi/2 at equator
		sr := math.Sin(ang)
		if i == 0 {
			sr = 0.002
		}
		zOff := -halfL - domeDepth*math.Cos(ang)
		rings = append(rings, ringSpec{
			z:      center.z + zOff,
			scaleR: sr,
			dz:     -math.Cos(ang) / math.Max(domeDepth, 1e-4),
			v:      t * domeDepth,
		})
	}
	// Front dome (+Z) from barrel end to tip.
	for i := 0; i <= domeRings; i++ {
		t := float64(i) / float64(domeRings)
		ang := (1.0 - t) * (math.Pi * 0.5) // pi/2 at equator, 0 at pole
		sr := math.Sin(ang)
		if i == domeRings {
			sr = 0.002
		}
		zOff := halfL + domeDepth*math.Cos(ang)
		rings = append(rings, ringSpec{
			z:      center.z + zOff,
			scaleR: sr,
			dz:     math.Cos(ang) / math.Max(domeDepth, 1e-4),
			v:      domeDepth + barrelLen + t*domeDepth,
		})
	}

	grid := make([][]uint32, len(rings))
	for rIdx, rg := range rings {
		row := make([]uint32, radSegs+1)
		for j := 0; j <= radSegs; j++ {
			tu := float64(j) / float64(radSegs)
			theta := tu * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := center.x + ct*rx*rg.scaleR
			py := center.y + st*ry*rg.scaleR
			pz := rg.z

			// Outward normal for ellipsoid / elliptical cylinder.
			nx := (ct / rx) * rg.scaleR
			ny := (st / ry) * rg.scaleR
			nz := rg.dz
			n := mtnktVec3{nx, ny, nz}.norm()
			row[j] = s.addVert(mtnktVec3{px, py, pz}, n, tu, rg.v)
		}
		grid[rIdx] = row
	}

	// Connect consecutive rings with outward-facing CCW winding.
	for rIdx := 0; rIdx < len(rings)-1; rIdx++ {
		for j := 0; j < radSegs; j++ {
			a := grid[rIdx][j]
			b := grid[rIdx][j+1]
			c := grid[rIdx+1][j+1]
			d := grid[rIdx+1][j]
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// addEllipticalBand adds a circumferential reinforcement ring or livery stripe
// hugging an elliptical tank barrel centered at (center.x, center.y) along Z.
func (s *mtnktSubmesh) addEllipticalBand(cx, cy, z0, z1, rxIn, ryIn, rxOut, ryOut float64, radSegs int, angleLo, angleHi float64) {
	if radSegs < 6 || z1 <= z0 {
		return
	}
	fullLoop := (angleHi - angleLo) >= (2.0*math.Pi - 1e-4)
	outer0 := make([]uint32, radSegs+1)
	outer1 := make([]uint32, radSegs+1)
	frontIn := make([]uint32, radSegs+1)
	frontOut := make([]uint32, radSegs+1)
	rearIn := make([]uint32, radSegs+1)
	rearOut := make([]uint32, radSegs+1)

	for i := 0; i <= radSegs; i++ {
		t := float64(i) / float64(radSegs)
		theta := angleLo + t*(angleHi-angleLo)
		ct, st := math.Cos(theta), math.Sin(theta)
		nOut := mtnktVec3{ct / rxOut, st / ryOut, 0}.norm()

		pOut0 := mtnktVec3{cx + ct*rxOut, cy + st*ryOut, z0}
		pOut1 := mtnktVec3{cx + ct*rxOut, cy + st*ryOut, z1}
		pIn0 := mtnktVec3{cx + ct*rxIn, cy + st*ryIn, z0}
		pIn1 := mtnktVec3{cx + ct*rxIn, cy + st*ryIn, z1}

		outer0[i] = s.addVert(pOut0, nOut, t, 0)
		outer1[i] = s.addVert(pOut1, nOut, t, z1-z0)

		rearIn[i] = s.addVert(pIn0, mtnktVec3{0, 0, -1}, t, 0)
		rearOut[i] = s.addVert(pOut0, mtnktVec3{0, 0, -1}, t, 1)

		frontIn[i] = s.addVert(pIn1, mtnktVec3{0, 0, 1}, t, 0)
		frontOut[i] = s.addVert(pOut1, mtnktVec3{0, 0, 1}, t, 1)
	}

	for i := 0; i < radSegs; i++ {
		// Outer cylindrical surface (outward normal).
		s.addTri(outer0[i], outer0[i+1], outer1[i+1])
		s.addTri(outer0[i], outer1[i+1], outer1[i])
		// Rear ring face (-Z).
		s.addTri(rearIn[i], rearOut[i+1], rearOut[i])
		s.addTri(rearIn[i], rearIn[i+1], rearOut[i+1])
		// Front ring face (+Z).
		s.addTri(frontIn[i], frontOut[i], frontOut[i+1])
		s.addTri(frontIn[i], frontOut[i+1], frontIn[i+1])
	}

	if !fullLoop {
		// Cap the two open ends of a partial arc stripe.
		for _, edge := range []struct {
			ang  float64
			sign float64
		}{
			{angleLo, -1},
			{angleHi, 1},
		} {
			ct, st := math.Cos(edge.ang), math.Sin(edge.ang)
			tang := mtnktVec3{-st * edge.sign, ct * edge.sign, 0}.norm()
			pIn0 := mtnktVec3{cx + ct*rxIn, cy + st*ryIn, z0}
			pOut0 := mtnktVec3{cx + ct*rxOut, cy + st*ryOut, z0}
			pOut1 := mtnktVec3{cx + ct*rxOut, cy + st*ryOut, z1}
			pIn1 := mtnktVec3{cx + ct*rxIn, cy + st*ryIn, z1}
			if edge.sign > 0 {
				s.addQuad(pOut0, pIn0, pIn1, pOut1, tang, 1, 0, 0, 1)
			} else {
				s.addQuad(pOut1, pIn1, pIn0, pOut0, tang, 1, 0, 0, 1)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Material Buckets
// ---------------------------------------------------------------------------

type mtnktMats struct {
	stainless *mtnktSubmesh
	paint     *mtnktSubmesh
	stripe    *mtnktSubmesh
	chassis   *mtnktSubmesh
	aluminum  *mtnktSubmesh
	hazmat    *mtnktSubmesh
	rubber    *mtnktSubmesh
	glass     *mtnktSubmesh
	headlight *mtnktSubmesh
	beacon    *mtnktSubmesh
	taillight *mtnktSubmesh
}

func mtnktNewMats() *mtnktMats {
	return &mtnktMats{
		stainless: &mtnktSubmesh{},
		paint:     &mtnktSubmesh{},
		stripe:    &mtnktSubmesh{},
		chassis:   &mtnktSubmesh{},
		aluminum:  &mtnktSubmesh{},
		hazmat:    &mtnktSubmesh{},
		rubber:    &mtnktSubmesh{},
		glass:     &mtnktSubmesh{},
		headlight: &mtnktSubmesh{},
		beacon:    &mtnktSubmesh{},
		taillight: &mtnktSubmesh{},
	}
}

func (m *mtnktMats) all() []*mtnktSubmesh {
	return []*mtnktSubmesh{
		m.stainless,
		m.paint,
		m.stripe,
		m.chassis,
		m.aluminum,
		m.hazmat,
		m.rubber,
		m.glass,
		m.headlight,
		m.beacon,
		m.taillight,
	}
}

// ---------------------------------------------------------------------------
// Shared Truck Assembly Helpers
// ---------------------------------------------------------------------------

// mtnktAddWheel builds a heavy commercial truck wheel at axle center (x, y, z).
// side = -1 for left (-X), +1 for right (+X).
func mtnktAddWheel(m *mtnktMats, x, y, z, radius, tireW float64, dual bool, side float64, rng *mtnktRNG) {
	offsets := []float64{0}
	if dual {
		gap := tireW * 0.56
		offsets = []float64{-gap, gap}
	}

	rimR := radius * 0.56
	hubR := radius * 0.24
	lugPhase := rng.rangeF(0, 2.0*math.Pi/8.0)

	for _, off := range offsets {
		wx := x + off
		p0 := mtnktVec3{wx - tireW*0.44, y, z}
		p1 := mtnktVec3{wx + tireW*0.44, y, z}
		// Main rubber tire carcass.
		m.rubber.addCylinder(p0, p1, radius, radius, 22, true, true)
		// Rounded sidewall shoulders.
		shoulderR := radius - tireW*0.14
		m.rubber.addTorus(mtnktVec3{wx - tireW*0.36, y, z}, mtnktVec3{1, 0, 0}, shoulderR, tireW*0.13, 20, 8)
		m.rubber.addTorus(mtnktVec3{wx + tireW*0.36, y, z}, mtnktVec3{1, 0, 0}, shoulderR, tireW*0.13, 20, 8)
	}

	// Outer rim, hubcap, and lug nuts on the outward-facing side.
	outerX := x
	if dual {
		outerX = x + side*(tireW*0.56)
	}
	rimFaceX := outerX + side*(tireW*0.38)
	m.stainless.addCylinder(
		mtnktVec3{outerX - side*tireW*0.20, y, z},
		mtnktVec3{rimFaceX, y, z},
		rimR, rimR*0.92, 18, true, true,
	)
	// Outer rim lip torus.
	m.stainless.addTorus(mtnktVec3{rimFaceX, y, z}, mtnktVec3{1, 0, 0}, rimR*0.90, 0.032, 18, 8)
	// Center axle hubcap.
	m.chassis.addCylinder(
		mtnktVec3{rimFaceX - side*0.02, y, z},
		mtnktVec3{rimFaceX + side*0.075, y, z},
		hubR, hubR*0.86, 14, true, true,
	)
	// 8 lug nuts around the bolt circle.
	boltR := rimR * 0.54
	for i := 0; i < 8; i++ {
		ang := lugPhase + float64(i)*2.0*math.Pi/8.0
		ly := y + math.Sin(ang)*boltR
		lz := z + math.Cos(ang)*boltR
		m.aluminum.addCylinder(
			mtnktVec3{rimFaceX, ly, lz},
			mtnktVec3{rimFaceX + side*0.035, ly, lz},
			0.022, 0.018, 6, false, true,
		)
	}
}

// mtnktAddAxle installs a full left+right axle with beam, differential housing, and wheels.
func mtnktAddAxle(m *mtnktMats, z, wheelR, trackHalf, tireW float64, dual, driven bool, rng *mtnktRNG) {
	// Axle tube spanning left-to-right.
	m.chassis.addCylinder(
		mtnktVec3{-trackHalf, wheelR, z},
		mtnktVec3{trackHalf, wheelR, z},
		0.075, 0.075, 12, true, true,
	)
	// Leaf-spring / air-ride suspension brackets.
	for _, side := range []float64{-1, 1} {
		sx := side * (trackHalf * 0.56)
		m.chassis.addBox(mtnktVec3{sx, wheelR + 0.14, z}, mtnktVec3{0.12, 0.20, 0.72})
	}
	if driven {
		// Central differential pumpkin.
		m.chassis.addSphere(mtnktVec3{0, wheelR, z}, 0.21, 8, 12)
	}
	mtnktAddWheel(m, -trackHalf, wheelR, z, wheelR, tireW, dual, -1, rng)
	mtnktAddWheel(m, trackHalf, wheelR, z, wheelR, tireW, dual, 1, rng)
}

// mtnktAddChassisFrame builds twin longitudinal steel C-channel rails, crossmembers,
// rear underride DOT bumper, mudflaps, and rear taillight clusters.
func mtnktAddChassisFrame(m *mtnktMats, zRear, zFront, frameY, railHalfX, bodyHalfW float64, rearAxleZ, wheelR float64) {
	frameLen := zFront - zRear
	frameMidZ := 0.5 * (zRear + zFront)

	// Twin longitudinal I/C-channel rails.
	for _, side := range []float64{-1, 1} {
		m.chassis.addBox(mtnktVec3{side * railHalfX, frameY, frameMidZ}, mtnktVec3{0.14, 0.24, frameLen})
		// Top & bottom rail flanges.
		m.chassis.addBox(mtnktVec3{side * railHalfX, frameY + 0.12, frameMidZ}, mtnktVec3{0.20, 0.035, frameLen})
		m.chassis.addBox(mtnktVec3{side * railHalfX, frameY - 0.12, frameMidZ}, mtnktVec3{0.20, 0.035, frameLen})
	}

	// Crossmembers along chassis length.
	nCross := 7
	for i := 0; i < nCross; i++ {
		t := float64(i) / float64(nCross-1)
		cz := zRear + 0.35 + t*(frameLen-0.70)
		m.chassis.addBox(mtnktVec3{0, frameY, cz}, mtnktVec3{railHalfX * 2.0, 0.16, 0.12})
	}

	// Rear underride guard bumper.
	bumperZ := zRear - 0.12
	bumperY := wheelR * 0.88
	m.chassis.addBox(mtnktVec3{0, bumperY, bumperZ}, mtnktVec3{bodyHalfW * 1.94, 0.16, 0.14})
	for _, side := range []float64{-1, 1} {
		m.chassis.addBeam(
			mtnktVec3{side * railHalfX, frameY, zRear + 0.05},
			mtnktVec3{side * railHalfX, bumperY, bumperZ},
			0.09, 0.09,
		)
		// Rear mudflaps behind tandem wheels.
		m.rubber.addBox(mtnktVec3{side * (bodyHalfW * 0.78), wheelR * 0.68, rearAxleZ - wheelR - 0.14}, mtnktVec3{0.62, wheelR * 0.95, 0.035})
		// Rear taillight housing & red lamp lenses.
		lightX := side * (bodyHalfW * 0.76)
		m.chassis.addBox(mtnktVec3{lightX, frameY + 0.04, zRear - 0.06}, mtnktVec3{0.44, 0.16, 0.10})
		m.taillight.addBox(mtnktVec3{lightX - side*0.09, frameY + 0.04, zRear - 0.115}, mtnktVec3{0.15, 0.10, 0.03})
		m.taillight.addBox(mtnktVec3{lightX + side*0.09, frameY + 0.04, zRear - 0.115}, mtnktVec3{0.15, 0.10, 0.03})
		// Amber turn signal next to taillights.
		m.beacon.addBox(mtnktVec3{lightX + side*0.24, frameY + 0.04, zRear - 0.11}, mtnktVec3{0.07, 0.09, 0.03})
	}
}

// mtnktAddTankCradles builds heavy steel saddle supports seating the tank onto the frame rails.
func mtnktAddTankCradles(m *mtnktMats, zStart, zEnd, frameTopY, tankCY, rx, ry float64, count int) {
	for i := 0; i < count; i++ {
		t := 0.5
		if count > 1 {
			t = float64(i) / float64(count-1)
		}
		cz := zStart + t*(zEnd-zStart)
		saddleH := math.Max(0.18, (tankCY-ry*0.74)-frameTopY)
		m.chassis.addBox(mtnktVec3{0, frameTopY + saddleH*0.5, cz}, mtnktVec3{rx * 1.48, saddleH, 0.16})
		// Angled cradle wings hugging lower tank arc.
		for _, side := range []float64{-1, 1} {
			m.chassis.addOrientedBox(
				mtnktVec3{side * rx * 0.72, frameTopY + saddleH + 0.10, cz},
				mtnktVec3{0.34, 0.12, 0.16},
				0, 0, side*0.42,
			)
		}
	}
}

// mtnktAddTopCatwalkAndHatches installs the aluminum top catwalk grating,
// rollover protection rails, and N (2..5) pressurized dome hatches.
func mtnktAddTopCatwalkAndHatches(m *mtnktMats, zStart, zEnd, tankTopY, catwalkHalfW float64, hatches int, rng *mtnktRNG) {
	span := zEnd - zStart
	midZ := 0.5 * (zStart + zEnd)
	deckY := tankTopY + 0.05

	// Longitudinal catwalk rails & non-slip cross slats.
	for _, side := range []float64{-1, 1} {
		m.aluminum.addBox(mtnktVec3{side * catwalkHalfW, deckY, midZ}, mtnktVec3{0.07, 0.04, span})
		// Rollover protection coaming rails flanking the hatches.
		railX := side * (catwalkHalfW + 0.12)
		m.aluminum.addBox(mtnktVec3{railX, deckY + 0.14, midZ}, mtnktVec3{0.055, 0.24, span + 0.12})
		// Angled top rollover lip.
		m.aluminum.addBox(mtnktVec3{railX - side*0.03, deckY + 0.26, midZ}, mtnktVec3{0.10, 0.035, span + 0.12})
	}
	nSlats := int(span / 0.22)
	if nSlats < 8 {
		nSlats = 8
	}
	for i := 0; i <= nSlats; i++ {
		sz := zStart + float64(i)/float64(nSlats)*span
		m.aluminum.addBox(mtnktVec3{0, deckY, sz}, mtnktVec3{catwalkHalfW * 1.94, 0.024, 0.09})
	}

	// Vapor recovery manifold pipe running along right rollover rail.
	m.aluminum.addCylinder(
		mtnktVec3{catwalkHalfW + 0.02, deckY + 0.16, zStart + 0.15},
		mtnktVec3{catwalkHalfW + 0.02, deckY + 0.16, zEnd - 0.15},
		0.038, 0.038, 10, true, true,
	)

	// Top dome hatches (2..5) spaced cleanly along the tank crown.
	margin := span * 0.14
	usable := span - 2.0*margin
	for i := 0; i < hatches; i++ {
		t := 0.5
		if hatches > 1 {
			t = float64(i) / float64(hatches-1)
		}
		hz := zStart + margin + t*usable
		// Cylindrical neck collar.
		m.aluminum.addCylinder(
			mtnktVec3{0, tankTopY - 0.04, hz},
			mtnktVec3{0, deckY + 0.16, hz},
			0.26, 0.26, 18, false, true,
		)
		// Bolted flange lip.
		m.stainless.addCylinder(
			mtnktVec3{0, deckY + 0.15, hz},
			mtnktVec3{0, deckY + 0.19, hz},
			0.30, 0.30, 18, true, true,
		)
		// Hinged dome hatch cover.
		m.aluminum.addCylinder(
			mtnktVec3{0, deckY + 0.19, hz},
			mtnktVec3{0, deckY + 0.23, hz},
			0.25, 0.21, 16, false, true,
		)
		// Pressure-relief vent valve & T-handle clamp.
		clampYaw := rng.rangeF(-0.25, 0.25)
		m.chassis.addOrientedBox(mtnktVec3{0, deckY + 0.26, hz}, mtnktVec3{0.34, 0.035, 0.05}, clampYaw, 0, 0)
		m.stainless.addCylinder(
			mtnktVec3{0.12, deckY + 0.22, hz + 0.08},
			mtnktVec3{0.12, deckY + 0.31, hz + 0.08},
			0.032, 0.024, 10, false, true,
		)
		// Vapor branch pipe connecting hatch to vapor recovery rail.
		m.aluminum.addCylinder(
			mtnktVec3{0.20, deckY + 0.14, hz},
			mtnktVec3{catwalkHalfW + 0.02, deckY + 0.16, hz},
			0.026, 0.026, 8, false, false,
		)
	}
}

// mtnktAddRearLadder builds a brushed-aluminum access ladder climbing the rear dome
// up to the top catwalk with curved grab handles.
func mtnktAddRearLadder(m *mtnktMats, zRearDome, yBottom, yTop, halfW float64) {
	railZ := zRearDome - 0.14
	for _, side := range []float64{-1, 1} {
		rx := side * halfW
		// Vertical ladder stringer.
		m.aluminum.addCylinder(
			mtnktVec3{rx, yBottom, railZ},
			mtnktVec3{rx, yTop + 0.24, railZ},
			0.024, 0.024, 10, true, true,
		)
		// Top grab-handle bend over the tank crown.
		m.aluminum.addCylinder(
			mtnktVec3{rx, yTop + 0.24, railZ},
			mtnktVec3{rx, yTop + 0.24, railZ + 0.42},
			0.024, 0.024, 8, true, true,
		)
		// Standoff mounting struts to rear tank head.
		for _, frac := range []float64{0.25, 0.65, 0.92} {
			sy := yBottom + frac*(yTop-yBottom)
			m.aluminum.addCylinder(
				mtnktVec3{rx, sy, railZ},
				mtnktVec3{rx, sy, zRearDome + 0.12},
				0.020, 0.020, 8, false, false,
			)
		}
	}
	// Ladder rungs.
	nRungs := int((yTop - yBottom) / 0.30)
	if nRungs < 5 {
		nRungs = 5
	}
	for i := 0; i <= nRungs; i++ {
		ry := yBottom + 0.12 + float64(i)/float64(nRungs)*(yTop-yBottom-0.16)
		m.aluminum.addCylinder(
			mtnktVec3{-halfW, ry, railZ},
			mtnktVec3{halfW, ry, railZ},
			0.018, 0.018, 8, false, false,
		)
	}
}

// mtnktAddHoseTubes mounts twin cylindrical steel hose storage tubes along the lower tank flanks.
func mtnktAddHoseTubes(m *mtnktMats, zStart, zEnd, y, xOff, radius float64) {
	for _, side := range []float64{-1, 1} {
		tx := side * xOff
		m.chassis.addCylinder(
			mtnktVec3{tx, y, zStart},
			mtnktVec3{tx, y, zEnd},
			radius, radius, 14, true, true,
		)
		// Brushed-aluminum latched end caps.
		m.aluminum.addCylinder(
			mtnktVec3{tx, y, zStart - 0.06},
			mtnktVec3{tx, y, zStart + 0.02},
			radius*1.08, radius*1.08, 14, true, true,
		)
		m.aluminum.addCylinder(
			mtnktVec3{tx, y, zEnd - 0.02},
			mtnktVec3{tx, y, zEnd + 0.06},
			radius*1.08, radius*1.08, 14, true, true,
		)
		// Mounting strap brackets.
		for _, frac := range []float64{0.2, 0.5, 0.8} {
			bz := zStart + frac*(zEnd-zStart)
			m.chassis.addBox(mtnktVec3{tx - side*radius*0.6, y + radius*0.7, bz}, mtnktVec3{radius * 1.4, 0.06, 0.09})
		}
	}
}

// mtnktAddSideValveCabinet builds an under-tank discharge manifold cabinet with spigots & levers.
func mtnktAddSideValveCabinet(m *mtnktMats, xSide, y, zCenter, length float64, rng *mtnktRNG) {
	sign := 1.0
	if xSide < 0 {
		sign = -1.0
	}
	// Outer cabinet housing.
	m.chassis.addBox(mtnktVec3{xSide, y, zCenter}, mtnktVec3{0.44, 0.52, length})
	// Brushed-aluminum recessed door trim & handle.
	m.aluminum.addBox(mtnktVec3{xSide + sign*0.225, y + 0.18, zCenter}, mtnktVec3{0.03, 0.10, length * 0.92})
	// 4 discharge manifold spigots + lever handles.
	for i := 0; i < 4; i++ {
		t := float64(i)/3.0 - 0.5
		vz := zCenter + t*(length*0.72)
		m.aluminum.addCylinder(
			mtnktVec3{xSide + sign*0.14, y - 0.06, vz},
			mtnktVec3{xSide + sign*0.30, y - 0.06, vz},
			0.055, 0.050, 12, false, true,
		)
		// Valve lever handle.
		leverPitch := rng.rangeF(-0.35, 0.35)
		m.hazmat.addOrientedBox(
			mtnktVec3{xSide + sign*0.26, y + 0.06, vz},
			mtnktVec3{0.03, 0.15, 0.035},
			0, leverPitch, 0,
		)
	}
}

// mtnktAddHazmatPlacard adds a 45-degree diamond hazmat placard facing along axis.
// faceDir: "rear" (-Z), "left" (-X), or "right" (+X).
func mtnktAddHazmatPlacard(m *mtnktMats, pos mtnktVec3, size float64, faceDir string) {
	switch faceDir {
	case "rear":
		// Backing steel diamond.
		m.chassis.addOrientedBox(pos, mtnktVec3{size, size, 0.025}, 0, 0, math.Pi*0.25)
		// White/aluminum inner border.
		m.stripe.addOrientedBox(pos.add(mtnktVec3{0, 0, -0.015}), mtnktVec3{size * 0.90, size * 0.90, 0.012}, 0, 0, math.Pi*0.25)
		// Orange-red hazmat diamond face.
		m.hazmat.addOrientedBox(pos.add(mtnktVec3{0, 0, -0.022}), mtnktVec3{size * 0.78, size * 0.78, 0.012}, 0, 0, math.Pi*0.25)
	case "left":
		m.chassis.addOrientedBox(pos, mtnktVec3{0.025, size, size}, 0, math.Pi*0.25, 0)
		m.stripe.addOrientedBox(pos.add(mtnktVec3{-0.015, 0, 0}), mtnktVec3{0.012, size * 0.90, size * 0.90}, 0, math.Pi*0.25, 0)
		m.hazmat.addOrientedBox(pos.add(mtnktVec3{-0.022, 0, 0}), mtnktVec3{0.012, size * 0.78, size * 0.78}, 0, math.Pi*0.25, 0)
	case "right":
		m.chassis.addOrientedBox(pos, mtnktVec3{0.025, size, size}, 0, math.Pi*0.25, 0)
		m.stripe.addOrientedBox(pos.add(mtnktVec3{0.015, 0, 0}), mtnktVec3{0.012, size * 0.90, size * 0.90}, 0, math.Pi*0.25, 0)
		m.hazmat.addOrientedBox(pos.add(mtnktVec3{0.022, 0, 0}), mtnktVec3{0.012, size * 0.78, size * 0.78}, 0, math.Pi*0.25, 0)
	}
}

// mtnktAddRoofBeacon adds a cylindrical amber warning beacon on an aluminum base.
func mtnktAddRoofBeacon(m *mtnktMats, pos mtnktVec3, radius, height float64, lit bool) {
	m.chassis.addCylinder(pos, pos.add(mtnktVec3{0, height * 0.30, 0}), radius*1.12, radius*1.05, 14, true, true)
	m.beacon.addCylinder(
		pos.add(mtnktVec3{0, height * 0.30, 0}),
		pos.add(mtnktVec3{0, height * 0.88, 0}),
		radius, radius*0.90, 14, false, true,
	)
	m.beacon.addSphere(pos.add(mtnktVec3{0, height * 0.88, 0}), radius*0.88, 6, 12)
	if lit {
		// Subtle inner glowing reflector ring when beacons are illuminated.
		m.headlight.addTorus(pos.add(mtnktVec3{0, height * 0.58, 0}), mtnktVec3{0, 1, 0}, radius*0.52, radius*0.14, 12, 6)
	}
}

// ---------------------------------------------------------------------------
// Style 1: Fuel — Stainless-Steel Highway Gasoline Tanker Semi-Truck
// ---------------------------------------------------------------------------

func mtnktBuildFuel(m *mtnktMats, opts mtnktOptions, rng *mtnktRNG) {
	const (
		wheelR    = 0.52
		tireW     = 0.28
		trackHalf = 1.00
		frameY    = 0.96
		railHalfX = 0.44
		bodyHalfW = 1.24
		zRear     = -5.10
		zFront    = 5.15
	)

	// 3 axles: front steer + rear tandem duals.
	mtnktAddAxle(m, 3.65, wheelR, trackHalf+0.08, tireW, false, false, rng)
	mtnktAddAxle(m, -2.55, wheelR, trackHalf-0.06, tireW, true, true, rng)
	mtnktAddAxle(m, -3.95, wheelR, trackHalf-0.06, tireW, true, true, rng)

	mtnktAddChassisFrame(m, zRear, zFront, frameY, railHalfX, bodyHalfW, -3.95, wheelR)

	// --- Long-Nose Tractor Cab (+Z) ---
	cabRearZ := 1.45
	cabFrontZ := 3.15
	hoodFrontZ := 5.05
	cabBaseY := frameY + 0.14
	cabTopY := 3.05
	cabW := 2.26

	// Main cab body + sleeper.
	m.paint.addBox(mtnktVec3{0, 0.5 * (cabBaseY + cabTopY), 0.5 * (cabRearZ + cabFrontZ)}, mtnktVec3{cabW, cabTopY - cabBaseY, cabFrontZ - cabRearZ})
	// Roof aerodynamic fairing cap.
	m.paint.addBox(mtnktVec3{0, cabTopY + 0.08, 0.5 * (cabRearZ + cabFrontZ)}, mtnktVec3{cabW * 0.92, 0.16, (cabFrontZ - cabRearZ) * 0.90})
	// Accent livery stripe along cab sides.
	m.stripe.addBox(mtnktVec3{0, cabBaseY + 0.58, 0.5 * (cabRearZ + cabFrontZ)}, mtnktVec3{cabW + 0.03, 0.14, cabFrontZ - cabRearZ + 0.02})

	// Long-nose engine hood.
	hoodLen := hoodFrontZ - cabFrontZ
	hoodMidZ := 0.5 * (cabFrontZ + hoodFrontZ)
	hoodTopY := 2.26
	hoodW := 1.44
	m.paint.addBox(mtnktVec3{0, 0.5 * (cabBaseY + hoodTopY), hoodMidZ}, mtnktVec3{hoodW, hoodTopY - cabBaseY, hoodLen})
	// Slightly tapered hood crown.
	m.paint.addBox(mtnktVec3{0, hoodTopY + 0.04, hoodMidZ - 0.06}, mtnktVec3{hoodW * 0.88, 0.08, hoodLen * 0.94})
	// Chrome hood center trim strip.
	m.stainless.addBox(mtnktVec3{0, hoodTopY + 0.09, hoodMidZ}, mtnktVec3{0.08, 0.03, hoodLen * 0.92})

	// Front fenders over steer wheels.
	for _, side := range []float64{-1, 1} {
		m.paint.addBox(mtnktVec3{side * 0.96, 1.42, 3.85}, mtnktVec3{0.52, 0.42, 1.55})
		m.paint.addOrientedBox(mtnktVec3{side * 0.96, 1.24, 4.72}, mtnktVec3{0.50, 0.50, 0.48}, 0, 0.35, 0)
		// Headlight bezels & glowing lamps.
		m.stainless.addBox(mtnktVec3{side * 0.95, 1.28, 4.98}, mtnktVec3{0.34, 0.18, 0.10})
		m.headlight.addBox(mtnktVec3{side * 0.95, 1.28, 5.04}, mtnktVec3{0.28, 0.12, 0.03})
		// Amber turn indicator beside headlight.
		m.beacon.addBox(mtnktVec3{side * 1.15, 1.28, 4.98}, mtnktVec3{0.08, 0.12, 0.06})
	}

	// Bold chrome radiator grille with vertical slats.
	m.stainless.addBox(mtnktVec3{0, 0.5 * (cabBaseY + hoodTopY), hoodFrontZ + 0.04}, mtnktVec3{hoodW * 0.86, hoodTopY - cabBaseY - 0.08, 0.10})
	m.chassis.addBox(mtnktVec3{0, 0.5 * (cabBaseY + hoodTopY), hoodFrontZ + 0.06}, mtnktVec3{hoodW * 0.76, hoodTopY - cabBaseY - 0.22, 0.08})
	for i := -4; i <= 4; i++ {
		m.stainless.addBox(mtnktVec3{float64(i) * 0.11, 0.5 * (cabBaseY + hoodTopY), hoodFrontZ + 0.10}, mtnktVec3{0.032, hoodTopY - cabBaseY - 0.24, 0.03})
	}

	// Heavy chrome front bumper.
	m.stainless.addBox(mtnktVec3{0, 0.72, zFront + 0.10}, mtnktVec3{bodyHalfW * 1.96, 0.34, 0.20})
	// Tow hooks on bumper.
	for _, side := range []float64{-1, 1} {
		m.chassis.addBox(mtnktVec3{side * 0.46, 0.72, zFront + 0.22}, mtnktVec3{0.08, 0.08, 0.12})
	}

	// Tinted windshield, side windows, and sun visor.
	m.glass.addBox(mtnktVec3{0, 2.58, cabFrontZ + 0.015}, mtnktVec3{cabW * 0.86, 0.62, 0.04})
	m.chassis.addBox(mtnktVec3{0, 2.58, cabFrontZ + 0.025}, mtnktVec3{0.05, 0.64, 0.05}) // center mullion
	for _, side := range []float64{-1, 1} {
		m.glass.addBox(mtnktVec3{side * (cabW*0.5 + 0.015), 2.56, 2.52}, mtnktVec3{0.04, 0.56, 0.96})
		// Wing mirrors on chrome brackets.
		m.stainless.addCylinder(mtnktVec3{side * (cabW * 0.5), 2.74, 2.94}, mtnktVec3{side * (cabW*0.5 + 0.24), 2.74, 2.94}, 0.018, 0.018, 8, false, false)
		m.stainless.addCylinder(mtnktVec3{side * (cabW * 0.5), 2.26, 2.94}, mtnktVec3{side * (cabW*0.5 + 0.24), 2.26, 2.94}, 0.018, 0.018, 8, false, false)
		m.stainless.addBox(mtnktVec3{side * (cabW*0.5 + 0.25), 2.50, 2.90}, mtnktVec3{0.08, 0.52, 0.18})
		// Cylindrical chrome saddle fuel tanks & step treads under cab doors.
		m.stainless.addCylinder(mtnktVec3{side * 0.96, 0.86, 1.55}, mtnktVec3{side * 0.96, 0.86, 2.85}, 0.28, 0.28, 16, true, true)
		m.aluminum.addBox(mtnktVec3{side * 1.18, 0.72, 2.38}, mtnktVec3{0.18, 0.04, 0.88})
		// Air-cleaner canisters flanking hood rear.
		m.stainless.addCylinder(mtnktVec3{side * 0.92, 1.72, 3.24}, mtnktVec3{side * 0.92, 2.34, 3.24}, 0.17, 0.17, 14, true, true)
	}
	// Chrome sun visor over windshield.
	m.stainless.addOrientedBox(mtnktVec3{0, 2.96, cabFrontZ + 0.14}, mtnktVec3{cabW * 0.92, 0.05, 0.28}, 0, 0.28, 0)

	// Roof clearance lights & twin amber roof warning beacons.
	for i := -2; i <= 2; i++ {
		m.beacon.addBox(mtnktVec3{float64(i) * 0.34, cabTopY + 0.18, cabFrontZ - 0.06}, mtnktVec3{0.09, 0.06, 0.10})
	}
	for _, side := range []float64{-1, 1} {
		mtnktAddRoofBeacon(m, mtnktVec3{side * 0.74, cabTopY + 0.16, 2.35}, 0.09, 0.20, opts.Lit)
	}

	// Twin vertical chrome exhaust stacks behind cab with heat shields & angled turnouts.
	for _, side := range []float64{-1, 1} {
		exX := side * (cabW*0.5 + 0.08)
		exZ := cabRearZ + 0.08
		m.stainless.addCylinder(mtnktVec3{exX, 1.15, exZ}, mtnktVec3{exX, 3.38, exZ}, 0.072, 0.072, 14, true, true)
		// Perforated heat shield sleeve.
		m.aluminum.addCylinder(mtnktVec3{exX, 1.50, exZ}, mtnktVec3{exX, 2.72, exZ}, 0.098, 0.098, 14, true, true)
		// Angled turnout tip.
		m.stainless.addCylinder(mtnktVec3{exX, 3.36, exZ}, mtnktVec3{exX + side*0.14, 3.52, exZ - 0.06}, 0.072, 0.068, 12, false, true)
	}

	// --- Polished Stainless-Steel Elliptical Pressurized Tank Barrel ---
	tankZStart := -4.45
	tankZEnd := 0.75
	tankLen := tankZEnd - tankZStart
	tankMidZ := 0.5 * (tankZStart + tankZEnd)
	tankRx := 1.18
	tankRy := 0.92
	tankCY := frameY + 0.22 + tankRy
	domeDepth := 0.55

	m.stainless.addEllipticalTank(mtnktVec3{0, tankCY, tankMidZ}, tankLen, tankRx, tankRy, domeDepth, 32, 6)

	// Circumferential stainless reinforcement rings.
	nRings := 6
	for i := 0; i < nRings; i++ {
		rz := tankZStart + 0.18 + float64(i)/float64(nRings-1)*(tankLen-0.36)
		m.stainless.addEllipticalBand(0, tankCY, rz-0.055, rz+0.055, tankRx-0.01, tankRy-0.01, tankRx+0.042, tankRy+0.042, 32, 0, 2.0*math.Pi)
	}
	// Painted crimson & white side livery stripes hugging the barrel flanks.
	for _, arc := range [][2]float64{{-0.24, 0.24}, {math.Pi - 0.24, math.Pi + 0.24}} {
		m.paint.addEllipticalBand(0, tankCY, tankZStart+0.08, tankZEnd-0.08, tankRx-0.005, tankRy-0.005, tankRx+0.016, tankRy+0.016, 10, arc[0], arc[1])
		m.stripe.addEllipticalBand(0, tankCY, tankZStart+0.08, tankZEnd-0.08, tankRx+0.005, tankRy+0.005, tankRx+0.022, tankRy+0.022, 6, arc[0]*0.32, arc[1]*0.32)
	}

	// Tank mounting cradles.
	mtnktAddTankCradles(m, tankZStart+0.25, tankZEnd-0.25, frameY+0.12, tankCY, tankRx, tankRy, 5)

	// Top catwalk, rollover protection rails, and N dome hatches.
	mtnktAddTopCatwalkAndHatches(m, tankZStart+0.15, tankZEnd-0.15, tankCY+tankRy, 0.42, opts.Hatches, rng)

	// Rear curved access ladder.
	mtnktAddRearLadder(m, tankZStart-domeDepth, frameY-0.18, tankCY+tankRy+0.05, 0.24)

	// Twin side hose storage tubes.
	mtnktAddHoseTubes(m, tankZStart-0.10, tankZEnd-0.15, frameY+0.34, 1.14, 0.105)

	// Side discharge valve cabinet (right flank between front & rear axles).
	mtnktAddSideValveCabinet(m, 0.96, frameY-0.04, -0.55, 1.48, rng)
	// Opposite side toolbox cabinet.
	m.chassis.addBox(mtnktVec3{-0.96, frameY - 0.04, -0.55}, mtnktVec3{0.44, 0.48, 1.32})
	m.aluminum.addBox(mtnktVec3{-1.19, frameY - 0.04, -0.55}, mtnktVec3{0.03, 0.36, 1.16})

	// Diamond hazmat placards on rear dome and both tank flanks.
	mtnktAddHazmatPlacard(m, mtnktVec3{0.58, tankCY - 0.12, tankZStart - domeDepth - 0.02}, 0.38, "rear")
	mtnktAddHazmatPlacard(m, mtnktVec3{-tankRx - 0.04, tankCY - 0.06, tankMidZ + 0.15}, 0.38, "left")
	mtnktAddHazmatPlacard(m, mtnktVec3{tankRx + 0.04, tankCY - 0.06, tankMidZ + 0.15}, 0.38, "right")
}

// ---------------------------------------------------------------------------
// Style 2: Aviation — Low-Profile Airport Jet-Fuel Refueler Bowser
// ---------------------------------------------------------------------------

func mtnktBuildAviation(m *mtnktMats, opts mtnktOptions, rng *mtnktRNG) {
	const (
		wheelR    = 0.46
		tireW     = 0.28
		trackHalf = 1.02
		frameY    = 0.86
		railHalfX = 0.48
		bodyHalfW = 1.28
		zRear     = -5.05
		zFront    = 5.05
	)

	// Low-profile 3-axle airport apron chassis.
	mtnktAddAxle(m, 3.65, wheelR, trackHalf+0.06, tireW, false, false, rng)
	mtnktAddAxle(m, -2.55, wheelR, trackHalf-0.06, tireW, true, true, rng)
	mtnktAddAxle(m, -3.85, wheelR, trackHalf-0.06, tireW, true, true, rng)

	mtnktAddChassisFrame(m, zRear, zFront, frameY, railHalfX, bodyHalfW, -3.85, wheelR)

	// --- Low-Profile Forward-Control Airport Cab ---
	cabRearZ := 3.00
	cabFrontZ := 4.95
	cabBaseY := frameY + 0.06
	cabTopY := 2.48
	cabW := 2.42

	m.paint.addBox(mtnktVec3{0, 0.5 * (cabBaseY + cabTopY), 0.5 * (cabRearZ + cabFrontZ)}, mtnktVec3{cabW, cabTopY - cabBaseY, cabFrontZ - cabRearZ})
	// High-visibility safety-yellow airport apron waist stripe & front bumper.
	m.stripe.addBox(mtnktVec3{0, cabBaseY + 0.42, 0.5 * (cabRearZ + cabFrontZ)}, mtnktVec3{cabW + 0.03, 0.22, cabFrontZ - cabRearZ + 0.03})
	m.stripe.addBox(mtnktVec3{0, 0.62, zFront + 0.06}, mtnktVec3{bodyHalfW * 1.96, 0.30, 0.22})

	// Panoramic forward-control windshield & side windows.
	m.glass.addBox(mtnktVec3{0, 1.98, cabFrontZ + 0.015}, mtnktVec3{cabW * 0.90, 0.72, 0.04})
	for _, side := range []float64{-1, 1} {
		m.glass.addBox(mtnktVec3{side * (cabW*0.5 + 0.015), 1.98, 4.18}, mtnktVec3{0.04, 0.66, 1.24})
		// Quad low-mounted apron headlights.
		m.chassis.addBox(mtnktVec3{side * 0.94, 1.12, cabFrontZ + 0.03}, mtnktVec3{0.44, 0.20, 0.08})
		m.headlight.addBox(mtnktVec3{side * 0.86, 1.12, cabFrontZ + 0.075}, mtnktVec3{0.16, 0.13, 0.03})
		m.headlight.addBox(mtnktVec3{side * 1.04, 1.12, cabFrontZ + 0.075}, mtnktVec3{0.14, 0.13, 0.03})
		// Compact side mirrors.
		m.chassis.addBox(mtnktVec3{side * (cabW*0.5 + 0.16), 2.02, 4.78}, mtnktVec3{0.06, 0.42, 0.14})
		m.chassis.addCylinder(mtnktVec3{side * (cabW * 0.5), 2.16, 4.80}, mtnktVec3{side * (cabW*0.5 + 0.16), 2.16, 4.78}, 0.016, 0.016, 8, false, false)
	}
	// Front ventilation grille.
	m.chassis.addBox(mtnktVec3{0, 1.16, cabFrontZ + 0.02}, mtnktVec3{1.10, 0.38, 0.06})
	for i := -3; i <= 3; i++ {
		m.aluminum.addBox(mtnktVec3{0, 1.16 + float64(i)*0.05, cabFrontZ + 0.055}, mtnktVec3{1.02, 0.02, 0.02})
	}

	// Roof lightbar with twin flashing amber airport beacons.
	m.aluminum.addBox(mtnktVec3{0, cabTopY + 0.06, 4.20}, mtnktVec3{1.42, 0.07, 0.24})
	mtnktAddRoofBeacon(m, mtnktVec3{-0.52, cabTopY + 0.09, 4.20}, 0.11, 0.22, opts.Lit)
	mtnktAddRoofBeacon(m, mtnktVec3{0.52, cabTopY + 0.09, 4.20}, 0.11, 0.22, opts.Lit)
	mtnktAddRoofBeacon(m, mtnktVec3{0, cabTopY + 0.09, 4.20}, 0.09, 0.18, opts.Lit)

	// --- Dual Hose Reels & Pump Metering Bay (between cab and tank) ---
	bayZRear := 1.45
	bayZFront := 2.90
	bayMidZ := 0.5 * (bayZRear + bayZFront)
	bayTopY := 2.18

	// Open-frame pump bay enclosure.
	m.chassis.addBox(mtnktVec3{0, frameY + 0.06, bayMidZ}, mtnktVec3{bodyHalfW * 1.88, 0.12, bayZFront - bayZRear})
	for _, side := range []float64{-1, 1} {
		// Corner structural posts.
		m.chassis.addBox(mtnktVec3{side * 1.10, 0.5 * (frameY + bayTopY), bayZRear + 0.08}, mtnktVec3{0.09, bayTopY - frameY, 0.09})
		m.chassis.addBox(mtnktVec3{side * 1.10, 0.5 * (frameY + bayTopY), bayZFront - 0.08}, mtnktVec3{0.09, bayTopY - frameY, 0.09})

		// Large side-mounted aviation fueling hose reel.
		reelX := side * 0.86
		reelY := frameY + 0.62
		reelZ := bayMidZ + side*0.04
		// Aluminum reel drum & side flanges.
		m.aluminum.addCylinder(mtnktVec3{reelX - side*0.24, reelY, reelZ}, mtnktVec3{reelX + side*0.24, reelY, reelZ}, 0.42, 0.42, 18, true, true)
		m.aluminum.addCylinder(mtnktVec3{reelX - side*0.26, reelY, reelZ}, mtnktVec3{reelX - side*0.22, reelY, reelZ}, 0.46, 0.46, 18, true, true)
		m.aluminum.addCylinder(mtnktVec3{reelX + side*0.22, reelY, reelZ}, mtnktVec3{reelX + side*0.26, reelY, reelZ}, 0.46, 0.46, 18, true, true)
		// Coiled black rubber aviation fueling hose wraps.
		for w := 0; w < 5; w++ {
			wx := reelX + side*(-0.16+float64(w)*0.08)
			m.rubber.addTorus(mtnktVec3{wx, reelY, reelZ}, mtnktVec3{1, 0, 0}, 0.36, 0.045, 20, 8)
		}
		// Nozzle coupler hanging beside reel.
		m.stainless.addCylinder(mtnktVec3{reelX + side*0.26, reelY - 0.16, reelZ + 0.30}, mtnktVec3{reelX + side*0.26, reelY + 0.14, reelZ + 0.30}, 0.045, 0.038, 10, true, true)
	}
	// Central metering manifold & filter-separator drum inside bay.
	m.stainless.addCylinder(mtnktVec3{0, frameY + 0.52, bayZRear + 0.25}, mtnktVec3{0, frameY + 0.52, bayZFront - 0.25}, 0.26, 0.26, 16, true, true)
	m.hazmat.addCylinder(mtnktVec3{0.42, frameY + 0.34, bayZFront - 0.18}, mtnktVec3{0.42, frameY + 0.82, bayZFront - 0.18}, 0.09, 0.09, 12, true, true) // fire extinguisher

	// --- Elevating Scissor Fueling Platform atop Pump Bay ---
	liftDelta := rng.rangeF(0.0, 0.18)
	platBaseY := bayTopY + 0.04
	platDeckY := platBaseY + 0.62 + liftDelta
	platW := 2.24
	platLen := 1.48

	// Twin crossed scissor-lift X-arm assemblies.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.88
		m.stripe.addBeam(mtnktVec3{sx, platBaseY, bayZRear + 0.16}, mtnktVec3{sx, platDeckY, bayZFront - 0.16}, 0.07, 0.07)
		m.stripe.addBeam(mtnktVec3{sx, platBaseY, bayZFront - 0.16}, mtnktVec3{sx, platDeckY, bayZRear + 0.16}, 0.07, 0.07)
		// Hydraulic lift ram cylinder.
		m.stainless.addCylinder(mtnktVec3{sx * 0.72, platBaseY, bayMidZ - 0.18}, mtnktVec3{sx * 0.72, platDeckY, bayMidZ + 0.18}, 0.042, 0.036, 10, true, true)
	}
	// Brushed-aluminum elevating work platform deck + safety guardrails.
	m.aluminum.addBox(mtnktVec3{0, platDeckY, bayMidZ}, mtnktVec3{platW, 0.07, platLen})
	railTopY := platDeckY + 0.62
	railMidY := platDeckY + 0.32
	for _, sx := range []float64{-platW * 0.48, platW * 0.48} {
		for _, sz := range []float64{bayMidZ - platLen*0.46, bayMidZ + platLen*0.46} {
			m.aluminum.addCylinder(mtnktVec3{sx, platDeckY, sz}, mtnktVec3{sx, railTopY, sz}, 0.022, 0.022, 8, false, true)
		}
		m.aluminum.addCylinder(mtnktVec3{sx, railTopY, bayMidZ - platLen*0.46}, mtnktVec3{sx, railTopY, bayMidZ + platLen*0.46}, 0.022, 0.022, 8, true, true)
		m.aluminum.addCylinder(mtnktVec3{sx, railMidY, bayMidZ - platLen*0.46}, mtnktVec3{sx, railMidY, bayMidZ + platLen*0.46}, 0.018, 0.018, 8, true, true)
	}
	for _, sz := range []float64{bayMidZ - platLen*0.46, bayMidZ + platLen*0.46} {
		m.aluminum.addCylinder(mtnktVec3{-platW * 0.48, railTopY, sz}, mtnktVec3{platW * 0.48, railTopY, sz}, 0.022, 0.022, 8, true, true)
		m.aluminum.addCylinder(mtnktVec3{-platW * 0.48, railMidY, sz}, mtnktVec3{platW * 0.48, railMidY, sz}, 0.018, 0.018, 8, true, true)
	}
	// Under-wing fueling coupler stand on platform.
	m.stainless.addCylinder(mtnktVec3{0.45, platDeckY, bayMidZ}, mtnktVec3{0.45, railTopY + 0.14, bayMidZ}, 0.045, 0.040, 10, false, true)

	// --- Low-Profile Elliptical Stainless Tank Barrel ---
	tankZStart := -4.45
	tankZEnd := 0.85
	tankLen := tankZEnd - tankZStart
	tankMidZ := 0.5 * (tankZStart + tankZEnd)
	tankRx := 1.24
	tankRy := 0.78
	tankCY := frameY + 0.18 + tankRy
	domeDepth := 0.48

	m.stainless.addEllipticalTank(mtnktVec3{0, tankCY, tankMidZ}, tankLen, tankRx, tankRy, domeDepth, 32, 6)

	// Circumferential reinforcement bands.
	for i := 0; i < 6; i++ {
		rz := tankZStart + 0.20 + float64(i)/5.0*(tankLen-0.40)
		m.stainless.addEllipticalBand(0, tankCY, rz-0.05, rz+0.05, tankRx-0.01, tankRy-0.01, tankRx+0.038, tankRy+0.038, 32, 0, 2.0*math.Pi)
	}
	// High-vis navy & safety-yellow aviation stripe bands.
	for _, arc := range [][2]float64{{-0.22, 0.22}, {math.Pi - 0.22, math.Pi + 0.22}} {
		m.paint.addEllipticalBand(0, tankCY, tankZStart+0.06, tankZEnd-0.06, tankRx-0.005, tankRy-0.005, tankRx+0.015, tankRy+0.015, 10, arc[0], arc[1])
		m.stripe.addEllipticalBand(0, tankCY, tankZStart+0.06, tankZEnd-0.06, tankRx+0.005, tankRy+0.005, tankRx+0.022, tankRy+0.022, 6, arc[0]*0.38, arc[1]*0.38)
	}

	mtnktAddTankCradles(m, tankZStart+0.25, tankZEnd-0.25, frameY+0.12, tankCY, tankRx, tankRy, 5)
	mtnktAddTopCatwalkAndHatches(m, tankZStart+0.15, tankZEnd-0.15, tankCY+tankRy, 0.44, opts.Hatches, rng)
	mtnktAddRearLadder(m, tankZStart-domeDepth, frameY-0.16, tankCY+tankRy+0.05, 0.24)
	mtnktAddHoseTubes(m, tankZStart-0.05, tankZEnd-0.10, frameY+0.26, 1.18, 0.095)

	// Hazmat Jet-A1 diamond placards.
	mtnktAddHazmatPlacard(m, mtnktVec3{0.62, tankCY - 0.08, tankZStart - domeDepth - 0.02}, 0.38, "rear")
	mtnktAddHazmatPlacard(m, mtnktVec3{-tankRx - 0.04, tankCY - 0.04, tankMidZ}, 0.38, "left")
	mtnktAddHazmatPlacard(m, mtnktVec3{tankRx + 0.04, tankCY - 0.04, tankMidZ}, 0.38, "right")
}

// ---------------------------------------------------------------------------
// Style 3: Water — Municipal / Construction Water-Spray Tanker Truck
// ---------------------------------------------------------------------------

func mtnktBuildWater(m *mtnktMats, opts mtnktOptions, rng *mtnktRNG) {
	const (
		wheelR    = 0.54
		tireW     = 0.30
		trackHalf = 1.00
		frameY    = 1.00
		railHalfX = 0.44
		bodyHalfW = 1.24
		zRear     = -4.95
		zFront    = 4.95
	)

	// Rugged high-clearance 3-axle chassis.
	mtnktAddAxle(m, 3.45, wheelR, trackHalf+0.08, tireW, false, false, rng)
	mtnktAddAxle(m, -2.35, wheelR, trackHalf-0.06, tireW, true, true, rng)
	mtnktAddAxle(m, -3.75, wheelR, trackHalf-0.06, tireW, true, true, rng)

	mtnktAddChassisFrame(m, zRear, zFront, frameY, railHalfX, bodyHalfW, -3.75, wheelR)

	// --- Rugged Vocational / Construction Cab ---
	cabRearZ := 1.75
	cabFrontZ := 3.35
	hoodFrontZ := 4.80
	cabBaseY := frameY + 0.14
	cabTopY := 3.00
	cabW := 2.24

	m.paint.addBox(mtnktVec3{0, 0.5 * (cabBaseY + cabTopY), 0.5 * (cabRearZ + cabFrontZ)}, mtnktVec3{cabW, cabTopY - cabBaseY, cabFrontZ - cabRearZ})
	m.stripe.addBox(mtnktVec3{0, cabBaseY + 0.52, 0.5 * (cabRearZ + cabFrontZ)}, mtnktVec3{cabW + 0.03, 0.16, cabFrontZ - cabRearZ + 0.02})

	// Stubby vocational engine hood.
	hoodLen := hoodFrontZ - cabFrontZ
	hoodMidZ := 0.5 * (cabFrontZ + hoodFrontZ)
	hoodTopY := 2.24
	hoodW := 1.54
	m.paint.addBox(mtnktVec3{0, 0.5 * (cabBaseY + hoodTopY), hoodMidZ}, mtnktVec3{hoodW, hoodTopY - cabBaseY, hoodLen})

	// Heavy dark-steel front fenders, grille, and off-road bull-bar bumper.
	for _, side := range []float64{-1, 1} {
		m.chassis.addBox(mtnktVec3{side * 0.98, 1.44, 3.65}, mtnktVec3{0.50, 0.36, 1.46})
		m.chassis.addBox(mtnktVec3{side * 0.96, 1.32, 4.74}, mtnktVec3{0.34, 0.20, 0.12})
		m.headlight.addBox(mtnktVec3{side * 0.96, 1.32, 4.81}, mtnktVec3{0.26, 0.13, 0.03})
	}
	m.chassis.addBox(mtnktVec3{0, 0.5 * (cabBaseY + hoodTopY), hoodFrontZ + 0.04}, mtnktVec3{hoodW * 0.82, hoodTopY - cabBaseY - 0.14, 0.10})
	for i := -3; i <= 3; i++ {
		m.aluminum.addBox(mtnktVec3{float64(i) * 0.15, 0.5 * (cabBaseY + hoodTopY), hoodFrontZ + 0.095}, mtnktVec3{0.04, hoodTopY - cabBaseY - 0.22, 0.03})
	}
	// Heavy bull-bar bumper with vertical brush guards.
	m.chassis.addBox(mtnktVec3{0, 0.78, zFront + 0.06}, mtnktVec3{bodyHalfW * 1.98, 0.34, 0.22})
	for _, side := range []float64{-1, 1} {
		m.chassis.addCylinder(mtnktVec3{side * 0.55, 0.92, zFront + 0.12}, mtnktVec3{side * 0.55, 1.66, zFront + 0.12}, 0.038, 0.038, 10, true, true)
	}
	m.chassis.addCylinder(mtnktVec3{-0.55, 1.62, zFront + 0.12}, mtnktVec3{0.55, 1.62, zFront + 0.12}, 0.036, 0.036, 10, true, true)

	// Windshield, side windows, mirrors, single vertical exhaust stack, roof amber lightbar.
	m.glass.addBox(mtnktVec3{0, 2.54, cabFrontZ + 0.015}, mtnktVec3{cabW * 0.86, 0.60, 0.04})
	for _, side := range []float64{-1, 1} {
		m.glass.addBox(mtnktVec3{side * (cabW*0.5 + 0.015), 2.52, 2.66}, mtnktVec3{0.04, 0.54, 0.94})
		m.chassis.addBox(mtnktVec3{side * (cabW*0.5 + 0.22), 2.48, 3.06}, mtnktVec3{0.07, 0.46, 0.16})
		m.chassis.addCylinder(mtnktVec3{side * (cabW * 0.5), 2.68, 3.08}, mtnktVec3{side * (cabW*0.5 + 0.22), 2.68, 3.06}, 0.018, 0.018, 8, false, false)
		m.chassis.addCylinder(mtnktVec3{side * (cabW * 0.5), 2.28, 3.08}, mtnktVec3{side * (cabW*0.5 + 0.22), 2.28, 3.06}, 0.018, 0.018, 8, false, false)
	}
	// Single right-side exhaust stack.
	m.stainless.addCylinder(mtnktVec3{cabW*0.5 + 0.09, 1.16, cabRearZ + 0.12}, mtnktVec3{cabW*0.5 + 0.09, 3.30, cabRearZ + 0.12}, 0.068, 0.068, 12, true, true)
	m.aluminum.addCylinder(mtnktVec3{cabW*0.5 + 0.09, 1.52, cabRearZ + 0.12}, mtnktVec3{cabW*0.5 + 0.09, 2.66, cabRearZ + 0.12}, 0.094, 0.094, 12, true, true)
	// Roof amber beacon bar.
	m.aluminum.addBox(mtnktVec3{0, cabTopY + 0.06, 2.65}, mtnktVec3{1.34, 0.06, 0.22})
	mtnktAddRoofBeacon(m, mtnktVec3{-0.48, cabTopY + 0.09, 2.65}, 0.10, 0.20, opts.Lit)
	mtnktAddRoofBeacon(m, mtnktVec3{0.48, cabTopY + 0.09, 2.65}, 0.10, 0.20, opts.Lit)

	// --- Matte Painted Cylindrical Water Tank ---
	tankZStart := -4.15
	tankZEnd := 1.05
	tankLen := tankZEnd - tankZStart
	tankMidZ := 0.5 * (tankZStart + tankZEnd)
	tankRx := 1.08
	tankRy := 0.98
	tankCY := frameY + 0.22 + tankRy
	domeDepth := 0.44

	// Matte painted heavy-gauge cylindrical tank.
	m.paint.addEllipticalTank(mtnktVec3{0, tankCY, tankMidZ}, tankLen, tankRx, tankRy, domeDepth, 32, 6)

	// External structural stiffening ribs & horizontal municipal stripe.
	for i := 0; i < 6; i++ {
		rz := tankZStart + 0.18 + float64(i)/5.0*(tankLen-0.36)
		m.chassis.addEllipticalBand(0, tankCY, rz-0.05, rz+0.05, tankRx-0.01, tankRy-0.01, tankRx+0.045, tankRy+0.045, 32, 0, 2.0*math.Pi)
	}
	for _, arc := range [][2]float64{{-0.18, 0.18}, {math.Pi - 0.18, math.Pi + 0.18}} {
		m.stripe.addEllipticalBand(0, tankCY, tankZStart+0.08, tankZEnd-0.08, tankRx-0.005, tankRy-0.005, tankRx+0.016, tankRy+0.016, 8, arc[0], arc[1])
	}

	mtnktAddTankCradles(m, tankZStart+0.25, tankZEnd-0.25, frameY+0.12, tankCY, tankRx, tankRy, 5)
	mtnktAddTopCatwalkAndHatches(m, tankZStart+0.15, tankZEnd-0.15, tankCY+tankRy, 0.40, opts.Hatches, rng)
	mtnktAddRearLadder(m, tankZStart-domeDepth, frameY-0.16, tankCY+tankRy+0.05, 0.24)
	mtnktAddHoseTubes(m, tankZStart+0.10, tankZEnd-0.15, frameY+0.30, 1.12, 0.10)

	// --- Top Water-Cannon Turret (Monitor) ---
	turretZ := tankZStart + 0.45
	turretBaseY := tankCY + tankRy + 0.08
	turretYaw := rng.rangeF(-0.45, 0.45)
	turretPitch := rng.rangeF(0.18, 0.42)

	// Flanged riser pedestal.
	m.chassis.addCylinder(mtnktVec3{0, turretBaseY, turretZ}, mtnktVec3{0, turretBaseY + 0.24, turretZ}, 0.15, 0.11, 14, true, true)
	m.aluminum.addCylinder(mtnktVec3{0, turretBaseY + 0.24, turretZ}, mtnktVec3{0, turretBaseY + 0.42, turretZ}, 0.085, 0.085, 12, true, true)
	// Swivel yoke & water-cannon barrel aimed rearward/upward.
	pivot := mtnktVec3{0, turretBaseY + 0.46, turretZ}
	aimDir := mtnktRotateEuler(mtnktVec3{0, 0, -1}, turretYaw, -turretPitch, 0).norm()
	barrelEnd := pivot.add(aimDir.scale(0.88))
	m.aluminum.addSphere(pivot, 0.11, 8, 12)
	m.aluminum.addCylinder(pivot, barrelEnd, 0.068, 0.044, 14, false, true)
	// Brass/stainless diffuser nozzle tip.
	m.stainless.addCylinder(barrelEnd, barrelEnd.add(aimDir.scale(0.16)), 0.052, 0.066, 14, false, true)
	// Manual aim handle behind pivot.
	m.chassis.addCylinder(pivot, pivot.sub(aimDir.scale(0.32)), 0.022, 0.022, 8, false, true)

	// --- Rear Pressurized Spray-Bar Manifold & Fan Nozzles ---
	barZ := zRear - 0.24
	barY := frameY - 0.18
	barHalfW := bodyHalfW * 0.98
	// Horizontal spray bar pipe.
	m.aluminum.addCylinder(mtnktVec3{-barHalfW, barY, barZ}, mtnktVec3{barHalfW, barY, barZ}, 0.062, 0.062, 14, true, true)
	// Vertical feed riser pipe from rear tank sump.
	m.aluminum.addCylinder(mtnktVec3{0, barY, barZ}, mtnktVec3{0, tankCY - tankRy*0.42, barZ + 0.24}, 0.068, 0.068, 12, true, true)
	// 6 angled fan-spray nozzle heads across the spray bar.
	for i := 0; i < 6; i++ {
		t := float64(i)/5.0 - 0.5
		nx := t * (barHalfW * 1.72)
		p0 := mtnktVec3{nx, barY, barZ}
		p1 := mtnktVec3{nx, barY - 0.14, barZ - 0.14}
		m.stainless.addCylinder(p0, p1, 0.032, 0.052, 10, false, true)
	}
	// Side duckbill spray nozzles on rear corners.
	for _, side := range []float64{-1, 1} {
		p0 := mtnktVec3{side * barHalfW, barY, barZ}
		p1 := mtnktVec3{side * (barHalfW + 0.18), barY - 0.06, barZ - 0.06}
		m.stainless.addCylinder(p0, p1, 0.036, 0.056, 10, false, true)
	}

	// Side pump control box.
	mtnktAddSideValveCabinet(m, 0.94, frameY-0.02, -0.45, 1.24, rng)

	// Caution/service diamond placards on rear & flanks.
	mtnktAddHazmatPlacard(m, mtnktVec3{0.54, tankCY - 0.10, tankZStart - domeDepth - 0.02}, 0.34, "rear")
	mtnktAddHazmatPlacard(m, mtnktVec3{-tankRx - 0.04, tankCY - 0.06, tankMidZ}, 0.34, "left")
	mtnktAddHazmatPlacard(m, mtnktVec3{tankRx + 0.04, tankCY - 0.06, tankMidZ}, 0.34, "right")
}

// ---------------------------------------------------------------------------
// Normalization, Materials & Scene Assembly
// ---------------------------------------------------------------------------

func mtnktNormalizeAndScale(m *mtnktMats, targetW, targetD, targetH float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false

	for _, sub := range m.all() {
		for _, p := range sub.positions {
			hasVerts = true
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
	if !hasVerts {
		return
	}

	curW := bMax[0] - bMin[0]
	curH := bMax[1] - bMin[1]
	curD := bMax[2] - bMin[2]
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}

	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	minY := bMin[1]

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sub := range m.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nx := float64(n.X) * invX
			ny := float64(n.Y) * invY
			nz := float64(n.Z) * invZ
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l < 1e-12 {
				nx, ny, nz = 0, 1, 0
			} else {
				nx /= l
				ny /= l
				nz /= l
			}
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

func mtnktBuildScene(opts mtnktOptions) (*scenemodel.Built, mtnktReport, error) {
	mats := mtnktNewMats()
	rng := mtnktNewRNG(opts.Seed)

	switch opts.Style {
	case "fuel":
		mtnktBuildFuel(mats, opts, rng)
	case "aviation":
		mtnktBuildAviation(mats, opts, rng)
	case "water":
		mtnktBuildWater(mats, opts, rng)
	default:
		return nil, mtnktReport{}, fmt.Errorf("gen mesh tanktruck: unsupported style %q", opts.Style)
	}

	mtnktNormalizeAndScale(mats, opts.Width, opts.Depth, opts.Height)

	// Style-specific paint and stripe PBR properties.
	paintMat := scenemodel.Material{
		Name:      "tanktruck_paint",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.10, Z: 0.12, W: 1.0}, // crimson tractor cab
		Metallic:  0.32,
		Roughness: 0.28,
	}
	stripeMat := scenemodel.Material{
		Name:      "tanktruck_stripe",
		BaseColor: math3d.Vec4{X: 0.92, Y: 0.92, Z: 0.90, W: 1.0}, // crisp white stripe
		Metallic:  0.10,
		Roughness: 0.34,
	}
	switch opts.Style {
	case "aviation":
		paintMat.BaseColor = math3d.Vec4{X: 0.10, Y: 0.22, Z: 0.44, W: 1.0} // airport navy
		paintMat.Metallic = 0.26
		paintMat.Roughness = 0.34
		stripeMat.BaseColor = math3d.Vec4{X: 0.94, Y: 0.74, Z: 0.08, W: 1.0} // safety yellow
		stripeMat.Metallic = 0.14
		stripeMat.Roughness = 0.36
	case "water":
		paintMat.BaseColor = math3d.Vec4{X: 0.84, Y: 0.58, Z: 0.10, W: 1.0} // matte construction ochre-yellow
		paintMat.Metallic = 0.12
		paintMat.Roughness = 0.62
		stripeMat.BaseColor = math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.92, W: 1.0} // municipal white band
		stripeMat.Metallic = 0.08
		stripeMat.Roughness = 0.52
	}

	headlightEm := math3d.Vec3{}
	beaconEm := math3d.Vec3{}
	taillightEm := math3d.Vec3{}
	if opts.Lit {
		headlightEm = math3d.Vec3{X: 1.00, Y: 0.96, Z: 0.84}
		beaconEm = math3d.Vec3{X: 1.00, Y: 0.58, Z: 0.06}
		taillightEm = math3d.Vec3{X: 0.96, Y: 0.10, Z: 0.08}
	}

	type matDef struct {
		sub *mtnktSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: mats.stainless,
			mat: scenemodel.Material{
				Name:      "tanktruck_stainless",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
				Metallic:  0.96,
				Roughness: 0.12,
			},
		},
		{
			sub: mats.paint,
			mat: paintMat,
		},
		{
			sub: mats.stripe,
			mat: stripeMat,
		},
		{
			sub: mats.chassis,
			mat: scenemodel.Material{
				Name:      "tanktruck_chassis",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
				Metallic:  0.72,
				Roughness: 0.52,
			},
		},
		{
			sub: mats.aluminum,
			mat: scenemodel.Material{
				Name:      "tanktruck_aluminum",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
				Metallic:  0.84,
				Roughness: 0.30,
			},
		},
		{
			sub: mats.hazmat,
			mat: scenemodel.Material{
				Name:      "tanktruck_hazmat",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.24, Z: 0.06, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.36,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "tanktruck_rubber",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
				Metallic:  0.02,
				Roughness: 0.88,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "tanktruck_glass",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.20, Z: 0.28, W: 1.0},
				Metallic:  0.15,
				Roughness: 0.08,
			},
		},
		{
			sub: mats.headlight,
			mat: scenemodel.Material{
				Name:      "tanktruck_headlight",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.86, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.14,
				Emissive:  headlightEm,
			},
		},
		{
			sub: mats.beacon,
			mat: scenemodel.Material{
				Name:      "tanktruck_beacon",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.56, Z: 0.06, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.18,
				Emissive:  beaconEm,
			},
		},
		{
			sub: mats.taillight,
			mat: scenemodel.Material{
				Name:      "tanktruck_taillight",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.08, Z: 0.08, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.18,
				Emissive:  taillightEm,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   authorwinding.WithArea(md.sub.positions, md.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "tanktruck_" + opts.Style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mtnktReport{}, fmt.Errorf("gen mesh tanktruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mtnktReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Hatches:   opts.Hatches,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtnktCleanVec3(bMin),
		BoundsMax: mtnktCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtnktWriteGLB(outPath string, opts mtnktOptions) (mtnktReport, error) {
	built, rep, err := mtnktBuildScene(opts)
	if err != nil {
		return mtnktReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtnktReport{}, fmt.Errorf("gen mesh tanktruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtnktReport{}, fmt.Errorf("gen mesh tanktruck: mkdir: %w", err)
	}
	if err := mtnktWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtnktReport{}, fmt.Errorf("gen mesh tanktruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mtnktWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtanktruck-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
