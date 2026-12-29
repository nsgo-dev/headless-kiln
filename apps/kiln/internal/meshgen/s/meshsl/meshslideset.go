package meshsl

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
	msldsDefaultStyle  = "classic"
	msldsDefaultWidth  = 1.6
	msldsDefaultDepth  = 3.8
	msldsDefaultHeight = 2.6
	msldsDefaultSteps  = 7
	msldsDefaultWaves  = 2
	msldsDefaultSeed   = int64(1)
)

var MeshslidesetCommand = &clikit.Command{
	Name:    "meshslideset",
	Summary: "Generate procedural playground and poolside slide GLBs (classic, spiral, water)",
	Define:  msldsDefine,
}

type msldsResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Steps     int        `json:"steps"`
	Waves     int        `json:"waves"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type msldsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Steps  int
	Waves  int
	Seed   int64
}

type msldsReport struct {
	Output    string
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Steps     int
	Waves     int
	Seed      int64
	Vertices  int
	Triangles int
	Submeshes int
	BoundsMin [3]float64
	BoundsMax [3]float64
}

func msldsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		steps   int
		waves   int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msldsDefaultStyle, "slide `style`: classic, spiral, or water")
	fs.Float64Var(&width, "width", msldsDefaultWidth, "overall slide footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", msldsDefaultDepth, "overall slide footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", msldsDefaultHeight, "overall slide `height` in meters (> 0)")
	fs.IntVar(&steps, "steps", msldsDefaultSteps, "number of ladder or stair `steps` (3..20)")
	fs.IntVar(&waves, "waves", msldsDefaultWaves, "chute wave undulations or spiral coil `waves` (1..8)")
	fs.Int64Var(&seed, "seed", msldsDefaultSeed, "deterministic PRNG `seed` for color and structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh slideset takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh slideset needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "classic", "spiral", "water":
		default:
			return clikit.Usagef("-style must be classic, spiral, or water, got %q", style)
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
		if steps < 3 || steps > 20 {
			return clikit.Usagef("-steps must be in [3, 20], got %d", steps)
		}
		if waves < 1 || waves > 8 {
			return clikit.Usagef("-waves must be in [1, 8], got %d", waves)
		}

		opts := msldsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Steps:  steps,
			Waves:  waves,
			Seed:   seed,
		}

		rep, err := msldsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msldsResult{
			Result:    clikit.Result{Version: clikit.JSONVersion, Command: "meshslideset"},
			Output:    rep.Output,
			Style:     rep.Style,
			Width:     rep.Width,
			Depth:     rep.Depth,
			Height:    rep.Height,
			Steps:     rep.Steps,
			Waves:     rep.Waves,
			Seed:      rep.Seed,
			Vertices:  rep.Vertices,
			Triangles: rep.Triangles,
			Submeshes: rep.Submeshes,
			BoundsMin: rep.BoundsMin,
			BoundsMax: rep.BoundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, steps=%d, waves=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Steps, rep.Waves, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// msldsRNG is a deterministic splitmix64 PRNG for procedural slide variation.
type msldsRNG struct {
	state uint64
}

func msldsNewRNG(seed int64) *msldsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msldsRNG{state: s}
}

func (r *msldsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msldsRNG) float32() float32 {
	return float32(r.nextU64()>>40) / float32(1<<24)
}

func (r *msldsRNG) rangeF32(lo, hi float32) float32 {
	return lo + (hi-lo)*r.float32()
}

func (r *msldsRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// msldsMesh accumulates indexed triangle geometry for a single PBR material slot.
type msldsMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

// msldsParts groups slide geometry by distinct PBR material slot.
type msldsParts struct {
	chuteSteel     msldsMesh // Polished stainless-steel wave chute bed / spray arch
	plasticPrimary msldsMesh // Bright molded polyethylene slide chute or spiral tube
	plasticAccent  msldsMesh // Contrasting flange collars, canopy panels, bumper trim
	steelFrame     msldsMesh // Powder-coated steel support posts, A-frame legs, handrails
	treadDark      msldsMesh // Non-slip ladder rungs, stair treads, anchor baseplates
	timberDeck     msldsMesh // Treated timber tower deck planks & canopy framing
	waterSheen     msldsMesh // Translucent turquoise water flow sheen for pool slide
}

func msldsAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func msldsSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func msldsMul(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func msldsLerp(a, b math3d.Vec3, t float32) math3d.Vec3 {
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
	}
}

func msldsDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func msldsCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msldsLen(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func msldsNorm(a math3d.Vec3) math3d.Vec3 {
	l := msldsLen(a)
	if l < 1e-7 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: a.X / l, Y: a.Y / l, Z: a.Z / l}
}

// msldsBasis returns orthonormal (R, U) perpendicular to axis such that R x U = norm(axis).
func msldsBasis(axis math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	t := msldsNorm(axis)
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(t.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	r := msldsNorm(msldsCross(ref, t))
	u := msldsNorm(msldsCross(t, r))
	return r, u
}

func msldsClampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (m *msldsMesh) addVert(pos, norm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, msldsNorm(norm))
	m.uvs = append(m.uvs, uv)
	return idx
}

func (m *msldsMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msldsMesh) addFlatTri(a, b, c math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n := msldsNorm(msldsCross(msldsSub(b, a), msldsSub(c, a)))
	ia := m.addVert(a, n, uv0)
	ib := m.addVert(b, n, uv1)
	ic := m.addVert(c, n, uv2)
	m.addTri(ia, ib, ic)
}

func (m *msldsMesh) addQuad(a, b, c, d math3d.Vec3, u0, v0, u1, v1 float32) {
	n := msldsNorm(msldsCross(msldsSub(b, a), msldsSub(c, a)))
	ia := m.addVert(a, n, math3d.Vec2{X: u0, Y: v0})
	ib := m.addVert(b, n, math3d.Vec2{X: u1, Y: v0})
	ic := m.addVert(c, n, math3d.Vec2{X: u1, Y: v1})
	id := m.addVert(d, n, math3d.Vec2{X: u0, Y: v1})
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *msldsMesh) addBox(center, size math3d.Vec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	x0, x1 := center.X-hx, center.X+hx
	y0, y1 := center.Y-hy, center.Y+hy
	z0, z1 := center.Z-hz, center.Z+hz

	// +Z front
	m.addQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		0, 0, size.X, size.Y,
	)
	// -Z back
	m.addQuad(
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		0, 0, size.X, size.Y,
	)
	// +X right
	m.addQuad(
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		0, 0, size.Z, size.Y,
	)
	// -X left
	m.addQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		0, 0, size.Z, size.Y,
	)
	// +Y top
	m.addQuad(
		math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0},
		0, 0, size.X, size.Z,
	)
	// -Y bottom
	m.addQuad(
		math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y0, Z: z1},
		0, 0, size.X, size.Z,
	)
}

// addOrientedBox builds a rectangular beam from p0 to p1 with cross-section (width along R, thickness along U).
func (m *msldsMesh) addOrientedBox(p0, p1 math3d.Vec3, width, thickness float32, upHint math3d.Vec3) {
	axis := msldsSub(p1, p0)
	length := msldsLen(axis)
	if length < 1e-6 {
		return
	}
	t := msldsMul(axis, 1.0/length)
	up := msldsNorm(upHint)
	if math.Abs(float64(msldsDot(t, up))) > 0.96 {
		_, up = msldsBasis(t)
	}
	r := msldsNorm(msldsCross(up, t))
	u := msldsNorm(msldsCross(t, r))

	hw := width * 0.5
	ht := thickness * 0.5
	c := func(base math3d.Vec3, sx, sy float32) math3d.Vec3 {
		return msldsAdd(base, msldsAdd(msldsMul(r, sx), msldsMul(u, sy)))
	}

	b00 := c(p0, -hw, -ht)
	b10 := c(p0, hw, -ht)
	b11 := c(p0, hw, ht)
	b01 := c(p0, -hw, ht)
	t00 := c(p1, -hw, -ht)
	t10 := c(p1, hw, -ht)
	t11 := c(p1, hw, ht)
	t01 := c(p1, -hw, ht)

	// Side faces (outward normals)
	m.addQuad(b11, b01, t01, t11, width, 0, 0, length) // +U
	m.addQuad(b00, b10, t10, t00, width, 0, 0, length) // -U
	m.addQuad(b10, b11, t11, t10, thickness, 0, 0, length)
	m.addQuad(b01, b00, t00, t01, thickness, 0, 0, length)
	// End caps
	m.addQuad(b00, b10, b11, b01, 0, 0, width, thickness)
	m.addQuad(t10, t00, t01, t11, 0, 0, width, thickness)
}

func (m *msldsMesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float32, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := msldsSub(p1, p0)
	length := msldsLen(axis)
	if length < 1e-6 {
		return
	}
	t := msldsMul(axis, 1.0/length)
	r, u := msldsBasis(t)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float32(i) / float32(segs)
		ang := float64(frac) * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rad := msldsAdd(msldsMul(r, ca), msldsMul(u, sa))
		n := msldsNorm(msldsAdd(rad, msldsMul(t, slope)))
		ring0[i] = m.addVert(msldsAdd(p0, msldsMul(rad, r0)), n, math3d.Vec2{X: frac, Y: 0})
		ring1[i] = m.addVert(msldsAdd(p1, msldsMul(rad, r1)), n, math3d.Vec2{X: frac, Y: length})
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := msldsMul(t, -1)
		c0 := m.addVert(p0, n0, math3d.Vec2{X: 0.5, Y: 0.5})
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := msldsAdd(msldsMul(r, ca), msldsMul(u, sa))
			capVerts[i] = m.addVert(msldsAdd(p0, msldsMul(rad, r0)), n0, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(c0, capVerts[next], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		c1 := m.addVert(p1, t, math3d.Vec2{X: 0.5, Y: 0.5})
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := msldsAdd(msldsMul(r, ca), msldsMul(u, sa))
			capVerts[i] = m.addVert(msldsAdd(p1, msldsMul(rad, r1)), t, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(c1, capVerts[i], capVerts[next])
		}
	}
}

// addPipe sweeps a circular tube along a 3D polyline using twist-free parallel-transport frames.
func (m *msldsMesh) addPipe(points []math3d.Vec3, radius float32, radialSegs int, capEnds bool) {
	nPts := len(points)
	if nPts < 2 || radius <= 1e-6 {
		return
	}
	if radialSegs < 5 {
		radialSegs = 5
	}

	tangents := make([]math3d.Vec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = msldsNorm(msldsSub(points[1], points[0]))
		case i == nPts-1:
			tangents[i] = msldsNorm(msldsSub(points[nPts-1], points[nPts-2]))
		default:
			d0 := msldsNorm(msldsSub(points[i], points[i-1]))
			d1 := msldsNorm(msldsSub(points[i+1], points[i]))
			sum := msldsAdd(d0, d1)
			if msldsLen(sum) < 1e-5 {
				tangents[i] = d1
			} else {
				tangents[i] = msldsNorm(sum)
			}
		}
	}

	rights := make([]math3d.Vec3, nPts)
	ups := make([]math3d.Vec3, nPts)
	rights[0], ups[0] = msldsBasis(tangents[0])
	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevR := rights[i-1]
		proj := msldsSub(prevR, msldsMul(t, msldsDot(prevR, t)))
		if msldsLen(proj) < 1e-5 {
			rights[i], ups[i] = msldsBasis(t)
		} else {
			rights[i] = msldsNorm(proj)
			ups[i] = msldsNorm(msldsCross(t, rights[i]))
		}
	}

	rings := make([][]uint32, nPts)
	dist := float32(0)
	for i := 0; i < nPts; i++ {
		if i > 0 {
			dist += msldsLen(msldsSub(points[i], points[i-1]))
		}
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			frac := float32(j) / float32(radialSegs)
			ang := float64(frac) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := msldsAdd(msldsMul(rights[i], ca), msldsMul(ups[i], sa))
			pos := msldsAdd(points[i], msldsMul(rad, radius))
			ring[j] = m.addVert(pos, rad, math3d.Vec2{X: frac, Y: dist})
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capEnds {
		// Start cap (-T)
		n0 := msldsMul(tangents[0], -1)
		c0 := m.addVert(points[0], n0, math3d.Vec2{X: 0.5, Y: 0.5})
		cap0 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := msldsAdd(msldsMul(rights[0], ca), msldsMul(ups[0], sa))
			cap0[j] = m.addVert(msldsAdd(points[0], msldsMul(rad, radius)), n0, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for j := 0; j < radialSegs; j++ {
			next := (j + 1) % radialSegs
			m.addTri(c0, cap0[next], cap0[j])
		}

		// End cap (+T)
		last := nPts - 1
		n1 := tangents[last]
		c1 := m.addVert(points[last], n1, math3d.Vec2{X: 0.5, Y: 0.5})
		cap1 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := msldsAdd(msldsMul(rights[last], ca), msldsMul(ups[last], sa))
			cap1[j] = m.addVert(msldsAdd(points[last], msldsMul(rad, radius)), n1, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for j := 0; j < radialSegs; j++ {
			next := (j + 1) % radialSegs
			m.addTri(c1, cap1[j], cap1[next])
		}
	}
}

// addTorusRing adds a flanged ring around center with normal axis.
func (m *msldsMesh) addTorusRing(center, axis math3d.Vec3, majorR, minorR float32, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	t := msldsNorm(axis)
	r, u := msldsBasis(t)

	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uFrac := float32(i) / float32(majorSegs)
		theta := float64(uFrac) * 2.0 * math.Pi
		ct, st := float32(math.Cos(theta)), float32(math.Sin(theta))
		radial := msldsAdd(msldsMul(r, ct), msldsMul(u, st))
		ringCenter := msldsAdd(center, msldsMul(radial, majorR))
		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vFrac := float32(j) / float32(minorSegs)
			phi := float64(vFrac) * 2.0 * math.Pi
			cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
			norm := msldsNorm(msldsAdd(msldsMul(radial, cp), msldsMul(t, sp)))
			pos := msldsAdd(ringCenter, msldsMul(norm, minorR))
			ring[j] = m.addVert(pos, norm, math3d.Vec2{X: uFrac, Y: vFrac})
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addTri(rings[i][j], rings[i+1][j], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

// addProfileSweep sweeps a closed 2D CCW profile (x=right, y=up) along a 3D spine with world-up hints.
// In the right-handed (R, U, T) frame where R = U x T, CCW profile order gives outward-facing normals.
func (m *msldsMesh) addProfileSweep(points []math3d.Vec3, upHints []math3d.Vec3, profile []math3d.Vec2, capEnds bool) {
	nPts := len(points)
	nProf := len(profile)
	if nPts < 2 || nProf < 3 {
		return
	}

	tangents := make([]math3d.Vec3, nPts)
	rights := make([]math3d.Vec3, nPts)
	ups := make([]math3d.Vec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = msldsNorm(msldsSub(points[1], points[0]))
		case i == nPts-1:
			tangents[i] = msldsNorm(msldsSub(points[nPts-1], points[nPts-2]))
		default:
			d0 := msldsNorm(msldsSub(points[i], points[i-1]))
			d1 := msldsNorm(msldsSub(points[i+1], points[i]))
			sum := msldsAdd(d0, d1)
			if msldsLen(sum) < 1e-5 {
				tangents[i] = d1
			} else {
				tangents[i] = msldsNorm(sum)
			}
		}
		up := math3d.Vec3{Y: 1}
		if i < len(upHints) && msldsLen(upHints[i]) > 1e-5 {
			up = msldsNorm(upHints[i])
		}
		if math.Abs(float64(msldsDot(tangents[i], up))) > 0.96 {
			_, up = msldsBasis(tangents[i])
		}
		rights[i] = msldsNorm(msldsCross(up, tangents[i]))
		ups[i] = msldsNorm(msldsCross(tangents[i], rights[i]))
	}

	// Precompute cumulative distances for UV mapping.
	spineV := make([]float32, nPts)
	for i := 1; i < nPts; i++ {
		spineV[i] = spineV[i-1] + msldsLen(msldsSub(points[i], points[i-1]))
	}
	profU := make([]float32, nProf+1)
	for j := 0; j < nProf; j++ {
		next := (j + 1) % nProf
		dx := profile[next].X - profile[j].X
		dy := profile[next].Y - profile[j].Y
		profU[j+1] = profU[j] + float32(math.Sqrt(float64(dx*dx+dy*dy)))
	}
	totalU := profU[nProf]
	if totalU < 1e-5 {
		totalU = 1
	}

	pt := func(i, j int) math3d.Vec3 {
		p := profile[j%nProf]
		return msldsAdd(points[i], msldsAdd(msldsMul(rights[i], p.X), msldsMul(ups[i], p.Y)))
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < nProf; j++ {
			next := (j + 1) % nProf
			a := pt(i, j)
			b := pt(i, next)
			c := pt(i+1, next)
			d := pt(i+1, j)
			m.addQuad(a, b, c, d, profU[j]/totalU, spineV[i], profU[j+1]/totalU, spineV[i+1])
		}
	}

	if capEnds {
		// Compute profile centroid for simple fan caps (works for star-shaped/convex-like cross sections).
		var cx, cy float32
		for _, p := range profile {
			cx += p.X
			cy += p.Y
		}
		cx /= float32(nProf)
		cy /= float32(nProf)

		// Start cap (-T)
		n0 := msldsMul(tangents[0], -1)
		c0Pos := msldsAdd(points[0], msldsAdd(msldsMul(rights[0], cx), msldsMul(ups[0], cy)))
		c0 := m.addVert(c0Pos, n0, math3d.Vec2{X: 0.5, Y: 0.5})
		ring0 := make([]uint32, nProf)
		for j := 0; j < nProf; j++ {
			ring0[j] = m.addVert(pt(0, j), n0, math3d.Vec2{X: profile[j].X + 0.5, Y: profile[j].Y + 0.5})
		}
		for j := 0; j < nProf; j++ {
			next := (j + 1) % nProf
			m.addTri(c0, ring0[next], ring0[j])
		}

		// End cap (+T)
		last := nPts - 1
		n1 := tangents[last]
		c1Pos := msldsAdd(points[last], msldsAdd(msldsMul(rights[last], cx), msldsMul(ups[last], cy)))
		c1 := m.addVert(c1Pos, n1, math3d.Vec2{X: 0.5, Y: 0.5})
		ring1 := make([]uint32, nProf)
		for j := 0; j < nProf; j++ {
			ring1[j] = m.addVert(pt(last, j), n1, math3d.Vec2{X: profile[j].X + 0.5, Y: profile[j].Y + 0.5})
		}
		for j := 0; j < nProf; j++ {
			next := (j + 1) % nProf
			m.addTri(c1, ring1[j], ring1[next])
		}
	}
}

// addHollowTubeSweep sweeps a thick hollow circular tube (outer wall + inner wall + end rims) along a 3D spine.
func (m *msldsMesh) addHollowTubeSweep(points []math3d.Vec3, outerR, innerR float32, radialSegs int) {
	nPts := len(points)
	if nPts < 2 || outerR <= innerR || innerR <= 1e-4 {
		return
	}
	if radialSegs < 8 {
		radialSegs = 8
	}

	tangents := make([]math3d.Vec3, nPts)
	rights := make([]math3d.Vec3, nPts)
	ups := make([]math3d.Vec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = msldsNorm(msldsSub(points[1], points[0]))
		case i == nPts-1:
			tangents[i] = msldsNorm(msldsSub(points[nPts-1], points[nPts-2]))
		default:
			d0 := msldsNorm(msldsSub(points[i], points[i-1]))
			d1 := msldsNorm(msldsSub(points[i+1], points[i]))
			sum := msldsAdd(d0, d1)
			if msldsLen(sum) < 1e-5 {
				tangents[i] = d1
			} else {
				tangents[i] = msldsNorm(sum)
			}
		}
	}
	rights[0], ups[0] = msldsBasis(tangents[0])
	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevR := rights[i-1]
		proj := msldsSub(prevR, msldsMul(t, msldsDot(prevR, t)))
		if msldsLen(proj) < 1e-5 {
			rights[i], ups[i] = msldsBasis(t)
		} else {
			rights[i] = msldsNorm(proj)
			ups[i] = msldsNorm(msldsCross(t, rights[i]))
		}
	}

	outRings := make([][]uint32, nPts)
	inRings := make([][]uint32, nPts)
	dist := float32(0)
	for i := 0; i < nPts; i++ {
		if i > 0 {
			dist += msldsLen(msldsSub(points[i], points[i-1]))
		}
		oRing := make([]uint32, radialSegs+1)
		iRing := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			frac := float32(j) / float32(radialSegs)
			ang := float64(frac) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			rad := msldsAdd(msldsMul(rights[i], ca), msldsMul(ups[i], sa))
			oRing[j] = m.addVert(msldsAdd(points[i], msldsMul(rad, outerR)), rad, math3d.Vec2{X: frac, Y: dist})
			iRing[j] = m.addVert(msldsAdd(points[i], msldsMul(rad, innerR)), msldsMul(rad, -1), math3d.Vec2{X: frac, Y: dist})
		}
		outRings[i] = oRing
		inRings[i] = iRing
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			// Outer surface (outward normal)
			m.addTri(outRings[i][j], outRings[i][j+1], outRings[i+1][j+1])
			m.addTri(outRings[i][j], outRings[i+1][j+1], outRings[i+1][j])
			// Inner surface (inward normal, reversed winding)
			m.addTri(inRings[i][j], inRings[i+1][j+1], inRings[i][j+1])
			m.addTri(inRings[i][j], inRings[i+1][j], inRings[i+1][j+1])
		}
	}

	// Start annular rim (-T)
	n0 := msldsMul(tangents[0], -1)
	for j := 0; j < radialSegs; j++ {
		a0 := float64(j) / float64(radialSegs) * 2.0 * math.Pi
		a1 := float64(j+1) / float64(radialSegs) * 2.0 * math.Pi
		r0 := msldsAdd(msldsMul(rights[0], float32(math.Cos(a0))), msldsMul(ups[0], float32(math.Sin(a0))))
		r1 := msldsAdd(msldsMul(rights[0], float32(math.Cos(a1))), msldsMul(ups[0], float32(math.Sin(a1))))
		vo0 := m.addVert(msldsAdd(points[0], msldsMul(r0, outerR)), n0, math3d.Vec2{X: 0, Y: 0})
		vo1 := m.addVert(msldsAdd(points[0], msldsMul(r1, outerR)), n0, math3d.Vec2{X: 1, Y: 0})
		vi1 := m.addVert(msldsAdd(points[0], msldsMul(r1, innerR)), n0, math3d.Vec2{X: 1, Y: 1})
		vi0 := m.addVert(msldsAdd(points[0], msldsMul(r0, innerR)), n0, math3d.Vec2{X: 0, Y: 1})
		m.addTri(vo0, vi0, vi1)
		m.addTri(vo0, vi1, vo1)
	}

	// End annular rim (+T)
	last := nPts - 1
	n1 := tangents[last]
	for j := 0; j < radialSegs; j++ {
		a0 := float64(j) / float64(radialSegs) * 2.0 * math.Pi
		a1 := float64(j+1) / float64(radialSegs) * 2.0 * math.Pi
		r0 := msldsAdd(msldsMul(rights[last], float32(math.Cos(a0))), msldsMul(ups[last], float32(math.Sin(a0))))
		r1 := msldsAdd(msldsMul(rights[last], float32(math.Cos(a1))), msldsMul(ups[last], float32(math.Sin(a1))))
		vo0 := m.addVert(msldsAdd(points[last], msldsMul(r0, outerR)), n1, math3d.Vec2{X: 0, Y: 0})
		vo1 := m.addVert(msldsAdd(points[last], msldsMul(r1, outerR)), n1, math3d.Vec2{X: 1, Y: 0})
		vi1 := m.addVert(msldsAdd(points[last], msldsMul(r1, innerR)), n1, math3d.Vec2{X: 1, Y: 1})
		vi0 := m.addVert(msldsAdd(points[last], msldsMul(r0, innerR)), n1, math3d.Vec2{X: 0, Y: 1})
		m.addTri(vo0, vo1, vi1)
		m.addTri(vo0, vi1, vi0)
	}
}

// msldsAnchorPlate places a bolted square steel footing plate resting at y = 0.
func msldsAnchorPlate(parts *msldsParts, x, z, plateW, plateH float32) {
	parts.treadDark.addBox(math3d.Vec3{X: x, Y: plateH * 0.5, Z: z}, math3d.Vec3{X: plateW, Y: plateH, Z: plateW})
	boltOff := plateW * 0.34
	boltH := plateH * 1.45
	for _, sx := range []float32{-boltOff, boltOff} {
		for _, sz := range []float32{-boltOff, boltOff} {
			parts.chuteSteel.addCylinder(
				math3d.Vec3{X: x + sx, Y: plateH, Z: z + sz},
				math3d.Vec3{X: x + sx, Y: boltH, Z: z + sz},
				plateW*0.06, plateW*0.06, 6, false, true,
			)
		}
	}
}

// msldsUChuteProfile creates a closed CCW 2D U-channel slide bed cross-section with rolled side walls.
func msldsUChuteProfile(halfW, wallH, thickness float32) []math3d.Vec2 {
	t := thickness
	// Outer contour CCW: bottom-left -> bottom-right -> outer-right-top -> inner-right-top -> inner-right-bottom -> inner-left-bottom -> inner-left-top -> outer-left-top
	return []math3d.Vec2{
		{X: -halfW - t, Y: -t},
		{X: halfW + t, Y: -t},
		{X: halfW + t*1.35, Y: wallH},
		{X: halfW - t*0.2, Y: wallH + t*0.3},
		{X: halfW, Y: 0.02},
		{X: halfW * 0.85, Y: 0},
		{X: -halfW * 0.85, Y: 0},
		{X: -halfW, Y: 0.02},
		{X: -halfW + t*0.2, Y: wallH + t*0.3},
		{X: -halfW - t*1.35, Y: wallH},
	}
}

// msldsCurvedFlumeProfile creates a deep concave fiberglass open-flume U-trough cross-section (CCW).
func msldsCurvedFlumeProfile(radius, thickness float32, arcSegs int) []math3d.Vec2 {
	if arcSegs < 8 {
		arcSegs = 8
	}
	// Outer arc from left rim (pi + 0.12) through bottom (1.5*pi) to right rim (2*pi - 0.12)
	startAng := math.Pi + 0.08
	endAng := 2.0*math.Pi - 0.08
	outerR := radius + thickness
	pts := make([]math3d.Vec2, 0, (arcSegs+1)*2+4)
	for i := 0; i <= arcSegs; i++ {
		frac := float64(i) / float64(arcSegs)
		ang := startAng + (endAng-startAng)*frac
		pts = append(pts, math3d.Vec2{
			X: float32(math.Cos(ang)) * outerR,
			Y: float32(math.Sin(ang))*outerR + radius,
		})
	}
	// Right rolled lip
	pts = append(pts, math3d.Vec2{X: radius + thickness*1.4, Y: radius + thickness*0.8})
	pts = append(pts, math3d.Vec2{X: radius - thickness*0.1, Y: radius + thickness*0.6})
	// Inner arc back from right rim to left rim
	for i := arcSegs; i >= 0; i-- {
		frac := float64(i) / float64(arcSegs)
		ang := startAng + (endAng-startAng)*frac
		pts = append(pts, math3d.Vec2{
			X: float32(math.Cos(ang)) * radius,
			Y: float32(math.Sin(ang))*radius + radius,
		})
	}
	// Left rolled lip
	pts = append(pts, math3d.Vec2{X: -radius + thickness*0.1, Y: radius + thickness*0.6})
	pts = append(pts, math3d.Vec2{X: -radius - thickness*1.4, Y: radius + thickness*0.8})
	return pts
}

// msldsWaterRibbonProfile creates a thin closed CCW concave water ribbon hugging the inner flume bed.
func msldsWaterRibbonProfile(radius, sheetThick float32, segs int) []math3d.Vec2 {
	if segs < 6 {
		segs = 6
	}
	startAng := 1.18 * math.Pi
	endAng := 1.82 * math.Pi
	innerR := radius - 0.012
	topR := innerR - sheetThick
	pts := make([]math3d.Vec2, 0, (segs+1)*2)
	// Bottom face CCW (left -> right)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := startAng + (endAng-startAng)*frac
		pts = append(pts, math3d.Vec2{
			X: float32(math.Cos(ang)) * innerR,
			Y: float32(math.Sin(ang))*innerR + radius,
		})
	}
	// Top face back (right -> left)
	for i := segs; i >= 0; i-- {
		frac := float64(i) / float64(segs)
		ang := startAng + (endAng-startAng)*frac
		pts = append(pts, math3d.Vec2{
			X: float32(math.Cos(ang)) * topR,
			Y: float32(math.Sin(ang))*topR + radius,
		})
	}
	return pts
}

// msldsBuildClassic constructs a nostalgic neighborhood park stainless-steel wave slide.
func msldsBuildClassic(parts *msldsParts, opts msldsOptions, rng *msldsRNG) {
	W := float32(opts.Width)
	D := float32(opts.Depth)
	H := float32(opts.Height)

	chuteHalfW := msldsClampF32(W*0.24, 0.24, 0.44)
	platH := H * 0.74
	loopTopY := H
	postR := msldsClampF32(W*0.022, 0.024, 0.036)
	railR := postR * 0.72

	zLadderFoot := -D * 0.48
	zPlatBack := -D * 0.24
	zPlatFront := -D * 0.08
	zChuteEnd := D * 0.48
	runoutY := msldsClampF32(platH*0.18, 0.26, 0.42)

	// 1. Rear angled ladder with twin side rails, non-slip rungs, and climbing handrails.
	ladderHalfW := chuteHalfW * 0.92
	for _, side := range []float32{-1, 1} {
		xRail := side * ladderHalfW
		foot := math3d.Vec3{X: xRail, Y: 0.02, Z: zLadderFoot}
		top := math3d.Vec3{X: xRail, Y: platH, Z: zPlatBack}
		parts.steelFrame.addCylinder(foot, top, postR, postR, 10, true, true)
		msldsAnchorPlate(parts, xRail, zLadderFoot, postR*4.5, 0.025)

		// Climbing handrail parallel above ladder stringer, curving into top safety guardrail.
		handrailPts := []math3d.Vec3{
			{X: xRail, Y: 0.48, Z: zLadderFoot + 0.08},
			{X: xRail, Y: platH*0.52 + 0.42, Z: (zLadderFoot + zPlatBack) * 0.5},
			{X: xRail, Y: platH + 0.46, Z: zPlatBack - 0.04},
			{X: xRail, Y: platH + 0.50, Z: zPlatFront},
		}
		parts.steelFrame.addPipe(handrailPts, railR, 8, true)
		// Vertical rail stanchions connecting handrail to ladder rail.
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: xRail, Y: 0.05, Z: zLadderFoot + 0.06},
			handrailPts[0], railR*0.85, railR*0.85, 8, true, true,
		)
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: xRail, Y: platH, Z: zPlatBack},
			handrailPts[2], railR*0.85, railR*0.85, 8, true, true,
		)
	}

	// Non-slip ladder rungs.
	for i := 1; i <= opts.Steps; i++ {
		frac := float32(i) / float32(opts.Steps+1)
		ry := frac * platH
		rz := zLadderFoot + frac*(zPlatBack-zLadderFoot)
		parts.treadDark.addBox(
			math3d.Vec3{X: 0, Y: ry + 0.012, Z: rz},
			math3d.Vec3{X: ladderHalfW * 1.92, Y: 0.026, Z: 0.085},
		)
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: -ladderHalfW, Y: ry - 0.005, Z: rz},
			math3d.Vec3{X: ladderHalfW, Y: ry - 0.005, Z: rz},
			railR*0.65, railR*0.65, 8, false, false,
		)
	}

	// 2. Top platform deck, A-frame support legs, and overhead safety enclosure loop.
	platDepth := zPlatFront - zPlatBack
	platCenterZ := (zPlatBack + zPlatFront) * 0.5
	parts.treadDark.addBox(
		math3d.Vec3{X: 0, Y: platH - 0.022, Z: platCenterZ},
		math3d.Vec3{X: chuteHalfW*2.0 + 0.06, Y: 0.044, Z: platDepth},
	)
	// Rear A-frame splayed support legs under platform.
	aSpreadX := W * 0.44
	for _, side := range []float32{-1, 1} {
		topPt := math3d.Vec3{X: side * chuteHalfW, Y: platH - 0.02, Z: zPlatFront - 0.04}
		botPt := math3d.Vec3{X: side * aSpreadX, Y: 0.02, Z: zPlatFront - 0.06}
		parts.steelFrame.addCylinder(botPt, topPt, postR*1.05, postR, 10, true, true)
		msldsAnchorPlate(parts, side*aSpreadX, zPlatFront-0.06, postR*4.8, 0.025)
	}
	// Horizontal A-frame cross-brace.
	parts.steelFrame.addCylinder(
		math3d.Vec3{X: -aSpreadX * 0.72, Y: platH * 0.46, Z: zPlatFront - 0.055},
		math3d.Vec3{X: aSpreadX * 0.72, Y: platH * 0.46, Z: zPlatFront - 0.055},
		railR*0.9, railR*0.9, 8, true, true,
	)

	// Overhead safety enclosure arch loop at the slide entrance.
	archPts := make([]math3d.Vec3, 0, 15)
	archPts = append(archPts, math3d.Vec3{X: -chuteHalfW, Y: platH, Z: zPlatFront})
	for i := 0; i <= 12; i++ {
		ang := math.Pi - float64(i)/12.0*math.Pi
		ax := float32(math.Cos(ang)) * chuteHalfW
		ay := platH + (loopTopY - platH - chuteHalfW*0.35) + float32(math.Sin(ang))*chuteHalfW*0.35
		archPts = append(archPts, math3d.Vec3{X: ax, Y: ay, Z: zPlatFront})
	}
	archPts = append(archPts, math3d.Vec3{X: chuteHalfW, Y: platH, Z: zPlatFront})
	parts.steelFrame.addPipe(archPts, railR*1.05, 8, true)

	// Molded yellow safety sit-down grip bar across top entrance.
	parts.plasticAccent.addCylinder(
		math3d.Vec3{X: -chuteHalfW, Y: platH + (loopTopY-platH)*0.68, Z: zPlatFront},
		math3d.Vec3{X: chuteHalfW, Y: platH + (loopTopY-platH)*0.68, Z: zPlatFront},
		railR*1.25, railR*1.25, 10, true, true,
	)

	// 3. Stainless-steel wave chute bed along smooth descending spline with `waves` undulations.
	nSamples := 42 + opts.Waves*8
	spine := make([]math3d.Vec3, nSamples)
	ups := make([]math3d.Vec3, nSamples)
	waveAmp := msldsClampF32(platH*0.048, 0.04, 0.12) * (1.0 + rng.rangeF32(-0.08, 0.08))
	chuteLen := zChuteEnd - zPlatFront
	for i := 0; i < nSamples; i++ {
		t := float64(i) / float64(nSamples-1)
		z := zPlatFront + float32(t)*chuteLen
		// Smooth S-curve descent from platH to runoutY with gentle level-out at top and bottom.
		smoothT := t * t * (3.0 - 2.0*t)
		baseY := platH + (runoutY-platH)*float32(smoothT)
		// Modulate middle portion with `waves` smooth undulations.
		env := math.Sin(math.Pi * t)
		waveY := float32(env*env*math.Sin(float64(opts.Waves)*2.0*math.Pi*t)) * waveAmp
		spine[i] = math3d.Vec3{X: 0, Y: baseY + waveY, Z: z}
		ups[i] = math3d.Vec3{Y: 1}
	}

	wallH := msldsClampF32(chuteHalfW*0.42, 0.11, 0.18)
	chuteProfile := msldsUChuteProfile(chuteHalfW, wallH, 0.024)
	parts.chuteSteel.addProfileSweep(spine, ups, chuteProfile, true)

	// 4. Twin tubular side handrails following the wave chute profile.
	for _, side := range []float32{-1, 1} {
		railPts := make([]math3d.Vec3, nSamples)
		for i := 0; i < nSamples; i++ {
			railPts[i] = math3d.Vec3{
				X: side * (chuteHalfW + 0.022),
				Y: spine[i].Y + wallH + 0.035,
				Z: spine[i].Z,
			}
		}
		parts.steelFrame.addPipe(railPts, railR*0.92, 8, true)
	}

	// 5. Mid-chute support stanchion(s) and front runout A-frame legs.
	midIdx := nSamples / 2
	midPt := spine[midIdx]
	for _, side := range []float32{-1, 1} {
		topP := math3d.Vec3{X: side * (chuteHalfW * 0.85), Y: midPt.Y - 0.02, Z: midPt.Z}
		botP := math3d.Vec3{X: side * (W * 0.36), Y: 0.02, Z: midPt.Z}
		parts.steelFrame.addCylinder(botP, topP, postR*0.9, postR*0.85, 8, true, true)
		msldsAnchorPlate(parts, botP.X, botP.Z, postR*4.0, 0.025)
	}
	// Front runout support cradle.
	endIdx := nSamples - 4
	endPt := spine[endIdx]
	for _, side := range []float32{-1, 1} {
		topP := math3d.Vec3{X: side * (chuteHalfW * 0.88), Y: endPt.Y - 0.02, Z: endPt.Z}
		botP := math3d.Vec3{X: side * (chuteHalfW * 1.18), Y: 0.02, Z: endPt.Z}
		parts.steelFrame.addCylinder(botP, topP, postR*0.9, postR*0.85, 8, true, true)
		msldsAnchorPlate(parts, botP.X, botP.Z, postR*4.0, 0.025)
	}
	parts.steelFrame.addCylinder(
		math3d.Vec3{X: -chuteHalfW * 0.9, Y: endPt.Y - 0.03, Z: endPt.Z},
		math3d.Vec3{X: chuteHalfW * 0.9, Y: endPt.Y - 0.03, Z: endPt.Z},
		railR*0.9, railR*0.9, 8, true, true,
	)
}

// msldsBuildSpiral constructs an enclosed helical spiral tube slide descending from a roofed 4-post playground tower.
func msldsBuildSpiral(parts *msldsParts, opts msldsOptions, rng *msldsRNG) {
	W := float32(opts.Width)
	D := float32(opts.Depth)
	H := float32(opts.Height)

	// Tower footprint sits at -Z, spiral tube coils around a central mast at +Z.
	towerHalf := msldsClampF32(msldsMinF32(W, D)*0.24, 0.42, 0.72)
	platH := H * 0.56
	eaveH := H * 0.84
	peakH := H
	postR := msldsClampF32(towerHalf*0.075, 0.036, 0.058)
	railR := postR * 0.52

	towerCenterZ := -D * 0.24
	towerCenterX := float32(0)

	// 1. 4-post tower corner posts & anchor footplates.
	for _, sx := range []float32{-1, 1} {
		for _, sz := range []float32{-1, 1} {
			px := towerCenterX + sx*towerHalf
			pz := towerCenterZ + sz*towerHalf
			parts.steelFrame.addCylinder(
				math3d.Vec3{X: px, Y: 0.02, Z: pz},
				math3d.Vec3{X: px, Y: eaveH, Z: pz},
				postR, postR, 10, true, true,
			)
			msldsAnchorPlate(parts, px, pz, postR*4.2, 0.028)
		}
	}

	// 2. Timber deck platform planks & perimeter joists.
	deckSize := towerHalf*2.0 + postR*1.2
	nPlanks := 6
	plankW := (deckSize - 0.04) / float32(nPlanks)
	for i := 0; i < nPlanks; i++ {
		px := towerCenterX - deckSize*0.5 + 0.02 + (float32(i)+0.5)*plankW
		parts.timberDeck.addBox(
			math3d.Vec3{X: px, Y: platH - 0.028, Z: towerCenterZ},
			math3d.Vec3{X: plankW * 0.90, Y: 0.055, Z: deckSize},
		)
	}
	// Under-deck perimeter beams.
	parts.timberDeck.addBox(
		math3d.Vec3{X: towerCenterX, Y: platH - 0.09, Z: towerCenterZ - towerHalf},
		math3d.Vec3{X: deckSize, Y: 0.09, Z: 0.07},
	)
	parts.timberDeck.addBox(
		math3d.Vec3{X: towerCenterX, Y: platH - 0.09, Z: towerCenterZ + towerHalf},
		math3d.Vec3{X: deckSize, Y: 0.09, Z: 0.07},
	)

	// Safety deck guardrails on the -X and +X sides (back -Z has stairs, front +Z has tube entry).
	railTopY := platH + msldsClampF32((eaveH-platH)*0.56, 0.45, 0.85)
	for _, sx := range []float32{-1, 1} {
		rx := towerCenterX + sx*towerHalf
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: rx, Y: railTopY, Z: towerCenterZ - towerHalf},
			math3d.Vec3{X: rx, Y: railTopY, Z: towerCenterZ + towerHalf},
			railR, railR, 8, true, true,
		)
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: rx, Y: (platH + railTopY) * 0.5, Z: towerCenterZ - towerHalf},
			math3d.Vec3{X: rx, Y: (platH + railTopY) * 0.5, Z: towerCenterZ + towerHalf},
			railR*0.8, railR*0.8, 8, true, true,
		)
		// Vertical picket slats.
		for k := 1; k <= 3; k++ {
			fz := towerCenterZ - towerHalf + float32(k)*0.25*(towerHalf*2.0)
			parts.steelFrame.addCylinder(
				math3d.Vec3{X: rx, Y: platH, Z: fz},
				math3d.Vec3{X: rx, Y: railTopY, Z: fz},
				railR*0.65, railR*0.65, 6, false, false,
			)
		}
	}

	// 3. Peaked 4-sided pyramid canopy roof over the tower.
	roofOverhang := towerHalf + 0.18
	roofPeak := math3d.Vec3{X: towerCenterX, Y: peakH, Z: towerCenterZ}
	c00 := math3d.Vec3{X: towerCenterX - roofOverhang, Y: eaveH, Z: towerCenterZ - roofOverhang}
	c10 := math3d.Vec3{X: towerCenterX + roofOverhang, Y: eaveH, Z: towerCenterZ - roofOverhang}
	c11 := math3d.Vec3{X: towerCenterX + roofOverhang, Y: eaveH, Z: towerCenterZ + roofOverhang}
	c01 := math3d.Vec3{X: towerCenterX - roofOverhang, Y: eaveH, Z: towerCenterZ + roofOverhang}
	// Four sloped canopy faces (outward normals) + flat soffit underside.
	parts.plasticAccent.addFlatTri(c01, c11, roofPeak, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	parts.plasticAccent.addFlatTri(c11, c10, roofPeak, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	parts.plasticAccent.addFlatTri(c10, c00, roofPeak, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	parts.plasticAccent.addFlatTri(c00, c01, roofPeak, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	parts.timberDeck.addQuad(c00, c10, c11, c01, 0, 0, 1, 1)
	// Roof ridge finial cap.
	parts.timberDeck.addCylinder(
		math3d.Vec3{X: towerCenterX, Y: peakH - 0.04, Z: towerCenterZ},
		math3d.Vec3{X: towerCenterX, Y: peakH + 0.06, Z: towerCenterZ},
		0.09, 0.03, 8, true, true,
	)

	// 4. Access stairs descending on the -Z side of the tower.
	stairHalfW := towerHalf * 0.68
	zStairTop := towerCenterZ - towerHalf
	zStairBot := zStairTop - msldsClampF32(D*0.26, 0.75, 1.35)
	for _, sx := range []float32{-1, 1} {
		xStr := towerCenterX + sx*stairHalfW
		parts.steelFrame.addOrientedBox(
			math3d.Vec3{X: xStr, Y: 0.03, Z: zStairBot},
			math3d.Vec3{X: xStr, Y: platH - 0.02, Z: zStairTop},
			0.05, 0.11, math3d.Vec3{Y: 1},
		)
		msldsAnchorPlate(parts, xStr, zStairBot, 0.14, 0.025)

		// Stair handrails.
		hPts := []math3d.Vec3{
			{X: xStr, Y: 0.56, Z: zStairBot},
			{X: xStr, Y: platH*0.5 + 0.56, Z: (zStairBot + zStairTop) * 0.5},
			{X: xStr, Y: railTopY, Z: zStairTop},
		}
		parts.steelFrame.addPipe(hPts, railR, 8, true)
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: xStr, Y: 0.03, Z: zStairBot},
			hPts[0], railR*0.85, railR*0.85, 8, true, true,
		)
	}
	for i := 1; i <= opts.Steps; i++ {
		frac := float32(i) / float32(opts.Steps+1)
		sy := frac * platH
		sz := zStairBot + frac*(zStairTop-zStairBot)
		parts.treadDark.addBox(
			math3d.Vec3{X: towerCenterX, Y: sy, Z: sz},
			math3d.Vec3{X: stairHalfW * 1.94, Y: 0.034, Z: 0.16},
		)
	}

	// 5. Helical enclosed fiberglass spiral tube slide around a central steel support mast.
	tubeOuterR := msldsClampF32(msldsMinF32(W, D)*0.16, 0.28, 0.42)
	tubeInnerR := tubeOuterR - 0.032
	coilR := msldsClampF32(msldsMinF32(W, D)*0.27, tubeOuterR+0.26, 0.85)
	mastX := towerCenterX
	mastZ := towerCenterZ + towerHalf + coilR + 0.06
	entryY := platH + tubeOuterR*0.82
	exitY := tubeOuterR + 0.12

	// Molded entry hood panel connecting tower front opening to spiral tube start.
	parts.plasticAccent.addBox(
		math3d.Vec3{X: towerCenterX, Y: entryY, Z: towerCenterZ + towerHalf + 0.04},
		math3d.Vec3{X: towerHalf * 1.96, Y: tubeOuterR*2.2 + 0.12, Z: 0.10},
	)

	// Central steel spiral support mast rising through helix center.
	mastTopY := entryY + 0.15
	parts.steelFrame.addCylinder(
		math3d.Vec3{X: mastX, Y: 0.02, Z: mastZ},
		math3d.Vec3{X: mastX, Y: mastTopY, Z: mastZ},
		postR*1.45, postR*1.35, 12, true, true,
	)
	msldsAnchorPlate(parts, mastX, mastZ, postR*6.5, 0.035)

	// Build smooth 3D helical spline: starts at tower front (-pi/2 in Z-X polar), coils around mast.
	// Number of turns scales cleanly with opts.Waves.
	turns := 0.72 + 0.36*float64(opts.Waves)
	dirSign := float64(1.0)
	if rng.intn(2) == 1 {
		dirSign = -1.0
	}
	nSegs := 44 + opts.Waves*16
	spine := make([]math3d.Vec3, 0, nSegs+6)
	// Short straight lead-in from tower deck.
	spine = append(spine,
		math3d.Vec3{X: towerCenterX, Y: entryY, Z: towerCenterZ + towerHalf + 0.02},
		math3d.Vec3{X: towerCenterX, Y: entryY - 0.02, Z: mastZ - coilR},
	)
	for i := 1; i <= nSegs; i++ {
		t := float64(i) / float64(nSegs)
		theta := -math.Pi*0.5 + dirSign*t*turns*2.0*math.Pi
		hx := mastX + float32(math.Cos(theta))*coilR
		hz := mastZ + float32(math.Sin(theta))*coilR
		// Smooth ease-in at entry and ease-out at runout.
		smoothT := t * t * (3.0 - 2.0*t)
		hy := entryY + (exitY-entryY)*float32(smoothT)
		spine = append(spine, math3d.Vec3{X: hx, Y: hy, Z: hz})
	}
	// Straight runout exit tangent.
	lastPt := spine[len(spine)-1]
	prevPt := spine[len(spine)-2]
	exitDir := msldsNorm(math3d.Vec3{X: lastPt.X - prevPt.X, Y: 0, Z: lastPt.Z - prevPt.Z})
	exitEnd := msldsAdd(lastPt, msldsMul(exitDir, 0.55))
	spine = append(spine,
		msldsAdd(lastPt, msldsMul(exitDir, 0.25)),
		exitEnd,
	)

	parts.plasticPrimary.addHollowTubeSweep(spine, tubeOuterR, tubeInnerR, 16)

	// Flanged fiberglass joint rings along the spiral tube + radial steel support struts to central mast.
	flangeCount := 4 + opts.Waves*3
	for k := 1; k < flangeCount; k++ {
		idx := k * (len(spine) - 2) / flangeCount
		if idx < 1 || idx >= len(spine)-1 {
			continue
		}
		p := spine[idx]
		tan := msldsNorm(msldsSub(spine[idx+1], spine[idx-1]))
		parts.plasticAccent.addTorusRing(p, tan, tubeOuterR+0.026, 0.034, 16, 6)

		// Every second flange gets a radial steel brace connecting underside to central mast.
		if k%2 == 1 {
			mastAttach := math3d.Vec3{X: mastX, Y: p.Y - tubeOuterR*0.65, Z: mastZ}
			tubeAttach := math3d.Vec3{X: p.X, Y: p.Y - tubeOuterR*0.85, Z: p.Z}
			parts.steelFrame.addCylinder(mastAttach, tubeAttach, railR*1.1, railR, 8, true, true)
		}
	}
	// Exit flared collar ring & support cradle post.
	parts.plasticAccent.addTorusRing(exitEnd, exitDir, tubeOuterR+0.032, 0.04, 16, 6)
	parts.steelFrame.addCylinder(
		math3d.Vec3{X: exitEnd.X, Y: 0.02, Z: exitEnd.Z},
		math3d.Vec3{X: exitEnd.X, Y: exitEnd.Y - tubeOuterR*0.92, Z: exitEnd.Z},
		postR*0.95, postR*0.85, 8, true, true,
	)
	msldsAnchorPlate(parts, exitEnd.X, exitEnd.Z, postR*4.2, 0.025)
}

// msldsBuildWater constructs a resort swimming-pool curved open-flume fiberglass water slide with spray arch and water sheen.
func msldsBuildWater(parts *msldsParts, opts msldsOptions, rng *msldsRNG) {
	W := float32(opts.Width)
	D := float32(opts.Depth)
	H := float32(opts.Height)

	platH := H * 0.72
	flumeR := msldsClampF32(W*0.20, 0.28, 0.42)
	flumeThick := float32(0.042)
	postR := msldsClampF32(W*0.024, 0.026, 0.042)
	railR := postR * 0.76

	zLadderFoot := -D * 0.48
	zBasinBack := -D * 0.24
	zBasinFront := -D * 0.08
	zExitLip := D * 0.48
	exitY := msldsClampF32(platH*0.24, 0.34, 0.56)

	// 1. White powder-coated poolside access ladder with wide non-slip treads and sweeping handrails.
	ladderHalfW := flumeR * 0.96
	for _, side := range []float32{-1, 1} {
		xL := side * ladderHalfW
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: xL, Y: 0.02, Z: zLadderFoot},
			math3d.Vec3{X: xL, Y: platH, Z: zBasinBack},
			postR, postR, 10, true, true,
		)
		msldsAnchorPlate(parts, xL, zLadderFoot, postR*4.5, 0.026)

		// Sweeping poolside safety handrail up the ladder and around the launch basin.
		hr := []math3d.Vec3{
			{X: xL, Y: 0.52, Z: zLadderFoot + 0.06},
			{X: xL, Y: platH*0.52 + 0.46, Z: (zLadderFoot + zBasinBack) * 0.5},
			{X: xL, Y: platH + 0.56, Z: zBasinBack},
			{X: side * (flumeR + 0.08), Y: platH + 0.58, Z: zBasinFront},
			{X: side * (flumeR + 0.08), Y: platH + flumeR*0.95, Z: zBasinFront + 0.08},
		}
		parts.steelFrame.addPipe(hr, railR, 8, true)
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: xL, Y: 0.04, Z: zLadderFoot + 0.05},
			hr[0], railR*0.85, railR*0.85, 8, true, true,
		)
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: xL, Y: platH, Z: zBasinBack},
			hr[2], railR*0.85, railR*0.85, 8, true, true,
		)
	}
	for i := 1; i <= opts.Steps; i++ {
		frac := float32(i) / float32(opts.Steps+1)
		sy := frac * platH
		sz := zLadderFoot + frac*(zBasinBack-zLadderFoot)
		parts.treadDark.addBox(
			math3d.Vec3{X: 0, Y: sy + 0.015, Z: sz},
			math3d.Vec3{X: ladderHalfW * 1.92, Y: 0.032, Z: 0.115},
		)
	}

	// 2. Elevated molded fiberglass entry splash basin & pedestal column.
	basinDepth := zBasinFront - zBasinBack
	basinCenterZ := (zBasinBack + zBasinFront) * 0.5
	parts.plasticPrimary.addBox(
		math3d.Vec3{X: 0, Y: platH - 0.03, Z: basinCenterZ},
		math3d.Vec3{X: (flumeR + flumeThick) * 2.1, Y: 0.09, Z: basinDepth + 0.06},
	)
	for _, side := range []float32{-1, 1} {
		parts.plasticPrimary.addBox(
			math3d.Vec3{X: side * (flumeR + flumeThick*0.6), Y: platH + flumeR*0.48, Z: basinCenterZ},
			math3d.Vec3{X: flumeThick * 1.4, Y: flumeR * 0.96, Z: basinDepth + 0.04},
		)
	}
	// Rear basin support legs.
	for _, side := range []float32{-1, 1} {
		topP := math3d.Vec3{X: side * flumeR * 0.85, Y: platH - 0.04, Z: zBasinFront - 0.04}
		botP := math3d.Vec3{X: side * (W * 0.34), Y: 0.02, Z: zBasinFront - 0.08}
		parts.steelFrame.addCylinder(botP, topP, postR*1.15, postR*1.05, 10, true, true)
		msldsAnchorPlate(parts, botP.X, botP.Z, postR*4.8, 0.028)
	}

	// 3. Overhead stainless-steel water spray arch bar + supply riser pipe + 3 spray nozzles.
	archTopY := H
	archPts := make([]math3d.Vec3, 0, 15)
	archPts = append(archPts, math3d.Vec3{X: -(flumeR + 0.06), Y: platH + flumeR*0.85, Z: zBasinFront})
	for i := 0; i <= 12; i++ {
		ang := math.Pi - float64(i)/12.0*math.Pi
		ax := float32(math.Cos(ang)) * (flumeR + 0.06)
		ay := platH + (archTopY-platH)*0.62 + float32(math.Sin(ang))*(archTopY-platH)*0.38
		archPts = append(archPts, math3d.Vec3{X: ax, Y: ay, Z: zBasinFront})
	}
	archPts = append(archPts, math3d.Vec3{X: flumeR + 0.06, Y: platH + flumeR*0.85, Z: zBasinFront})
	parts.chuteSteel.addPipe(archPts, railR*0.92, 10, true)

	// Vertical stainless water supply riser pipe up the right side to the spray arch.
	parts.chuteSteel.addCylinder(
		math3d.Vec3{X: flumeR + 0.14, Y: 0.02, Z: zBasinFront},
		math3d.Vec3{X: flumeR + 0.14, Y: platH + flumeR*0.85, Z: zBasinFront},
		railR*0.75, railR*0.75, 8, true, true,
	)
	parts.chuteSteel.addCylinder(
		math3d.Vec3{X: flumeR + 0.06, Y: platH + flumeR*0.85, Z: zBasinFront},
		math3d.Vec3{X: flumeR + 0.14, Y: platH + flumeR*0.85, Z: zBasinFront},
		railR*0.72, railR*0.72, 8, true, true,
	)
	// Three downward-pointing spray nozzle heads along the crown of the spray arch.
	for _, idx := range []int{4, 7, 10} {
		np := archPts[idx]
		parts.chuteSteel.addCylinder(
			np,
			math3d.Vec3{X: np.X, Y: np.Y - 0.075, Z: np.Z + 0.03},
			railR*0.65, railR*1.15, 8, true, true,
		)
	}

	// 4. Curved open-flume fiberglass chute sweeping laterally with `waves` S-curves/bends.
	nSamples := 48 + opts.Waves*10
	spine := make([]math3d.Vec3, nSamples)
	ups := make([]math3d.Vec3, nSamples)
	sweepSign := float32(1.0)
	if rng.intn(2) == 1 {
		sweepSign = -1.0
	}
	lateralAmp := msldsClampF32((W*0.5-flumeR-0.06)*0.82, 0.14, 0.65)
	flumeLen := zExitLip - zBasinFront
	for i := 0; i < nSamples; i++ {
		t := float64(i) / float64(nSamples-1)
		z := zBasinFront + float32(t)*flumeLen
		// Smooth S-curve descent into pool-edge launch lip.
		smoothT := t * t * (3.0 - 2.0*t)
		y := platH + (exitY-platH)*float32(smoothT)
		// Lateral sweep: `waves` smooth sinusoidal curves banked cleanly into the turns.
		env := math.Sin(math.Pi * t)
		x := sweepSign * lateralAmp * float32(env*math.Sin(float64(opts.Waves)*math.Pi*t))
		spine[i] = math3d.Vec3{X: x, Y: y, Z: z}
		// Subtle banking into lateral turns for realistic water-slide flume geometry.
		bank := -sweepSign * 0.18 * float32(env*math.Cos(float64(opts.Waves)*math.Pi*t))
		ups[i] = msldsNorm(math3d.Vec3{X: bank, Y: 1.0, Z: 0})
	}

	flumeProfile := msldsCurvedFlumeProfile(flumeR, flumeThick, 12)
	parts.plasticPrimary.addProfileSweep(spine, ups, flumeProfile, true)

	// Molded resort-white fiberglass reinforcement collar ribs along the flume + steel monopole legs.
	ribCount := 3 + opts.Waves
	for k := 1; k < ribCount; k++ {
		idx := k * (nSamples - 1) / ribCount
		p := spine[idx]
		// White structural cradle collar wrapping underneath the flume.
		tan := msldsNorm(msldsSub(spine[idx+1], spine[idx-1]))
		parts.plasticAccent.addTorusRing(
			math3d.Vec3{X: p.X, Y: p.Y + flumeR*0.95, Z: p.Z},
			tan, flumeR+flumeThick*1.1, 0.032, 14, 6,
		)
		// White steel support pedestal column down to anchor plate.
		parts.steelFrame.addCylinder(
			math3d.Vec3{X: p.X, Y: 0.02, Z: p.Z},
			math3d.Vec3{X: p.X, Y: p.Y - flumeThick*0.5, Z: p.Z},
			postR*1.25, postR*1.1, 10, true, true,
		)
		msldsAnchorPlate(parts, p.X, p.Z, postR*5.0, 0.028)
	}

	// 5. Translucent turquoise water flow sheen ribbon cascading down the inner flume bed.
	waterSpine := make([]math3d.Vec3, nSamples+2)
	waterUps := make([]math3d.Vec3, nSamples+2)
	for i := 0; i < nSamples; i++ {
		// Subtle ripple modulation along the water flow.
		ripple := float32(math.Sin(float64(i)*0.75)) * 0.004
		waterSpine[i] = math3d.Vec3{X: spine[i].X, Y: spine[i].Y + 0.006 + ripple, Z: spine[i].Z}
		waterUps[i] = ups[i]
	}
	// Cascading splashdown water tongue extending slightly past the pool-edge exit lip.
	lastPt := spine[nSamples-1]
	waterSpine[nSamples] = math3d.Vec3{X: lastPt.X, Y: lastPt.Y - 0.04, Z: lastPt.Z + 0.14}
	waterUps[nSamples] = math3d.Vec3{Y: 1}
	waterSpine[nSamples+1] = math3d.Vec3{X: lastPt.X, Y: lastPt.Y - 0.13, Z: lastPt.Z + 0.26}
	waterUps[nSamples+1] = math3d.Vec3{Y: 1}

	waterProfile := msldsWaterRibbonProfile(flumeR, 0.012, 8)
	parts.waterSheen.addProfileSweep(waterSpine, waterUps, waterProfile, true)
}

func msldsMinF32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func msldsPalette(style string, rng *msldsRNG) (primaryCol, accentCol, frameCol math3d.Vec4) {
	switch style {
	case "classic":
		// Classic neighborhood park steel frame colors (emerald green, cobalt blue, crimson red).
		frameOptions := []math3d.Vec4{
			{X: 0.10, Y: 0.42, Z: 0.24, W: 1}, // park emerald green
			{X: 0.12, Y: 0.34, Z: 0.68, W: 1}, // playground cobalt blue
			{X: 0.74, Y: 0.16, Z: 0.14, W: 1}, // vintage crimson red
		}
		frameCol = frameOptions[rng.intn(len(frameOptions))]
		primaryCol = math3d.Vec4{X: 0.94, Y: 0.74, Z: 0.08, W: 1} // safety yellow
		accentCol = math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.10, W: 1}  // yellow top bumper bar
	case "spiral":
		// Bright primary-colored molded polyethylene tube & contrasting flange/roof palette.
		type pair struct {
			primary math3d.Vec4
			accent  math3d.Vec4
			frame   math3d.Vec4
		}
		palettes := []pair{
			{
				primary: math3d.Vec4{X: 0.96, Y: 0.74, Z: 0.06, W: 1}, // bright yellow spiral tube
				accent:  math3d.Vec4{X: 0.82, Y: 0.14, Z: 0.14, W: 1}, // crimson flanges & canopy
				frame:   math3d.Vec4{X: 0.10, Y: 0.36, Z: 0.72, W: 1}, // royal blue steel posts
			},
			{
				primary: math3d.Vec4{X: 0.10, Y: 0.44, Z: 0.84, W: 1}, // bright blue spiral tube
				accent:  math3d.Vec4{X: 0.96, Y: 0.76, Z: 0.08, W: 1}, // yellow flanges & canopy
				frame:   math3d.Vec4{X: 0.78, Y: 0.16, Z: 0.14, W: 1}, // red steel posts
			},
			{
				primary: math3d.Vec4{X: 0.86, Y: 0.18, Z: 0.14, W: 1}, // bright red spiral tube
				accent:  math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.10, W: 1}, // yellow flanges & canopy
				frame:   math3d.Vec4{X: 0.12, Y: 0.48, Z: 0.28, W: 1}, // forest green steel posts
			},
		}
		p := palettes[rng.intn(len(palettes))]
		primaryCol, accentCol, frameCol = p.primary, p.accent, p.frame
	case "water":
		// Resort poolside glossy fiberglass aqua/sky-blue chute with crisp white steel & ribs.
		chuteOptions := []math3d.Vec4{
			{X: 0.10, Y: 0.62, Z: 0.86, W: 1}, // resort cerulean blue
			{X: 0.08, Y: 0.70, Z: 0.72, W: 1}, // tropical aqua teal
			{X: 0.14, Y: 0.50, Z: 0.88, W: 1}, // ocean cobalt
		}
		primaryCol = chuteOptions[rng.intn(len(chuteOptions))]
		accentCol = math3d.Vec4{X: 0.94, Y: 0.96, Z: 0.98, W: 1} // crisp white fiberglass ribs
		frameCol = math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1}  // white powder-coated steel
	}
	return primaryCol, accentCol, frameCol
}

func msldsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msldsBuild(opts msldsOptions) (*scenemodel.Built, msldsReport, error) {
	rng := msldsNewRNG(opts.Seed)
	var parts msldsParts

	switch opts.Style {
	case "classic":
		msldsBuildClassic(&parts, opts, rng)
	case "spiral":
		msldsBuildSpiral(&parts, opts, rng)
	case "water":
		msldsBuildWater(&parts, opts, rng)
	default:
		return nil, msldsReport{}, fmt.Errorf("gen mesh slideset: unknown style %q", opts.Style)
	}

	meshes := []*msldsMesh{
		&parts.chuteSteel,
		&parts.plasticPrimary,
		&parts.plasticAccent,
		&parts.steelFrame,
		&parts.treadDark,
		&parts.timberDeck,
		&parts.waterSheen,
	}

	// Ground cleanly so the lowest vertex sits at y = 0.
	minY := float32(math.Inf(1))
	for _, m := range meshes {
		for _, v := range m.positions {
			if v.Y < minY {
				minY = v.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) {
		for _, m := range meshes {
			for i := range m.positions {
				m.positions[i].Y -= minY
			}
		}
	}

	primaryCol, accentCol, frameCol := msldsPalette(opts.Style, rng)
	primaryRough := float32(0.28)
	if opts.Style == "water" {
		primaryRough = 0.16 // glossy wet-chute fiberglass finish
	}

	specs := []struct {
		mesh *msldsMesh
		mat  scenemodel.Material
	}{
		{
			mesh: &parts.chuteSteel,
			mat: scenemodel.Material{
				Name:      "slide_stainless_steel",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1},
				Roughness: 0.14,
				Metallic:  0.94,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.plasticPrimary,
			mat: scenemodel.Material{
				Name:      "slide_molded_polyethylene",
				BaseColor: primaryCol,
				Roughness: primaryRough,
				Metallic:  0.00,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.plasticAccent,
			mat: scenemodel.Material{
				Name:      "slide_flange_accent",
				BaseColor: accentCol,
				Roughness: 0.30,
				Metallic:  0.00,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.steelFrame,
			mat: scenemodel.Material{
				Name:      "slide_powdercoat_steel",
				BaseColor: frameCol,
				Roughness: 0.36,
				Metallic:  0.55,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.treadDark,
			mat: scenemodel.Material{
				Name:      "slide_nonslip_tread",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1},
				Roughness: 0.78,
				Metallic:  0.18,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.timberDeck,
			mat: scenemodel.Material{
				Name:      "slide_timber_deck",
				BaseColor: math3d.Vec4{X: 0.56, Y: 0.36, Z: 0.20, W: 1},
				Roughness: 0.72,
				Metallic:  0.00,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: &parts.waterSheen,
			mat: scenemodel.Material{
				Name:      "slide_water_sheen",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.76, Z: 0.88, W: 0.56},
				Roughness: 0.08,
				Metallic:  0.05,
				AlphaMode: render3d.AlphaBlend,
			},
		},
	}

	sceneParts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 || len(sp.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(sceneParts))
		sceneParts = append(sceneParts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("slideset")
	if err := root.AddChild(node); err != nil {
		return nil, msldsReport{}, fmt.Errorf("gen mesh slideset: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"slideset": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "slideset",
			Parts:  sceneParts,
		}},
		Meshes:    len(sceneParts),
		Materials: len(sceneParts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sp := range sceneParts {
		totalVerts += len(sp.Mesh.Positions)
		totalTris += len(sp.Mesh.Indices) / 3
		for _, v := range sp.Mesh.Positions {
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

	rep := msldsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Steps:     opts.Steps,
		Waves:     opts.Waves,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(sceneParts),
		BoundsMin: msldsCleanVec3(bMin),
		BoundsMax: msldsCleanVec3(bMax),
	}
	return built, rep, nil
}

func msldsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshslideset-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}

func msldsWriteGLB(outPath string, opts msldsOptions) (msldsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msldsReport{}, errors.New("gen mesh slideset: output path is required")
	}
	built, rep, err := msldsBuild(opts)
	if err != nil {
		return msldsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msldsReport{}, fmt.Errorf("gen mesh slideset: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msldsReport{}, fmt.Errorf("gen mesh slideset: mkdir: %w", err)
	}
	if err := msldsWriteFileAtomic(outPath, glbBytes); err != nil {
		return msldsReport{}, fmt.Errorf("gen mesh slideset: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
