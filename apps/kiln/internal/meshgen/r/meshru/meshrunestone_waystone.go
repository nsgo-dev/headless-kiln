package meshru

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
	mwysDefaultStyle  = "waystone"
	mwysDefaultWidth  = 2.4
	mwysDefaultDepth  = 2.4
	mwysDefaultHeight = 3.6
	mwysDefaultSeed   = int64(1)

	mwysMinFootprint = 0.5
	mwysMaxFootprint = 10.0
	mwysMinHeight    = 1.0
	mwysMaxHeight    = 12.0
)

// mwysCommand builds the waystone-beacon, leyline and celtic-marker styles of kiln gen mesh runestone, the models kiln gen mesh waystone made before it was merged into runestone.
var mwysCommand = &clikit.Command{
	Name:   "meshrunestone",
	Define: mwysDefine,
}

type mwysOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Active bool
	Seed   int64
}

type mwysReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Active    bool       `json:"active"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwysResult struct {
	clikit.Result
	mwysReport
}

func mwysDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		active  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwysDefaultStyle, "waystone `style`: waystone, leyline, or celtic")
	fs.Float64Var(&width, "width", mwysDefaultWidth, "overall footprint `width` in meters (0.5..10.0)")
	fs.Float64Var(&depth, "depth", mwysDefaultDepth, "overall footprint `depth` in meters (0.5..10.0)")
	fs.Float64Var(&height, "height", mwysDefaultHeight, "overall monument `height` in meters (1.0..12.0)")
	fs.BoolVar(&active, "lit", true, "enable awakened glowing runes and crystals (false for dormant weathered stone)")
	fs.Int64Var(&seed, "seed", mwysDefaultSeed, "deterministic PRNG `seed` for stone weathering, boulders, and crystal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh runestone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh runestone needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "waystone", "leyline", "celtic":
		default:
			return clikit.Usagef("-style must be waystone, leyline, or celtic, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mwysMinFootprint || width > mwysMaxFootprint {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mwysMinFootprint, mwysMaxFootprint, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mwysMinFootprint || depth > mwysMaxFootprint {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mwysMinFootprint, mwysMaxFootprint, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mwysMinHeight || height > mwysMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mwysMinHeight, mwysMaxHeight, height)
		}

		opts := mwysOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Active: active,
			Seed:   seed,
		}

		rep, err := mwysWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwysResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrunestone"},
			mwysReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, active=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Active, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mwysRNG struct {
	state uint64
}

func mwysNewRNG(seed int64) *mwysRNG {
	s := uint64(seed)*6364136223846793005 + 1442695040888963407
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mwysRNG{state: s}
}

func (r *mwysRNG) nextUint64() uint64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return r.state
}

func (r *mwysRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mwysRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mwysVec3 struct {
	x, y, z float64
}

func mwysAdd(a, b mwysVec3) mwysVec3 {
	return mwysVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mwysSub(a, b mwysVec3) mwysVec3 {
	return mwysVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mwysScale(a mwysVec3, s float64) mwysVec3 {
	return mwysVec3{a.x * s, a.y * s, a.z * s}
}

func mwysCross(a, b mwysVec3) mwysVec3 {
	return mwysVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mwysDot(a, b mwysVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mwysLen(a mwysVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mwysNorm(a mwysVec3) mwysVec3 {
	l := mwysLen(a)
	if l < 1e-12 {
		return mwysVec3{0, 1, 0}
	}
	return mwysVec3{a.x / l, a.y / l, a.z / l}
}

func mwysRotX(v mwysVec3, rad float64) mwysVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwysVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mwysRotY(v mwysVec3, rad float64) mwysVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwysVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mwysRotZ(v mwysVec3, rad float64) mwysVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwysVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mwysTransform(v mwysVec3, rx, ry, rz float64, offset mwysVec3) mwysVec3 {
	if rx != 0 {
		v = mwysRotX(v, rx)
	}
	if rz != 0 {
		v = mwysRotZ(v, rz)
	}
	if ry != 0 {
		v = mwysRotY(v, ry)
	}
	return mwysAdd(v, offset)
}

type mwysSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwysSubmesh) addTri(p0, p1, p2 mwysVec3, uv0, uv1, uv2 [2]float64) {
	e1 := mwysSub(p1, p0)
	e2 := mwysSub(p2, p0)
	n := mwysCross(e1, e2)
	if mwysLen(n) < 1e-10 {
		return
	}
	n = mwysNorm(n)
	nv := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
	)
	s.normals = append(s.normals, nv, nv, nv)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mwysSubmesh) addQuad(p0, p1, p2, p3 mwysVec3, u0, v0, u1, v1 float64) {
	e1 := mwysSub(p1, p0)
	e2 := mwysSub(p2, p0)
	n := mwysCross(e1, e2)
	if mwysLen(n) < 1e-10 {
		n = mwysCross(mwysSub(p2, p0), mwysSub(p3, p0))
		if mwysLen(n) < 1e-10 {
			return
		}
	}
	n = mwysNorm(n)
	nv := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
		math3d.Vec3{X: float32(p3.x), Y: float32(p3.y), Z: float32(p3.z)},
	)
	s.normals = append(s.normals, nv, nv, nv, nv)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func (s *mwysSubmesh) addBox(center, size mwysVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	local := [8]mwysVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var c [8]mwysVec3
	for i, p := range local {
		c[i] = mwysTransform(p, rx, ry, rz, center)
	}
	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom (CCW outward)
	s.addQuad(c[4], c[5], c[6], c[7], 0, 0, 1, 1)
	s.addQuad(c[1], c[0], c[3], c[2], 0, 0, 1, 1)
	s.addQuad(c[5], c[1], c[2], c[6], 0, 0, 1, 1)
	s.addQuad(c[0], c[4], c[7], c[3], 0, 0, 1, 1)
	s.addQuad(c[7], c[6], c[2], c[3], 0, 0, 1, 1)
	s.addQuad(c[0], c[1], c[5], c[4], 0, 0, 1, 1)
}

func (s *mwysSubmesh) addPrism(center mwysVec3, botR, topR, height float64, sides int, phase, jitter float64, rng *mwysRNG, rx, ry, rz float64) {
	if sides < 3 {
		sides = 3
	}
	halfH := height * 0.5
	bot := make([]mwysVec3, sides)
	top := make([]mwysVec3, sides)
	for i := 0; i < sides; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(sides)
		jb := 1.0
		jt := 1.0
		if jitter > 0 && rng != nil {
			jb += rng.rangeF(-jitter, jitter)
			jt += rng.rangeF(-jitter, jitter)
		}
		pb := mwysVec3{math.Cos(ang) * botR * jb, -halfH, math.Sin(ang) * botR * jb}
		pt := mwysVec3{math.Cos(ang) * topR * jt, +halfH, math.Sin(ang) * topR * jt}
		bot[i] = mwysTransform(pb, rx, ry, rz, center)
		top[i] = mwysTransform(pt, rx, ry, rz, center)
	}
	topC := mwysTransform(mwysVec3{0, +halfH, 0}, rx, ry, rz, center)
	botC := mwysTransform(mwysVec3{0, -halfH, 0}, rx, ry, rz, center)

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		// Outward side face (CCW when viewed from outside; angle increases from +X toward +Z)
		s.addQuad(bot[j], bot[i], top[i], top[j], u0, 0, u1, 1)
		// Top cap (+Y)
		s.addTri(topC, top[j], top[i], [2]float64{0.5, 0.5}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Bottom cap (-Y)
		s.addTri(botC, bot[i], bot[j], [2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

func (s *mwysSubmesh) addCrystal(center mwysVec3, radius, height float64, sides int, rx, ry, rz float64) {
	if sides < 4 {
		sides = 4
	}
	tipH := height * 0.5
	beltH := height * 0.22
	botRing := make([]mwysVec3, sides)
	topRing := make([]mwysVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		rScale := 1.0
		if i%2 == 1 {
			rScale = 0.88
		}
		r := radius * rScale
		botRing[i] = mwysTransform(mwysVec3{math.Cos(ang) * r, -beltH, math.Sin(ang) * r}, rx, ry, rz, center)
		topRing[i] = mwysTransform(mwysVec3{math.Cos(ang) * r * 0.94, +beltH, math.Sin(ang) * r * 0.94}, rx, ry, rz, center)
	}
	topTip := mwysTransform(mwysVec3{0, +tipH, 0}, rx, ry, rz, center)
	botTip := mwysTransform(mwysVec3{0, -tipH, 0}, rx, ry, rz, center)

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		s.addQuad(botRing[j], botRing[i], topRing[i], topRing[j], u0, 0.25, u1, 0.75)
		s.addTri(topTip, topRing[j], topRing[i], [2]float64{0.5, 1}, [2]float64{u1, 0.75}, [2]float64{u0, 0.75})
		s.addTri(botTip, botRing[i], botRing[j], [2]float64{0.5, 0}, [2]float64{u0, 0.25}, [2]float64{u1, 0.25})
	}
}

func (s *mwysSubmesh) addBoulder(center mwysVec3, rx, ry, rz float64, latSegs, lonSegs int, roughness float64, rng *mwysRNG) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 5 {
		lonSegs = 5
	}
	phaseA := rng.rangeF(0, 2*math.Pi)
	phaseB := rng.rangeF(0, 2*math.Pi)
	grid := make([][]mwysVec3, latSegs+1)
	for la := 0; la <= latSegs; la++ {
		v := float64(la) / float64(latSegs)
		phi := math.Pi * v
		grid[la] = make([]mwysVec3, lonSegs)
		for lo := 0; lo < lonSegs; lo++ {
			u := float64(lo) / float64(lonSegs)
			theta := 2 * math.Pi * u
			nx := math.Sin(phi) * math.Cos(theta)
			ny := math.Cos(phi)
			nz := math.Sin(phi) * math.Sin(theta)
			disp := 1.0 + roughness*(0.55*math.Sin(3*theta+phaseA)*math.Sin(2*phi+phaseB)+0.45*math.Cos(2*theta-phaseB)*math.Sin(phi))
			if la == 0 || la == latSegs {
				disp = 1.0
			}
			// Slightly flatten bottom of boulders so they sit naturally on the ground.
			yVal := ny * ry * disp
			if yVal < -ry*0.72 {
				yVal = -ry * 0.72
			}
			grid[la][lo] = mwysVec3{
				x: center.x + nx*rx*disp,
				y: center.y + yVal,
				z: center.z + nz*rz*disp,
			}
		}
	}
	for la := 0; la < latSegs; la++ {
		v0 := float64(la) / float64(latSegs)
		v1 := float64(la+1) / float64(latSegs)
		for lo := 0; lo < lonSegs; lo++ {
			loN := (lo + 1) % lonSegs
			u0 := float64(lo) / float64(lonSegs)
			u1 := float64(lo+1) / float64(lonSegs)
			p00 := grid[la][lo]
			p01 := grid[la][loN]
			p10 := grid[la+1][lo]
			p11 := grid[la+1][loN]
			if la == 0 {
				s.addTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if la == latSegs-1 {
				s.addTri(p00, p01, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				s.addQuad(p00, p01, p11, p10, u0, v0, u1, v1)
			}
		}
	}
}

func (s *mwysSubmesh) addTorus(center mwysVec3, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	rings := make([][]mwysVec3, majorSegs)
	for i := 0; i < majorSegs; i++ {
		u := 2 * math.Pi * float64(i) / float64(majorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		rings[i] = make([]mwysVec3, minorSegs)
		for j := 0; j < minorSegs; j++ {
			v := 2 * math.Pi * float64(j) / float64(minorSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := majorR + minorR*cv
			// Torus lies in XZ plane before rotation.
			p := mwysVec3{r * cu, minorR * sv, r * su}
			rings[i][j] = mwysTransform(p, rx, ry, rz, center)
		}
	}
	for i := 0; i < majorSegs; i++ {
		iN := (i + 1) % majorSegs
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			jN := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			s.addQuad(rings[i][j], rings[i][jN], rings[iN][jN], rings[iN][j], u0, v0, u1, v1)
		}
	}
}

func (s *mwysSubmesh) addTube(points []mwysVec3, radii []float64, sides int) {
	if len(points) < 2 || len(points) != len(radii) {
		return
	}
	if sides < 4 {
		sides = 4
	}
	rings := make([][]mwysVec3, len(points))
	for i, pt := range points {
		var tang mwysVec3
		if i == 0 {
			tang = mwysSub(points[1], points[0])
		} else if i == len(points)-1 {
			tang = mwysSub(points[i], points[i-1])
		} else {
			tang = mwysSub(points[i+1], points[i-1])
		}
		tang = mwysNorm(tang)
		up := mwysVec3{0, 1, 0}
		if math.Abs(mwysDot(tang, up)) > 0.92 {
			up = mwysVec3{1, 0, 0}
		}
		right := mwysNorm(mwysCross(tang, up))
		ortho := mwysNorm(mwysCross(right, tang))

		rings[i] = make([]mwysVec3, sides)
		r := radii[i]
		for j := 0; j < sides; j++ {
			ang := 2 * math.Pi * float64(j) / float64(sides)
			offset := mwysAdd(mwysScale(right, math.Cos(ang)*r), mwysScale(ortho, math.Sin(ang)*r))
			rings[i][j] = mwysAdd(pt, offset)
		}
	}
	for i := 0; i < len(points)-1; i++ {
		v0 := float64(i) / float64(len(points)-1)
		v1 := float64(i+1) / float64(len(points)-1)
		for j := 0; j < sides; j++ {
			jN := (j + 1) % sides
			u0 := float64(j) / float64(sides)
			u1 := float64(j+1) / float64(sides)
			s.addQuad(rings[i][jN], rings[i][j], rings[i+1][j], rings[i+1][jN], u1, v0, u0, v1)
		}
	}
	// End caps
	last := len(points) - 1
	for j := 0; j < sides; j++ {
		jN := (j + 1) % sides
		s.addTri(points[0], rings[0][j], rings[0][jN], [2]float64{0.5, 0}, [2]float64{1, 0}, [2]float64{0, 0})
		s.addTri(points[last], rings[last][j], rings[last][jN], [2]float64{0.5, 1}, [2]float64{0, 1}, [2]float64{1, 1})
	}
}

type mwysMeshSet struct {
	granite     *mwysSubmesh
	basalt      *mwysSubmesh
	mossStone   *mwysSubmesh
	bronze      *mwysSubmesh
	runeGlow    *mwysSubmesh
	crystalGlow *mwysSubmesh
}

func mwysNewMeshSet() *mwysMeshSet {
	return &mwysMeshSet{
		granite:     &mwysSubmesh{},
		basalt:      &mwysSubmesh{},
		mossStone:   &mwysSubmesh{},
		bronze:      &mwysSubmesh{},
		runeGlow:    &mwysSubmesh{},
		crystalGlow: &mwysSubmesh{},
	}
}

func (ms *mwysMeshSet) all() []*mwysSubmesh {
	return []*mwysSubmesh{
		ms.granite,
		ms.basalt,
		ms.mossStone,
		ms.bronze,
		ms.runeGlow,
		ms.crystalGlow,
	}
}

// mwysBuildWaystone builds a towering faceted dark-granite fast-travel monolith
// set on a circular stepped cobblestone dais with carved glowing cyan/gold rune bands,
// levitating cracked stone crown cap, orbiting crystal shards, and flanking stone offering lanterns.
func mwysBuildWaystone(ms *mwysMeshSet, rng *mwysRNG) {
	// 1. Two-tier stepped circular cobblestone dais.
	ms.basalt.addPrism(mwysVec3{0, 0.08, 0}, 1.18, 1.14, 0.16, 12, math.Pi/12, 0.015, rng, 0, 0, 0)
	ms.granite.addPrism(mwysVec3{0, 0.23, 0}, 0.96, 0.92, 0.14, 12, math.Pi/12, 0.015, rng, 0, 0, 0)

	// Cobblestone curb blocks ringing the lower dais perimeter.
	const curbCount = 14
	for i := 0; i < curbCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(curbCount)
		r := 1.07 + rng.rangeF(-0.02, 0.02)
		cx, cz := math.Cos(ang)*r, math.Sin(ang)*r
		w := 0.28 + rng.rangeF(-0.02, 0.02)
		h := 0.17 + rng.rangeF(-0.015, 0.015)
		d := 0.16 + rng.rangeF(-0.01, 0.01)
		target := ms.granite
		if i%3 == 0 {
			target = ms.mossStone
		}
		target.addBox(mwysVec3{cx, h * 0.5, cz}, mwysVec3{w, h, d}, 0, -ang+math.Pi/2, 0)
	}

	// Bronze compass inlay ring and glowing arcane circle on upper dais.
	ms.bronze.addTorus(mwysVec3{0, 0.305, 0}, 0.78, 0.024, 24, 6, 0, 0, 0)
	ms.runeGlow.addTorus(mwysVec3{0, 0.308, 0}, 0.64, 0.014, 24, 5, 0, 0, 0)

	// 2. Heavy dark-basalt plinth with bronze corner clasps.
	ms.basalt.addPrism(mwysVec3{0, 0.48, 0}, 0.54, 0.44, 0.36, 8, math.Pi/8, 0.01, rng, 0, 0, 0)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		bx, bz := math.Cos(ang)*0.45, math.Sin(ang)*0.45
		ms.bronze.addBox(mwysVec3{bx, 0.46, bz}, mwysVec3{0.09, 0.34, 0.09}, 0, -ang, 0)
	}

	// 3. Towering faceted dark-granite monolith shaft (3 stacked slightly-chiseled tiers).
	ms.granite.addPrism(mwysVec3{0, 1.02, 0}, 0.42, 0.37, 0.74, 6, 0, 0.025, rng, 0, 0, 0)
	ms.granite.addPrism(mwysVec3{0, 1.72, 0}, 0.37, 0.31, 0.70, 6, 0, 0.028, rng, 0, 0, 0)
	ms.granite.addPrism(mwysVec3{0, 2.34, 0}, 0.31, 0.25, 0.56, 6, 0, 0.025, rng, 0, 0, 0)

	// Aged bronze binding collars between shaft segments.
	ms.bronze.addTorus(mwysVec3{0, 0.68, 0}, 0.41, 0.026, 18, 6, 0, 0, 0)
	ms.bronze.addTorus(mwysVec3{0, 1.38, 0}, 0.36, 0.024, 18, 6, 0, 0, 0)
	ms.bronze.addTorus(mwysVec3{0, 2.06, 0}, 0.31, 0.022, 18, 6, 0, 0, 0)

	// Carved glowing rune bands on all 6 faces of the monolith shaft.
	bandY := []float64{1.02, 1.72, 2.34}
	bandR := []float64{0.355, 0.305, 0.250}
	for b, y := range bandY {
		rFace := bandR[b]
		for side := 0; side < 6; side++ {
			ang := float64(side)*math.Pi/3 + math.Pi/6
			fx, fz := math.Cos(ang)*rFace, math.Sin(ang)*rFace
			yaw := -ang + math.Pi/2
			// Vertical rune spine + angled chevron strokes.
			ms.runeGlow.addBox(mwysVec3{fx, y, fz}, mwysVec3{0.028, 0.34, 0.024}, 0, yaw, 0)
			ms.runeGlow.addBox(mwysVec3{fx, y + 0.09, fz}, mwysVec3{0.11, 0.024, 0.024}, 0, yaw, 0.55)
			ms.runeGlow.addBox(mwysVec3{fx, y - 0.08, fz}, mwysVec3{0.11, 0.024, 0.024}, 0, yaw, -0.55)
		}
	}

	// 4. Levitating cracked stone crown cap floating above a glowing energy core.
	ms.runeGlow.addCrystal(mwysVec3{0, 2.74, 0}, 0.13, 0.32, 6, 0, 0.3, 0)
	// Main upper fractured crown cap.
	ms.granite.addPrism(mwysVec3{0, 3.22, 0}, 0.25, 0.04, 0.62, 6, 0, 0.03, rng, 0.04, 0, -0.03)
	// Cracked floating sub-fragment offset slightly from the crown.
	ms.basalt.addPrism(mwysVec3{0.16, 2.98, 0.09}, 0.09, 0.03, 0.24, 5, 0.4, 0.04, rng, 0.18, 0.5, -0.22)
	ms.bronze.addTorus(mwysVec3{0, 2.94, 0}, 0.27, 0.02, 18, 6, 0.06, 0, -0.04)

	// 5. Orbiting crystal shards hovering around the upper monolith.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + rng.rangeF(0.2, 0.6)
		orbitR := 0.56 + rng.rangeF(-0.04, 0.05)
		cy := 2.38 + float64(i%2)*0.34 + rng.rangeF(-0.06, 0.06)
		cx, cz := math.Cos(ang)*orbitR, math.Sin(ang)*orbitR
		tiltX := rng.rangeF(-0.26, 0.26)
		tiltZ := rng.rangeF(-0.26, 0.26)
		if i%2 == 0 {
			ms.crystalGlow.addCrystal(mwysVec3{cx, cy, cz}, 0.075, 0.34, 6, tiltX, ang, tiltZ)
		} else {
			ms.runeGlow.addCrystal(mwysVec3{cx, cy, cz}, 0.068, 0.30, 6, tiltX, ang, tiltZ)
		}
	}

	// 6. Two flanking stone offering lanterns on the front-left and front-right of the dais.
	lanternX := []float64{-0.84, 0.84}
	for _, lx := range lanternX {
		lz := 0.52
		// Base plinth & granite column.
		ms.basalt.addBox(mwysVec3{lx, 0.11, lz}, mwysVec3{0.30, 0.22, 0.30}, 0, 0.12, 0)
		ms.granite.addPrism(mwysVec3{lx, 0.52, lz}, 0.11, 0.09, 0.62, 6, 0, 0.02, rng, 0, 0, 0)
		// Lantern sill.
		ms.basalt.addBox(mwysVec3{lx, 0.86, lz}, mwysVec3{0.26, 0.07, 0.26}, 0, 0, 0)
		// Glowing lantern core.
		ms.crystalGlow.addCrystal(mwysVec3{lx, 1.03, lz}, 0.075, 0.22, 6, 0, 0, 0)
		// Bronze lantern corner mullions (4 vertical bars).
		for _, ox := range []float64{-0.095, 0.095} {
			for _, oz := range []float64{-0.095, 0.095} {
				ms.bronze.addBox(mwysVec3{lx + ox, 1.03, lz + oz}, mwysVec3{0.022, 0.26, 0.022}, 0, 0, 0)
			}
		}
		// Pitched granite lantern roof cap.
		ms.granite.addPrism(mwysVec3{lx, 1.24, lz}, 0.20, 0.03, 0.18, 4, math.Pi/4, 0.01, rng, 0, 0, 0)
	}

	// Small mossy accent rocks nestled against the dais base.
	for i := 0; i < 5; i++ {
		ang := float64(i)*1.25 + rng.rangeF(0.1, 0.5)
		r := 1.14 + rng.rangeF(-0.04, 0.05)
		rx := 0.16 + rng.rangeF(0, 0.08)
		ry := 0.11 + rng.rangeF(0, 0.06)
		rz := 0.15 + rng.rangeF(0, 0.07)
		ms.mossStone.addBoulder(mwysVec3{math.Cos(ang) * r, ry * 0.55, math.Sin(ang) * r}, rx, ry, rz, 4, 7, 0.22, rng)
	}
}

// mwysBuildLeyline builds an ancient druidic split-pillar twin-spire stone arch waystone
// cradling a hovering glowing emerald ley-line crystal prism with mossy root-wrapped base boulders.
func mwysBuildLeyline(ms *mwysMeshSet, rng *mwysRNG) {
	// 1. Central rough-hewn basalt offering slab with glowing emerald ley-line ring.
	ms.basalt.addPrism(mwysVec3{0, 0.10, 0}, 0.94, 0.86, 0.20, 9, 0.2, 0.04, rng, 0, 0, 0)
	ms.runeGlow.addTorus(mwysVec3{0, 0.21, 0}, 0.48, 0.018, 22, 5, 0, 0, 0)
	ms.bronze.addTorus(mwysVec3{0, 0.205, 0}, 0.62, 0.022, 22, 5, 0, 0, 0)

	// 2. Mossy base boulders clustered around the twin spire roots.
	boulderSpecs := []struct {
		x, y, z, rx, ry, rz float64
		moss                bool
	}{
		{-0.88, 0.24, 0.15, 0.34, 0.28, 0.30, true},
		{0.86, 0.25, -0.10, 0.35, 0.29, 0.32, true},
		{-0.55, 0.18, 0.68, 0.28, 0.22, 0.26, true},
		{0.58, 0.19, 0.64, 0.29, 0.23, 0.25, false},
		{-0.62, 0.20, -0.62, 0.32, 0.25, 0.28, true},
		{0.64, 0.22, -0.58, 0.30, 0.24, 0.28, true},
		{0.02, 0.15, -0.86, 0.34, 0.20, 0.26, false},
		{-0.18, 0.12, 0.88, 0.24, 0.15, 0.22, true},
	}
	for _, b := range boulderSpecs {
		jx := rng.rangeF(-0.04, 0.04)
		jz := rng.rangeF(-0.04, 0.04)
		target := ms.mossStone
		if !b.moss {
			target = ms.granite
		}
		target.addBoulder(mwysVec3{b.x + jx, b.y, b.z + jz}, b.rx, b.ry, b.rz, 4, 7, 0.24, rng)
	}

	// 3. Split-pillar twin-spire stone arch rising on left and right and curving inward.
	for _, sign := range []float64{-1.0, 1.0} {
		// 5 stacked leaning stone blocks forming each curving spire.
		segs := []struct {
			cx, cy, botR, topR, h, tiltZ float64
		}{
			{sign * 0.72, 0.56, 0.30, 0.26, 0.74, sign * 0.04},
			{sign * 0.68, 1.24, 0.26, 0.23, 0.70, sign * 0.10},
			{sign * 0.59, 1.90, 0.23, 0.20, 0.68, sign * 0.18},
			{sign * 0.45, 2.52, 0.20, 0.16, 0.66, sign * 0.28},
			{sign * 0.26, 3.12, 0.16, 0.06, 0.68, sign * 0.36},
		}
		for idx, sg := range segs {
			ms.granite.addPrism(
				mwysVec3{sg.cx, sg.cy, 0},
				sg.botR, sg.topR, sg.h, 6, 0.25, 0.035, rng,
				0, 0, sg.tiltZ,
			)
			// Vertical glowing emerald rune vein on the inner face of each spire segment.
			if idx < 4 {
				innerX := sg.cx - sign*(sg.botR*0.78)
				ms.runeGlow.addBox(mwysVec3{innerX, sg.cy, 0}, mwysVec3{0.03, sg.h * 0.72, 0.055}, 0, 0, sg.tiltZ)
			}
			// Aged bronze binding band around lower and mid spire.
			if idx == 1 || idx == 3 {
				ms.bronze.addTorus(mwysVec3{sg.cx, sg.cy, 0}, sg.botR*0.95, 0.022, 16, 5, 0, 0, sg.tiltZ)
			}
		}

		// Sweeping mossy root tubes curling from ground over boulders and gripping the spire base.
		for rIdx := 0; rIdx < 3; rIdx++ {
			zOff := float64(rIdx-1) * 0.28
			pts := []mwysVec3{
				{sign * (1.12 + rng.rangeF(-0.05, 0.05)), 0.04, zOff * 1.6},
				{sign * 0.96, 0.28 + rng.rangeF(-0.03, 0.04), zOff * 1.1},
				{sign * 0.80, 0.54 + rng.rangeF(-0.04, 0.04), zOff * 0.6},
				{sign * 0.70, 0.92 + rng.rangeF(-0.05, 0.05), zOff * 0.25},
				{sign * 0.66, 1.24, zOff * 0.1},
			}
			radii := []float64{0.075, 0.062, 0.050, 0.036, 0.022}
			ms.mossStone.addTube(pts, radii, 6)
		}
	}

	// 4. Hovering glowing emerald ley-line crystal prism cradled inside the arch.
	ms.crystalGlow.addCrystal(mwysVec3{0, 1.98, 0}, 0.22, 0.96, 6, 0.05, 0.25, -0.04)

	// Tilted aged-bronze warding ring encircling the hovering crystal.
	ms.bronze.addTorus(mwysVec3{0, 1.98, 0}, 0.36, 0.022, 24, 6, 0.42, 0.30, 0.25)

	// 3 smaller floating emerald crystal splinters orbiting the central prism.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3 + rng.rangeF(0.1, 0.4)
		cx := math.Cos(ang) * 0.34
		cz := math.Sin(ang) * 0.34
		cy := 1.72 + float64(i)*0.24
		ms.runeGlow.addCrystal(mwysVec3{cx, cy, cz}, 0.055, 0.26, 5, 0.18, ang, -0.15)
	}
}

// mwysBuildCeltic builds a weathered roadside standing stone slab with carved ringed
// Celtic wheel-cross relief, mossy cairn rocks piled at the base, and a glowing waypoint glyph.
func mwysBuildCeltic(ms *mwysMeshSet, rng *mwysRNG) {
	// 1. Flat roadside threshold stepping stone in front.
	ms.basalt.addPrism(mwysVec3{0, 0.06, 0.68}, 0.52, 0.48, 0.12, 7, 0.3, 0.05, rng, 0, 0, 0)

	// 2. Mossy cairn rocks piled naturally around the standing stone base.
	const cairnCount = 12
	for i := 0; i < cairnCount; i++ {
		ang := 2*math.Pi*float64(i)/float64(cairnCount) + rng.rangeF(-0.14, 0.14)
		layer := i % 2
		rX := (0.64 - float64(layer)*0.16) + rng.rangeF(-0.05, 0.05)
		rZ := (0.46 - float64(layer)*0.10) + rng.rangeF(-0.04, 0.04)
		bx := math.Cos(ang) * rX
		bz := math.Sin(ang) * rZ
		rx := 0.22 + rng.rangeF(0, 0.10)
		ry := 0.16 + rng.rangeF(0, 0.09)
		rz := 0.20 + rng.rangeF(0, 0.09)
		by := ry*0.58 + float64(layer)*0.18
		target := ms.mossStone
		if i%3 == 1 {
			target = ms.granite
		} else if i%4 == 0 {
			target = ms.basalt
		}
		target.addBoulder(mwysVec3{bx, by, bz}, rx, ry, rz, 4, 7, 0.24, rng)
	}

	// 3. Weathered standing stone slab (tapered chamfered granite stele).
	slabTiltZ := rng.rangeF(-0.025, 0.025)
	// Lower thick slab base.
	ms.granite.addBox(mwysVec3{0, 0.92, 0}, mwysVec3{0.96, 1.56, 0.34}, 0, 0, slabTiltZ)
	// Upper slightly tapered slab body.
	ms.granite.addBox(mwysVec3{0, 2.34, 0}, mwysVec3{0.86, 1.38, 0.30}, 0, 0, slabTiltZ)
	// Weathered chamfered crown stone on top.
	ms.granite.addPrism(mwysVec3{0, 3.24, 0}, 0.44, 0.22, 0.46, 6, 0, 0.03, rng, 0, 0, slabTiltZ)
	// Side bevel ribs for weathered monolithic silhouette.
	for _, sign := range []float64{-1.0, 1.0} {
		ms.basalt.addBox(mwysVec3{sign * 0.47, 1.62, 0}, mwysVec3{0.08, 2.40, 0.22}, 0, 0, slabTiltZ)
	}

	// 4. Carved ringed Celtic wheel-cross relief on both front (+Z) and back (-Z) faces.
	const crossY = 2.42
	for _, zSign := range []float64{1.0, -1.0} {
		zFace := zSign * 0.165
		// Carved stone wheel ring (rotated into XY plane via rx=Pi/2).
		ms.granite.addTorus(mwysVec3{0, crossY, zFace}, 0.28, 0.042, 22, 6, math.Pi/2, 0, slabTiltZ)
		// Vertical and horizontal flared cross arms.
		ms.granite.addBox(mwysVec3{0, crossY, zFace}, mwysVec3{0.12, 0.84, 0.065}, 0, 0, slabTiltZ)
		ms.granite.addBox(mwysVec3{0, crossY, zFace}, mwysVec3{0.72, 0.12, 0.065}, 0, 0, slabTiltZ)
		// Central aged-bronze boss medallion.
		ms.bronze.addTorus(mwysVec3{0, crossY, zFace + zSign*0.032}, 0.075, 0.022, 14, 5, math.Pi/2, 0, slabTiltZ)
		// Glowing rune inlays along the cross arms.
		ms.runeGlow.addBox(mwysVec3{0, crossY, zFace + zSign*0.036}, mwysVec3{0.034, 0.68, 0.018}, 0, 0, slabTiltZ)
		ms.runeGlow.addBox(mwysVec3{0, crossY, zFace + zSign*0.036}, mwysVec3{0.58, 0.034, 0.018}, 0, 0, slabTiltZ)
	}

	// 5. Glowing waypoint diamond glyph & aged-bronze frame on the lower-mid front face.
	const glyphY = 1.28
	const glyphZ = 0.185
	// Diamond waypoint glyph (two rotated bars + glowing inner crystal diamond).
	ms.runeGlow.addBox(mwysVec3{0, glyphY, glyphZ}, mwysVec3{0.26, 0.036, 0.022}, 0, 0, math.Pi/4)
	ms.runeGlow.addBox(mwysVec3{0, glyphY, glyphZ}, mwysVec3{0.26, 0.036, 0.022}, 0, 0, -math.Pi/4)
	ms.crystalGlow.addCrystal(mwysVec3{0, glyphY, glyphZ + 0.01}, 0.065, 0.18, 4, 0, 0, 0)
	// Bronze corner rivets framing the waypoint glyph.
	for _, ox := range []float64{-0.26, 0.26} {
		for _, oy := range []float64{-0.26, 0.26} {
			ms.bronze.addBox(mwysVec3{ox, glyphY + oy, glyphZ - 0.005}, mwysVec3{0.048, 0.048, 0.032}, 0, 0, math.Pi/4)
		}
	}

	// 6. Small roadside crystal offering nestled at the front cairn base.
	ms.crystalGlow.addCrystal(mwysVec3{0.26, 0.34, 0.44}, 0.055, 0.22, 6, 0.18, 0.4, -0.14)
	ms.crystalGlow.addCrystal(mwysVec3{-0.24, 0.30, 0.46}, 0.045, 0.18, 5, -0.14, 0.8, 0.20)
}

type mwysPalette struct {
	granite     [3]float64
	basalt      [3]float64
	mossStone   [3]float64
	bronze      [3]float64
	runeBase    [3]float64
	runeEmis    [3]float64
	crystalBase [3]float64
	crystalEmis [3]float64
}

func mwysStylePalette(style string, active bool) mwysPalette {
	p := mwysPalette{
		granite:   [3]float64{0.28, 0.30, 0.33},
		basalt:    [3]float64{0.14, 0.15, 0.17},
		mossStone: [3]float64{0.24, 0.34, 0.21},
		bronze:    [3]float64{0.48, 0.39, 0.23},
	}
	switch style {
	case "leyline":
		p.granite = [3]float64{0.31, 0.34, 0.31}
		p.mossStone = [3]float64{0.20, 0.36, 0.19}
		if active {
			p.runeBase = [3]float64{0.18, 0.96, 0.46}
			p.runeEmis = [3]float64{0.14, 0.92, 0.42}
			p.crystalBase = [3]float64{0.24, 1.00, 0.58}
			p.crystalEmis = [3]float64{0.20, 0.95, 0.52}
		}
	case "celtic":
		p.granite = [3]float64{0.44, 0.43, 0.40}
		p.basalt = [3]float64{0.24, 0.24, 0.23}
		p.mossStone = [3]float64{0.26, 0.36, 0.22}
		if active {
			p.runeBase = [3]float64{1.00, 0.78, 0.28}
			p.runeEmis = [3]float64{0.95, 0.70, 0.20}
			p.crystalBase = [3]float64{0.58, 0.92, 1.00}
			p.crystalEmis = [3]float64{0.48, 0.86, 0.98}
		}
	default: // waystone
		if active {
			p.runeBase = [3]float64{0.22, 0.88, 1.00}
			p.runeEmis = [3]float64{0.18, 0.82, 1.00}
			p.crystalBase = [3]float64{1.00, 0.76, 0.24}
			p.crystalEmis = [3]float64{0.95, 0.68, 0.18}
		}
	}
	if !active {
		p.runeBase = [3]float64{0.20, 0.22, 0.24}
		p.runeEmis = [3]float64{0, 0, 0}
		p.crystalBase = [3]float64{0.24, 0.27, 0.29}
		p.crystalEmis = [3]float64{0, 0, 0}
	}
	return p
}

func mwysCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mwysBuildScene(opts mwysOptions) (*scenemodel.Built, mwysReport, error) {
	rng := mwysNewRNG(opts.Seed)
	ms := mwysNewMeshSet()

	switch opts.Style {
	case "waystone":
		mwysBuildWaystone(ms, rng)
	case "leyline":
		mwysBuildLeyline(ms, rng)
	case "celtic":
		mwysBuildCeltic(ms, rng)
	default:
		return nil, mwysReport{}, fmt.Errorf("gen mesh runestone: unsupported style %q", opts.Style)
	}

	// Scale from canonical dimensions (2.4 x 3.6 x 2.4) to requested width/height/depth,
	// updating normals via inverse-transpose and grounding minY at y=0.
	sx := opts.Width / mwysDefaultWidth
	sy := opts.Height / mwysDefaultHeight
	sz := opts.Depth / mwysDefaultDepth
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz

	minY := math.Inf(1)
	for _, sub := range ms.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			p.X = float32(float64(p.X) * sx)
			p.Y = float32(float64(p.Y) * sy)
			p.Z = float32(float64(p.Z) * sz)
			sub.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}

			n := sub.normals[i]
			nn := mwysNorm(mwysVec3{
				x: float64(n.X) * invSX,
				y: float64(n.Y) * invSY,
				z: float64(n.Z) * invSZ,
			})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(minY)
		for _, sub := range ms.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shift
			}
		}
	}

	pal := mwysStylePalette(opts.Style, opts.Active)
	runeRough := float32(0.88)
	runeMetal := float32(0.02)
	crysRough := float32(0.62)
	crysMetal := float32(0.08)
	if opts.Active {
		runeRough = 0.18
		runeMetal = 0.10
		crysRough = 0.12
		crysMetal = 0.18
	}

	type matDef struct {
		sub *mwysSubmesh
		mat scenemodel.Material
	}
	matDefs := []matDef{
		{
			sub: ms.granite,
			mat: scenemodel.Material{
				Name:      "waystone_granite",
				BaseColor: math3d.Vec4{X: float32(pal.granite[0]), Y: float32(pal.granite[1]), Z: float32(pal.granite[2]), W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.basalt,
			mat: scenemodel.Material{
				Name:      "waystone_basalt",
				BaseColor: math3d.Vec4{X: float32(pal.basalt[0]), Y: float32(pal.basalt[1]), Z: float32(pal.basalt[2]), W: 1.0},
				Roughness: 0.78,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.mossStone,
			mat: scenemodel.Material{
				Name:      "waystone_moss_stone",
				BaseColor: math3d.Vec4{X: float32(pal.mossStone[0]), Y: float32(pal.mossStone[1]), Z: float32(pal.mossStone[2]), W: 1.0},
				Roughness: 0.90,
				Metallic:  0.00,
			},
		},
		{
			sub: ms.bronze,
			mat: scenemodel.Material{
				Name:      "waystone_bronze",
				BaseColor: math3d.Vec4{X: float32(pal.bronze[0]), Y: float32(pal.bronze[1]), Z: float32(pal.bronze[2]), W: 1.0},
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			sub: ms.runeGlow,
			mat: scenemodel.Material{
				Name:      "waystone_rune_glow",
				BaseColor: math3d.Vec4{X: float32(pal.runeBase[0]), Y: float32(pal.runeBase[1]), Z: float32(pal.runeBase[2]), W: 1.0},
				Emissive:  math3d.Vec3{X: float32(pal.runeEmis[0]), Y: float32(pal.runeEmis[1]), Z: float32(pal.runeEmis[2])},
				Roughness: runeRough,
				Metallic:  runeMetal,
			},
		},
		{
			sub: ms.crystalGlow,
			mat: scenemodel.Material{
				Name:      "waystone_crystal_glow",
				BaseColor: math3d.Vec4{X: float32(pal.crystalBase[0]), Y: float32(pal.crystalBase[1]), Z: float32(pal.crystalBase[2]), W: 1.0},
				Emissive:  math3d.Vec3{X: float32(pal.crystalEmis[0]), Y: float32(pal.crystalEmis[1]), Z: float32(pal.crystalEmis[2])},
				Roughness: crysRough,
				Metallic:  crysMetal,
			},
		},
	}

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
	node := scene3d.NewNode("waystone")
	if err := root.AddChild(node); err != nil {
		return nil, mwysReport{}, fmt.Errorf("gen mesh runestone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"waystone": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "waystone",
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

	rep := mwysReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Active:    opts.Active,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mwysCleanVec3(bMin),
		BoundsMax: mwysCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwysWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrunestone-*.tmp")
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

func mwysWriteGLB(outPath string, opts mwysOptions) (mwysReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwysReport{}, errors.New("gen mesh runestone: output path is required")
	}

	built, rep, err := mwysBuildScene(opts)
	if err != nil {
		return mwysReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwysReport{}, fmt.Errorf("gen mesh runestone: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwysReport{}, fmt.Errorf("gen mesh runestone: mkdir: %w", err)
	}
	if err := mwysWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwysReport{}, fmt.Errorf("gen mesh runestone: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
