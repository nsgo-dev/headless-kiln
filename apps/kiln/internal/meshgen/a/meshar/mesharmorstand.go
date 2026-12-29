package meshar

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
	marmstDefaultStyle  = "knight"
	marmstDefaultWidth  = 0.78
	marmstDefaultDepth  = 0.62
	marmstDefaultHeight = 1.85
	marmstDefaultCrest  = true
	marmstDefaultWeapon = true
	marmstDefaultSeed   = int64(1)

	marmstMinWidth  = 0.25
	marmstMaxWidth  = 4.0
	marmstMinDepth  = 0.25
	marmstMaxDepth  = 4.0
	marmstMinHeight = 0.60
	marmstMaxHeight = 5.0
)

var MesharmorstandCommand = &clikit.Command{
	Name:    "mesharmorstand",
	Summary: "Generate procedural medieval knight plate, samurai yoroi, and viking armor display stand GLBs",
	Define:  marmstDefine,
}

type marmstOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Crest  bool
	Weapon bool
	Seed   int64
}

type marmstReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Crest     bool       `json:"crest"`
	Weapon    bool       `json:"weapon"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type marmstResult struct {
	clikit.Result
	marmstReport
}

func marmstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		crest   bool
		weapon  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", marmstDefaultStyle, "armor stand `style`: knight, samurai, or viking")
	fs.Float64Var(&width, "width", marmstDefaultWidth, "overall stand width in `metres` (0.25..4.0)")
	fs.Float64Var(&depth, "depth", marmstDefaultDepth, "overall stand depth in `metres` (0.25..4.0)")
	fs.Float64Var(&height, "height", marmstDefaultHeight, "overall stand height in `metres` (0.60..5.0)")
	fs.BoolVar(&crest, "crest", marmstDefaultCrest, "include helmet plume, crescent maedate, or brow crest ornament")
	fs.BoolVar(&weapon, "weapon", marmstDefaultWeapon, "include mounted display weapon (longsword, katana, or bearded axe)")
	fs.Int64Var(&seed, "seed", marmstDefaultSeed, "deterministic PRNG `seed` for subtle trim and strap variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh armorstand takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh armorstand needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "knight", "samurai", "viking":
		default:
			return clikit.Usagef("-style must be knight, samurai, or viking, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < marmstMinWidth || width > marmstMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.2f, %.1f], got %v", marmstMinWidth, marmstMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < marmstMinDepth || depth > marmstMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.1f], got %v", marmstMinDepth, marmstMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < marmstMinHeight || height > marmstMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.2f, %.1f], got %v", marmstMinHeight, marmstMaxHeight, height)
		}

		opts := marmstOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Crest:  crest,
			Weapon: weapon,
			Seed:   seed,
		}

		rep, err := marmstWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marmstResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "mesharmorstand"},
			marmstReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, crest=%v, weapon=%v, seed=%d, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Crest, rep.Weapon, rep.Seed, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type marmstRNG struct {
	state uint64
}

func marmstNewRNG(seed int64) *marmstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &marmstRNG{state: s}
}

func (r *marmstRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *marmstRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *marmstRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type marmstVec3 struct {
	x, y, z float64
}

func marmstAdd(a, b marmstVec3) marmstVec3           { return marmstVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func marmstSub(a, b marmstVec3) marmstVec3           { return marmstVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func marmstScale(a marmstVec3, s float64) marmstVec3 { return marmstVec3{a.x * s, a.y * s, a.z * s} }
func marmstDot(a, b marmstVec3) float64              { return a.x*b.x + a.y*b.y + a.z*b.z }

func marmstCross(a, b marmstVec3) marmstVec3 {
	return marmstVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func marmstLen(a marmstVec3) float64 { return math.Sqrt(marmstDot(a, a)) }

func marmstNorm(a marmstVec3) marmstVec3 {
	l := marmstLen(a)
	if l < 1e-12 {
		return marmstVec3{0, 1, 0}
	}
	return marmstScale(a, 1.0/l)
}

func marmstOrthoBasis(axis marmstVec3) (u, v, n marmstVec3) {
	n = marmstNorm(axis)
	ref := marmstVec3{0, 1, 0}
	if math.Abs(marmstDot(n, ref)) > 0.92 {
		ref = marmstVec3{1, 0, 0}
	}
	u = marmstNorm(marmstCross(ref, n))
	v = marmstCross(n, u)
	return u, v, n
}

func marmstRotX(p marmstVec3, rad float64) marmstVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return marmstVec3{p.x, p.y*c - p.z*s, p.y*s + p.z*c}
}

func marmstRotY(p marmstVec3, rad float64) marmstVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return marmstVec3{p.x*c + p.z*s, p.y, -p.x*s + p.z*c}
}

func marmstRotZ(p marmstVec3, rad float64) marmstVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return marmstVec3{p.x*c - p.y*s, p.x*s + p.y*c, p.z}
}

type marmstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *marmstSubmesh) addVertex(p, n marmstVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := marmstNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *marmstSubmesh) addQuad(p0, p1, p2, p3, n marmstVec3) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *marmstSubmesh) addOrientedBox(center, xAxis, yAxis, zAxis, size marmstVec3) {
	hx := marmstScale(marmstNorm(xAxis), size.x*0.5)
	hy := marmstScale(marmstNorm(yAxis), size.y*0.5)
	hz := marmstScale(marmstNorm(zAxis), size.z*0.5)

	ux := marmstNorm(xAxis)
	uy := marmstNorm(yAxis)
	uz := marmstNorm(zAxis)

	pt := func(sx, sy, sz float64) marmstVec3 {
		return marmstAdd(center, marmstAdd(marmstScale(hx, sx), marmstAdd(marmstScale(hy, sy), marmstScale(hz, sz))))
	}

	// +Z front
	s.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz)
	// -Z back
	s.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), marmstScale(uz, -1))
	// +X right
	s.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux)
	// -X left
	s.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), marmstScale(ux, -1))
	// +Y top
	s.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy)
	// -Y bottom
	s.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), marmstScale(uy, -1))
}

func (s *marmstSubmesh) addBox(center, size marmstVec3) {
	s.addOrientedBox(center, marmstVec3{1, 0, 0}, marmstVec3{0, 1, 0}, marmstVec3{0, 0, 1}, size)
}

func (s *marmstSubmesh) addCylinder(p0, p1 marmstVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := marmstSub(p1, p0)
	h := marmstLen(axis)
	if h < 1e-9 || segs < 3 {
		return
	}
	u, v, n := marmstOrthoBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := marmstAdd(marmstScale(u, ca), marmstScale(v, sa))
		sideNorm := marmstNorm(marmstAdd(radDir, marmstScale(n, slope)))
		q0 := marmstAdd(p0, marmstScale(radDir, r0))
		q1 := marmstAdd(p1, marmstScale(radDir, r1))
		ring0[i] = s.addVertex(q0, sideNorm, t, 0)
		ring1[i] = s.addVertex(q1, sideNorm, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring0[i+1], ring1[i+1])
		s.indices = append(s.indices, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		cn := marmstScale(n, -1)
		cIdx := s.addVertex(p0, cn, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := marmstAdd(marmstScale(u, ca), marmstScale(v, sa))
			cRing[i] = s.addVertex(marmstAdd(p0, marmstScale(radDir, r0)), cn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cRing[i+1], cRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cn := n
		cIdx := s.addVertex(p1, cn, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := marmstAdd(marmstScale(u, ca), marmstScale(v, sa))
			cRing[i] = s.addVertex(marmstAdd(p1, marmstScale(radDir, r1)), cn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cRing[i], cRing[i+1])
		}
	}
}

func (s *marmstSubmesh) addLathe(center marmstVec3, profile [][2]float64, segs int, scaleX, scaleZ float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rows := len(profile)
	grid := make([][]uint32, rows)
	for j := 0; j < rows; j++ {
		grid[j] = make([]uint32, segs+1)
		r := profile[j][0]
		y := profile[j][1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case j == rows-1:
			dr = profile[rows-1][0] - profile[rows-2][0]
			dy = profile[rows-1][1] - profile[rows-2][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		vCoord := float64(j) / float64(rows-1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2 * math.Pi
			sa, ca := math.Sin(ang), math.Cos(ang)
			pos := marmstVec3{
				x: center.x + r*sa*scaleX,
				y: center.y + y,
				z: center.z + r*ca*scaleZ,
			}
			// Outward normal adjusted for elliptical cross section.
			nx := (sa / math.Max(scaleX, 1e-4)) * dy
			nz := (ca / math.Max(scaleZ, 1e-4)) * dy
			ny := -dr
			norm := marmstNorm(marmstVec3{nx, ny, nz})
			grid[j][i] = s.addVertex(pos, norm, uCoord, vCoord)
		}
	}
	for j := 0; j < rows-1; j++ {
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, grid[j][i], grid[j][i+1], grid[j+1][i+1])
			s.indices = append(s.indices, grid[j][i], grid[j+1][i+1], grid[j+1][i])
		}
	}
}

func (s *marmstSubmesh) addEllipsoid(center, radii marmstVec3, latSegs, lonSegs int) {
	if latSegs < 3 || lonSegs < 3 {
		return
	}
	grid := make([][]uint32, latSegs+1)
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := -0.5*math.Pi + v*math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[j] = make([]uint32, lonSegs+1)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			pos := marmstVec3{
				x: center.x + radii.x*cp*st,
				y: center.y + radii.y*sp,
				z: center.z + radii.z*cp*ct,
			}
			norm := marmstNorm(marmstVec3{
				x: (cp * st) / math.Max(radii.x, 1e-4),
				y: sp / math.Max(radii.y, 1e-4),
				z: (cp * ct) / math.Max(radii.z, 1e-4),
			})
			grid[j][i] = s.addVertex(pos, norm, u, v)
		}
	}
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			s.indices = append(s.indices, grid[j][i], grid[j][i+1], grid[j+1][i+1])
			s.indices = append(s.indices, grid[j][i], grid[j+1][i+1], grid[j+1][i])
		}
	}
}

func (s *marmstSubmesh) addTorus(center, axis marmstVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v, n := marmstOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a := tu * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := marmstAdd(marmstScale(u, ca), marmstScale(v, sa))
		ringCenter := marmstAdd(center, marmstScale(radDir, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			b := tv * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			norm := marmstNorm(marmstAdd(marmstScale(radDir, cb), marmstScale(n, sb)))
			pos := marmstAdd(ringCenter, marmstScale(norm, minorR))
			grid[i][j] = s.addVertex(pos, norm, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.indices = append(s.indices, grid[i][j], grid[i+1][j], grid[i+1][j+1])
			s.indices = append(s.indices, grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// addCurvedPlate generates a thick curved armor plate spanning [angStart, angEnd] around the Y axis
// (where angle 0 faces +Z and +pi/2 faces +X), with optional elliptical X/Z scaling.
func (s *marmstSubmesh) addCurvedPlate(center marmstVec3, rBot, rTop, yBot, yTop, angStart, angEnd, thickness, scaleX, scaleZ float64, segs int) {
	if segs < 2 || thickness <= 0 || math.Abs(angEnd-angStart) < 1e-6 {
		return
	}
	dr := rTop - rBot
	dy := yTop - yBot

	outBot := make([]uint32, segs+1)
	outTop := make([]uint32, segs+1)
	inBot := make([]uint32, segs+1)
	inTop := make([]uint32, segs+1)

	ptOuter := func(r, y, ang float64) marmstVec3 {
		return marmstVec3{
			x: center.x + r*math.Sin(ang)*scaleX,
			y: center.y + y,
			z: center.z + r*math.Cos(ang)*scaleZ,
		}
	}
	ptInner := func(r, y, ang float64) marmstVec3 {
		ri := math.Max(r-thickness, 0.002)
		return marmstVec3{
			x: center.x + ri*math.Sin(ang)*scaleX,
			y: center.y + y,
			z: center.z + ri*math.Cos(ang)*scaleZ,
		}
	}

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := angStart + t*(angEnd-angStart)
		sa, ca := math.Sin(ang), math.Cos(ang)
		outNorm := marmstNorm(marmstVec3{
			x: (sa / math.Max(scaleX, 1e-4)) * dy,
			y: -dr,
			z: (ca / math.Max(scaleZ, 1e-4)) * dy,
		})
		inNorm := marmstScale(outNorm, -1)

		outBot[i] = s.addVertex(ptOuter(rBot, yBot, ang), outNorm, t, 0)
		outTop[i] = s.addVertex(ptOuter(rTop, yTop, ang), outNorm, t, 1)
		inBot[i] = s.addVertex(ptInner(rBot, yBot, ang), inNorm, t, 0)
		inTop[i] = s.addVertex(ptInner(rTop, yTop, ang), inNorm, t, 1)
	}

	for i := 0; i < segs; i++ {
		// Outer surface
		s.indices = append(s.indices, outBot[i], outBot[i+1], outTop[i+1])
		s.indices = append(s.indices, outBot[i], outTop[i+1], outTop[i])
		// Inner surface
		s.indices = append(s.indices, inBot[i], inTop[i+1], inBot[i+1])
		s.indices = append(s.indices, inBot[i], inTop[i], inTop[i+1])

		a0 := angStart + float64(i)/float64(segs)*(angEnd-angStart)
		a1 := angStart + float64(i+1)/float64(segs)*(angEnd-angStart)
		// Top rim
		s.addQuad(
			ptOuter(rTop, yTop, a0),
			ptOuter(rTop, yTop, a1),
			ptInner(rTop, yTop, a1),
			ptInner(rTop, yTop, a0),
			marmstVec3{0, 1, 0},
		)
		// Bottom rim
		s.addQuad(
			ptOuter(rBot, yBot, a0),
			ptInner(rBot, yBot, a0),
			ptInner(rBot, yBot, a1),
			ptOuter(rBot, yBot, a1),
			marmstVec3{0, -1, 0},
		)
	}

	// Start side cap
	nStart := marmstNorm(marmstVec3{-math.Cos(angStart), 0, math.Sin(angStart)})
	s.addQuad(
		ptInner(rBot, yBot, angStart),
		ptOuter(rBot, yBot, angStart),
		ptOuter(rTop, yTop, angStart),
		ptInner(rTop, yTop, angStart),
		nStart,
	)
	// End side cap
	nEnd := marmstNorm(marmstVec3{math.Cos(angEnd), 0, -math.Sin(angEnd)})
	s.addQuad(
		ptOuter(rBot, yBot, angEnd),
		ptInner(rBot, yBot, angEnd),
		ptInner(rTop, yTop, angEnd),
		ptOuter(rTop, yTop, angEnd),
		nEnd,
	)
}

type marmstRig struct {
	steel          *marmstSubmesh
	darkIron       *marmstSubmesh
	lacquerBlack   *marmstSubmesh
	lacquerCrimson *marmstSubmesh
	brass          *marmstSubmesh
	oak            *marmstSubmesh
	leather        *marmstSubmesh
	cloth          *marmstSubmesh
	fur            *marmstSubmesh
}

func marmstNewRig() *marmstRig {
	return &marmstRig{
		steel:          &marmstSubmesh{},
		darkIron:       &marmstSubmesh{},
		lacquerBlack:   &marmstSubmesh{},
		lacquerCrimson: &marmstSubmesh{},
		brass:          &marmstSubmesh{},
		oak:            &marmstSubmesh{},
		leather:        &marmstSubmesh{},
		cloth:          &marmstSubmesh{},
		fur:            &marmstSubmesh{},
	}
}

func (r *marmstRig) all() []*marmstSubmesh {
	return []*marmstSubmesh{
		r.steel, r.darkIron, r.lacquerBlack, r.lacquerCrimson,
		r.brass, r.oak, r.leather, r.cloth, r.fur,
	}
}

func marmstSRGB(r, g, b float64) [3]float64 {
	conv := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return [3]float64{conv(r), conv(g), conv(b)}
}

func marmstBuildMaterials() map[string]scenemodel.Material {
	opaque := func(name string, c [3]float64, metal, rough float32) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1.0},
			Metallic:  metal,
			Roughness: rough,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		}
	}
	return map[string]scenemodel.Material{
		"armor_steel":           opaque("armor_steel", marmstSRGB(0.76, 0.79, 0.83), 0.92, 0.22),
		"armor_dark_iron":       opaque("armor_dark_iron", marmstSRGB(0.25, 0.27, 0.30), 0.86, 0.42),
		"armor_lacquer_black":   opaque("armor_lacquer_black", marmstSRGB(0.09, 0.09, 0.11), 0.14, 0.16),
		"armor_lacquer_crimson": opaque("armor_lacquer_crimson", marmstSRGB(0.60, 0.11, 0.09), 0.16, 0.22),
		"armor_brass":           opaque("armor_brass", marmstSRGB(0.84, 0.66, 0.24), 0.94, 0.24),
		"stand_oak":             opaque("stand_oak", marmstSRGB(0.37, 0.23, 0.13), 0.00, 0.62),
		"armor_leather":         opaque("armor_leather", marmstSRGB(0.28, 0.16, 0.10), 0.00, 0.72),
		"armor_cloth":           opaque("armor_cloth", marmstSRGB(0.58, 0.10, 0.12), 0.00, 0.84),
		"armor_fur":             opaque("armor_fur", marmstSRGB(0.49, 0.42, 0.34), 0.00, 0.92),
	}
}

// marmstBuildKnight builds a medieval polished steel full-plate knight armor set
// mounted on a turned oak mannequin stand with stepped wooden plinth, fluted
// cuirass, layered pauldrons, visored armet helmet with plume, gauntlets, and tassets.
func marmstBuildKnight(rig *marmstRig, opts marmstOptions, rng *marmstRNG) {
	// Subtle deterministic variation from seed.
	plumeTilt := rng.rangeF(-0.06, 0.06)
	swordTilt := rng.rangeF(-0.04, 0.04)

	// 1. Stepped octagonal wooden plinth and turned oak stand.
	rig.oak.addCylinder(marmstVec3{0, 0.00, 0}, marmstVec3{0, 0.075, 0}, 0.34, 0.32, 8, true, true)
	rig.oak.addCylinder(marmstVec3{0, 0.075, 0}, marmstVec3{0, 0.135, 0}, 0.26, 0.23, 8, true, true)
	rig.brass.addTorus(marmstVec3{0, 0.076, 0}, marmstVec3{0, 1, 0}, 0.265, 0.008, 16, 8)
	// Brass plinth corner studs.
	for i := 0; i < 8; i++ {
		ang := (float64(i) + 0.5) * math.Pi / 4.0
		p := marmstVec3{0.29 * math.Sin(ang), 0.078, 0.29 * math.Cos(ang)}
		rig.brass.addEllipsoid(p, marmstVec3{0.011, 0.007, 0.011}, 6, 8)
	}

	// Turned oak central baluster post.
	postProfile := [][2]float64{
		{0.075, 0.13},
		{0.068, 0.18},
		{0.042, 0.24},
		{0.056, 0.32},
		{0.040, 0.42},
		{0.036, 0.72},
		{0.052, 0.82},
		{0.038, 0.90},
		{0.036, 1.38},
		{0.050, 1.44},
		{0.032, 1.50},
	}
	rig.oak.addLathe(marmstVec3{0, 0, 0}, postProfile, 16, 1.0, 1.0)
	// Shoulder crossbar and hip crossbar.
	rig.oak.addCylinder(marmstVec3{-0.33, 1.38, 0}, marmstVec3{0.33, 1.38, 0}, 0.024, 0.024, 12, true, true)
	rig.brass.addEllipsoid(marmstVec3{-0.34, 1.38, 0}, marmstVec3{0.028, 0.028, 0.028}, 8, 10)
	rig.brass.addEllipsoid(marmstVec3{0.34, 1.38, 0}, marmstVec3{0.028, 0.028, 0.028}, 8, 10)
	rig.oak.addCylinder(marmstVec3{-0.18, 0.86, 0}, marmstVec3{0.18, 0.86, 0}, 0.018, 0.018, 10, true, true)

	// 2. Crimson cloth surcoat / skirt hanging beneath the fauld.
	rig.cloth.addCurvedPlate(marmstVec3{0, 0, 0}, 0.155, 0.125, 0.34, 0.84, -0.58, 0.58, 0.014, 1.15, 0.95, 10)
	rig.cloth.addCurvedPlate(marmstVec3{0, 0, 0}, 0.155, 0.125, 0.36, 0.84, math.Pi-0.55, math.Pi+0.55, 0.014, 1.15, 0.95, 10)
	rig.brass.addBox(marmstVec3{0, 0.36, 0.145}, marmstVec3{0.16, 0.016, 0.018})

	// 3. Fluted steel cuirass breastplate & backplate.
	cuirassProfile := [][2]float64{
		{0.148, 0.95},
		{0.135, 1.02},
		{0.152, 1.12},
		{0.172, 1.24},
		{0.168, 1.34},
		{0.136, 1.41},
		{0.095, 1.44},
	}
	rig.steel.addLathe(marmstVec3{0, 0, 0}, cuirassProfile, 20, 1.18, 0.86)
	// Central sternal keel ridge and gothic fluting ribs on front cuirass.
	rig.steel.addCylinder(marmstVec3{0, 0.98, 0.145}, marmstVec3{0, 1.40, 0.140}, 0.014, 0.010, 8, true, true)
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			t := float64(k+1) * 0.036
			p0 := marmstVec3{side * (0.028 + t*0.5), 1.02 + float64(k)*0.02, 0.128 - float64(k)*0.008}
			p1 := marmstVec3{side * (0.068 + t*1.1), 1.33 - float64(k)*0.03, 0.122 - float64(k)*0.014}
			rig.steel.addCylinder(p0, p1, 0.008, 0.006, 6, true, true)
		}
		// Brass breastplate armhole trim.
		rig.brass.addTorus(marmstVec3{side * 0.185, 1.32, 0.0}, marmstVec3{side, 0.15, 0}, 0.088, 0.008, 14, 8)
	}
	// Brass neckline edging and gorget collar.
	rig.steel.addLathe(marmstVec3{0, 0, 0}, [][2]float64{
		{0.115, 1.41},
		{0.092, 1.45},
		{0.084, 1.51},
	}, 18, 1.05, 0.98)
	rig.brass.addTorus(marmstVec3{0, 1.435, 0}, marmstVec3{0, 1, 0}, 0.110, 0.008, 18, 8)

	// 4. Leather waist belt with brass buckle + layered fauld & tasset skirt.
	rig.leather.addTorus(marmstVec3{0, 0.96, 0}, marmstVec3{0, 1, 0}, 0.158, 0.018, 20, 8)
	rig.brass.addBox(marmstVec3{0, 0.96, 0.168}, marmstVec3{0.055, 0.044, 0.018})
	rig.darkIron.addBox(marmstVec3{0, 0.96, 0.175}, marmstVec3{0.030, 0.022, 0.010})

	// 3 overlapping fauld hoops.
	for i := 0; i < 3; i++ {
		yTop := 0.95 - float64(i)*0.046
		yBot := yTop - 0.055
		rTop := 0.150 + float64(i)*0.012
		rBot := rTop + 0.014
		rig.steel.addCurvedPlate(marmstVec3{0, 0, 0}, rBot, rTop, yBot, yTop, -math.Pi*0.44, math.Pi*0.44, 0.012, 1.18, 0.88, 14)
		rig.steel.addCurvedPlate(marmstVec3{0, 0, 0}, rBot, rTop, yBot, yTop, math.Pi*0.56, math.Pi*1.44, 0.012, 1.18, 0.88, 14)
	}
	// Articulated thigh tassets (3 curved plates per side hung by leather straps).
	for _, side := range []float64{-1, 1} {
		for s := 0; s < 2; s++ {
			sx := side * (0.075 + float64(s)*0.055)
			rig.leather.addBox(marmstVec3{sx, 0.81, 0.145}, marmstVec3{0.018, 0.055, 0.012})
			rig.brass.addBox(marmstVec3{sx, 0.81, 0.152}, marmstVec3{0.022, 0.014, 0.008})
		}
		for l := 0; l < 3; l++ {
			yTop := 0.80 - float64(l)*0.058
			yBot := yTop - 0.064
			a0 := 0.12
			a1 := 0.72
			if side < 0 {
				a0, a1 = -0.72, -0.12
			}
			rig.steel.addCurvedPlate(marmstVec3{0, 0, 0}, 0.185+float64(l)*0.006, 0.178+float64(l)*0.006, yBot, yTop, a0, a1, 0.012, 1.15, 0.90, 8)
		}
	}

	// 5. Layered shoulder pauldrons, arms, elbow couters, and articulated gauntlets.
	for _, side := range []float64{-1, 1} {
		// Main domed pauldron cap.
		rig.steel.addEllipsoid(marmstVec3{side * 0.255, 1.38, 0.0}, marmstVec3{0.105, 0.090, 0.115}, 12, 14)
		rig.brass.addTorus(marmstVec3{side * 0.245, 1.38, 0.0}, marmstVec3{side * 0.35, 0.92, 0}, 0.098, 0.007, 14, 6)
		// 3 descending pauldron lames.
		for l := 0; l < 3; l++ {
			ly := 1.30 - float64(l)*0.042
			rx := side * (0.275 + float64(l)*0.010)
			rig.steel.addEllipsoid(marmstVec3{rx, ly, 0.0}, marmstVec3{0.072 - float64(l)*0.006, 0.032, 0.088 - float64(l)*0.007}, 8, 12)
		}
		// Upper arm rerebrace.
		rig.steel.addCylinder(marmstVec3{side * 0.275, 1.24, 0.0}, marmstVec3{side * 0.295, 1.07, 0.01}, 0.054, 0.048, 12, true, true)
		// Elbow couter with fan wing.
		rig.steel.addEllipsoid(marmstVec3{side * 0.300, 1.05, 0.01}, marmstVec3{0.060, 0.054, 0.064}, 10, 12)
		rig.brass.addEllipsoid(marmstVec3{side * 0.345, 1.05, 0.01}, marmstVec3{0.018, 0.042, 0.052}, 8, 10)
		// Forearm vambrace.
		rig.steel.addCylinder(marmstVec3{side * 0.295, 1.04, 0.01}, marmstVec3{side * 0.275, 0.88, 0.045}, 0.048, 0.040, 12, true, true)
		// Flared steel gauntlet cuff + knuckle plate + plated fingers.
		rig.steel.addCylinder(marmstVec3{side * 0.278, 0.91, 0.040}, marmstVec3{side * 0.268, 0.83, 0.060}, 0.050, 0.042, 10, true, true)
		rig.brass.addTorus(marmstVec3{side * 0.277, 0.905, 0.041}, marmstVec3{-0.12 * side, 0.96, -0.24}, 0.049, 0.006, 12, 6)
		rig.steel.addBox(marmstVec3{side * 0.264, 0.80, 0.066}, marmstVec3{0.044, 0.056, 0.062})
		rig.leather.addBox(marmstVec3{side * 0.256, 0.79, 0.062}, marmstVec3{0.032, 0.050, 0.050})
	}

	// 6. Visored armet/sallet helmet with central comb and optional crimson plume crest.
	rig.steel.addEllipsoid(marmstVec3{0, 1.62, -0.01}, marmstVec3{0.105, 0.125, 0.122}, 14, 18)
	// Neck guard / bevor.
	rig.steel.addCylinder(marmstVec3{0, 1.49, 0.0}, marmstVec3{0, 1.56, 0.005}, 0.095, 0.105, 16, true, true)
	// Pointed bellows/sparrow-beak visor projecting +Z.
	rig.steel.addOrientedBox(
		marmstVec3{0, 1.585, 0.115},
		marmstVec3{1, 0, 0},
		marmstVec3{0, 0.94, 0.34},
		marmstVec3{0, -0.34, 0.94},
		marmstVec3{0.155, 0.085, 0.105},
	)
	rig.steel.addCylinder(marmstVec3{0, 1.585, 0.145}, marmstVec3{0, 1.575, 0.195}, 0.042, 0.010, 8, true, true)
	// Dark iron recessed visor eye slit and temple pivot studs.
	rig.darkIron.addBox(marmstVec3{0, 1.615, 0.148}, marmstVec3{0.125, 0.016, 0.030})
	for _, side := range []float64{-1, 1} {
		rig.brass.addCylinder(marmstVec3{side * 0.102, 1.59, 0.02}, marmstVec3{side * 0.118, 1.59, 0.02}, 0.014, 0.014, 10, true, true)
	}
	// Helmet central comb ridge.
	rig.steel.addBox(marmstVec3{0, 1.725, -0.01}, marmstVec3{0.018, 0.048, 0.19})
	rig.brass.addBox(marmstVec3{0, 1.748, -0.01}, marmstVec3{0.012, 0.012, 0.195})

	if opts.Crest {
		// Sweeping crimson horsehair plume crest arching over helmet crown.
		rig.brass.addCylinder(marmstVec3{0, 1.74, 0.02}, marmstVec3{0, 1.78, 0.02}, 0.016, 0.020, 10, true, true)
		plumeSegs := 9
		for i := 0; i < plumeSegs; i++ {
			t := float64(i) / float64(plumeSegs-1)
			ang := -0.35 + t*2.15
			px := plumeTilt * math.Sin(t*math.Pi)
			py := 1.76 + 0.085*math.Sin(ang+0.6) - 0.14*t*t
			pz := 0.02 - 0.22*t
			rx := 0.026 * (1.0 - 0.35*t)
			ry := 0.042 * (1.0 - 0.20*t)
			rz := 0.048
			rig.cloth.addEllipsoid(marmstVec3{px, py, pz}, marmstVec3{rx, ry, rz}, 8, 10)
		}
	}

	// 7. Optional display longsword resting upright beside the right side of the plinth.
	if opts.Weapon {
		sx := 0.255
		sz := 0.115
		// Double-edged blade tapering to tip resting on plinth.
		rig.steel.addOrientedBox(
			marmstVec3{sx + swordTilt*0.2, 0.56, sz},
			marmstVec3{1, 0, 0},
			marmstVec3{swordTilt, 1, 0},
			marmstVec3{0, 0, 1},
			marmstVec3{0.046, 0.84, 0.012},
		)
		rig.darkIron.addBox(marmstVec3{sx + swordTilt*0.2, 0.58, sz + 0.006}, marmstVec3{0.012, 0.68, 0.004})
		// Brass crossguard.
		rig.brass.addBox(marmstVec3{sx + swordTilt*0.5, 0.99, sz}, marmstVec3{0.21, 0.022, 0.028})
		rig.brass.addEllipsoid(marmstVec3{sx + swordTilt*0.5 - 0.105, 0.99, sz}, marmstVec3{0.018, 0.018, 0.018}, 6, 8)
		rig.brass.addEllipsoid(marmstVec3{sx + swordTilt*0.5 + 0.105, 0.99, sz}, marmstVec3{0.018, 0.018, 0.018}, 6, 8)
		// Leather grip and brass pommel.
		rig.leather.addCylinder(marmstVec3{sx + swordTilt*0.5, 1.00, sz}, marmstVec3{sx + swordTilt*0.65, 1.19, sz}, 0.017, 0.015, 10, true, true)
		rig.brass.addEllipsoid(marmstVec3{sx + swordTilt*0.68, 1.215, sz}, marmstVec3{0.026, 0.030, 0.026}, 8, 10)
	}
}

// marmstBuildSamurai builds a feudal Japanese gusoku/yoroi lacquer armor set displayed
// atop a black-lacquered gusoku-bitsu chest with horned kabuto, lamellar do, wide sode,
// kusazuri tassets, silk lacing, and optional katana display.
func marmstBuildSamurai(rig *marmstRig, opts marmstOptions, rng *marmstRNG) {
	cordJitter := rng.rangeF(-0.008, 0.008)

	// 1. Black-lacquered gusoku-bitsu wooden armor chest (y = 0.00..0.52).
	for _, sx := range []float64{-0.24, 0.24} {
		for _, sz := range []float64{-0.19, 0.19} {
			rig.lacquerBlack.addBox(marmstVec3{sx, 0.025, sz}, marmstVec3{0.08, 0.05, 0.08})
		}
	}
	rig.lacquerBlack.addBox(marmstVec3{0, 0.26, 0}, marmstVec3{0.56, 0.42, 0.46})
	// Fitted overhanging lid.
	rig.lacquerBlack.addBox(marmstVec3{0, 0.495, 0}, marmstVec3{0.60, 0.065, 0.50})

	// Brass corner reinforcing plates (kanagu) and front lock escutcheon.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for _, cy := range []float64{0.09, 0.43, 0.495} {
				rig.brass.addBox(marmstVec3{sx * 0.282, cy, sz * 0.232}, marmstVec3{0.055, 0.048, 0.055})
			}
		}
		// Side carrying rings.
		rig.brass.addTorus(marmstVec3{sx * 0.295, 0.30, 0}, marmstVec3{sx, 0, 0}, 0.042, 0.009, 14, 8)
	}
	// Front lock plate and crimson carrying cord wrap.
	rig.brass.addBox(marmstVec3{0, 0.37, 0.236}, marmstVec3{0.11, 0.09, 0.016})
	rig.darkIron.addBox(marmstVec3{0, 0.37, 0.246}, marmstVec3{0.022, 0.036, 0.008})
	for _, sx := range []float64{-0.15, 0.15} {
		rig.cloth.addBox(marmstVec3{sx + cordJitter, 0.26, 0.235}, marmstVec3{0.022, 0.42, 0.014})
		rig.cloth.addBox(marmstVec3{sx + cordJitter, 0.26, -0.235}, marmstVec3{0.022, 0.42, 0.014})
		rig.cloth.addBox(marmstVec3{sx + cordJitter, 0.532, 0}, marmstVec3{0.022, 0.012, 0.505})
	}

	// Internal wooden armor stand rising from the chest lid.
	rig.oak.addCylinder(marmstVec3{0, 0.52, 0}, marmstVec3{0, 1.50, 0}, 0.032, 0.026, 12, true, true)
	rig.oak.addCylinder(marmstVec3{-0.32, 1.34, 0}, marmstVec3{0.32, 1.34, 0}, 0.022, 0.022, 10, true, true)

	// 2. Lamellar Do chestplate (5 overlapping lacquered horizontal lames + silk odoshi lacing).
	for i := 0; i < 5; i++ {
		yBot := 0.90 + float64(i)*0.092
		yTop := yBot + 0.098
		rBot := 0.155 + float64(i)*0.005
		rTop := 0.152 + float64(i)*0.005
		sub := rig.lacquerBlack
		if i%2 == 1 {
			sub = rig.lacquerCrimson
		}
		sub.addCurvedPlate(marmstVec3{0, 0, 0}, rBot, rTop, yBot, yTop, -math.Pi*0.48, math.Pi*0.48, 0.016, 1.24, 0.88, 16)
		sub.addCurvedPlate(marmstVec3{0, 0, 0}, rBot, rTop, yBot, yTop, math.Pi*0.52, math.Pi*1.48, 0.016, 1.24, 0.88, 16)
		// Silk lacing cords across front and back.
		for k := -3; k <= 3; k++ {
			ang := float64(k) * 0.28
			px := (rBot + 0.004) * math.Sin(ang) * 1.24
			pz := (rBot + 0.004) * math.Cos(ang) * 0.88
			rig.cloth.addBox(marmstVec3{px, yBot + 0.048, pz}, marmstVec3{0.014, 0.088, 0.010})
			rig.cloth.addBox(marmstVec3{px, yBot + 0.048, -pz}, marmstVec3{0.014, 0.088, 0.010})
		}
	}
	// Brass chest crest (mon) medallion & upper muna-ita trim.
	rig.brass.addCylinder(marmstVec3{0, 1.28, 0.148}, marmstVec3{0, 1.28, 0.165}, 0.036, 0.036, 16, true, true)
	rig.brass.addBox(marmstVec3{0, 1.365, 0.146}, marmstVec3{0.28, 0.022, 0.018})
	// Crimson silk waist sash (obi) with front knot.
	rig.cloth.addTorus(marmstVec3{0, 0.895, 0}, marmstVec3{0, 1, 0}, 0.180, 0.026, 20, 8)
	rig.cloth.addEllipsoid(marmstVec3{0, 0.895, 0.195}, marmstVec3{0.052, 0.036, 0.034}, 8, 10)
	rig.cloth.addBox(marmstVec3{-0.038, 0.80, 0.195}, marmstVec3{0.028, 0.16, 0.014})
	rig.cloth.addBox(marmstVec3{0.038, 0.80, 0.195}, marmstVec3{0.028, 0.16, 0.014})

	// 3. Six hanging Kusazuri skirt tasset panels (4 lamellar tiers each).
	tassetAngles := []float64{0, math.Pi, 0.65, -0.65, math.Pi - 0.65, -math.Pi + 0.65}
	for _, baseAng := range tassetAngles {
		for l := 0; l < 4; l++ {
			yTop := 0.87 - float64(l)*0.072
			yBot := yTop - 0.078
			r := 0.175 + float64(l)*0.014
			sub := rig.lacquerBlack
			if l == 3 {
				sub = rig.lacquerCrimson
			}
			sub.addCurvedPlate(marmstVec3{0, 0, 0}, r+0.008, r, yBot, yTop, baseAng-0.24, baseAng+0.24, 0.013, 1.20, 0.92, 6)
			// Silk lacing highlights.
			px := (r + 0.008) * math.Sin(baseAng) * 1.20
			pz := (r + 0.008) * math.Cos(baseAng) * 0.92
			rig.cloth.addBox(marmstVec3{px, (yTop + yBot) * 0.5, pz}, marmstVec3{0.016, 0.064, 0.014})
		}
	}

	// 4. Wide rectangular curved Sode shoulder shields & armored Kote sleeves.
	for _, side := range []float64{-1, 1} {
		// Brass top cap bar of the sode.
		rig.brass.addOrientedBox(
			marmstVec3{side * 0.285, 1.385, 0},
			marmstVec3{0.92, -side * 0.39, 0},
			marmstVec3{side * 0.39, 0.92, 0},
			marmstVec3{0, 0, 1},
			marmstVec3{0.085, 0.024, 0.215},
		)
		// 5 stepped lacquered sode lames.
		for l := 0; l < 5; l++ {
			ly := 1.34 - float64(l)*0.056
			lx := side * (0.295 + float64(l)*0.014)
			sub := rig.lacquerBlack
			if l%2 == 1 {
				sub = rig.lacquerCrimson
			}
			sub.addOrientedBox(
				marmstVec3{lx, ly, 0},
				marmstVec3{0.94, -side * 0.34, 0},
				marmstVec3{side * 0.34, 0.94, 0},
				marmstVec3{0, 0, 1},
				marmstVec3{0.022, 0.062, 0.21 - float64(l)*0.008},
			)
			// Crimson lacing strip on sode.
			for _, sz := range []float64{-0.055, 0.055} {
				rig.cloth.addBox(marmstVec3{lx + side*0.012, ly, sz}, marmstVec3{0.010, 0.054, 0.014})
			}
		}
		// Dark-iron armored kote sleeves hanging beneath sode.
		rig.darkIron.addCylinder(marmstVec3{side * 0.26, 1.18, 0}, marmstVec3{side * 0.27, 0.90, 0.02}, 0.048, 0.038, 10, true, true)
		rig.lacquerBlack.addBox(marmstVec3{side * 0.295, 1.00, 0.02}, marmstVec3{0.020, 0.16, 0.052})
	}

	// 5. Ribbed Kabuto helmet, Shikoro neck guard, Menpo mask, and crescent Maedate.
	rig.lacquerBlack.addEllipsoid(marmstVec3{0, 1.59, -0.005}, marmstVec3{0.118, 0.112, 0.125}, 14, 18)
	// Suji-bachi helmet ribs and brass tehen crown ring.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		p0 := marmstVec3{0.115 * math.Sin(ang), 1.56, -0.005 + 0.120*math.Cos(ang)}
		p1 := marmstVec3{0.022 * math.Sin(ang), 1.695, -0.005 + 0.022*math.Cos(ang)}
		rig.brass.addCylinder(p0, p1, 0.005, 0.004, 6, true, true)
	}
	rig.brass.addTorus(marmstVec3{0, 1.702, -0.005}, marmstVec3{0, 1, 0}, 0.026, 0.007, 14, 8)
	// Flared front brow visor (mabizashi).
	rig.lacquerBlack.addCurvedPlate(marmstVec3{0, 0, 0}, 0.155, 0.118, 1.525, 1.565, -0.78, 0.78, 0.012, 1.0, 1.05, 10)
	rig.brass.addCurvedPlate(marmstVec3{0, 0, 0}, 0.159, 0.152, 1.522, 1.534, -0.78, 0.78, 0.009, 1.0, 1.05, 10)

	// 4-tier sweeping Shikoro neck guard wrapping back & sides.
	for l := 0; l < 4; l++ {
		yTop := 1.545 - float64(l)*0.036
		yBot := yTop - 0.042
		rTop := 0.122 + float64(l)*0.018
		rBot := rTop + 0.022
		rig.lacquerBlack.addCurvedPlate(marmstVec3{0, 0, -0.005}, rBot, rTop, yBot, yTop, 0.85, 2*math.Pi-0.85, 0.011, 1.05, 1.05, 16)
	}
	// Crimson-lacquered Menpo half-face mask.
	rig.lacquerCrimson.addCurvedPlate(marmstVec3{0, 0, 0}, 0.096, 0.108, 1.435, 1.515, -0.72, 0.72, 0.014, 1.0, 1.02, 10)
	rig.brass.addBox(marmstVec3{0, 1.465, 0.112}, marmstVec3{0.056, 0.012, 0.012})

	if opts.Crest {
		// Iconic gilded brass crescent moon / twin-horn Maedate crest.
		rig.brass.addCylinder(marmstVec3{0, 1.605, 0.118}, marmstVec3{0, 1.605, 0.145}, 0.026, 0.026, 12, true, true)
		for _, side := range []float64{-1, 1} {
			hornSegs := 7
			for i := 0; i < hornSegs; i++ {
				t0 := float64(i) / float64(hornSegs)
				t1 := float64(i+1) / float64(hornSegs)
				pt := func(t float64) marmstVec3 {
					x := side * (0.018 + 0.21*math.Sin(t*1.25))
					y := 1.61 + 0.24*t*t + 0.02*t
					z := 0.138 + 0.025*math.Sin(t*math.Pi)
					return marmstVec3{x, y, z}
				}
				r0 := 0.018 * (1.0 - 0.78*t0)
				r1 := 0.018 * (1.0 - 0.78*t1)
				rig.brass.addCylinder(pt(t0), pt(t1), r0, r1, 8, i == 0, i == hornSegs-1)
			}
		}
	}

	// 6. Optional horizontal Katana resting on a low cradle atop the front edge of the gusoku-bitsu lid.
	if opts.Weapon {
		// Two small wooden cradle uprights.
		for _, sx := range []float64{-0.17, 0.17} {
			rig.oak.addBox(marmstVec3{sx, 0.565, 0.205}, marmstVec3{0.024, 0.075, 0.032})
			rig.brass.addBox(marmstVec3{sx, 0.598, 0.205}, marmstVec3{0.028, 0.012, 0.036})
		}
		// Lacquered scabbard (saya).
		rig.lacquerBlack.addCylinder(marmstVec3{-0.33, 0.615, 0.205}, marmstVec3{0.15, 0.615, 0.205}, 0.016, 0.018, 10, true, true)
		rig.brass.addCylinder(marmstVec3{-0.34, 0.615, 0.205}, marmstVec3{-0.31, 0.615, 0.205}, 0.017, 0.017, 10, true, true)
		// Crimson sageo cord wrap near front of scabbard.
		rig.cloth.addCylinder(marmstVec3{0.02, 0.615, 0.205}, marmstVec3{0.09, 0.615, 0.205}, 0.021, 0.021, 10, true, true)
		// Brass tsuba handguard.
		rig.brass.addCylinder(marmstVec3{0.15, 0.615, 0.205}, marmstVec3{0.162, 0.615, 0.205}, 0.038, 0.038, 14, true, true)
		// Wrapped tsuka hilt and brass kashira pommel.
		rig.cloth.addCylinder(marmstVec3{0.162, 0.615, 0.205}, marmstVec3{0.34, 0.615, 0.205}, 0.017, 0.016, 10, true, true)
		rig.brass.addCylinder(marmstVec3{0.34, 0.615, 0.205}, marmstVec3{0.358, 0.615, 0.205}, 0.017, 0.017, 10, true, true)
	}
}

// marmstBuildViking builds a Norse timber A-frame gear stand holding a spectacled iron
// gjermundbu helmet, leather-strapped iron-bossed round wooden shield, fur-trimmed
// brigandine torso, and optional bearded battle axe mount.
func marmstBuildViking(rig *marmstRig, opts marmstOptions, rng *marmstRNG) {
	shieldRoll := rng.rangeF(-0.08, 0.08)

	// 1. Heavy Norse timber A-frame gear stand.
	for _, side := range []float64{-1, 1} {
		// Timber skid feet.
		rig.oak.addBox(marmstVec3{side * 0.30, 0.04, 0}, marmstVec3{0.09, 0.08, 0.56})
		// Front and rear iron end-caps on skids.
		rig.darkIron.addBox(marmstVec3{side * 0.30, 0.04, 0.28}, marmstVec3{0.096, 0.084, 0.018})
		rig.darkIron.addBox(marmstVec3{side * 0.30, 0.04, -0.28}, marmstVec3{0.096, 0.084, 0.018})

		// Angled A-frame uprights converging toward upper crossbeam.
		pBotF := marmstVec3{side * 0.30, 0.07, 0.18}
		pBotB := marmstVec3{side * 0.30, 0.07, -0.18}
		pTop := marmstVec3{side * 0.24, 1.44, 0}
		rig.oak.addCylinder(pBotF, pTop, 0.036, 0.030, 8, true, true)
		rig.oak.addCylinder(pBotB, pTop, 0.036, 0.030, 8, true, true)
		// Leather lashing at top junction.
		rig.leather.addTorus(marmstVec3{side * 0.24, 1.40, 0}, marmstVec3{0, 1, 0}, 0.042, 0.014, 12, 8)
	}
	// Lower mortised stretcher beam and upper shoulder crossbar.
	rig.oak.addBox(marmstVec3{0, 0.24, 0}, marmstVec3{0.62, 0.065, 0.075})
	rig.oak.addCylinder(marmstVec3{-0.38, 1.38, 0}, marmstVec3{0.38, 1.38, 0}, 0.032, 0.032, 10, true, true)
	rig.darkIron.addCylinder(marmstVec3{-0.39, 1.38, 0}, marmstVec3{-0.36, 1.38, 0}, 0.036, 0.036, 10, true, true)
	rig.darkIron.addCylinder(marmstVec3{0.36, 1.38, 0}, marmstVec3{0.39, 1.38, 0}, 0.036, 0.036, 10, true, true)
	// Central vertical helmet post.
	rig.oak.addCylinder(marmstVec3{0, 0.24, 0}, marmstVec3{0, 1.62, 0}, 0.034, 0.026, 10, true, true)

	// 2. Chainmail hauberk & riveted leather brigandine torso with wolf-fur shoulder mantle.
	hauberkProfile := [][2]float64{
		{0.185, 0.68},
		{0.170, 0.80},
		{0.155, 0.94},
		{0.168, 1.12},
		{0.175, 1.28},
		{0.145, 1.38},
	}
	rig.darkIron.addLathe(marmstVec3{0, 0, 0}, hauberkProfile, 18, 1.16, 0.88)

	// Riveted leather brigandine vest over the chainmail.
	rig.leather.addCurvedPlate(marmstVec3{0, 0, 0}, 0.168, 0.178, 0.88, 1.32, -math.Pi*0.46, math.Pi*0.46, 0.016, 1.18, 0.90, 14)
	rig.leather.addCurvedPlate(marmstVec3{0, 0, 0}, 0.168, 0.178, 0.88, 1.32, math.Pi*0.54, math.Pi*1.46, 0.016, 1.18, 0.90, 14)
	// Brass brigandine stud rows.
	for row := 0; row < 4; row++ {
		ry := 0.95 + float64(row)*0.095
		for col := -2; col <= 2; col++ {
			ang := float64(col) * 0.28
			px := 0.182 * math.Sin(ang) * 1.18
			pz := 0.182 * math.Cos(ang) * 0.90
			rig.brass.addEllipsoid(marmstVec3{px, ry, pz}, marmstVec3{0.010, 0.010, 0.008}, 6, 8)
		}
	}
	// Wide diagonal leather baldric strap and heavy war belt with brass buckle & pouch.
	rig.leather.addOrientedBox(
		marmstVec3{0, 1.10, 0.165},
		marmstVec3{0.78, 0.62, 0},
		marmstVec3{-0.62, 0.78, 0},
		marmstVec3{0, 0, 1},
		marmstVec3{0.42, 0.042, 0.018},
	)
	rig.leather.addTorus(marmstVec3{0, 0.88, 0}, marmstVec3{0, 1, 0}, 0.178, 0.024, 18, 8)
	rig.brass.addBox(marmstVec3{0, 0.88, 0.195}, marmstVec3{0.068, 0.052, 0.020})
	rig.leather.addBox(marmstVec3{0.145, 0.79, 0.135}, marmstVec3{0.085, 0.105, 0.048})
	rig.brass.addEllipsoid(marmstVec3{0.145, 0.78, 0.162}, marmstVec3{0.012, 0.012, 0.008}, 6, 8)

	// Sculpted Nordic wolf-fur shoulder mantle & collar.
	for i := 0; i < 14; i++ {
		ang := float64(i) / 14.0 * 2 * math.Pi
		fx := 0.205 * math.Sin(ang) * 1.25
		fz := 0.155 * math.Cos(ang)
		fy := 1.36 + 0.025*math.Cos(ang*2)
		rig.fur.addEllipsoid(marmstVec3{fx, fy, fz}, marmstVec3{0.085, 0.055, 0.075}, 8, 10)
	}

	// 3. Spectacled iron Gjermundbu helmet with riveted steel bands & mail aventail.
	rig.darkIron.addEllipsoid(marmstVec3{0, 1.62, 0}, marmstVec3{0.112, 0.115, 0.120}, 14, 18)
	// Steel spangenhelm brow band and crossed crown bands.
	rig.steel.addTorus(marmstVec3{0, 1.565, 0}, marmstVec3{0, 1, 0}, 0.114, 0.012, 18, 8)
	rig.steel.addTorus(marmstVec3{0, 1.62, 0}, marmstVec3{1, 0, 0}, 0.116, 0.009, 18, 8)
	rig.steel.addTorus(marmstVec3{0, 1.62, 0}, marmstVec3{0, 0, 1}, 0.114, 0.009, 18, 8)
	// Iconic spectacled ocular guard & nasal bridge on +Z.
	rig.steel.addBox(marmstVec3{0, 1.535, 0.128}, marmstVec3{0.022, 0.095, 0.016})
	for _, side := range []float64{-1, 1} {
		rig.steel.addTorus(marmstVec3{side * 0.044, 1.545, 0.122}, marmstVec3{side * 0.20, 0, 1}, 0.032, 0.009, 14, 8)
		rig.brass.addEllipsoid(marmstVec3{side * 0.085, 1.565, 0.088}, marmstVec3{0.010, 0.010, 0.010}, 6, 8)
	}
	// Mail aventail curtain around back and sides.
	rig.darkIron.addCurvedPlate(marmstVec3{0, 0, 0}, 0.132, 0.114, 1.40, 1.56, 0.72, 2*math.Pi-0.72, 0.012, 1.02, 1.05, 16)

	if opts.Crest {
		// Forged steel/brass crown ridge fin and twin Norse brow wing ornaments.
		rig.brass.addBox(marmstVec3{0, 1.745, 0}, marmstVec3{0.018, 0.048, 0.18})
		for _, side := range []float64{-1, 1} {
			for i := 0; i < 6; i++ {
				t0 := float64(i) / 6.0
				t1 := float64(i+1) / 6.0
				pt := func(t float64) marmstVec3 {
					x := side * (0.105 + 0.12*t)
					y := 1.62 + 0.22*t*t + 0.03*t
					z := 0.04 - 0.04*t
					return marmstVec3{x, y, z}
				}
				rig.brass.addCylinder(pt(t0), pt(t1), 0.018*(1-0.65*t0), 0.018*(1-0.65*t1), 8, i == 0, i == 5)
			}
		}
	}

	// 4. Leather-strapped, iron-bossed round wooden shield mounted on left side of A-frame.
	shCenter := marmstVec3{-0.27, 0.62, 0.18}
	shAxis := marmstNorm(marmstVec3{-0.32, 0.12, 0.94})
	shU, shV, _ := marmstOrthoBasis(shAxis)
	shR := 0.27
	// Planked wooden shield disk.
	pBack := marmstSub(shCenter, marmstScale(shAxis, 0.014))
	pFront := marmstAdd(shCenter, marmstScale(shAxis, 0.014))
	rig.oak.addCylinder(pBack, pFront, shR, shR, 20, true, true)
	// Painted crimson decorative shield face ring.
	rig.cloth.addTorus(marmstAdd(shCenter, marmstScale(shAxis, 0.013)), shAxis, shR*0.64, 0.022, 20, 8)
	// Forged iron shield rim.
	rig.darkIron.addTorus(shCenter, shAxis, shR, 0.016, 22, 8)
	// Domed steel central shield boss (umbo) + 6 brass rivets.
	rig.steel.addEllipsoid(marmstAdd(shCenter, marmstScale(shAxis, 0.026)), marmstVec3{0.072, 0.072, 0.055}, 10, 12)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + shieldRoll
		dir := marmstAdd(marmstScale(shU, math.Cos(ang)), marmstScale(shV, math.Sin(ang)))
		riv := marmstAdd(marmstAdd(shCenter, marmstScale(shAxis, 0.018)), marmstScale(dir, 0.088))
		rig.brass.addEllipsoid(riv, marmstVec3{0.010, 0.010, 0.010}, 6, 8)
	}
	// Leather hanger strap looping up to the A-frame crossbar.
	rig.leather.addCylinder(marmstAdd(shCenter, marmstVec3{0, shR * 0.85, -0.02}), marmstVec3{-0.26, 1.37, 0.02}, 0.012, 0.012, 8, true, true)

	// 5. Optional bearded battle axe mounted on the right A-frame post.
	if opts.Weapon {
		axX := 0.30
		axZ := 0.14
		// Curved ash/oak haft.
		rig.oak.addCylinder(marmstVec3{axX, 0.24, axZ}, marmstVec3{axX - 0.01, 0.82, axZ + 0.01}, 0.020, 0.022, 10, true, true)
		rig.oak.addCylinder(marmstVec3{axX - 0.01, 0.82, axZ + 0.01}, marmstVec3{axX + 0.01, 1.24, axZ}, 0.022, 0.020, 10, true, true)
		// Leather grip wrap.
		rig.leather.addCylinder(marmstVec3{axX, 0.32, axZ}, marmstVec3{axX - 0.004, 0.56, axZ + 0.005}, 0.024, 0.024, 10, true, true)
		// Iron mounting bracket on stand post.
		rig.darkIron.addBox(marmstVec3{axX - 0.03, 1.06, axZ - 0.05}, marmstVec3{0.08, 0.026, 0.12})
		// Forged dark-iron bearded axe head & polished steel cutting edge.
		rig.darkIron.addBox(marmstVec3{axX + 0.01, 1.14, axZ}, marmstVec3{0.052, 0.072, 0.058})
		rig.darkIron.addOrientedBox(
			marmstVec3{axX + 0.01, 1.09, axZ + 0.085},
			marmstVec3{1, 0, 0},
			marmstVec3{0, 0.96, 0.28},
			marmstVec3{0, -0.28, 0.96},
			marmstVec3{0.018, 0.185, 0.125},
		)
		rig.steel.addOrientedBox(
			marmstVec3{axX + 0.01, 1.08, axZ + 0.148},
			marmstVec3{1, 0, 0},
			marmstVec3{0, 0.96, 0.28},
			marmstVec3{0, -0.28, 0.96},
			marmstVec3{0.009, 0.195, 0.026},
		)
	}
}

func marmstCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func marmstBuild(opts marmstOptions) (*scenemodel.Built, marmstReport, error) {
	rig := marmstNewRig()
	rng := marmstNewRNG(opts.Seed)

	switch opts.Style {
	case "knight":
		marmstBuildKnight(rig, opts, rng)
	case "samurai":
		marmstBuildSamurai(rig, opts, rng)
	case "viking":
		marmstBuildViking(rig, opts, rng)
	default:
		return nil, marmstReport{}, fmt.Errorf("gen mesh armorstand: unknown style %q", opts.Style)
	}

	// Ground cleanly at y=0 and scale to requested width/depth/height proportions.
	minY := math.Inf(1)
	for _, sub := range rig.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, marmstReport{}, errors.New("gen mesh armorstand: generated empty mesh")
	}

	sx := opts.Width / marmstDefaultWidth
	sy := opts.Height / marmstDefaultHeight
	sz := opts.Depth / marmstDefaultDepth
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sub := range rig.all() {
		for i := range sub.positions {
			sub.positions[i].X = float32(float64(sub.positions[i].X) * sx)
			sub.positions[i].Y = float32((float64(sub.positions[i].Y) - minY) * sy)
			sub.positions[i].Z = float32(float64(sub.positions[i].Z) * sz)

			nn := marmstNorm(marmstVec3{
				x: float64(sub.normals[i].X) * invSX,
				y: float64(sub.normals[i].Y) * invSY,
				z: float64(sub.normals[i].Z) * invSZ,
			})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}

	mats := marmstBuildMaterials()
	type marmstSlot struct {
		name string
		sub  *marmstSubmesh
	}
	slots := []marmstSlot{
		{"armor_steel", rig.steel},
		{"armor_dark_iron", rig.darkIron},
		{"armor_lacquer_black", rig.lacquerBlack},
		{"armor_lacquer_crimson", rig.lacquerCrimson},
		{"armor_brass", rig.brass},
		{"stand_oak", rig.oak},
		{"armor_leather", rig.leather},
		{"armor_cloth", rig.cloth},
		{"armor_fur", rig.fur},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[sl.name],
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "armorstand_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, marmstReport{}, fmt.Errorf("gen mesh armorstand: build scene graph: %w", err)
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

	rep := marmstReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Crest:     opts.Crest,
		Weapon:    opts.Weapon,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: marmstCleanVec3(bMin),
		BoundsMax: marmstCleanVec3(bMax),
	}
	return built, rep, nil
}

func marmstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mesharmorstand-*.glb")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func marmstWriteGLB(outPath string, opts marmstOptions) (marmstReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return marmstReport{}, errors.New("gen mesh armorstand: output path is required")
	}

	built, rep, err := marmstBuild(opts)
	if err != nil {
		return marmstReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return marmstReport{}, fmt.Errorf("gen mesh armorstand: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return marmstReport{}, fmt.Errorf("gen mesh armorstand: mkdir: %w", err)
	}
	if err := marmstWriteFileAtomic(outPath, glbBytes); err != nil {
		return marmstReport{}, fmt.Errorf("gen mesh armorstand: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
