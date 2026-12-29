package meshtu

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
	mtgbtDefaultStyle   = "harbor"
	mtgbtDefaultWidth   = 4.6
	mtgbtDefaultDepth   = 13.5
	mtgbtDefaultHeight  = 6.8
	mtgbtDefaultFenders = true
	mtgbtDefaultLit     = true
	mtgbtDefaultSeed    = int64(1)

	mtgbtMinWidth  = 1.5
	mtgbtMaxWidth  = 40.0
	mtgbtMinDepth  = 3.0
	mtgbtMaxDepth  = 100.0
	mtgbtMinHeight = 1.8
	mtgbtMaxHeight = 50.0
)

var MeshtugboatCommand = &clikit.Command{
	Name:    "meshtugboat",
	Summary: "Generate procedural tugboat and river pushboat GLBs (harbor, steam, pushboat)",
	Define:  mtgbtDefine,
}

type mtgbtOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Fenders bool
	Lit     bool
	Seed    int64
}

type mtgbtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Fenders   bool       `json:"fenders"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtgbtResult struct {
	clikit.Result
	mtgbtReport
}

func mtgbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		fenders bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtgbtDefaultStyle, "tugboat `style`: harbor, steam, or pushboat")
	fs.Float64Var(&width, "width", mtgbtDefaultWidth, "hull beam `width` in meters (1.5..40)")
	fs.Float64Var(&depth, "depth", mtgbtDefaultDepth, "overall hull length (`depth`) in meters (3..100)")
	fs.Float64Var(&height, "height", mtgbtDefaultHeight, "overall vessel `height` in meters (1.8..50)")
	fs.BoolVar(&fenders, "fenders", mtgbtDefaultFenders, "include bow rubber pudding bumper and hanging side tire fenders")
	fs.BoolVar(&lit, "lit", mtgbtDefaultLit, "enable glowing bridge searchlight, wheelhouse interior, and navigation lights")
	fs.Int64Var(&seed, "seed", mtgbtDefaultSeed, "deterministic PRNG `seed` for fender wear, towline coils, and deck gear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tugboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tugboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "harbor", "steam", "pushboat":
		default:
			return clikit.Usagef("-style must be harbor, steam, or pushboat, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mtgbtMinWidth || width > mtgbtMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.0f], got %v", mtgbtMinWidth, mtgbtMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mtgbtMinDepth || depth > mtgbtMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.0f], got %v", mtgbtMinDepth, mtgbtMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mtgbtMinHeight || height > mtgbtMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.0f], got %v", mtgbtMinHeight, mtgbtMaxHeight, height)
		}

		opts := mtgbtOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Fenders: fenders,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mtgbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtgbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtugboat"},
			mtgbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, fenders=%t, lit=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Fenders, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// Deterministic xorshift64* PRNG.
type mtgbtRNG struct {
	state uint64
}

func mtgbtNewRNG(seed int64) *mtgbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtgbtRNG{state: s}
}

func (r *mtgbtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mtgbtRNG) nextFloat() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtgbtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat()
}

type mtgbtVec3 struct {
	x, y, z float64
}

func mtgbtAdd(a, b mtgbtVec3) mtgbtVec3 { return mtgbtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mtgbtSub(a, b mtgbtVec3) mtgbtVec3 { return mtgbtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mtgbtScale(a mtgbtVec3, s float64) mtgbtVec3 {
	return mtgbtVec3{a.x * s, a.y * s, a.z * s}
}
func mtgbtDot(a, b mtgbtVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mtgbtCross(a, b mtgbtVec3) mtgbtVec3 {
	return mtgbtVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mtgbtLen(a mtgbtVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mtgbtNorm(a mtgbtVec3) mtgbtVec3 {
	l := mtgbtLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mtgbtVec3{0, 1, 0}
	}
	return mtgbtVec3{a.x / l, a.y / l, a.z / l}
}

func mtgbtOrthoBasis(axis mtgbtVec3) (mtgbtVec3, mtgbtVec3, mtgbtVec3) {
	n := mtgbtNorm(axis)
	ref := mtgbtVec3{0, 1, 0}
	if math.Abs(mtgbtDot(n, ref)) > 0.92 {
		ref = mtgbtVec3{1, 0, 0}
	}
	u := mtgbtNorm(mtgbtCross(ref, n))
	v := mtgbtNorm(mtgbtCross(n, u))
	return u, v, n
}

func mtgbtSRGB(r, g, b float64) [3]float64 {
	toLin := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return [3]float64{toLin(r), toLin(g), toLin(b)}
}

type mtgbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtgbtSubmesh) addVertex(p, n mtgbtVec3, u, v float64) uint32 {
	nn := mtgbtNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtgbtSubmesh) addQuad(a, b, c, d mtgbtVec3, u0, v0, u1, v1 float64) {
	n := mtgbtNorm(mtgbtCross(mtgbtSub(b, a), mtgbtSub(c, a)))
	ia := s.addVertex(a, n, u0, v0)
	ib := s.addVertex(b, n, u1, v0)
	ic := s.addVertex(c, n, u1, v1)
	id := s.addVertex(d, n, u0, v1)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *mtgbtSubmesh) addTri(a, b, c mtgbtVec3) {
	n := mtgbtNorm(mtgbtCross(mtgbtSub(b, a), mtgbtSub(c, a)))
	ia := s.addVertex(a, n, 0, 0)
	ib := s.addVertex(b, n, 1, 0)
	ic := s.addVertex(c, n, 0.5, 1)
	s.indices = append(s.indices, ia, ib, ic)
}

// addBox adds an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (s *mtgbtSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	p000 := mtgbtVec3{x0, y0, z0}
	p100 := mtgbtVec3{x1, y0, z0}
	p110 := mtgbtVec3{x1, y1, z0}
	p010 := mtgbtVec3{x0, y1, z0}
	p001 := mtgbtVec3{x0, y0, z1}
	p101 := mtgbtVec3{x1, y0, z1}
	p111 := mtgbtVec3{x1, y1, z1}
	p011 := mtgbtVec3{x0, y1, z1}

	// +Z front
	s.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z back
	s.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X port
	s.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X starboard
	s.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y top
	s.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y bottom
	s.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

// addFrustumBox adds a tapered 8-corner prism (bottom y0: [bx0,bx1]x[bz0,bz1], top y1: [tx0,tx1]x[tz0,tz1]).
func (s *mtgbtSubmesh) addFrustumBox(y0, y1, bx0, bx1, bz0, bz1, tx0, tx1, tz0, tz1 float64) {
	if y1 <= y0+1e-7 {
		return
	}
	b00 := mtgbtVec3{bx0, y0, bz0}
	b10 := mtgbtVec3{bx1, y0, bz0}
	b11 := mtgbtVec3{bx1, y0, bz1}
	b01 := mtgbtVec3{bx0, y0, bz1}

	t00 := mtgbtVec3{tx0, y1, tz0}
	t10 := mtgbtVec3{tx1, y1, tz0}
	t11 := mtgbtVec3{tx1, y1, tz1}
	t01 := mtgbtVec3{tx0, y1, tz1}

	// +Z front
	s.addQuad(b01, b11, t11, t01, 0, 0, 1, 1)
	// -Z back
	s.addQuad(b10, b00, t00, t10, 0, 0, 1, 1)
	// +X side
	s.addQuad(b11, b10, t10, t11, 0, 0, 1, 1)
	// -X side
	s.addQuad(b00, b01, t01, t00, 0, 0, 1, 1)
	// +Y top
	s.addQuad(t01, t11, t10, t00, 0, 0, 1, 1)
	// -Y bottom
	s.addQuad(b00, b10, b11, b01, 0, 0, 1, 1)
}

// addCylinder adds a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func (s *mtgbtSubmesh) addCylinder(p0, p1 mtgbtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mtgbtSub(p1, p0)
	h := mtgbtLen(axis)
	if h < 1e-7 || segs < 4 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	u, v, n := mtgbtOrthoBasis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		tu := float64(i) / float64(segs)
		ang := tu * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mtgbtAdd(mtgbtScale(u, ca), mtgbtScale(v, sa))
		norm := mtgbtNorm(mtgbtAdd(rad, mtgbtScale(n, slope)))
		ring0[i] = s.addVertex(mtgbtAdd(p0, mtgbtScale(rad, r0)), norm, tu, 0)
		ring1[i] = s.addVertex(mtgbtAdd(p1, mtgbtScale(rad, r1)), norm, tu, 1)
	}
	for i := 0; i < segs; i++ {
		a, b := ring0[i], ring0[i+1]
		c, d := ring1[i+1], ring1[i]
		s.indices = append(s.indices, a, b, c, a, c, d)
	}
	if cap0 && r0 > 1e-7 {
		negN := mtgbtScale(n, -1)
		cIdx := s.addVertex(p0, negN, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mtgbtAdd(mtgbtScale(u, ca), mtgbtScale(v, sa))
			capRing[i] = s.addVertex(mtgbtAdd(p0, mtgbtScale(rad, r0)), negN, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := s.addVertex(p1, n, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mtgbtAdd(mtgbtScale(u, ca), mtgbtScale(v, sa))
			capRing[i] = s.addVertex(mtgbtAdd(p1, mtgbtScale(rad, r1)), n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
}

// addTorus adds a torus centered at center with symmetry axis.
func (s *mtgbtSubmesh) addTorus(center, axis mtgbtVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, n := mtgbtOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		phi := tu * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := mtgbtAdd(mtgbtScale(u, cp), mtgbtScale(v, sp))
		ringCenter := mtgbtAdd(center, mtgbtScale(radDir, majorR))

		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			theta := tv * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			norm := mtgbtAdd(mtgbtScale(radDir, ct), mtgbtScale(n, st))
			pos := mtgbtAdd(ringCenter, mtgbtScale(norm, minorR))
			row[j] = s.addVertex(pos, norm, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

// addSphere adds a UV sphere centered at center with radius r.
func (s *mtgbtSubmesh) addSphere(center mtgbtVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || latSegs < 4 || lonSegs < 6 {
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
			theta := tu * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := sp*ct, cp, sp*st
			pos := mtgbtVec3{center.x + dx*rx, center.y + dy*ry, center.z + dz*rz}
			norm := mtgbtNorm(mtgbtVec3{dx / rx, dy / ry, dz / rz})
			row[j] = s.addVertex(pos, norm, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				s.indices = append(s.indices, a, c, b)
			}
			if i < latSegs-1 {
				s.indices = append(s.indices, a, d, c)
			}
		}
	}
}

// addSweptTube sweeps a circular tube of varying radius along spine points.
func (s *mtgbtSubmesh) addSweptTube(pts []mtgbtVec3, radii []float64, radialSegs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || radialSegs < 4 {
		return
	}
	tangents := make([]mtgbtVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mtgbtVec3
		switch i {
		case 0:
			t = mtgbtSub(pts[1], pts[0])
		case nPts - 1:
			t = mtgbtSub(pts[nPts-1], pts[nPts-2])
		default:
			t = mtgbtSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mtgbtNorm(t)
	}
	u0, v0, _ := mtgbtOrthoBasis(tangents[0])
	us := make([]mtgbtVec3, nPts)
	vs := make([]mtgbtVec3, nPts)
	us[0], vs[0] = u0, v0
	for i := 1; i < nPts; i++ {
		ti := tangents[i]
		proj := mtgbtSub(us[i-1], mtgbtScale(ti, mtgbtDot(us[i-1], ti)))
		if mtgbtLen(proj) < 1e-6 {
			us[i], vs[i], _ = mtgbtOrthoBasis(ti)
		} else {
			us[i] = mtgbtNorm(proj)
			vs[i] = mtgbtNorm(mtgbtCross(ti, us[i]))
		}
	}

	grid := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		tv := float64(i) / float64(nPts-1)
		r := radii[i]
		if r < 1e-5 {
			r = 1e-5
		}
		row := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			tu := float64(j) / float64(radialSegs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			norm := mtgbtAdd(mtgbtScale(us[i], ca), mtgbtScale(vs[i], sa))
			pos := mtgbtAdd(pts[i], mtgbtScale(norm, r))
			row[j] = s.addVertex(pos, norm, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
	if capStart && radii[0] > 1e-5 {
		negT := mtgbtScale(tangents[0], -1)
		cIdx := s.addVertex(pts[0], negT, 0.5, 0.5)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mtgbtAdd(mtgbtScale(us[0], ca*radii[0]), mtgbtScale(vs[0], sa*radii[0]))
			ring[j] = s.addVertex(mtgbtAdd(pts[0], off), negT, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			s.indices = append(s.indices, cIdx, ring[j+1], ring[j])
		}
	}
	if capEnd && radii[nPts-1] > 1e-5 {
		last := nPts - 1
		posT := tangents[last]
		cIdx := s.addVertex(pts[last], posT, 0.5, 0.5)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mtgbtAdd(mtgbtScale(us[last], ca*radii[last]), mtgbtScale(vs[last], sa*radii[last]))
			ring[j] = s.addVertex(mtgbtAdd(pts[last], off), posT, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			s.indices = append(s.indices, cIdx, ring[j], ring[j+1])
		}
	}
}

// mtgbtHullProfile returns half-beam, keelY, waterlineY, deckY, and bulwarkY at normalized longitudinal coordinate t in [0..1] (0=stern, 1=bow).
type mtgbtHullStation struct {
	z        float64
	halfBeam float64
	keelY    float64
	waterY   float64
	deckY    float64
	bulwarkY float64
}

func mtgbtHullStations(style string, W, L, hullH float64, nStations int) []mtgbtHullStation {
	stations := make([]mtgbtHullStation, nStations+1)
	halfW := W * 0.5
	halfL := L * 0.5
	for i := 0; i <= nStations; i++ {
		t := float64(i) / float64(nStations) // 0 = stern (-L/2), 1 = bow (+L/2)
		z := -halfL + t*L

		var beamFactor float64
		var sheerLift float64
		var keelLift float64

		switch style {
		case "pushboat":
			// Squared-off river barge towboat: wide flat bow, slight taper at stern.
			if t < 0.14 {
				u := t / 0.14
				beamFactor = 0.86 + 0.14*math.Sin(u*math.Pi*0.5)
			} else if t > 0.94 {
				u := (1.0 - t) / 0.06
				beamFactor = 0.96 + 0.04*math.Sin(u*math.Pi*0.5)
			} else {
				beamFactor = 1.0
			}
			// Nearly flat river sheer with slight bow rise.
			sheerLift = hullH * (0.04*t*t + 0.02*(1-t)*(1-t))
			// Raked underwater scow bow and stern tunnel.
			if t > 0.80 {
				u := (t - 0.80) / 0.20
				keelLift = hullH * 0.42 * u * u
			} else if t < 0.18 {
				u := (0.18 - t) / 0.18
				keelLift = hullH * 0.24 * u * u
			}
		case "steam":
			// Classic 1920s steam tug: fuller rounded bow, sweeping sheer, counter stern.
			if t < 0.24 {
				u := t / 0.24
				beamFactor = 0.46 + 0.54*math.Pow(math.Sin(u*math.Pi*0.5), 0.72)
			} else if t > 0.68 {
				u := (1.0 - t) / 0.32
				beamFactor = 0.08 + 0.92*math.Pow(math.Sin(u*math.Pi*0.5), 0.62)
			} else {
				beamFactor = 1.0
			}
			sheerLift = hullH * (0.26*math.Pow(math.Max(0, t-0.38)/0.62, 1.8) + 0.10*math.Pow(math.Max(0, 0.42-t)/0.42, 1.8))
			if t > 0.82 {
				u := (t - 0.82) / 0.18
				keelLift = hullH * 0.32 * u * u
			} else if t < 0.16 {
				u := (0.16 - t) / 0.16
				keelLift = hullH * 0.28 * u * u
			}
		default: // "harbor"
			// Classic stout diesel harbor tugboat: bluff rounded bow, broad beam, rounded stern.
			if t < 0.22 {
				u := t / 0.22
				beamFactor = 0.52 + 0.48*math.Pow(math.Sin(u*math.Pi*0.5), 0.68)
			} else if t > 0.70 {
				u := (1.0 - t) / 0.30
				beamFactor = 0.12 + 0.88*math.Pow(math.Sin(u*math.Pi*0.5), 0.58)
			} else {
				beamFactor = 1.0
			}
			sheerLift = hullH * (0.24*math.Pow(math.Max(0, t-0.40)/0.60, 1.7) + 0.08*math.Pow(math.Max(0, 0.40-t)/0.40, 1.7))
			if t > 0.84 {
				u := (t - 0.84) / 0.16
				keelLift = hullH * 0.30 * u * u
			} else if t < 0.15 {
				u := (0.15 - t) / 0.15
				keelLift = hullH * 0.24 * u * u
			}
		}

		deckY := hullH*0.78 + sheerLift
		bulwarkH := hullH * 0.24
		if style == "pushboat" {
			bulwarkH = hullH * 0.14
		}
		stations[i] = mtgbtHullStation{
			z:        z,
			halfBeam: halfW * beamFactor,
			keelY:    hullH*0.08 + keelLift,
			waterY:   hullH * 0.44,
			deckY:    deckY,
			bulwarkY: deckY + bulwarkH,
		}
	}
	return stations
}

// mtgbtSampleStation linearly interpolates hull station metrics at arbitrary z in [-L/2, L/2].
func mtgbtSampleStation(stations []mtgbtHullStation, z float64) mtgbtHullStation {
	n := len(stations)
	if z <= stations[0].z {
		return stations[0]
	}
	if z >= stations[n-1].z {
		return stations[n-1]
	}
	for i := 0; i < n-1; i++ {
		if z >= stations[i].z && z <= stations[i+1].z {
			span := stations[i+1].z - stations[i].z
			f := 0.0
			if span > 1e-9 {
				f = (z - stations[i].z) / span
			}
			a, b := stations[i], stations[i+1]
			return mtgbtHullStation{
				z:        z,
				halfBeam: a.halfBeam + (b.halfBeam-a.halfBeam)*f,
				keelY:    a.keelY + (b.keelY-a.keelY)*f,
				waterY:   a.waterY + (b.waterY-a.waterY)*f,
				deckY:    a.deckY + (b.deckY-a.deckY)*f,
				bulwarkY: a.bulwarkY + (b.bulwarkY-a.bulwarkY)*f,
			}
		}
	}
	return stations[n-1]
}

// mtgbtAddHull constructs the lofted hull (lower anti-fouling boot + upper painted steel topsides + bulwarks + deck + keel/rudder/propeller).
func mtgbtAddHull(
	lower, upper, deck, trim, metal, brass *mtgbtSubmesh,
	stations []mtgbtHullStation,
	style string,
	W, L, hullH float64,
	rng *mtgbtRNG,
) {
	n := len(stations)
	// Cross-section profile from keel (0) -> chine (1) -> waterline (2) -> deck sheer (3) -> bulwark top (4).
	// Lower hull: levels 0..2; Upper hull: levels 2..4.
	bilgeScale := 0.72
	chScale := 0.88
	if style == "pushboat" {
		bilgeScale = 0.90
		chScale = 0.97
	}

	sectionPts := func(st mtgbtHullStation, side float64) [5]mtgbtVec3 {
		keelW := st.halfBeam * 0.16
		if style == "pushboat" {
			keelW = st.halfBeam * 0.80
		}
		wy := math.Max(st.waterY, st.keelY+hullH*0.06)
		bilgeY := st.keelY + (wy-st.keelY)*0.45
		return [5]mtgbtVec3{
			{side * keelW, st.keelY, st.z},
			{side * st.halfBeam * bilgeScale, bilgeY, st.z},
			{side * st.halfBeam * chScale, wy, st.z},
			{side * st.halfBeam, st.deckY, st.z},
			{side * (st.halfBeam * 0.97), st.bulwarkY, st.z},
		}
	}

	// Loft port (+X) and starboard (-X) outer hull skins, plus flat keel bottom strip.
	for i := 0; i < n-1; i++ {
		st0, st1 := stations[i], stations[i+1]
		p0 := sectionPts(st0, 1)
		p1 := sectionPts(st1, 1)
		s0 := sectionPts(st0, -1)
		s1 := sectionPts(st1, -1)

		u0 := float64(i) / float64(n-1)
		u1 := float64(i+1) / float64(n-1)

		// Bottom keel flat between starboard keel and port keel (normal pointing -Y).
		lower.addQuad(s0[0], p0[0], p1[0], s1[0], u0, 0, u1, 1)

		// Port side (+X): outward normal points +X.
		// Lower hull (0->1, 1->2)
		lower.addQuad(p0[0], p0[1], p1[1], p1[0], u0, 0, u1, 0.5)
		lower.addQuad(p0[1], p0[2], p1[2], p1[1], u0, 0.5, u1, 1.0)
		// Upper hull (2->3, 3->4)
		upper.addQuad(p0[2], p0[3], p1[3], p1[2], u0, 0, u1, 0.65)
		upper.addQuad(p0[3], p0[4], p1[4], p1[3], u0, 0.65, u1, 1.0)

		// Starboard side (-X): outward normal points -X.
		lower.addQuad(s0[1], s0[0], s1[0], s1[1], u0, 0, u1, 0.5)
		lower.addQuad(s0[2], s0[1], s1[1], s1[2], u0, 0.5, u1, 1.0)
		upper.addQuad(s0[3], s0[2], s1[2], s1[3], u0, 0, u1, 0.65)
		upper.addQuad(s0[4], s0[3], s1[3], s1[4], u0, 0.65, u1, 1.0)

		// Inner bulwark walls & cap rail.
		bwThick := math.Max(0.08, W*0.025)
		pi0Top := mtgbtVec3{math.Max(0, p0[4].x-bwThick), st0.bulwarkY, st0.z}
		pi1Top := mtgbtVec3{math.Max(0, p1[4].x-bwThick), st1.bulwarkY, st1.z}
		pi0Bot := mtgbtVec3{math.Max(0, p0[3].x-bwThick), st0.deckY, st0.z}
		pi1Bot := mtgbtVec3{math.Max(0, p1[3].x-bwThick), st1.deckY, st1.z}

		si0Top := mtgbtVec3{math.Min(0, s0[4].x+bwThick), st0.bulwarkY, st0.z}
		si1Top := mtgbtVec3{math.Min(0, s1[4].x+bwThick), st1.bulwarkY, st1.z}
		si0Bot := mtgbtVec3{math.Min(0, s0[3].x+bwThick), st0.deckY, st0.z}
		si1Bot := mtgbtVec3{math.Min(0, s1[3].x+bwThick), st1.deckY, st1.z}

		// Port inner bulwark (normal -X) and top cap (+Y)
		upper.addQuad(pi0Top, pi0Bot, pi1Bot, pi1Top, u0, 0, u1, 1)
		trim.addQuad(p0[4], pi0Top, pi1Top, p1[4], u0, 0, u1, 1)

		// Starboard inner bulwark (normal +X) and top cap (+Y)
		upper.addQuad(si0Bot, si0Top, si1Top, si1Bot, u0, 0, u1, 1)
		trim.addQuad(si0Top, s0[4], s1[4], si1Top, u0, 0, u1, 1)

		// Main deck surface spanning from starboard inner bulwark to port inner bulwark (+Y).
		deck.addQuad(pi0Bot, si0Bot, si1Bot, pi1Bot, u1, 0, u0, 1)
	}

	// Close stern transom (station 0, outward normal -Z).
	{
		st := stations[0]
		p := sectionPts(st, 1)
		s := sectionPts(st, -1)
		lower.addQuad(s[0], s[1], p[1], p[0], 0, 0, 1, 0.5)
		lower.addQuad(s[1], s[2], p[2], p[1], 0, 0.5, 1, 1.0)
		upper.addQuad(s[2], s[3], p[3], p[2], 0, 0, 1, 0.65)
		upper.addQuad(s[3], s[4], p[4], p[3], 0, 0.65, 1, 1.0)

		bwThick := math.Max(0.08, W*0.025)
		// Stern inner bulwark & cap
		zIn := st.z + bwThick
		stIn := mtgbtSampleStation(stations, zIn)
		upper.addQuad(
			mtgbtVec3{-stIn.halfBeam + bwThick, st.deckY, zIn},
			mtgbtVec3{stIn.halfBeam - bwThick, st.deckY, zIn},
			mtgbtVec3{stIn.halfBeam - bwThick, st.bulwarkY, zIn},
			mtgbtVec3{-stIn.halfBeam + bwThick, st.bulwarkY, zIn},
			0, 0, 1, 1,
		)
		trim.addQuad(
			mtgbtVec3{st.halfBeam * 0.97, st.bulwarkY, st.z},
			mtgbtVec3{-st.halfBeam * 0.97, st.bulwarkY, st.z},
			mtgbtVec3{-stIn.halfBeam + bwThick, st.bulwarkY, zIn},
			mtgbtVec3{stIn.halfBeam - bwThick, st.bulwarkY, zIn},
			1, 0, 0, 1,
		)
	}

	// Close bow stem / transom (station n-1, outward normal +Z).
	{
		st := stations[n-1]
		p := sectionPts(st, 1)
		s := sectionPts(st, -1)
		lower.addQuad(p[0], p[1], s[1], s[0], 0, 0, 1, 0.5)
		lower.addQuad(p[1], p[2], s[2], s[1], 0, 0.5, 1, 1.0)
		upper.addQuad(p[2], p[3], s[3], s[2], 0, 0, 1, 0.65)
		upper.addQuad(p[3], p[4], s[4], s[3], 0, 0.65, 1, 1.0)

		bwThick := math.Max(0.08, W*0.025)
		zIn := st.z - bwThick
		stIn := mtgbtSampleStation(stations, zIn)
		upper.addQuad(
			mtgbtVec3{stIn.halfBeam - bwThick, st.deckY, zIn},
			mtgbtVec3{-stIn.halfBeam + bwThick, st.deckY, zIn},
			mtgbtVec3{-stIn.halfBeam + bwThick, st.bulwarkY, zIn},
			mtgbtVec3{stIn.halfBeam - bwThick, st.bulwarkY, zIn},
			0, 0, 1, 1,
		)
		trim.addQuad(
			mtgbtVec3{-st.halfBeam * 0.97, st.bulwarkY, st.z},
			mtgbtVec3{st.halfBeam * 0.97, st.bulwarkY, st.z},
			mtgbtVec3{stIn.halfBeam - bwThick, st.bulwarkY, zIn},
			mtgbtVec3{-stIn.halfBeam + bwThick, st.bulwarkY, zIn},
			1, 0, 0, 1,
		)
	}

	// Protruding steel rub-rail strakes along both sides of the sheer line.
	rubR := math.Max(0.045, W*0.015)
	for _, side := range []float64{-1, 1} {
		pts := make([]mtgbtVec3, n)
		rads := make([]float64, n)
		for i, st := range stations {
			pts[i] = mtgbtVec3{side * (st.halfBeam + rubR*0.4), st.deckY + hullH*0.02, st.z}
			rads[i] = rubR
		}
		metal.addSweptTube(pts, rads, 8, true, true)
	}

	// Underwater keel skeg bar resting at y = 0.
	keelBarW := math.Max(0.14, W*0.045)
	keelZ0 := -L * 0.36
	keelZ1 := L * 0.34
	lower.addBox(-keelBarW*0.5, 0, keelZ0, keelBarW*0.5, hullH*0.14, keelZ1)

	// Rudder blade and stern propeller assembly.
	rudderZ0 := -L * 0.44
	rudderZ1 := -L * 0.37
	rudderW := math.Max(0.08, W*0.024)
	lower.addBox(-rudderW*0.5, hullH*0.03, rudderZ0, rudderW*0.5, hullH*0.36, rudderZ1)

	// Bronze propeller hub & 4 angled blades on stern shaft.
	propZ := -L * 0.34
	propY := hullH * 0.19
	propR := math.Min(hullH*0.13, W*0.11)
	metal.addCylinder(mtgbtVec3{0, propY, propZ + L*0.08}, mtgbtVec3{0, propY, propZ - propR*0.2}, propR*0.18, propR*0.18, 10, true, true)
	brass.addSphere(mtgbtVec3{0, propY, propZ - propR*0.22}, propR*0.24, propR*0.24, propR*0.32, 8, 10)
	phase := rng.rangeF(0, math.Pi*0.5)
	for b := 0; b < 4; b++ {
		ang := phase + float64(b)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBase := mtgbtVec3{ca * propR * 0.18, propY + sa*propR*0.18, propZ - propR*0.14}
		pTip := mtgbtVec3{ca * propR, propY + sa*propR, propZ - propR*0.26}
		brass.addCylinder(pBase, pTip, propR*0.16, propR*0.28, 6, true, true)
	}
}

// mtgbtAddFenders adds bow rubber pudding fender, stern rubber bumper, and hanging side tire fenders.
func mtgbtAddFenders(
	rubber, rope *mtgbtSubmesh,
	stations []mtgbtHullStation,
	style string,
	W, L, hullH float64,
	rng *mtgbtRNG,
) {
	n := len(stations)

	// 1. Bow rubber pudding fender (harbor and steam styles).
	if style != "pushboat" {
		// Thick curved cylindrical rubber pudding wrapping the bow around sheer height.
		bowPts := make([]mtgbtVec3, 0, 15)
		bowRads := make([]float64, 0, 15)
		puddingR := math.Max(0.14, W*0.055)
		bowStart := int(float64(n-1) * 0.78)
		// Starboard side -> bow tip -> port side
		for i := bowStart; i < n; i++ {
			st := stations[i]
			t := float64(i-bowStart) / float64(n-1-bowStart)
			r := puddingR * (0.68 + 0.42*t)
			bowPts = append(bowPts, mtgbtVec3{-(st.halfBeam + r*0.65), st.deckY + hullH*0.06, st.z})
			bowRads = append(bowRads, r)
		}
		bowTip := stations[n-1]
		bowPts = append(bowPts, mtgbtVec3{0, bowTip.deckY + hullH*0.08, bowTip.z + puddingR*0.85})
		bowRads = append(bowRads, puddingR*1.18)
		for i := n - 1; i >= bowStart; i-- {
			st := stations[i]
			t := float64(i-bowStart) / float64(n-1-bowStart)
			r := puddingR * (0.68 + 0.42*t)
			bowPts = append(bowPts, mtgbtVec3{st.halfBeam + r*0.65, st.deckY + hullH*0.06, st.z})
			bowRads = append(bowRads, r)
		}
		rubber.addSweptTube(bowPts, bowRads, 12, true, true)

		// Vertical rubber bow stem ribs + hemp lashing straps around the pudding.
		for k := -2; k <= 2; k++ {
			xOff := float64(k) * puddingR * 0.72
			zPos := bowTip.z + puddingR*0.55 - math.Abs(xOff)*0.32
			yTop := bowTip.deckY + hullH*0.06
			yBot := bowTip.waterY + hullH*0.08
			rubber.addCylinder(
				mtgbtVec3{xOff, yBot, zPos - puddingR*0.25},
				mtgbtVec3{xOff, yTop, zPos},
				puddingR*0.32, puddingR*0.38, 8, true, true,
			)
		}
		// Rope lashings at three points along the bow pudding.
		for _, frac := range []float64{0.25, 0.5, 0.75} {
			idx := int(frac * float64(len(bowPts)-1))
			if idx > 0 && idx < len(bowPts)-1 {
				dir := mtgbtSub(bowPts[idx+1], bowPts[idx-1])
				rope.addTorus(bowPts[idx], dir, bowRads[idx]*1.04, puddingR*0.14, 12, 6)
			}
		}

		// Stern curved rubber bumper.
		sternPts := make([]mtgbtVec3, 0, 11)
		sternRads := make([]float64, 0, 11)
		sR := puddingR * 0.72
		sternEnd := int(float64(n-1) * 0.14)
		for i := sternEnd; i >= 0; i-- {
			st := stations[i]
			sternPts = append(sternPts, mtgbtVec3{-(st.halfBeam + sR*0.55), st.deckY + hullH*0.03, st.z})
			sternRads = append(sternRads, sR)
		}
		sternTip := stations[0]
		sternPts = append(sternPts, mtgbtVec3{0, sternTip.deckY + hullH*0.03, sternTip.z - sR*0.75})
		sternRads = append(sternRads, sR*1.05)
		for i := 0; i <= sternEnd; i++ {
			st := stations[i]
			sternPts = append(sternPts, mtgbtVec3{st.halfBeam + sR*0.55, st.deckY + hullH*0.03, st.z})
			sternRads = append(sternRads, sR)
		}
		rubber.addSweptTube(sternPts, sternRads, 10, true, true)
	}

	// 2. Hanging rubber tire fenders along both port and starboard hull sides.
	tireMajor := math.Min(hullH*0.18, W*0.085)
	tireMinor := tireMajor * 0.42
	numTires := 5
	if style == "pushboat" {
		numTires = 4
	}
	zMin := -L * 0.30
	zMax := L * 0.28
	if style == "pushboat" {
		zMin = -L * 0.32
		zMax = L * 0.24
	}
	for _, side := range []float64{-1, 1} {
		for k := 0; k < numTires; k++ {
			frac := float64(k) / float64(numTires-1)
			z := zMin + frac*(zMax-zMin) + rng.rangeF(-L*0.012, L*0.012)
			st := mtgbtSampleStation(stations, z)
			hangDrop := rng.rangeF(0.0, tireMajor*0.22)
			yCenter := st.deckY - tireMajor*0.55 - hangDrop
			if yCenter-tireMajor-tireMinor < st.waterY*0.85 {
				yCenter = st.waterY*0.85 + tireMajor + tireMinor
			}
			xCenter := side * (st.halfBeam + tireMinor*0.92)
			// Slight deterministic tilt from wear.
			tiltZ := rng.rangeF(-0.08, 0.08)
			axis := mtgbtNorm(mtgbtVec3{side, 0.06, tiltZ})
			rubber.addTorus(mtgbtVec3{xCenter, yCenter, z}, axis, tireMajor, tireMinor, 14, 8)

			// Hanging rope lanyard from bulwark cap down to tire top.
			ropeR := math.Max(0.018, tireMinor*0.16)
			ropeTop := mtgbtVec3{side * (st.halfBeam * 0.97), st.bulwarkY + 0.01, z}
			ropeBot := mtgbtVec3{xCenter, yCenter + tireMajor*0.82, z}
			rope.addCylinder(ropeTop, ropeBot, ropeR, ropeR, 6, true, true)
		}
	}
}

// mtgbtAddPushKnees adds heavy vertical twin steel push-knees with rubber bumper faces at the bow of a pushboat.
func mtgbtAddPushKnees(
	metal, rubber, trim *mtgbtSubmesh,
	stations []mtgbtHullStation,
	W, L, hullH float64,
) {
	bow := stations[len(stations)-1]
	kneeW := W * 0.14
	kneeD := L * 0.075
	kneeH := hullH * 1.15
	yBase := bow.keelY + hullH*0.04
	yTop := bow.deckY + kneeH*0.58
	zFace := bow.z + kneeD*0.55

	for _, side := range []float64{-1, 1} {
		xc := side * W * 0.27
		// Main vertical steel knee column.
		metal.addBox(xc-kneeW*0.5, yBase, bow.z-kneeD*0.45, xc+kneeW*0.5, yTop, zFace)
		// Rear diagonal gusset brace back onto bow deck.
		metal.addFrustumBox(
			bow.deckY, yTop-kneeH*0.18,
			xc-kneeW*0.42, xc+kneeW*0.42, bow.z-kneeD*1.9, bow.z-kneeD*0.35,
			xc-kneeW*0.42, xc+kneeW*0.42, bow.z-kneeD*0.55, bow.z-kneeD*0.25,
		)
		// Top safety yellow trim cap plate.
		trim.addBox(xc-kneeW*0.54, yTop, bow.z-kneeD*0.50, xc+kneeW*0.54, yTop+hullH*0.06, zFace+0.03)
		// Heavy vertical black rubber contact pad on forward face of push-knee.
		padT := math.Max(0.10, L*0.014)
		rubber.addBox(xc-kneeW*0.46, yBase+hullH*0.06, zFace, xc+kneeW*0.46, yTop-hullH*0.04, zFace+padT)
		// Stepped horizontal steel ladder rungs on inner face of push-knee.
		innerX := xc - side*(kneeW*0.52)
		for r := 0; r < 4; r++ {
			ry := bow.deckY + float64(r+1)*(yTop-bow.deckY)/5.0
			metal.addBox(innerX-0.04, ry-0.02, bow.z-kneeD*0.3, innerX+0.04, ry+0.02, zFace-0.05)
		}
	}
}

// mtgbtAddDeckhouseAndWheelhouse builds the superstructure tailored to each tugboat style.
func mtgbtAddDeckhouseAndWheelhouse(
	cabin, trim, glass, metal, brass, lifering, lightRed, lightGreen, lightWhite *mtgbtSubmesh,
	stations []mtgbtHullStation,
	style string,
	W, L, hullH, totalH float64,
) (whTopY, whCenterZ, dhTopY, dhAftZ float64) {
	midSt := mtgbtSampleStation(stations, 0)
	baseDeckY := midSt.deckY - hullH*0.02

	if style == "pushboat" {
		// Tiered multi-story river towboat superstructure:
		// Tier 1: Wide main deck crew cabin.
		t1W := W * 0.78
		t1Z0, t1Z1 := -L*0.34, L*0.24
		t1H := (totalH - hullH) * 0.34
		t1Top := baseDeckY + t1H
		cabin.addBox(-t1W*0.5, baseDeckY, t1Z0, t1W*0.5, t1Top, t1Z1)
		// Trim accent stripe & overhang roof deck.
		trim.addBox(-t1W*0.52, baseDeckY+t1H*0.10, t1Z0-0.03, t1W*0.52, baseDeckY+t1H*0.22, t1Z1+0.03)
		metal.addBox(-t1W*0.55, t1Top, t1Z0-0.12, t1W*0.55, t1Top+0.08, t1Z1+0.15)
		// Tier 1 side windows.
		for k := 0; k < 4; k++ {
			wz := t1Z0 + (t1Z1-t1Z0)*(0.18+0.21*float64(k))
			for _, side := range []float64{-1, 1} {
				x0 := side * (t1W*0.5 - 0.01)
				x1 := side * (t1W*0.5 + 0.035)
				if x0 > x1 {
					x0, x1 = x1, x0
				}
				glass.addBox(x0, baseDeckY+t1H*0.44, wz-L*0.035, x1, baseDeckY+t1H*0.78, wz+L*0.035)
			}
		}

		// Tier 2: Upper officer cabin.
		t2W := W * 0.62
		t2Z0, t2Z1 := -L*0.24, L*0.19
		t2H := (totalH - hullH) * 0.28
		t2Top := t1Top + 0.08 + t2H
		cabin.addBox(-t2W*0.5, t1Top+0.08, t2Z0, t2W*0.5, t2Top, t2Z1)
		trim.addBox(-t2W*0.52, t1Top+0.08+t2H*0.08, t2Z0-0.03, t2W*0.52, t1Top+0.08+t2H*0.18, t2Z1+0.03)
		metal.addBox(-t2W*0.56, t2Top, t2Z0-0.10, t2W*0.56, t2Top+0.08, t2Z1+0.12)
		for k := 0; k < 3; k++ {
			wz := t2Z0 + (t2Z1-t2Z0)*(0.22+0.28*float64(k))
			for _, side := range []float64{-1, 1} {
				x0 := side * (t2W*0.5 - 0.01)
				x1 := side * (t2W*0.5 + 0.035)
				if x0 > x1 {
					x0, x1 = x1, x0
				}
				glass.addBox(x0, t1Top+0.08+t2H*0.42, wz-L*0.035, x1, t1Top+0.08+t2H*0.78, wz+L*0.035)
			}
		}

		// Tier 3: High elevated 360-degree pilothouse with forward-slanted panoramic glass.
		phW := W * 0.44
		phZ0, phZ1 := -L*0.06, L*0.16
		phBase := t2Top + 0.08
		phH := (totalH - hullH) * 0.25
		phTop := phBase + phH
		// Lower solid pilothouse skirt.
		skirtTop := phBase + phH*0.42
		cabin.addBox(-phW*0.5, phBase, phZ0, phW*0.5, skirtTop, phZ1)
		// Panoramic wrap-around glass band (slightly flared outward at top).
		glass.addFrustumBox(
			skirtTop, phTop-phH*0.08,
			-phW*0.48, phW*0.48, phZ0+0.03, phZ1-0.03,
			-phW*0.52, phW*0.52, phZ0-0.02, phZ1+0.05,
		)
		// Corner mullions.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{phZ0, phZ1} {
				metal.addCylinder(
					mtgbtVec3{sx * phW * 0.49, skirtTop, sz},
					mtgbtVec3{sx * phW * 0.52, phTop - phH*0.08, sz},
					0.04, 0.04, 6, true, true,
				)
			}
		}
		// Overhanging pilothouse roof visor.
		cabin.addBox(-phW*0.58, phTop-phH*0.08, phZ0-0.14, phW*0.58, phTop+0.06, phZ1+0.20)
		trim.addBox(-phW*0.59, phTop-phH*0.08, phZ0-0.15, phW*0.59, phTop-phH*0.02, phZ1+0.21)

		// Deck perimeter handrails around Tier 1 and Tier 2 catwalks.
		mtgbtAddRailingRect(metal, -t1W*0.53, t1W*0.53, t1Z0-0.08, t1Z1+0.10, t1Top+0.08, math.Min(0.85, hullH*0.48))
		mtgbtAddRailingRect(metal, -t2W*0.54, t2W*0.54, t2Z0-0.06, t2Z1+0.08, t2Top+0.08, math.Min(0.85, hullH*0.48))

		// Port (red) and starboard (green) navigation lamps on pilothouse wings.
		wingY := phTop - phH*0.20
		wingZ := (phZ0 + phZ1) * 0.5
		mtgbtAddNavLamp(metal, lightRed, mtgbtVec3{phW*0.56 + 0.08, wingY, wingZ}, 0.09)
		mtgbtAddNavLamp(metal, lightGreen, mtgbtVec3{-(phW*0.56 + 0.08), wingY, wingZ}, 0.09)

		// Twin forward bridge searchlights aimed toward barges.
		for _, side := range []float64{-1, 1} {
			mtgbtAddSearchlight(metal, brass, lightWhite, mtgbtVec3{side * phW * 0.32, phTop + 0.06, phZ1 + 0.04}, 0.14)
		}

		// Life-rings on Tier 1 sides.
		lrR := math.Min(0.32, hullH*0.18)
		for _, side := range []float64{-1, 1} {
			lifering.addTorus(mtgbtVec3{side * (t1W*0.5 + lrR*0.28), baseDeckY + t1H*0.55, t1Z0 + (t1Z1-t1Z0)*0.12}, mtgbtVec3{side, 0, 0}, lrR, lrR*0.24, 14, 8)
		}

		return phTop + 0.06, (phZ0 + phZ1) * 0.5, t2Top + 0.08, t2Z0
	}

	// Harbor & Steam tugboat deckhouse + wheelhouse.
	dhW := W * 0.58
	dhZ0, dhZ1 := -L*0.22, L*0.26
	dhH := (totalH - hullH) * 0.28
	if style == "steam" {
		dhW = W * 0.54
		dhZ0, dhZ1 = -L*0.25, L*0.24
		dhH = (totalH - hullH) * 0.24
	}
	dhTop := baseDeckY + dhH

	// Main deckhouse body.
	cabin.addBox(-dhW*0.5, baseDeckY, dhZ0, dhW*0.5, dhTop, dhZ1)
	// Rounded forward deckhouse front bulge.
	cabin.addCylinder(
		mtgbtVec3{0, baseDeckY, dhZ1},
		mtgbtVec3{0, dhTop, dhZ1},
		dhW*0.48, dhW*0.48, 14, true, true,
	)
	// Base coaming / trim band around deckhouse.
	trim.addBox(-dhW*0.52, baseDeckY, dhZ0-0.03, dhW*0.52, baseDeckY+dhH*0.16, dhZ1+0.04)
	// Deckhouse roof overhang.
	cabin.addBox(-dhW*0.55, dhTop, dhZ0-0.12, dhW*0.55, dhTop+0.08, dhZ1+dhW*0.46)
	trim.addBox(-dhW*0.56, dhTop+0.05, dhZ0-0.13, dhW*0.56, dhTop+0.10, dhZ1+dhW*0.47)

	// Brass-rimmed circular portholes along port & starboard deckhouse sides.
	portholeR := math.Min(dhH*0.18, L*0.022)
	for k := 0; k < 3; k++ {
		pz := dhZ0 + (dhZ1-dhZ0)*(0.22+0.28*float64(k))
		py := baseDeckY + dhH*0.56
		for _, side := range []float64{-1, 1} {
			px := side * (dhW*0.5 + 0.015)
			brass.addTorus(mtgbtVec3{px, py, pz}, mtgbtVec3{side, 0, 0}, portholeR, portholeR*0.22, 12, 6)
			glass.addCylinder(
				mtgbtVec3{side * (dhW*0.5 - 0.01), py, pz},
				mtgbtVec3{side * (dhW*0.5 + 0.025), py, pz},
				portholeR*0.86, portholeR*0.86, 12, true, true,
			)
		}
	}

	// Watertight cabin doors on port & starboard aft deckhouse.
	doorW := L * 0.055
	doorH := dhH * 0.78
	doorZ := dhZ0 + (dhZ1-dhZ0)*0.08
	for _, side := range []float64{-1, 1} {
		x0 := side * (dhW*0.5 - 0.01)
		x1 := side * (dhW*0.5 + 0.04)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		trim.addBox(x0, baseDeckY+dhH*0.08, doorZ-doorW*0.5, x1, baseDeckY+dhH*0.08+doorH, doorZ+doorW*0.5)
	}

	// Elevated 360-degree Wheelhouse on forward half of deckhouse.
	whW := dhW * 0.80
	whZ0, whZ1 := dhZ0+(dhZ1-dhZ0)*0.44, dhZ1+dhW*0.22
	whBase := dhTop + 0.08
	whH := (totalH - hullH) * 0.28
	if style == "steam" {
		whH = (totalH - hullH) * 0.25
	}
	whTop := whBase + whH
	skirtTop := whBase + whH*0.44

	// Lower wheelhouse walls (teak-trimmed for steam, painted cabin for harbor).
	if style == "steam" {
		trim.addBox(-whW*0.5, whBase, whZ0, whW*0.5, skirtTop, whZ1)
	} else {
		cabin.addBox(-whW*0.5, whBase, whZ0, whW*0.5, skirtTop, whZ1)
		trim.addBox(-whW*0.515, whBase+whH*0.34, whZ0-0.02, whW*0.515, skirtTop, whZ1+0.02)
	}

	// 360-degree panoramic wheelhouse windows.
	glass.addFrustumBox(
		skirtTop, whTop-whH*0.08,
		-whW*0.48, whW*0.48, whZ0+0.02, whZ1-0.02,
		-whW*0.51, whW*0.51, whZ0-0.02, whZ1+0.04,
	)

	// Window mullions (vertical pillars around bridge glass).
	mullionMat := metal
	if style == "steam" {
		mullionMat = trim
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{whZ0, (whZ0 + whZ1) * 0.5, whZ1} {
			mullionMat.addCylinder(
				mtgbtVec3{sx * whW * 0.49, skirtTop, sz},
				mtgbtVec3{sx * whW * 0.51, whTop - whH*0.08, sz},
				0.04, 0.04, 6, true, true,
			)
		}
	}
	// Forward center window divider.
	mullionMat.addCylinder(
		mtgbtVec3{0, skirtTop, whZ1 - 0.01},
		mtgbtVec3{0, whTop - whH*0.08, whZ1 + 0.04},
		0.038, 0.038, 6, true, true,
	)

	// Wheelhouse roof & overhanging visor brow.
	if style == "steam" {
		// Cambered vintage roof with teak coaming.
		cabin.addBox(-whW*0.57, whTop-whH*0.08, whZ0-0.14, whW*0.57, whTop+0.04, whZ1+0.20)
		trim.addBox(-whW*0.58, whTop-whH*0.08, whZ0-0.15, whW*0.58, whTop-whH*0.02, whZ1+0.21)
		// Slightly raised center skylight hatch on steam wheelhouse roof.
		trim.addBox(-whW*0.26, whTop+0.04, whZ0+0.12, whW*0.26, whTop+0.16, whZ1-0.12)
	} else {
		cabin.addBox(-whW*0.58, whTop-whH*0.08, whZ0-0.14, whW*0.58, whTop+0.06, whZ1+0.24)
		trim.addBox(-whW*0.59, whTop-whH*0.08, whZ0-0.15, whW*0.59, whTop-whH*0.02, whZ1+0.25)
	}

	// Wheelhouse roof handrail.
	mtgbtAddRailingRect(metal, -whW*0.52, whW*0.52, whZ0-0.06, whZ1+0.08, whTop+0.05, math.Min(0.65, hullH*0.36))

	// Bridge wing port (red) and starboard (green) navigation lamps.
	wingY := whTop - whH*0.22
	wingZ := (whZ0 + whZ1) * 0.5
	lampMat := metal
	if style == "steam" {
		lampMat = brass
	}
	mtgbtAddNavLamp(lampMat, lightRed, mtgbtVec3{whW*0.56 + 0.07, wingY, wingZ}, 0.09)
	mtgbtAddNavLamp(lampMat, lightGreen, mtgbtVec3{-(whW*0.56 + 0.07), wingY, wingZ}, 0.09)

	// Bridge roof searchlight (brass for steam, gunmetal for harbor).
	searchMat := metal
	if style == "steam" {
		searchMat = brass
	}
	mtgbtAddSearchlight(searchMat, brass, lightWhite, mtgbtVec3{0, whTop + 0.05, whZ1 + 0.06}, 0.15)

	// High-visibility orange life-rings mounted on both deckhouse sides.
	lrR := math.Min(0.32, hullH*0.18)
	for _, side := range []float64{-1, 1} {
		lifering.addTorus(
			mtgbtVec3{side * (dhW*0.5 + lrR*0.28), baseDeckY + dhH*0.58, dhZ0 + (dhZ1-dhZ0)*0.48},
			mtgbtVec3{side, 0, 0}, lrR, lrR*0.24, 14, 8,
		)
	}

	return whTop + 0.06, (whZ0 + whZ1) * 0.5, dhTop + 0.08, dhZ0
}

// mtgbtAddRailingRect adds a tubular safety railing perimeter around [x0,x1] x [z0,z1] at deckY with height h.
func mtgbtAddRailingRect(metal *mtgbtSubmesh, x0, x1, z0, z1, deckY, h float64) {
	if h < 0.15 {
		return
	}
	r := 0.022
	topY := deckY + h
	midY := deckY + h*0.52
	corners := [4]mtgbtVec3{
		{x0, deckY, z0},
		{x1, deckY, z0},
		{x1, deckY, z1},
		{x0, deckY, z1},
	}
	for i := 0; i < 4; i++ {
		c := corners[i]
		n := corners[(i+1)%4]
		// Corner stanchion.
		metal.addCylinder(c, mtgbtVec3{c.x, topY, c.z}, r, r, 6, true, true)
		// Top & mid rails along edge.
		metal.addCylinder(mtgbtVec3{c.x, topY, c.z}, mtgbtVec3{n.x, topY, n.z}, r, r, 6, true, true)
		metal.addCylinder(mtgbtVec3{c.x, midY, c.z}, mtgbtVec3{n.x, midY, n.z}, r*0.8, r*0.8, 6, true, true)
		// Intermediate stanchion at midpoint.
		mid := mtgbtVec3{(c.x + n.x) * 0.5, deckY, (c.z + n.z) * 0.5}
		metal.addCylinder(mid, mtgbtVec3{mid.x, topY, mid.z}, r*0.85, r*0.85, 6, true, true)
	}
}

func mtgbtAddNavLamp(housing, lens *mtgbtSubmesh, pos mtgbtVec3, r float64) {
	// Hooded marine navigation lamp box + glowing lens globe.
	housing.addBox(pos.x-r*0.9, pos.y-r*0.9, pos.z-r*1.1, pos.x+r*0.9, pos.y+r*0.9, pos.z+r*0.4)
	lens.addSphere(mtgbtVec3{pos.x, pos.y, pos.z + r*0.45}, r*0.62, r*0.68, r*0.62, 8, 10)
}

func mtgbtAddSearchlight(body, brass, lens *mtgbtSubmesh, base mtgbtVec3, r float64) {
	// Pedestal post + U-yoke + cylindrical lamp drum aimed forward (+Z).
	pedH := r * 1.6
	body.addCylinder(base, mtgbtVec3{base.x, base.y + pedH, base.z}, r*0.26, r*0.22, 8, true, true)
	cy := base.y + pedH + r*0.9
	body.addCylinder(
		mtgbtVec3{base.x, cy, base.z - r*1.1},
		mtgbtVec3{base.x, cy, base.z + r*0.9},
		r*0.88, r*1.05, 14, true, false,
	)
	brass.addTorus(mtgbtVec3{base.x, cy, base.z + r*0.9}, mtgbtVec3{0, 0, 1}, r*1.02, r*0.12, 14, 6)
	lens.addCylinder(
		mtgbtVec3{base.x, cy, base.z + r*0.80},
		mtgbtVec3{base.x, cy, base.z + r*0.94},
		r*0.92, r*0.92, 14, false, true,
	)
}

// mtgbtAddFunnelsAndVents builds the exhaust smokestack(s), steam whistle, ventilator cowls, and lifeboat davit.
func mtgbtAddFunnelsAndVents(
	funnel, trim, brass, metal, cabin *mtgbtSubmesh,
	style string,
	W, L, hullH, totalH, dhTopY, dhAftZ float64,
) {
	switch style {
	case "steam":
		// Tall slender 1920s brass-banded smokestack.
		stackZ := dhAftZ + L*0.11
		stackR := math.Min(W*0.11, L*0.042)
		stackTopY := math.Max(dhTopY+hullH*1.15, totalH*0.96)
		rake := -L * 0.018
		p0 := mtgbtVec3{0, dhTopY, stackZ}
		p1 := mtgbtVec3{0, stackTopY, stackZ + rake}
		funnel.addCylinder(p0, p1, stackR*1.06, stackR*0.94, 18, true, true)
		// Base collar skirt.
		metal.addCylinder(p0, mtgbtVec3{0, dhTopY + stackR*0.9, stackZ}, stackR*1.32, stackR*1.12, 16, true, true)
		// Twin polished brass decorative bands & crown lip.
		for _, frac := range []float64{0.36, 0.78} {
			bp := mtgbtAdd(p0, mtgbtScale(mtgbtSub(p1, p0), frac))
			bp2 := mtgbtAdd(p0, mtgbtScale(mtgbtSub(p1, p0), frac+0.06))
			brass.addCylinder(bp, bp2, stackR*1.04, stackR*1.04, 18, true, true)
		}
		brass.addTorus(p1, mtgbtSub(p1, p0), stackR*0.96, stackR*0.12, 18, 8)
		// Brass steam whistle pipe along forward side of funnel.
		wBase := mtgbtVec3{0, dhTopY + 0.1, stackZ + stackR*1.18}
		wTop := mtgbtVec3{0, dhTopY + (stackTopY-dhTopY)*0.68, stackZ + rake*0.68 + stackR*1.12}
		brass.addCylinder(wBase, wTop, stackR*0.13, stackR*0.13, 8, true, true)
		brass.addCylinder(wTop, mtgbtVec3{0, wTop.y + stackR*0.75, wTop.z}, stackR*0.24, stackR*0.20, 10, true, true)

		// Guy-wire stay rods from upper stack to deckhouse corners.
		guyP := mtgbtAdd(p0, mtgbtScale(mtgbtSub(p1, p0), 0.74))
		for _, sx := range []float64{-1, 1} {
			for _, dz := range []float64{-L * 0.08, L * 0.08} {
				metal.addCylinder(guyP, mtgbtVec3{sx * W * 0.24, dhTopY, stackZ + dz}, 0.015, 0.015, 6, true, true)
			}
		}

		// Twin Dorade deck ventilator cowls flanking the funnel.
		for _, side := range []float64{-1, 1} {
			vx := side * W * 0.19
			vz := stackZ - L*0.02
			vH := (stackTopY - dhTopY) * 0.28
			vR := stackR * 0.34
			cabin.addCylinder(mtgbtVec3{vx, dhTopY, vz}, mtgbtVec3{vx, dhTopY + vH, vz}, vR, vR*0.92, 10, true, true)
			cabin.addSphere(mtgbtVec3{vx, dhTopY + vH, vz}, vR*1.05, vR*1.05, vR*1.05, 8, 10)
			// Forward-facing flared scoop mouth with brass rim.
			cabin.addCylinder(
				mtgbtVec3{vx, dhTopY + vH, vz},
				mtgbtVec3{vx, dhTopY + vH + vR*0.15, vz + vR*1.65},
				vR*0.85, vR*1.55, 12, false, true,
			)
			brass.addTorus(mtgbtVec3{vx, dhTopY + vH + vR*0.15, vz + vR*1.65}, mtgbtVec3{0, 0.1, 1}, vR*1.55, vR*0.18, 12, 6)
		}

		// Aft lifeboat davit & compact wooden tender on deckhouse aft roof.
		davZ := dhAftZ + L*0.04
		davX := W * 0.21
		davH := (stackTopY - dhTopY) * 0.34
		davPts := []mtgbtVec3{
			{davX, dhTopY, davZ},
			{davX, dhTopY + davH*0.72, davZ},
			{davX + W*0.06, dhTopY + davH*0.96, davZ},
			{davX + W*0.12, dhTopY + davH*0.88, davZ},
		}
		metal.addSweptTube(davPts, []float64{0.055, 0.05, 0.045, 0.04}, 8, true, true)
		// Small tender hull cradled on deckhouse roof.
		tenderZ := dhAftZ + L*0.04
		cabin.addFrustumBox(
			dhTopY+0.04, dhTopY+0.36,
			-W*0.16, W*0.16, tenderZ-L*0.035, tenderZ+L*0.035,
			-W*0.21, W*0.21, tenderZ-L*0.048, tenderZ+L*0.048,
		)
		trim.addBox(-W*0.22, dhTopY+0.34, tenderZ-L*0.05, W*0.22, dhTopY+0.39, tenderZ+L*0.05)

	case "pushboat":
		// Twin parallel exhaust stacks aft of the upper cabin.
		stackZ := dhAftZ + L*0.05
		stackR := math.Min(W*0.075, L*0.032)
		stackTopY := math.Max(dhTopY+hullH*0.82, totalH*0.90)
		for _, side := range []float64{-1, 1} {
			sx := side * W * 0.22
			p0 := mtgbtVec3{sx, dhTopY, stackZ}
			p1 := mtgbtVec3{sx, stackTopY, stackZ - L*0.01}
			funnel.addCylinder(p0, p1, stackR*1.12, stackR*0.92, 14, true, true)
			// Safety yellow trim band.
			b0 := mtgbtAdd(p0, mtgbtScale(mtgbtSub(p1, p0), 0.62))
			b1 := mtgbtAdd(p0, mtgbtScale(mtgbtSub(p1, p0), 0.78))
			trim.addCylinder(b0, b1, stackR*1.02, stackR*0.98, 14, true, true)
			// Inner exhaust pipe rising above stack top.
			metal.addCylinder(p1, mtgbtVec3{sx, stackTopY + stackR*1.1, p1.z - L*0.005}, stackR*0.42, stackR*0.38, 10, true, true)
		}

	default: // "harbor"
		// Bold stout striped diesel tugboat funnel stack aft of wheelhouse.
		stackZ := dhAftZ + L*0.10
		stackR := math.Min(W*0.14, L*0.055)
		stackTopY := math.Max(dhTopY+hullH*0.95, totalH*0.86)
		rake := -L * 0.025
		p0 := mtgbtVec3{0, dhTopY, stackZ}
		pMid := mtgbtVec3{0, dhTopY + (stackTopY-dhTopY)*0.68, stackZ + rake*0.68}
		pTop := mtgbtVec3{0, stackTopY, stackZ + rake}
		// Lower crimson/red funnel body + white/cream accent stripe + black soot cap.
		trim.addCylinder(p0, pMid, stackR*1.10, stackR*0.96, 18, true, true)
		b0 := mtgbtAdd(p0, mtgbtScale(mtgbtSub(pTop, p0), 0.56))
		b1 := mtgbtAdd(p0, mtgbtScale(mtgbtSub(pTop, p0), 0.68))
		cabin.addCylinder(b0, b1, stackR*1.03, stackR*1.00, 18, true, true)
		funnel.addCylinder(pMid, pTop, stackR*0.98, stackR*0.90, 18, true, true)
		// Twin inner diesel exhaust pipes projecting from top of funnel.
		for _, sx := range []float64{-1, 1} {
			metal.addCylinder(
				mtgbtVec3{sx * stackR * 0.36, stackTopY - 0.05, pTop.z},
				mtgbtVec3{sx * stackR * 0.36, stackTopY + stackR*0.52, pTop.z - L*0.006},
				stackR*0.24, stackR*0.22, 10, true, true,
			)
		}
	}
}

// mtgbtAddMastAndLights builds the towing mast, radar scanner, yardarm, and vertical white towing masthead lights.
func mtgbtAddMastAndLights(
	metal, brass, lightWhite *mtgbtSubmesh,
	style string,
	W, L, totalH, whTopY, whCenterZ float64,
) {
	mastZ := whCenterZ - L*0.02
	if style == "steam" {
		mastZ = whCenterZ + L*0.03
	}
	mastTopY := totalH
	if mastTopY < whTopY+1.1 {
		mastTopY = whTopY + 1.1
	}
	mastR := math.Max(0.045, W*0.014)
	mastMat := metal
	if style == "steam" {
		mastMat = brass
	}

	// Main vertical mast pole.
	mastMat.addCylinder(
		mtgbtVec3{0, whTopY, mastZ},
		mtgbtVec3{0, mastTopY, mastZ - L*0.015},
		mastR*1.25, mastR*0.65, 10, true, true,
	)

	// Angled aft tripod stay legs supporting mast.
	for _, side := range []float64{-1, 1} {
		metal.addCylinder(
			mtgbtVec3{side * W * 0.14, whTopY, mastZ - L*0.06},
			mtgbtVec3{0, whTopY + (mastTopY-whTopY)*0.55, mastZ - L*0.008},
			mastR*0.55, mastR*0.45, 6, true, true,
		)
	}

	// Cross-tree yardarm.
	yardY := whTopY + (mastTopY-whTopY)*0.68
	yardW := W * 0.28
	metal.addCylinder(
		mtgbtVec3{-yardW, yardY, mastZ - L*0.01},
		mtgbtVec3{yardW, yardY, mastZ - L*0.01},
		mastR*0.55, mastR*0.55, 8, true, true,
	)

	// Rotating marine radar scanner bar (harbor & pushboat).
	if style != "steam" {
		radY := whTopY + (mastTopY-whTopY)*0.42
		radZ := mastZ + mastR*2.2
		metal.addBox(-mastR*1.5, radY-0.06, mastZ, mastR*1.5, radY+0.06, radZ+0.08)
		// Scanner pedestal & wide spinning array bar.
		metal.addCylinder(mtgbtVec3{0, radY + 0.06, radZ}, mtgbtVec3{0, radY + 0.22, radZ}, 0.08, 0.07, 8, true, true)
		barW := W * 0.22
		metal.addBox(-barW, radY+0.20, radZ-0.06, barW, radY+0.30, radZ+0.06)
	}

	// Three vertical white towing masthead lights (standard COLREGs tug-with-tow signal).
	lightR := math.Max(0.065, W*0.018)
	for k := 0; k < 3; k++ {
		frac := 0.54 + 0.19*float64(k)
		ly := whTopY + (mastTopY-whTopY)*frac
		lz := mastZ + mastR*1.8
		metal.addBox(-lightR*0.5, ly-lightR*0.3, mastZ, lightR*0.5, ly+lightR*0.3, lz)
		lightWhite.addSphere(mtgbtVec3{0, ly, lz + lightR*0.4}, lightR, lightR*1.15, lightR, 8, 10)
	}
}

// mtgbtAddDeckGear adds the stern towing H-bitt, hawser winch drum, towing arch, bow bollards, and coiled hemp towline.
func mtgbtAddDeckGear(
	metal, rope, brass *mtgbtSubmesh,
	stations []mtgbtHullStation,
	style string,
	W, L, hullH float64,
	rng *mtgbtRNG,
) {
	// 1. Aft Towing Winch / Hawser Drum & H-Bitt Bollard (harbor & steam).
	if style != "pushboat" {
		winchZ := -L * 0.30
		stW := mtgbtSampleStation(stations, winchZ)
		deckY := stW.deckY
		drumW := W * 0.26
		drumR := math.Min(hullH*0.22, W*0.095)

		// Winch side stanchion cheeks & base bedplate.
		metal.addBox(-drumW*0.64, deckY, winchZ-drumR*1.3, drumW*0.64, deckY+0.09, winchZ+drumR*1.3)
		for _, side := range []float64{-1, 1} {
			xc := side * drumW * 0.56
			metal.addBox(xc-0.07, deckY+0.08, winchZ-drumR*1.15, xc+0.07, deckY+drumR*2.25, winchZ+drumR*1.15)
		}
		// Steel drum flanges + thick wound hemp hawser on drum.
		drumY := deckY + drumR*1.22
		metal.addCylinder(mtgbtVec3{-drumW * 0.50, drumY, winchZ}, mtgbtVec3{-drumW * 0.44, drumY, winchZ}, drumR*1.05, drumR*1.05, 14, true, true)
		metal.addCylinder(mtgbtVec3{drumW * 0.44, drumY, winchZ}, mtgbtVec3{drumW * 0.50, drumY, winchZ}, drumR*1.05, drumR*1.05, 14, true, true)
		rope.addCylinder(mtgbtVec3{-drumW * 0.44, drumY, winchZ}, mtgbtVec3{drumW * 0.44, drumY, winchZ}, drumR*0.86, drumR*0.86, 16, true, true)
		// Ribbed hawser coil wraps around drum.
		for k := 0; k < 5; k++ {
			wx := -drumW*0.36 + float64(k)*(drumW*0.72)/4.0
			rope.addTorus(mtgbtVec3{wx, drumY, winchZ}, mtgbtVec3{1, 0, 0}, drumR*0.82, drumR*0.13, 14, 6)
		}

		// Heavy stern H-bitt towing bollard right aft of the winch.
		bittZ := -L * 0.39
		stB := mtgbtSampleStation(stations, bittZ)
		bY := stB.deckY
		bH := hullH * 0.46
		bR := math.Max(0.08, W*0.026)
		bSpan := W * 0.14
		for _, side := range []float64{-1, 1} {
			metal.addCylinder(mtgbtVec3{side * bSpan, bY, bittZ}, mtgbtVec3{side * bSpan, bY + bH, bittZ}, bR, bR*0.95, 10, true, true)
			metal.addCylinder(mtgbtVec3{side * bSpan, bY + bH, bittZ}, mtgbtVec3{side * bSpan, bY + bH + 0.06, bittZ}, bR*1.28, bR*1.22, 10, true, true)
		}
		// Horizontal H-bitt cross-bar.
		metal.addCylinder(
			mtgbtVec3{-bSpan * 1.45, bY + bH*0.62, bittZ},
			mtgbtVec3{bSpan * 1.45, bY + bH*0.62, bittZ},
			bR*0.82, bR*0.82, 10, true, true,
		)

		// Arched steel towing rail (gob-rope arch) over the stern deck.
		archZ := -L * 0.43
		stA := mtgbtSampleStation(stations, archZ)
		archHalfW := stA.halfBeam * 0.78
		archPts := make([]mtgbtVec3, 9)
		archRads := make([]float64, 9)
		for i := 0; i < 9; i++ {
			u := float64(i)/8.0*2.0 - 1.0 // -1..1
			archPts[i] = mtgbtVec3{u * archHalfW, stA.deckY + hullH*0.24 + (1.0-u*u)*hullH*0.26, archZ}
			archRads[i] = math.Max(0.045, W*0.014)
		}
		metal.addSweptTube(archPts, archRads, 8, true, true)
		// Arch support stanchions down to stern deck.
		for _, u := range []float64{-1.0, -0.5, 0.5, 1.0} {
			topY := stA.deckY + hullH*0.24 + (1.0-u*u)*hullH*0.26
			metal.addCylinder(
				mtgbtVec3{u * archHalfW, stA.deckY, archZ},
				mtgbtVec3{u * archHalfW, topY, archZ},
				math.Max(0.038, W*0.011), math.Max(0.038, W*0.011), 8, true, true,
			)
		}

		// Coiled hemp towline resting on aft deck.
		coilX := rng.rangeF(W*0.18, W*0.24)
		coilZ := -L*0.35 + rng.rangeF(-L*0.015, L*0.015)
		stC := mtgbtSampleStation(stations, coilZ)
		coilR := math.Min(W*0.095, L*0.04)
		ropeThick := coilR * 0.22
		for layer := 0; layer < 3; layer++ {
			ly := stC.deckY + ropeThick + float64(layer)*ropeThick*1.55
			lr := coilR * (1.0 - float64(layer)*0.16)
			rope.addTorus(mtgbtVec3{coilX, ly, coilZ}, mtgbtVec3{0, 1, 0}, lr, ropeThick, 14, 7)
		}
	} else {
		// Pushboat: twin forward barge-coupling capstan winches behind the push-knees.
		winchZ := L * 0.36
		stW := mtgbtSampleStation(stations, winchZ)
		for _, side := range []float64{-1, 1} {
			wx := side * W * 0.27
			capR := math.Min(W*0.075, hullH*0.20)
			capH := hullH * 0.34
			metal.addCylinder(mtgbtVec3{wx, stW.deckY, winchZ}, mtgbtVec3{wx, stW.deckY + capH, winchZ}, capR*1.15, capR*0.85, 12, true, true)
			metal.addCylinder(mtgbtVec3{wx, stW.deckY + capH, winchZ}, mtgbtVec3{wx, stW.deckY + capH + 0.08, winchZ}, capR*1.12, capR*1.12, 12, true, true)
			rope.addTorus(mtgbtVec3{wx, stW.deckY + capH*0.48, winchZ}, mtgbtVec3{0, 1, 0}, capR*0.92, capR*0.18, 12, 6)
		}
		// Coiled mooring hawser on pushboat bow deck.
		coilX := rng.rangeF(-W*0.08, W*0.08)
		coilZ := L * 0.32
		coilR := math.Min(W*0.085, L*0.035)
		ropeThick := coilR * 0.22
		for layer := 0; layer < 2; layer++ {
			rope.addTorus(mtgbtVec3{coilX, stW.deckY + ropeThick + float64(layer)*ropeThick*1.5, coilZ}, mtgbtVec3{0, 1, 0}, coilR*(1-0.18*float64(layer)), ropeThick, 12, 6)
		}
	}

	// 2. Forward bow anchor windlass / Samson post & side mooring bollards (all styles).
	bowPostZ := L * 0.39
	if style == "pushboat" {
		bowPostZ = -L * 0.42
	}
	stP := mtgbtSampleStation(stations, bowPostZ)
	pR := math.Max(0.075, W*0.025)
	pH := hullH * 0.36
	metal.addCylinder(mtgbtVec3{0, stP.deckY, bowPostZ}, mtgbtVec3{0, stP.deckY + pH, bowPostZ}, pR, pR, 10, true, true)
	metal.addCylinder(mtgbtVec3{-pR * 2.2, stP.deckY + pH*0.68, bowPostZ}, mtgbtVec3{pR * 2.2, stP.deckY + pH*0.68, bowPostZ}, pR*0.62, pR*0.62, 8, true, true)
	brass.addSphere(mtgbtVec3{0, stP.deckY + pH + pR*0.35, bowPostZ}, pR*0.75, pR*0.55, pR*0.75, 6, 8)

	// Port & starboard twin mooring bollards along fore and aft gunwales.
	for _, zFrac := range []float64{-0.38, 0.32} {
		bz := L * zFrac
		st := mtgbtSampleStation(stations, bz)
		for _, side := range []float64{-1, 1} {
			bx := side * (st.halfBeam * 0.78)
			br := math.Max(0.055, W*0.018)
			bh := hullH * 0.24
			metal.addBox(bx-br*1.4, st.deckY, bz-br*2.6, bx+br*1.4, st.deckY+0.05, bz+br*2.6)
			metal.addCylinder(mtgbtVec3{bx, st.deckY + 0.05, bz - br*1.2}, mtgbtVec3{bx, st.deckY + bh, bz - br*1.2}, br*0.72, br*0.72, 8, true, true)
			metal.addCylinder(mtgbtVec3{bx, st.deckY + 0.05, bz + br*1.2}, mtgbtVec3{bx, st.deckY + bh, bz + br*1.2}, br*0.72, br*0.72, 8, true, true)
		}
	}
}

func mtgbtBuildMaterials(style string, lit bool) map[string]scenemodel.Material {
	var hullUpperCol, hullLowerCol, deckCol, cabinCol, trimCol, funnelCol [3]float64
	var deckMetal, deckRough float32

	switch style {
	case "steam":
		hullUpperCol = mtgbtSRGB(0.11, 0.14, 0.19) // Classic dark navy-black riveted iron
		hullLowerCol = mtgbtSRGB(0.56, 0.14, 0.11) // Oxide red anti-fouling boot
		deckCol = mtgbtSRGB(0.48, 0.33, 0.20)      // Weathered teak planking
		deckMetal, deckRough = 0.0, 0.76
		cabinCol = mtgbtSRGB(0.93, 0.90, 0.82)  // Warm cream deckhouse
		trimCol = mtgbtSRGB(0.43, 0.24, 0.11)   // Oiled teak wheelhouse trim
		funnelCol = mtgbtSRGB(0.12, 0.13, 0.15) // Tall matte soot-black smokestack
	case "pushboat":
		hullUpperCol = mtgbtSRGB(0.50, 0.13, 0.11) // Industrial crimson-oxide steel hull
		hullLowerCol = mtgbtSRGB(0.18, 0.15, 0.15) // Heavy dark barge-hull bottom
		deckCol = mtgbtSRGB(0.24, 0.28, 0.27)      // Non-skid industrial grey-green deck
		deckMetal, deckRough = 0.15, 0.70
		cabinCol = mtgbtSRGB(0.89, 0.91, 0.93)  // Crisp white riverboat superstructure
		trimCol = mtgbtSRGB(0.85, 0.61, 0.12)   // Safety yellow-amber trim
		funnelCol = mtgbtSRGB(0.18, 0.21, 0.25) // Dark gunmetal twin exhaust stacks
	default: // "harbor"
		hullUpperCol = mtgbtSRGB(0.12, 0.14, 0.17) // Heavy maritime charcoal-black steel
		hullLowerCol = mtgbtSRGB(0.58, 0.13, 0.10) // Red anti-fouling lower boot
		deckCol = mtgbtSRGB(0.22, 0.28, 0.25)      // Non-skid maritime slate-green steel deck
		deckMetal, deckRough = 0.12, 0.72
		cabinCol = mtgbtSRGB(0.92, 0.90, 0.85)  // Off-white cream deckhouse & wheelhouse
		trimCol = mtgbtSRGB(0.72, 0.15, 0.12)   // Bold harbor crimson accent & funnel band
		funnelCol = mtgbtSRGB(0.11, 0.12, 0.15) // Soot-black funnel crown
	}

	rubberCol := mtgbtSRGB(0.09, 0.095, 0.10)
	metalCol := mtgbtSRGB(0.20, 0.23, 0.27)
	brassCol := mtgbtSRGB(0.80, 0.61, 0.23)
	ropeCol := mtgbtSRGB(0.66, 0.54, 0.35)
	liferingCol := mtgbtSRGB(0.92, 0.30, 0.09)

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

	glassBase := mtgbtSRGB(0.09, 0.14, 0.20)
	var glassEmissive math3d.Vec3
	if lit {
		glassBase = mtgbtSRGB(0.22, 0.24, 0.22)
		warm := mtgbtSRGB(1.0, 0.76, 0.38)
		glassEmissive = math3d.Vec3{X: float32(warm[0]) * 0.75, Y: float32(warm[1]) * 0.75, Z: float32(warm[2]) * 0.75}
	}

	redCol := mtgbtSRGB(0.95, 0.14, 0.10)
	greenCol := mtgbtSRGB(0.12, 0.92, 0.30)
	whiteCol := mtgbtSRGB(1.00, 0.95, 0.80)

	lampMat := func(name string, col [3]float64, scale float32) scenemodel.Material {
		m := scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(col[0]), Y: float32(col[1]), Z: float32(col[2]), W: 1.0},
			Metallic:  0.05,
			Roughness: 0.14,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		}
		if lit {
			m.Emissive = math3d.Vec3{X: float32(col[0]) * scale, Y: float32(col[1]) * scale, Z: float32(col[2]) * scale}
		} else {
			m.BaseColor = math3d.Vec4{X: float32(col[0]) * 0.32, Y: float32(col[1]) * 0.32, Z: float32(col[2]) * 0.32, W: 1.0}
			m.Roughness = 0.25
		}
		return m
	}

	return map[string]scenemodel.Material{
		"tug_hull_upper": opaque("tug_hull_upper", hullUpperCol, 0.36, 0.48),
		"tug_hull_lower": opaque("tug_hull_lower", hullLowerCol, 0.15, 0.56),
		"tug_deck":       opaque("tug_deck", deckCol, deckMetal, deckRough),
		"tug_cabin":      opaque("tug_cabin", cabinCol, 0.08, 0.42),
		"tug_trim":       opaque("tug_trim", trimCol, 0.14, 0.46),
		"tug_glass": {
			Name:      "tug_glass",
			BaseColor: math3d.Vec4{X: float32(glassBase[0]), Y: float32(glassBase[1]), Z: float32(glassBase[2]), W: 1.0},
			Emissive:  glassEmissive,
			Metallic:  0.12,
			Roughness: 0.12,
			IOR:       1.52,
			AlphaMode: render3d.AlphaOpaque,
		},
		"tug_rubber":      opaque("tug_rubber", rubberCol, 0.02, 0.86),
		"tug_metal":       opaque("tug_metal", metalCol, 0.84, 0.38),
		"tug_brass":       opaque("tug_brass", brassCol, 0.90, 0.26),
		"tug_rope":        opaque("tug_rope", ropeCol, 0.0, 0.88),
		"tug_lifering":    opaque("tug_lifering", liferingCol, 0.02, 0.45),
		"tug_funnel":      opaque("tug_funnel", funnelCol, 0.28, 0.54),
		"tug_light_red":   lampMat("tug_light_red", redCol, 2.8),
		"tug_light_green": lampMat("tug_light_green", greenCol, 2.8),
		"tug_light_white": lampMat("tug_light_white", whiteCol, 3.2),
	}
}

func mtgbtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mtgbtBuild(opts mtgbtOptions) (*scenemodel.Built, mtgbtReport, error) {
	rng := mtgbtNewRNG(opts.Seed)

	hullUpper := &mtgbtSubmesh{}
	hullLower := &mtgbtSubmesh{}
	deck := &mtgbtSubmesh{}
	cabin := &mtgbtSubmesh{}
	trim := &mtgbtSubmesh{}
	glass := &mtgbtSubmesh{}
	rubber := &mtgbtSubmesh{}
	metal := &mtgbtSubmesh{}
	brass := &mtgbtSubmesh{}
	rope := &mtgbtSubmesh{}
	lifering := &mtgbtSubmesh{}
	funnel := &mtgbtSubmesh{}
	lightRed := &mtgbtSubmesh{}
	lightGreen := &mtgbtSubmesh{}
	lightWhite := &mtgbtSubmesh{}

	W := opts.Width
	L := opts.Depth
	H := opts.Height

	// Hull freeboard height is ~30% of overall height (26% for tall-pilothouse pushboat).
	hullH := H * 0.30
	if opts.Style == "pushboat" {
		hullH = H * 0.25
	}

	stations := mtgbtHullStations(opts.Style, W, L, hullH, 24)

	// 1. Hull, deck, bulwarks, keel, rudder, and bronze propeller.
	mtgbtAddHull(hullLower, hullUpper, deck, trim, metal, brass, stations, opts.Style, W, L, hullH, rng)

	// 2. Pushboat twin vertical steel push-knees at bow.
	if opts.Style == "pushboat" {
		mtgbtAddPushKnees(metal, rubber, trim, stations, W, L, hullH)
	}

	// 3. Optional bow rubber pudding bumper & hanging side rubber tire fenders.
	if opts.Fenders {
		mtgbtAddFenders(rubber, rope, stations, opts.Style, W, L, hullH, rng)
	}

	// 4. Superstructure: deckhouse, 360-degree wheelhouse, life-rings, searchlight & nav lights.
	whTopY, whCenterZ, dhTopY, dhAftZ := mtgbtAddDeckhouseAndWheelhouse(
		cabin, trim, glass, metal, brass, lifering, lightRed, lightGreen, lightWhite,
		stations, opts.Style, W, L, hullH, H,
	)

	// 5. Exhaust funnel stack(s), steam whistle, ventilator cowls & lifeboat davit.
	mtgbtAddFunnelsAndVents(funnel, trim, brass, metal, cabin, opts.Style, W, L, hullH, H, dhTopY, dhAftZ)

	// 6. Towing mast, radar scanner, yardarm & vertical white towing masthead lights.
	mtgbtAddMastAndLights(metal, brass, lightWhite, opts.Style, W, L, H, whTopY, whCenterZ)

	// 7. Towing winch / hawser drum, H-bitt bollard, towing arch, bow bollards & coiled hemp towline.
	mtgbtAddDeckGear(metal, rope, brass, stations, opts.Style, W, L, hullH, rng)

	type mtgbtSlot struct {
		name string
		sub  *mtgbtSubmesh
	}
	slots := []mtgbtSlot{
		{"tug_hull_upper", hullUpper},
		{"tug_hull_lower", hullLower},
		{"tug_deck", deck},
		{"tug_cabin", cabin},
		{"tug_trim", trim},
		{"tug_glass", glass},
		{"tug_rubber", rubber},
		{"tug_metal", metal},
		{"tug_brass", brass},
		{"tug_rope", rope},
		{"tug_lifering", lifering},
		{"tug_funnel", funnel},
		{"tug_light_red", lightRed},
		{"tug_light_green", lightGreen},
		{"tug_light_white", lightWhite},
	}

	// Ground mesh so the lowest keel vertex rests strictly at y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
	}

	mats := mtgbtBuildMaterials(opts.Style, opts.Lit)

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
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[sl.name],
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "tugboat_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mtgbtReport{}, fmt.Errorf("gen mesh tugboat: build scene graph: %w", err)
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

	rep := mtgbtReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Fenders:   opts.Fenders,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtgbtCleanVec3(bMin),
		BoundsMax: mtgbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtgbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtugboat-*.glb")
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

func mtgbtWriteGLB(outPath string, opts mtgbtOptions) (mtgbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtgbtReport{}, errors.New("gen mesh tugboat: output path is required")
	}

	built, rep, err := mtgbtBuild(opts)
	if err != nil {
		return mtgbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtgbtReport{}, fmt.Errorf("gen mesh tugboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtgbtReport{}, fmt.Errorf("gen mesh tugboat: mkdir: %w", err)
	}
	if err := mtgbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtgbtReport{}, fmt.Errorf("gen mesh tugboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
