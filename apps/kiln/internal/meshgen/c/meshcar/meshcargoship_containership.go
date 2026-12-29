package meshcar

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
	mcntsDefaultStyle  = "panamax"
	mcntsDefaultWidth  = 32.0
	mcntsDefaultDepth  = 180.0
	mcntsDefaultHeight = 42.0
	mcntsDefaultStacks = 3
	mcntsDefaultLit    = false
	mcntsDefaultSeed   = int64(1)

	mcntsMinStacks = 0
	mcntsMaxStacks = 5
)

// mcntsCommand builds the panamax, feeder and handysize-bulk styles of kiln gen mesh cargoship, the models kiln gen mesh containership made before it was merged into cargoship.
var mcntsCommand = &clikit.Command{
	Name:   "meshcargoship",
	Define: mcntsDefine,
}

type mcntsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Stacks int
	Lit    bool
	Seed   int64
}

type mcntsReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stacks    int        `json:"stacks"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mcntsResult struct {
	clikit.Result
	mcntsReport
}

func mcntsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		stacks  int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcntsDefaultStyle, "freighter `style`: panamax, feeder, or bulk")
	fs.Float64Var(&width, "width", mcntsDefaultWidth, "hull beam `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mcntsDefaultDepth, "overall ship length `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mcntsDefaultHeight, "overall vessel `height` in meters (> 0)")
	fs.IntVar(&stacks, "stacks", mcntsDefaultStacks, "ISO container stack height `tiers` (0..5)")
	fs.BoolVar(&lit, "lit", mcntsDefaultLit, "enable glowing bridge windows, deck floodlights, and navigation lights")
	fs.Int64Var(&seed, "seed", mcntsDefaultSeed, "deterministic PRNG `seed` for container color and stack variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cargoship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cargoship needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "panamax", "feeder", "bulk":
		default:
			return clikit.Usagef("-style must be panamax, feeder, or bulk, got %q", style)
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
		if stacks < mcntsMinStacks || stacks > mcntsMaxStacks {
			return clikit.Usagef("-stacks must be in [%d, %d], got %d", mcntsMinStacks, mcntsMaxStacks, stacks)
		}

		opts := mcntsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Stacks: stacks,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mcntsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcntsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcargoship"},
			mcntsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, stacks=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stacks, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mcntsRNG provides deterministic pseudo-random numbers without touching global state.
type mcntsRNG struct {
	state uint64
}

func mcntsNewRNG(seed int64) *mcntsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcntsRNG{state: s}
}

func (r *mcntsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcntsRNG) float01() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mcntsRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

type mcntsVec3 struct {
	x, y, z float64
}

func mcntsAdd(a, b mcntsVec3) mcntsVec3           { return mcntsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcntsSub(a, b mcntsVec3) mcntsVec3           { return mcntsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcntsScale(a mcntsVec3, s float64) mcntsVec3 { return mcntsVec3{a.x * s, a.y * s, a.z * s} }
func mcntsDot(a, b mcntsVec3) float64             { return a.x*b.x + a.y*b.y + a.z*b.z }

func mcntsCross(a, b mcntsVec3) mcntsVec3 {
	return mcntsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcntsLen(a mcntsVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mcntsNorm(a mcntsVec3) mcntsVec3 {
	l := mcntsLen(a)
	if l < 1e-12 {
		return mcntsVec3{0, 1, 0}
	}
	return mcntsVec3{a.x / l, a.y / l, a.z / l}
}

func mcntsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcntsSmoothstep(edge0, edge1, x float64) float64 {
	if math.Abs(edge1-edge0) < 1e-12 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := mcntsClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func mcntsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mcntsOrthonormalBasis(axis mcntsVec3) (mcntsVec3, mcntsVec3, mcntsVec3) {
	w := mcntsNorm(axis)
	ref := mcntsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcntsVec3{1, 0, 0}
	}
	u := mcntsNorm(mcntsCross(ref, w))
	v := mcntsCross(w, u)
	return u, v, w
}

type mcntsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcntsSubmesh) addVertex(p, n mcntsVec3, u, v float64) uint32 {
	nn := mcntsNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcntsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcntsSubmesh) addQuadFlat(p0, p1, p2, p3 mcntsVec3, uScale, vScale float64) {
	n := mcntsCross(mcntsSub(p1, p0), mcntsSub(p2, p0))
	if mcntsLen(n) < 1e-12 {
		n = mcntsCross(mcntsSub(p2, p0), mcntsSub(p3, p0))
		if mcntsLen(n) < 1e-12 {
			return
		}
	}
	nn := mcntsNorm(n)
	du := mcntsLen(mcntsSub(p1, p0)) * uScale
	dv := mcntsLen(mcntsSub(p3, p0)) * vScale
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, du, 0)
	i2 := s.addVertex(p2, nn, du, dv)
	i3 := s.addVertex(p3, nn, 0, dv)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mcntsSubmesh) addTriFlat(p0, p1, p2 mcntsVec3, uvScale float64) {
	n := mcntsCross(mcntsSub(p1, p0), mcntsSub(p2, p0))
	if mcntsLen(n) < 1e-12 {
		return
	}
	nn := mcntsNorm(n)
	e1 := mcntsSub(p1, p0)
	e2 := mcntsSub(p2, p0)
	uAxis := mcntsNorm(e1)
	vAxis := mcntsNorm(mcntsCross(nn, uAxis))
	i0 := s.addVertex(p0, nn, 0, 0)
	i1 := s.addVertex(p1, nn, mcntsDot(e1, uAxis)*uvScale, mcntsDot(e1, vAxis)*uvScale)
	i2 := s.addVertex(p2, nn, mcntsDot(e2, uAxis)*uvScale, mcntsDot(e2, vAxis)*uvScale)
	s.addTri(i0, i1, i2)
}

// addBox adds an axis-aligned box with outward normals and box-projected UVs.
func (s *mcntsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addOrientedBox(mcntsVec3{cx, cy, cz}, mcntsVec3{1, 0, 0}, mcntsVec3{0, 1, 0}, mcntsVec3{0, 0, 1}, sx, sy, sz)
}

// addOrientedBox adds a box defined by center, orthonormal axes (ax, ay, az), and full dimensions (sx, sy, sz).
func (s *mcntsSubmesh) addOrientedBox(c, ax, ay, az mcntsVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	pt := func(dx, dy, dz float64) mcntsVec3 {
		return mcntsAdd(c, mcntsAdd(mcntsScale(ax, dx), mcntsAdd(mcntsScale(ay, dy), mcntsScale(az, dz))))
	}
	c000 := pt(-hx, -hy, -hz)
	c100 := pt(+hx, -hy, -hz)
	c110 := pt(+hx, +hy, -hz)
	c010 := pt(-hx, +hy, -hz)
	c001 := pt(-hx, -hy, +hz)
	c101 := pt(+hx, -hy, +hz)
	c111 := pt(+hx, +hy, +hz)
	c011 := pt(-hx, +hy, +hz)

	// +Z, -Z, +X, -X, +Y, -Y faces (CCW outward).
	s.addQuadFlat(c001, c101, c111, c011, 0.25, 0.25)
	s.addQuadFlat(c100, c000, c010, c110, 0.25, 0.25)
	s.addQuadFlat(c101, c100, c110, c111, 0.25, 0.25)
	s.addQuadFlat(c000, c001, c011, c010, 0.25, 0.25)
	s.addQuadFlat(c011, c111, c110, c010, 0.25, 0.25)
	s.addQuadFlat(c000, c100, c101, c001, 0.25, 0.25)
}

// addFrustum adds a smooth cylinder/frustum/cone from p0 (radius r0) to p1 (radius r1).
func (s *mcntsSubmesh) addFrustum(p0, p1 mcntsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcntsSub(p1, p0)
	length := mcntsLen(axis)
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	uAxis, vAxis, wAxis := mcntsOrthonormalBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mcntsAdd(mcntsScale(uAxis, ca), mcntsScale(vAxis, sa))
		n := mcntsNorm(mcntsAdd(radDir, mcntsScale(wAxis, slope)))
		q0 := mcntsAdd(p0, mcntsScale(radDir, r0))
		q1 := mcntsAdd(p1, mcntsScale(radDir, r1))
		ring0[i] = s.addVertex(q0, n, t, 0)
		ring1[i] = s.addVertex(q1, n, t, length*0.25)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mcntsScale(wAxis, -1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mcntsAdd(mcntsScale(uAxis, ca), mcntsScale(vAxis, sa))
			q := mcntsAdd(p0, mcntsScale(radDir, r0))
			cRing[i] = s.addVertex(q, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, cRing[i+1], cRing[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := wAxis
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mcntsAdd(mcntsScale(uAxis, ca), mcntsScale(vAxis, sa))
			q := mcntsAdd(p1, mcntsScale(radDir, r1))
			cRing[i] = s.addVertex(q, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, cRing[i], cRing[i+1])
		}
	}
}

// addEllipsoid adds a smooth UV ellipsoid centered at c with semi-axes (rx, ry, rz).
func (s *mcntsSubmesh) addEllipsoid(c mcntsVec3, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 {
		return
	}
	if stacks < 6 {
		stacks = 6
	}
	if slices < 8 {
		slices = 8
	}
	rings := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		rings[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			p := mcntsVec3{
				x: c.x + rx*nx,
				y: c.y + ry*ny,
				z: c.z + rz*nz,
			}
			n := mcntsNorm(mcntsVec3{x: nx / rx, y: ny / ry, z: nz / rz})
			rings[i][j] = s.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			cIdx := rings[i+1][j+1]
			d := rings[i+1][j]
			if i > 0 {
				s.addTri(a, cIdx, b)
			}
			if i < stacks-1 {
				s.addTri(a, d, cIdx)
			}
		}
	}
}

type mcntsMeshes struct {
	hullUpper      mcntsSubmesh
	hullLower      mcntsSubmesh
	deck           mcntsSubmesh
	superstructure mcntsSubmesh
	funnel         mcntsSubmesh
	steelDark      mcntsSubmesh
	brass          mcntsSubmesh
	boxBlue        mcntsSubmesh
	boxRed         mcntsSubmesh
	boxOchre       mcntsSubmesh
	boxGreen       mcntsSubmesh
	glass          mcntsSubmesh
	lightWhite     mcntsSubmesh
	lightPort      mcntsSubmesh
	lightStarboard mcntsSubmesh
}

// mcntsHullSpec captures derived hull dimensions for a given style.
type mcntsHullSpec struct {
	W          float64 // beam (X)
	L          float64 // overall length (Z)
	H          float64 // overall height budget (Y)
	hullH      float64 // main deck height above keel (y=0)
	wlY        float64 // waterline / anti-fouling boot height
	fcastRise  float64 // forecastle rise at bow
	superZ     float64 // center Z of aft superstructure
	superLen   float64 // Z length of superstructure base
	superDecks int     // number of accommodation decks
	bridgeY    float64 // Y height of navigation bridge deck
}

func mcntsMakeHullSpec(opts mcntsOptions) mcntsHullSpec {
	w, l, h := opts.Width, opts.Depth, opts.Height
	spec := mcntsHullSpec{
		W: w,
		L: l,
		H: h,
	}
	switch opts.Style {
	case "feeder":
		spec.hullH = h * 0.30
		spec.wlY = spec.hullH * 0.44
		spec.fcastRise = spec.hullH * 0.18
		spec.superZ = -l * 0.34
		spec.superLen = l * 0.14
		spec.superDecks = 4
		spec.bridgeY = spec.hullH + h*0.36
	case "bulk":
		spec.hullH = h * 0.34
		spec.wlY = spec.hullH * 0.46
		spec.fcastRise = spec.hullH * 0.16
		spec.superZ = -l * 0.36
		spec.superLen = l * 0.13
		spec.superDecks = 4
		spec.bridgeY = spec.hullH + h*0.35
	default: // panamax
		spec.hullH = h * 0.33
		spec.wlY = spec.hullH * 0.44
		spec.fcastRise = spec.hullH * 0.16
		spec.superZ = -l * 0.25
		spec.superLen = l * 0.115
		spec.superDecks = 5
		spec.bridgeY = spec.hullH + h*0.44
	}
	return spec
}

// mcntsStation defines half-beams and heights at longitudinal parameter u in [0, 1] (0=stern, 1=bow).
type mcntsStation struct {
	z      float64
	yKeel  float64
	yBilge float64
	yWL    float64
	yDeck  float64
	bKeel  float64
	bBilge float64
	bWL    float64
	bDeck  float64
}

func mcntsEvalStation(spec mcntsHullSpec, style string, u float64) mcntsStation {
	halfW := spec.W * 0.5
	z := (u - 0.5) * spec.L

	// Deck half-beam profile: transom stern, parallel midbody, flared pointed bow.
	sternFrac := 0.62
	if style == "bulk" {
		sternFrac = 0.58
	}
	var bDeck float64
	switch {
	case u < 0.20:
		t := mcntsSmoothstep(0.0, 0.20, u)
		bDeck = halfW * mcntsLerp(sternFrac, 1.0, t)
	case u <= 0.72:
		bDeck = halfW
	default:
		t := (u - 0.72) / 0.28
		// Full convex bow flare near deck.
		bDeck = halfW * math.Pow(math.Max(0, 1.0-math.Pow(t, 1.85)), 0.72)
		if bDeck < halfW*0.02 {
			bDeck = halfW * 0.02
		}
	}

	// Waterline half-beam: finer bow entry and narrower stern counter than deck.
	var bWL float64
	switch {
	case u < 0.22:
		t := mcntsSmoothstep(0.0, 0.22, u)
		bWL = halfW * mcntsLerp(0.24, 1.0, t)
	case u <= 0.70:
		bWL = halfW
	default:
		t := (u - 0.70) / 0.30
		bWL = halfW * math.Pow(math.Max(0, 1.0-math.Pow(t, 1.45)), 0.85)
		if bWL < halfW*0.015 {
			bWL = halfW * 0.015
		}
	}
	if bWL > bDeck {
		bWL = bDeck
	}

	// Bilge and flat keel half-beam.
	bBilge := bWL * 0.94
	keelFactor := 0.82
	if u < 0.22 {
		keelFactor = mcntsLerp(0.18, 0.82, mcntsSmoothstep(0.0, 0.22, u))
	} else if u > 0.72 {
		keelFactor = mcntsLerp(0.82, 0.15, mcntsSmoothstep(0.72, 1.0, u))
	}
	bKeel := bWL * keelFactor

	// Keel bottom rises at stern counter and slightly at bow forefoot, flat at y=0 midship.
	yKeel := 0.0
	if u < 0.15 {
		t := 1.0 - mcntsSmoothstep(0.0, 0.15, u)
		yKeel = spec.wlY * 0.78 * t * t
	} else if u > 0.92 {
		t := mcntsSmoothstep(0.92, 1.0, u)
		yKeel = spec.wlY * 0.35 * t * t
	}

	yBilge := yKeel + (spec.wlY-yKeel)*0.28
	yWL := spec.wlY
	if yWL < yBilge+0.02*spec.hullH {
		yWL = yBilge + 0.02*spec.hullH
	}

	// Main deck sheer with raised forecastle at bow.
	yDeck := spec.hullH
	if u > 0.84 {
		yDeck += spec.fcastRise * mcntsSmoothstep(0.84, 0.94, u)
	}

	return mcntsStation{
		z:      z,
		yKeel:  yKeel,
		yBilge: yBilge,
		yWL:    yWL,
		yDeck:  yDeck,
		bKeel:  bKeel,
		bBilge: bBilge,
		bWL:    bWL,
		bDeck:  bDeck,
	}
}

// mcntsBuildHull lofts the parametric ship hull split cleanly at the waterline,
// with flat keel resting at y = 0, closed transom, closed stem, and main deck.
func mcntsBuildHull(ms *mcntsMeshes, spec mcntsHullSpec, style string) {
	const nStations = 28
	sts := make([]mcntsStation, nStations+1)
	for i := 0; i <= nStations; i++ {
		u := float64(i) / float64(nStations)
		sts[i] = mcntsEvalStation(spec, style, u)
	}

	for i := 0; i < nStations; i++ {
		a := sts[i]
		b := sts[i+1]

		// Flat bottom keel plate (outward normal -Y).
		ms.hullLower.addQuadFlat(
			mcntsVec3{-a.bKeel, a.yKeel, a.z},
			mcntsVec3{+a.bKeel, a.yKeel, a.z},
			mcntsVec3{+b.bKeel, b.yKeel, b.z},
			mcntsVec3{-b.bKeel, b.yKeel, b.z},
			0.1, 0.1,
		)

		// Starboard (-X) and Port (+X) hull plating strips.
		// Lower bilge turn: keel -> bilge (hullLower).
		ms.hullLower.addQuadFlat(
			mcntsVec3{+a.bKeel, a.yKeel, a.z},
			mcntsVec3{+a.bBilge, a.yBilge, a.z},
			mcntsVec3{+b.bBilge, b.yBilge, b.z},
			mcntsVec3{+b.bKeel, b.yKeel, b.z},
			0.1, 0.1,
		)
		ms.hullLower.addQuadFlat(
			mcntsVec3{-a.bBilge, a.yBilge, a.z},
			mcntsVec3{-a.bKeel, a.yKeel, a.z},
			mcntsVec3{-b.bKeel, b.yKeel, b.z},
			mcntsVec3{-b.bBilge, b.yBilge, b.z},
			0.1, 0.1,
		)

		// Lower side: bilge -> waterline (hullLower).
		ms.hullLower.addQuadFlat(
			mcntsVec3{+a.bBilge, a.yBilge, a.z},
			mcntsVec3{+a.bWL, a.yWL, a.z},
			mcntsVec3{+b.bWL, b.yWL, b.z},
			mcntsVec3{+b.bBilge, b.yBilge, b.z},
			0.1, 0.1,
		)
		ms.hullLower.addQuadFlat(
			mcntsVec3{-a.bWL, a.yWL, a.z},
			mcntsVec3{-a.bBilge, a.yBilge, a.z},
			mcntsVec3{-b.bBilge, b.yBilge, b.z},
			mcntsVec3{-b.bWL, b.yWL, b.z},
			0.1, 0.1,
		)

		// Upper freeboard: waterline -> main deck (hullUpper).
		ms.hullUpper.addQuadFlat(
			mcntsVec3{+a.bWL, a.yWL, a.z},
			mcntsVec3{+a.bDeck, a.yDeck, a.z},
			mcntsVec3{+b.bDeck, b.yDeck, b.z},
			mcntsVec3{+b.bWL, b.yWL, b.z},
			0.1, 0.1,
		)
		ms.hullUpper.addQuadFlat(
			mcntsVec3{-a.bDeck, a.yDeck, a.z},
			mcntsVec3{-a.bWL, a.yWL, a.z},
			mcntsVec3{-b.bWL, b.yWL, b.z},
			mcntsVec3{-b.bDeck, b.yDeck, b.z},
			0.1, 0.1,
		)

		// Main deck surface (outward normal +Y).
		ms.deck.addQuadFlat(
			mcntsVec3{-a.bDeck, a.yDeck, a.z},
			mcntsVec3{-b.bDeck, b.yDeck, b.z},
			mcntsVec3{+b.bDeck, b.yDeck, b.z},
			mcntsVec3{+a.bDeck, a.yDeck, a.z},
			0.1, 0.1,
		)

		// Gunwale / bulwark coaming along port and starboard edges.
		bulwarkH := spec.hullH * 0.08
		bulwarkT := spec.W * 0.022
		if a.bDeck > bulwarkT*2 && b.bDeck > bulwarkT*2 {
			// Port (+X) outer bulwark wall.
			ms.hullUpper.addQuadFlat(
				mcntsVec3{+a.bDeck, a.yDeck, a.z},
				mcntsVec3{+a.bDeck, a.yDeck + bulwarkH, a.z},
				mcntsVec3{+b.bDeck, b.yDeck + bulwarkH, b.z},
				mcntsVec3{+b.bDeck, b.yDeck, b.z},
				0.15, 0.15,
			)
			// Port inner bulwark wall.
			ms.hullUpper.addQuadFlat(
				mcntsVec3{+a.bDeck - bulwarkT, a.yDeck + bulwarkH, a.z},
				mcntsVec3{+a.bDeck - bulwarkT, a.yDeck, a.z},
				mcntsVec3{+b.bDeck - bulwarkT, b.yDeck, b.z},
				mcntsVec3{+b.bDeck - bulwarkT, b.yDeck + bulwarkH, b.z},
				0.15, 0.15,
			)
			// Port bulwark cap.
			ms.hullUpper.addQuadFlat(
				mcntsVec3{+a.bDeck - bulwarkT, a.yDeck + bulwarkH, a.z},
				mcntsVec3{+b.bDeck - bulwarkT, b.yDeck + bulwarkH, b.z},
				mcntsVec3{+b.bDeck, b.yDeck + bulwarkH, b.z},
				mcntsVec3{+a.bDeck, a.yDeck + bulwarkH, a.z},
				0.15, 0.15,
			)
			// Starboard (-X) outer bulwark wall.
			ms.hullUpper.addQuadFlat(
				mcntsVec3{-a.bDeck, a.yDeck + bulwarkH, a.z},
				mcntsVec3{-a.bDeck, a.yDeck, a.z},
				mcntsVec3{-b.bDeck, b.yDeck, b.z},
				mcntsVec3{-b.bDeck, b.yDeck + bulwarkH, b.z},
				0.15, 0.15,
			)
			// Starboard inner bulwark wall.
			ms.hullUpper.addQuadFlat(
				mcntsVec3{-a.bDeck + bulwarkT, a.yDeck, a.z},
				mcntsVec3{-a.bDeck + bulwarkT, a.yDeck + bulwarkH, a.z},
				mcntsVec3{-b.bDeck + bulwarkT, b.yDeck + bulwarkH, b.z},
				mcntsVec3{-b.bDeck + bulwarkT, b.yDeck, b.z},
				0.15, 0.15,
			)
			// Starboard bulwark cap.
			ms.hullUpper.addQuadFlat(
				mcntsVec3{-a.bDeck, a.yDeck + bulwarkH, a.z},
				mcntsVec3{-b.bDeck, b.yDeck + bulwarkH, b.z},
				mcntsVec3{-b.bDeck + bulwarkT, b.yDeck + bulwarkH, b.z},
				mcntsVec3{-a.bDeck + bulwarkT, a.yDeck + bulwarkH, a.z},
				0.15, 0.15,
			)
		}
	}

	// Close stern transom (u = 0, outward normal -Z).
	st0 := sts[0]
	ms.hullLower.addQuadFlat(
		mcntsVec3{+st0.bKeel, st0.yKeel, st0.z},
		mcntsVec3{-st0.bKeel, st0.yKeel, st0.z},
		mcntsVec3{-st0.bBilge, st0.yBilge, st0.z},
		mcntsVec3{+st0.bBilge, st0.yBilge, st0.z},
		0.1, 0.1,
	)
	ms.hullLower.addQuadFlat(
		mcntsVec3{+st0.bBilge, st0.yBilge, st0.z},
		mcntsVec3{-st0.bBilge, st0.yBilge, st0.z},
		mcntsVec3{-st0.bWL, st0.yWL, st0.z},
		mcntsVec3{+st0.bWL, st0.yWL, st0.z},
		0.1, 0.1,
	)
	ms.hullUpper.addQuadFlat(
		mcntsVec3{+st0.bWL, st0.yWL, st0.z},
		mcntsVec3{-st0.bWL, st0.yWL, st0.z},
		mcntsVec3{-st0.bDeck, st0.yDeck, st0.z},
		mcntsVec3{+st0.bDeck, st0.yDeck, st0.z},
		0.1, 0.1,
	)

	// Close bow stem (u = 1, outward normal +Z).
	st1 := sts[nStations]
	ms.hullLower.addQuadFlat(
		mcntsVec3{-st1.bKeel, st1.yKeel, st1.z},
		mcntsVec3{+st1.bKeel, st1.yKeel, st1.z},
		mcntsVec3{+st1.bBilge, st1.yBilge, st1.z},
		mcntsVec3{-st1.bBilge, st1.yBilge, st1.z},
		0.1, 0.1,
	)
	ms.hullLower.addQuadFlat(
		mcntsVec3{-st1.bBilge, st1.yBilge, st1.z},
		mcntsVec3{+st1.bBilge, st1.yBilge, st1.z},
		mcntsVec3{+st1.bWL, st1.yWL, st1.z},
		mcntsVec3{-st1.bWL, st1.yWL, st1.z},
		0.1, 0.1,
	)
	ms.hullUpper.addQuadFlat(
		mcntsVec3{-st1.bWL, st1.yWL, st1.z},
		mcntsVec3{+st1.bWL, st1.yWL, st1.z},
		mcntsVec3{+st1.bDeck, st1.yDeck, st1.z},
		mcntsVec3{-st1.bDeck, st1.yDeck, st1.z},
		0.1, 0.1,
	)
}

// mcntsBuildBulbousBow adds the signature submerged anti-fouling bulbous bow.
func mcntsBuildBulbousBow(ms *mcntsMeshes, spec mcntsHullSpec) {
	rx := spec.W * 0.085
	ry := spec.wlY * 0.38
	rz := spec.L * 0.042
	cy := math.Max(ry+spec.hullH*0.04, spec.wlY*0.46)
	cz := spec.L*0.5 + rz*0.35
	ms.hullLower.addEllipsoid(mcntsVec3{0, cy, cz}, rx, ry, rz, 10, 14)
	// Transition neck blending bulb into bow stem (bounded by ry so it stays above keel).
	neckR := math.Min(rx, ry) * 0.92
	ms.hullLower.addFrustum(
		mcntsVec3{0, cy, spec.L*0.5 - rz*0.55},
		mcntsVec3{0, cy, cz},
		neckR, neckR*0.82, 12, false, false,
	)
}

// mcntsBuildSternGear adds stern skeg, rudder blade, propeller shaft, and 4-blade bronze propeller.
func mcntsBuildSternGear(ms *mcntsMeshes, spec mcntsHullSpec) {
	skegTop := spec.wlY * 0.72
	skegBot := spec.hullH * 0.04
	skegZ := -spec.L * 0.44
	skegLen := spec.L * 0.08
	ms.hullLower.addBox(0, (skegTop+skegBot)*0.5, skegZ, spec.W*0.055, skegTop-skegBot, skegLen)

	// Rudder blade behind propeller.
	rudderZ := -spec.L * 0.485
	rudderH := spec.wlY * 0.54
	rudderY := skegBot + rudderH*0.5 + spec.hullH*0.02
	ms.hullLower.addBox(0, rudderY, rudderZ, spec.W*0.032, rudderH, spec.L*0.024)

	// Propeller shaft & hub with guaranteed keel clearance (y > 0).
	hubR := math.Min(spec.W*0.024, spec.wlY*0.09)
	bladeLen := math.Min(spec.wlY*0.22, spec.W*0.085)
	minPropY := hubR + bladeLen + spec.hullH*0.05
	propY := math.Max(skegBot+spec.wlY*0.38, minPropY)
	propZ := -spec.L * 0.462
	shaftR := hubR * 0.65
	ms.steelDark.addFrustum(
		mcntsVec3{0, propY, propZ + spec.L*0.03},
		mcntsVec3{0, propY, propZ},
		shaftR, shaftR*0.85, 10, true, true,
	)
	ms.brass.addEllipsoid(mcntsVec3{0, propY, propZ - hubR*0.4}, hubR, hubR, hubR*1.4, 8, 10)

	// 4 pitched propeller blades.
	bladeW := bladeLen * 0.42
	bladeT := bladeLen * 0.08
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mcntsVec3{ca, sa, 0}
		tanDir := mcntsVec3{-sa, ca, 0}
		// Pitch blade ~30 deg around radial axis.
		pitchC, pitchS := math.Cos(0.52), math.Sin(0.52)
		ax := mcntsAdd(mcntsScale(tanDir, pitchC), mcntsScale(mcntsVec3{0, 0, 1}, pitchS))
		az := mcntsAdd(mcntsScale(tanDir, -pitchS), mcntsScale(mcntsVec3{0, 0, 1}, pitchC))
		center := mcntsAdd(mcntsVec3{0, propY, propZ}, mcntsScale(radDir, hubR+bladeLen*0.45))
		ms.brass.addOrientedBox(center, ax, radDir, az, bladeW, bladeLen, bladeT)
	}
}

// mcntsBuildForecastle adds the bow breakwater, anchor windlasses, stockless anchors, and foremast.
func mcntsBuildForecastle(ms *mcntsMeshes, spec mcntsHullSpec) {
	fcastY := spec.hullH + spec.fcastRise
	// V-shaped wave breakwater behind forecastle deck.
	bwZ := spec.L * 0.39
	bwH := spec.hullH * 0.24
	bwSpan := spec.W * 0.34
	bwThick := spec.L * 0.008
	for _, sign := range []float64{-1, 1} {
		p0 := mcntsVec3{0, fcastY + bwH*0.5, bwZ + spec.L*0.02}
		p1 := mcntsVec3{sign * bwSpan, fcastY + bwH*0.5, bwZ}
		dir := mcntsNorm(mcntsSub(p1, p0))
		segLen := mcntsLen(mcntsSub(p1, p0))
		mid := mcntsScale(mcntsAdd(p0, p1), 0.5)
		ay := mcntsVec3{0, 1, 0}
		az := mcntsNorm(mcntsCross(dir, ay))
		ms.hullUpper.addOrientedBox(mid, dir, ay, az, segLen, bwH, bwThick)
	}

	// Twin anchor windlasses and mooring bollards on forecastle.
	windZ := spec.L * 0.435
	for _, sign := range []float64{-1, 1} {
		wx := sign * spec.W * 0.12
		ms.steelDark.addBox(wx, fcastY+spec.hullH*0.05, windZ, spec.W*0.07, spec.hullH*0.10, spec.L*0.018)
		ms.steelDark.addFrustum(
			mcntsVec3{wx - spec.W*0.045, fcastY + spec.hullH*0.08, windZ},
			mcntsVec3{wx + spec.W*0.045, fcastY + spec.hullH*0.08, windZ},
			spec.hullH*0.045, spec.hullH*0.045, 10, true, true,
		)
		// Twin mooring bollards.
		for _, dz := range []float64{-0.014, 0.016} {
			bx := sign * spec.W * 0.16
			bz := spec.L * (0.42 + dz)
			ms.steelDark.addFrustum(
				mcntsVec3{bx, fcastY, bz},
				mcntsVec3{bx, fcastY + spec.hullH*0.075, bz},
				spec.W*0.014, spec.W*0.016, 8, true, true,
			)
		}

		// Stockless anchor tucked against bow side plating.
		stBow := mcntsEvalStation(spec, "", 0.90)
		ax := sign * (stBow.bDeck*0.92 + spec.W*0.012)
		ay := spec.hullH * 0.82
		az := stBow.z
		ms.steelDark.addBox(ax, ay, az, spec.W*0.022, spec.hullH*0.14, spec.L*0.012)
		ms.steelDark.addBox(ax, ay-spec.hullH*0.06, az, spec.W*0.032, spec.hullH*0.05, spec.L*0.024)
	}

	// Foremast with forward masthead navigation light.
	mastZ := spec.L * 0.465
	mastH := spec.H * 0.24
	ms.superstructure.addFrustum(
		mcntsVec3{0, fcastY, mastZ},
		mcntsVec3{0, fcastY + mastH, mastZ},
		spec.W*0.018, spec.W*0.008, 10, true, true,
	)
	// Foremast cross-yard.
	yardY := fcastY + mastH*0.76
	ms.superstructure.addBox(0, yardY, mastZ, spec.W*0.14, spec.W*0.012, spec.W*0.012)
	// Forward white masthead light.
	lightR := math.Max(spec.W*0.016, 0.28)
	ms.lightWhite.addBox(0, fcastY+mastH+lightR*0.6, mastZ, lightR, lightR*1.2, lightR)
}

// mcntsBuildSuperstructure constructs the multi-deck white aft accommodation tower,
// cantilevered navigation bridge wings, panoramic bridge windows, radar mast,
// deck floodlights, and port/starboard navigation sidelights.
func mcntsBuildSuperstructure(ms *mcntsMeshes, spec mcntsHullSpec, style string) {
	baseY := spec.hullH
	towerH := spec.bridgeY - baseY
	nDecks := spec.superDecks
	deckH := towerH / float64(nDecks)

	baseW := spec.W * 0.86
	if style == "feeder" {
		baseW = spec.W * 0.78
	}
	baseL := spec.superLen

	for d := 0; d < nDecks; d++ {
		t := float64(d) / float64(nDecks)
		tierW := baseW * (1.0 - 0.16*t)
		tierL := baseL * (1.0 - 0.14*t)
		cy := baseY + (float64(d)+0.5)*deckH
		cz := spec.superZ - (baseL-tierL)*0.22

		// Main accommodation block.
		ms.superstructure.addBox(0, cy, cz, tierW, deckH*0.98, tierL)
		// Deck overhang slab.
		ms.deck.addBox(0, baseY+float64(d+1)*deckH, cz, tierW*1.03, deckH*0.08, tierL*1.04)

		// Recessed cabin porthole/window bands on forward (+Z) and aft (-Z) faces.
		winH := deckH * 0.34
		winY := cy + deckH*0.08
		nWin := 6
		winSpan := tierW * 0.78
		winW := (winSpan / float64(nWin)) * 0.58
		for wi := 0; wi < nWin; wi++ {
			wx := -winSpan*0.5 + (float64(wi)+0.5)*(winSpan/float64(nWin))
			ms.glass.addBox(wx, winY, cz+tierL*0.5+0.04, winW, winH, 0.10)
			ms.glass.addBox(wx, winY, cz-tierL*0.5-0.04, winW, winH, 0.10)
		}
		// Side cabin windows.
		for _, sign := range []float64{-1, 1} {
			for si := 0; si < 3; si++ {
				wz := cz - tierL*0.30 + float64(si)*tierL*0.30
				ms.glass.addBox(sign*(tierW*0.5+0.04), winY, wz, 0.10, winH, tierL*0.16)
			}
		}
	}

	// Navigation bridge deck & cantilevered full-beam wings.
	bridgeH := deckH * 1.18
	bridgeBaseY := spec.bridgeY
	bridgeCenterY := bridgeBaseY + bridgeH*0.5
	bridgeZ := spec.superZ + baseL*0.08
	wheelhouseW := baseW * 0.76
	wheelhouseL := baseL * 0.68

	// Wheelhouse core.
	ms.superstructure.addBox(0, bridgeCenterY, bridgeZ, wheelhouseW, bridgeH, wheelhouseL)
	// Bridge roof overhang visor.
	ms.superstructure.addBox(0, bridgeBaseY+bridgeH+bridgeH*0.08, bridgeZ+wheelhouseL*0.04, wheelhouseW*1.06, bridgeH*0.14, wheelhouseL*1.12)

	// Panoramic wrap-around bridge windows.
	panH := bridgeH * 0.44
	panY := bridgeCenterY + bridgeH*0.06
	ms.glass.addBox(0, panY, bridgeZ+wheelhouseL*0.5+0.05, wheelhouseW*0.88, panH, 0.12)
	for _, sign := range []float64{-1, 1} {
		ms.glass.addBox(sign*(wheelhouseW*0.5+0.05), panY, bridgeZ+wheelhouseL*0.06, 0.12, panH, wheelhouseL*0.72)
	}

	// Cantilevered bridge wings extending across full beam (and slightly beyond).
	wingSpan := spec.W * 1.06
	wingL := wheelhouseL * 0.46
	wingZ := bridgeZ + wheelhouseL*0.18
	wingFloorH := bridgeH * 0.24
	wingRailH := bridgeH * 0.42
	ms.superstructure.addBox(0, bridgeBaseY+wingFloorH*0.5, wingZ, wingSpan, wingFloorH, wingL)
	// Front wind dodger along bridge wings.
	ms.superstructure.addBox(0, bridgeBaseY+wingFloorH+wingRailH*0.5, wingZ+wingL*0.5-0.12, wingSpan, wingRailH, 0.24)
	// Wing end caps & diagonal under-wing structural struts.
	for _, sign := range []float64{-1, 1} {
		ms.superstructure.addBox(sign*(wingSpan*0.5-0.12), bridgeBaseY+wingFloorH+wingRailH*0.5, wingZ, 0.24, wingRailH, wingL)
		pInner := mcntsVec3{sign * (wheelhouseW * 0.48), bridgeBaseY - deckH*0.85, wingZ}
		pOuter := mcntsVec3{sign * (wingSpan * 0.44), bridgeBaseY, wingZ}
		ms.superstructure.addFrustum(pInner, pOuter, spec.W*0.016, spec.W*0.014, 8, true, true)
	}

	// Port (+X, red) and Starboard (-X, green) navigation sidelights on bridge wing tips.
	navBox := math.Max(spec.W*0.022, 0.35)
	navY := bridgeBaseY + wingFloorH + wingRailH*0.75
	navZ := wingZ + wingL*0.42
	// Port (+X) red light + dark housing.
	ms.steelDark.addBox(wingSpan*0.5+navBox*0.35, navY, navZ-navBox*0.2, navBox*0.9, navBox*1.1, navBox*1.2)
	ms.lightPort.addBox(wingSpan*0.5+navBox*0.55, navY, navZ+navBox*0.35, navBox*0.65, navBox*0.80, navBox*0.55)
	// Starboard (-X) green light + dark housing.
	ms.steelDark.addBox(-wingSpan*0.5-navBox*0.35, navY, navZ-navBox*0.2, navBox*0.9, navBox*1.1, navBox*1.2)
	ms.lightStarboard.addBox(-wingSpan*0.5-navBox*0.55, navY, navZ+navBox*0.35, navBox*0.65, navBox*0.80, navBox*0.55)

	// Bridge-front deck floodlights illuminating the cargo bays.
	floodY := bridgeBaseY + bridgeH*0.92
	floodZ := bridgeZ + wheelhouseL*0.56
	for _, frac := range []float64{-0.36, -0.14, 0.14, 0.36} {
		fx := wingSpan * frac
		ms.steelDark.addBox(fx, floodY, floodZ-0.14, navBox*0.9, navBox*0.6, navBox*0.5)
		ms.lightWhite.addBox(fx, floodY, floodZ+0.12, navBox*0.75, navBox*0.45, navBox*0.25)
	}

	// Radar mast on bridge roof (reaches near spec.H).
	roofY := bridgeBaseY + bridgeH + bridgeH*0.14
	mastH := math.Max(spec.H-roofY, spec.H*0.14)
	mastZ := bridgeZ - wheelhouseL*0.08
	ms.superstructure.addFrustum(
		mcntsVec3{0, roofY, mastZ},
		mcntsVec3{0, roofY + mastH*0.92, mastZ},
		spec.W*0.030, spec.W*0.012, 10, true, true,
	)
	// Upper and lower radar scanner crossbars.
	for _, frac := range []float64{0.48, 0.74} {
		ry := roofY + mastH*frac
		span := spec.W * (0.24 - 0.08*frac)
		ms.superstructure.addBox(0, ry, mastZ, span, spec.W*0.014, spec.W*0.016)
		// Rotating radar scanner bar.
		ms.steelDark.addBox(0, ry+spec.W*0.018, mastZ+spec.W*0.02, span*0.55, spec.W*0.014, spec.W*0.014)
	}
	// Twin satcom radomes on bridge roof.
	domeR := spec.W * 0.036
	for _, sign := range []float64{-1, 1} {
		dx := sign * wheelhouseW * 0.34
		dz := bridgeZ - wheelhouseL*0.18
		ms.steelDark.addFrustum(
			mcntsVec3{dx, roofY, dz},
			mcntsVec3{dx, roofY + domeR*0.7, dz},
			domeR*0.45, domeR*0.35, 8, true, true,
		)
		ms.superstructure.addEllipsoid(mcntsVec3{dx, roofY + domeR*1.35, dz}, domeR, domeR, domeR, 8, 12)
	}
	// Main masthead white navigation light.
	ms.lightWhite.addBox(0, roofY+mastH*0.96, mastZ, navBox*0.7, navBox*0.9, navBox*0.7)
}

// mcntsBuildFunnelAndLifeboat constructs the bold orange/vermilion funnel casing
// with dark steel exhaust pipes and the aft free-fall lifeboat on its launch ramp.
func mcntsBuildFunnelAndLifeboat(ms *mcntsMeshes, spec mcntsHullSpec, style string) {
	baseY := spec.hullH
	funnelZ := spec.superZ - spec.superLen*0.76
	funnelW := spec.W * 0.22
	funnelL := spec.superLen * 0.42
	funnelH := (spec.bridgeY - baseY) * 1.12
	if style == "panamax" {
		funnelH = (spec.bridgeY - baseY) * 1.08
	}

	// Lower engine casing (white).
	casingH := funnelH * 0.42
	ms.superstructure.addBox(0, baseY+casingH*0.5, funnelZ, funnelW*1.12, casingH, funnelL*1.08)

	// Upper funnel body (orange/vermilion) with raked top.
	upperBase := baseY + casingH
	upperH := funnelH - casingH
	ms.funnel.addBox(0, upperBase+upperH*0.45, funnelZ, funnelW, upperH*0.90, funnelL)
	// Sloped dark steel crown cap.
	capY := upperBase + upperH*0.92
	ms.steelDark.addBox(0, capY, funnelZ, funnelW*1.04, upperH*0.12, funnelL*1.04)

	// Twin exhaust uptake stacks protruding from funnel top.
	for _, sign := range []float64{-1, 1} {
		px := sign * funnelW * 0.22
		ms.steelDark.addFrustum(
			mcntsVec3{px, capY, funnelZ},
			mcntsVec3{px, capY + upperH*0.24, funnelZ - funnelL*0.08},
			funnelW*0.13, funnelW*0.11, 10, false, true,
		)
	}

	// Free-fall lifeboat mounted on inclined stern launch davit.
	lbW := spec.W * 0.11
	lbH := spec.hullH * 0.18
	lbL := spec.L * 0.048
	lbX := spec.W * 0.26
	lbY := baseY + spec.hullH*0.36
	lbZ := funnelZ - funnelL*0.82
	// Launch ramp frame.
	rampDir := mcntsNorm(mcntsVec3{0, -0.45, -1})
	rampUp := mcntsNorm(mcntsCross(mcntsVec3{1, 0, 0}, rampDir))
	ms.steelDark.addOrientedBox(mcntsVec3{lbX, lbY - lbH*0.45, lbZ}, mcntsVec3{1, 0, 0}, rampUp, rampDir, lbW*1.15, lbH*0.24, lbL*1.15)
	// Support legs to deck.
	ms.steelDark.addFrustum(
		mcntsVec3{lbX, baseY, lbZ + lbL*0.22},
		mcntsVec3{lbX, lbY - lbH*0.3, lbZ + lbL*0.22},
		spec.W*0.015, spec.W*0.012, 8, true, true,
	)
	// Lifeboat hull (bright orange).
	ms.funnel.addEllipsoid(mcntsVec3{lbX, lbY + lbH*0.10, lbZ}, lbW*0.5, lbH*0.5, lbL*0.55, 8, 12)
}

// mcntsAddISOContainer adds one corrugated ISO shipping container with end frames.
func mcntsAddISOContainer(sub *mcntsSubmesh, frame *mcntsSubmesh, cx, cy, cz, sx, sy, sz float64) {
	// Main container body.
	sub.addBox(cx, cy, cz, sx, sy, sz)
	// Subtle vertical side corrugation ribs along both X sides.
	ribCount := 4
	ribThick := sx * 0.035
	ribLen := sz * 0.06
	for i := 0; i < ribCount; i++ {
		t := (float64(i) + 0.5) / float64(ribCount)
		rz := cz - sz*0.42 + t*sz*0.84
		sub.addBox(cx+sx*0.5+ribThick*0.4, cy, rz, ribThick, sy*0.88, ribLen)
		sub.addBox(cx-sx*0.5-ribThick*0.4, cy, rz, ribThick, sy*0.88, ribLen)
	}
	// Corner casting / end frame accent bars.
	barT := math.Min(sx, sy) * 0.07
	frame.addBox(cx, cy+sy*0.5-barT*0.4, cz+sz*0.5-barT*0.4, sx*1.01, barT, barT)
	frame.addBox(cx, cy-sy*0.5+barT*0.4, cz+sz*0.5-barT*0.4, sx*1.01, barT, barT)
}

// mcntsBuildContainerBays places hatch coamings, lashing bridges, and multi-tier
// stacked multi-color ISO shipping containers across a Z range [zStart, zEnd].
func mcntsBuildContainerBays(ms *mcntsMeshes, spec mcntsHullSpec, rng *mcntsRNG, zStart, zEnd float64, nBays, maxCols, maxTiers int, style string) {
	if nBays <= 0 || zEnd <= zStart {
		return
	}
	totalLen := zEnd - zStart
	bayPitch := totalLen / float64(nBays)
	boxL := bayPitch * 0.84
	coamingH := spec.hullH * 0.11

	boxSubs := []*mcntsSubmesh{&ms.boxBlue, &ms.boxRed, &ms.boxOchre, &ms.boxGreen}

	// Standard container aspect relative to beam.
	boxW := (spec.W * 0.84) / float64(maxCols)
	boxH := boxW * 1.02
	// Cap stack height so containers do not tower above the bridge sightline.
	maxStackBudget := (spec.bridgeY - spec.hullH - coamingH) * 0.92
	if maxTiers > 0 && boxH*float64(maxTiers) > maxStackBudget && maxStackBudget > 0.5 {
		boxH = maxStackBudget / float64(maxTiers)
	}

	for b := 0; b < nBays; b++ {
		bz := zStart + (float64(b)+0.5)*bayPitch
		u := mcntsClamp((bz/spec.L)+0.5, 0.02, 0.98)
		st := mcntsEvalStation(spec, style, u)
		availW := st.bDeck * 2 * 0.84

		// Raised steel hatch coaming + cover for this bay.
		coamingW := math.Min(availW*1.02, spec.W*0.88)
		ms.deck.addBox(0, spec.hullH+coamingH*0.5, bz, coamingW, coamingH, boxL*1.04)
		ms.steelDark.addBox(0, spec.hullH+coamingH+coamingH*0.08, bz, coamingW*0.98, coamingH*0.16, boxL*1.02)

		// Lashing bridge gantry between bays.
		if b > 0 {
			lashZ := zStart + float64(b)*bayPitch
			lashH := coamingH + boxH*1.35
			if maxTiers == 0 {
				lashH = coamingH * 1.4
			}
			ms.steelDark.addBox(0, spec.hullH+lashH*0.5, lashZ, coamingW*0.96, lashH, bayPitch*0.04)
		}

		if maxTiers <= 0 {
			continue
		}

		// Determine how many container columns fit at this longitudinal station.
		cols := int(math.Floor(availW / (boxW * 1.04)))
		if cols > maxCols {
			cols = maxCols
		}
		if cols < 2 {
			cols = 2
		}
		colPitch := boxW * 1.04
		startX := -float64(cols-1) * colPitch * 0.5
		baseStackY := spec.hullH + coamingH + coamingH*0.16

		// Near the bow, taper max stack height slightly for bridge line-of-sight.
		bayMaxTiers := maxTiers
		if u > 0.78 && bayMaxTiers > 2 {
			bayMaxTiers--
		}

		for c := 0; c < cols; c++ {
			cx := startX + float64(c)*colPitch
			// Realistic variation: inner columns full height, outer/random columns 0..1 tier lower.
			tiers := bayMaxTiers
			if bayMaxTiers > 1 && rng.float01() < 0.30 {
				tiers--
			}
			if (c == 0 || c == cols-1) && bayMaxTiers > 2 && rng.float01() < 0.35 {
				tiers--
			}
			for t := 0; t < tiers; t++ {
				cy := baseStackY + (float64(t)+0.5)*boxH
				sub := boxSubs[rng.intN(len(boxSubs))]
				mcntsAddISOContainer(sub, &ms.steelDark, cx, cy, bz, boxW*0.96, boxH*0.96, boxL*0.96)
			}
		}
	}
}

// mcntsBuildDeckCrane builds a ship-mounted pedestal cargo jib crane at (cx, baseY, cz).
func mcntsBuildDeckCrane(ms *mcntsMeshes, spec mcntsHullSpec, cx, baseY, cz, boomYaw, boomPitch, craneScale float64) {
	pedR := spec.W * 0.052 * craneScale
	pedH := spec.hullH * 0.78 * craneScale
	// Cylindrical steel pedestal.
	ms.steelDark.addFrustum(
		mcntsVec3{cx, baseY, cz},
		mcntsVec3{cx, baseY + pedH, cz},
		pedR*1.12, pedR, 12, true, true,
	)
	// Slewing machinery house (orange/vermilion body + dark cab).
	houseY := baseY + pedH + pedR*1.1
	houseW := pedR * 2.2
	houseH := pedR * 2.1
	houseL := pedR * 2.8
	ms.funnel.addBox(cx, houseY, cz, houseW, houseH, houseL)
	// Operator glass cab window on crane side.
	ms.glass.addBox(cx+houseW*0.42, houseY+houseH*0.10, cz+houseL*0.25, houseW*0.28, houseH*0.45, houseL*0.35)

	// A-frame gantry atop machinery house.
	gantryTop := mcntsVec3{cx, houseY + houseH*1.25, cz - houseL*0.25}
	for _, sign := range []float64{-1, 1} {
		ms.steelDark.addFrustum(
			mcntsVec3{cx + sign*houseW*0.4, houseY + houseH*0.45, cz - houseL*0.25},
			gantryTop,
			pedR*0.22, pedR*0.16, 8, true, true,
		)
	}

	// Luffing lattice/box boom pointing along (boomYaw, boomPitch).
	boomLen := spec.L * 0.145 * craneScale
	cyaw, syaw := math.Cos(boomYaw), math.Sin(boomYaw)
	cpitch, spitch := math.Cos(boomPitch), math.Sin(boomPitch)
	boomDir := mcntsNorm(mcntsVec3{syaw * cpitch, spitch, cyaw * cpitch})
	boomStart := mcntsVec3{cx, houseY + houseH*0.22, cz}
	boomTip := mcntsAdd(boomStart, mcntsScale(boomDir, boomLen))
	boomMid := mcntsScale(mcntsAdd(boomStart, boomTip), 0.5)
	uAx, vAx, wAx := mcntsOrthonormalBasis(boomDir)
	ms.steelDark.addOrientedBox(boomMid, uAx, vAx, wAx, pedR*0.65, pedR*0.75, boomLen)

	// Topping lift cable from gantry top to boom tip.
	ms.steelDark.addFrustum(gantryTop, boomTip, pedR*0.07, pedR*0.07, 6, false, false)

	// Hoist wire + cargo hook block hanging below boom tip.
	hookY := math.Max(baseY+spec.hullH*0.35, boomTip.y-boomLen*0.35)
	hookPos := mcntsVec3{boomTip.x, hookY, boomTip.z}
	ms.steelDark.addFrustum(boomTip, hookPos, pedR*0.06, pedR*0.06, 6, false, false)
	ms.funnel.addBox(hookPos.x, hookPos.y-pedR*0.35, hookPos.z, pedR*0.55, pedR*0.70, pedR*0.35)
}

// mcntsBuildBulkHatches constructs wide raised bulk-carrier cargo hatch coamings,
// ribbed folding steel hatch covers, and 3 deck-mounted jib cranes.
func mcntsBuildBulkHatches(ms *mcntsMeshes, spec mcntsHullSpec) {
	zStart := spec.superZ + spec.superLen*0.78
	zEnd := spec.L * 0.36
	nHatches := 4
	pitch := (zEnd - zStart) / float64(nHatches)
	coamingH := spec.hullH * 0.18
	coverH := spec.hullH * 0.08

	for i := 0; i < nHatches; i++ {
		hz := zStart + (float64(i)+0.5)*pitch
		u := mcntsClamp((hz/spec.L)+0.5, 0.05, 0.95)
		st := mcntsEvalStation(spec, "bulk", u)
		hatchW := st.bDeck * 2 * 0.68
		hatchL := pitch * 0.72

		// Raised steel hatch coaming.
		ms.deck.addBox(0, spec.hullH+coamingH*0.5, hz, hatchW, coamingH, hatchL)
		// Heavy corrugated/ribbed steel hatch cover panels (port & starboard halves).
		coverY := spec.hullH + coamingH + coverH*0.5
		ms.steelDark.addBox(-hatchW*0.245, coverY, hz, hatchW*0.48, coverH, hatchL*1.02)
		ms.steelDark.addBox(+hatchW*0.245, coverY, hz, hatchW*0.48, coverH, hatchL*1.02)
		// Transverse stiffening ribs across cover.
		for r := -2; r <= 2; r++ {
			rz := hz + float64(r)*hatchL*0.18
			ms.steelDark.addBox(0, coverY+coverH*0.55, rz, hatchW*0.96, coverH*0.28, hatchL*0.04)
		}
	}

	// 3 centerline deck-mounted jib cranes between the 4 cargo hatches.
	for i := 1; i < nHatches; i++ {
		cz := zStart + float64(i)*pitch
		yaw := 0.18
		if i%2 == 0 {
			yaw = -0.18
		}
		mcntsBuildDeckCrane(ms, spec, 0, spec.hullH, cz, yaw, 0.42, 1.0)
	}
}

func mcntsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcntsBuildScene(opts mcntsOptions) (*scenemodel.Built, mcntsReport, error) {
	rng := mcntsNewRNG(opts.Seed)
	spec := mcntsMakeHullSpec(opts)
	var ms mcntsMeshes

	// Core maritime hull, bulbous bow, stern gear, forecastle, superstructure & funnel.
	mcntsBuildHull(&ms, spec, opts.Style)
	mcntsBuildBulbousBow(&ms, spec)
	mcntsBuildSternGear(&ms, spec)
	mcntsBuildForecastle(&ms, spec)
	mcntsBuildSuperstructure(&ms, spec, opts.Style)
	mcntsBuildFunnelAndLifeboat(&ms, spec, opts.Style)

	// Style-specific cargo deck arrangement.
	switch opts.Style {
	case "panamax":
		// Forward container bays (between superstructure and forecastle).
		fwdStart := spec.superZ + spec.superLen*0.66
		fwdEnd := spec.L * 0.37
		mcntsBuildContainerBays(&ms, spec, rng, fwdStart, fwdEnd, 6, 7, opts.Stacks, opts.Style)
		// Aft container bay behind the funnel.
		aftStart := -spec.L * 0.46
		aftEnd := spec.superZ - spec.superLen*1.22
		if aftEnd-aftStart > spec.L*0.06 {
			mcntsBuildContainerBays(&ms, spec, rng, aftStart, aftEnd, 1, 5, opts.Stacks, opts.Style)
		}

	case "feeder":
		// Geared coastal feeder: forward container bays flanked by twin tall pedestal cranes.
		fwdStart := spec.superZ + spec.superLen*0.68
		fwdEnd := spec.L * 0.36
		midZ := (fwdStart + fwdEnd) * 0.5
		craneGap := spec.L * 0.055
		// Aft-forward bays and bow-forward bays separated by crane pedestals.
		mcntsBuildContainerBays(&ms, spec, rng, fwdStart, midZ-craneGap*0.5, 2, 5, opts.Stacks, opts.Style)
		mcntsBuildContainerBays(&ms, spec, rng, midZ+craneGap*0.5, fwdEnd, 2, 5, opts.Stacks, opts.Style)
		// Twin tall pedestal deck cargo cranes mounted slightly off-center (port side).
		craneX := spec.W * 0.34
		mcntsBuildDeckCrane(&ms, spec, craneX, spec.hullH, midZ, -0.35, 0.46, 0.95)
		mcntsBuildDeckCrane(&ms, spec, craneX, spec.hullH, fwdStart+spec.L*0.03, -0.25, 0.48, 0.92)

	case "bulk":
		// Ocean bulk-carrier freighter: 4 wide raised steel cargo hatch covers + 3 jib cranes.
		mcntsBuildBulkHatches(&ms, spec)
	}

	// Configure PBR materials (with emissive lighting when -lit is true).
	glassColor := math3d.Vec4{X: 0.06, Y: 0.11, Z: 0.16, W: 1}
	glassEmissive := math3d.Vec3{}
	whiteEmissive := math3d.Vec3{}
	portEmissive := math3d.Vec3{}
	starboardEmissive := math3d.Vec3{}
	if opts.Lit {
		glassColor = math3d.Vec4{X: 0.94, Y: 0.82, Z: 0.52, W: 1}
		glassEmissive = math3d.Vec3{X: 1.85, Y: 1.45, Z: 0.72}
		whiteEmissive = math3d.Vec3{X: 2.50, Y: 2.35, Z: 2.05}
		portEmissive = math3d.Vec3{X: 2.60, Y: 0.22, Z: 0.14}
		starboardEmissive = math3d.Vec3{X: 0.18, Y: 2.55, Z: 0.48}
	}

	type mcntsMatDef struct {
		sub *mcntsSubmesh
		mat scenemodel.Material
	}
	matDefs := []mcntsMatDef{
		{
			sub: &ms.hullUpper,
			mat: scenemodel.Material{
				Name:      "containership_hull_upper",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.14, Z: 0.24, W: 1},
				Roughness: 0.58,
				Metallic:  0.26,
			},
		},
		{
			sub: &ms.hullLower,
			mat: scenemodel.Material{
				Name:      "containership_hull_lower",
				BaseColor: math3d.Vec4{X: 0.48, Y: 0.13, Z: 0.10, W: 1},
				Roughness: 0.65,
				Metallic:  0.12,
			},
		},
		{
			sub: &ms.deck,
			mat: scenemodel.Material{
				Name:      "containership_deck",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.25, W: 1},
				Roughness: 0.72,
				Metallic:  0.28,
			},
		},
		{
			sub: &ms.superstructure,
			mat: scenemodel.Material{
				Name:      "containership_superstructure",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.92, W: 1},
				Roughness: 0.45,
				Metallic:  0.08,
			},
		},
		{
			sub: &ms.funnel,
			mat: scenemodel.Material{
				Name:      "containership_funnel",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.26, Z: 0.08, W: 1},
				Roughness: 0.48,
				Metallic:  0.15,
			},
		},
		{
			sub: &ms.steelDark,
			mat: scenemodel.Material{
				Name:      "containership_steel_dark",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1},
				Roughness: 0.52,
				Metallic:  0.68,
			},
		},
		{
			sub: &ms.brass,
			mat: scenemodel.Material{
				Name:      "containership_brass",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.54, Z: 0.22, W: 1},
				Roughness: 0.32,
				Metallic:  0.88,
			},
		},
		{
			sub: &ms.boxBlue,
			mat: scenemodel.Material{
				Name:      "containership_box_blue",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.48, Z: 0.70, W: 1},
				Roughness: 0.56,
				Metallic:  0.22,
			},
		},
		{
			sub: &ms.boxRed,
			mat: scenemodel.Material{
				Name:      "containership_box_red",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.17, Z: 0.14, W: 1},
				Roughness: 0.58,
				Metallic:  0.22,
			},
		},
		{
			sub: &ms.boxOchre,
			mat: scenemodel.Material{
				Name:      "containership_box_ochre",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.56, Z: 0.14, W: 1},
				Roughness: 0.56,
				Metallic:  0.22,
			},
		},
		{
			sub: &ms.boxGreen,
			mat: scenemodel.Material{
				Name:      "containership_box_green",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.38, Z: 0.22, W: 1},
				Roughness: 0.58,
				Metallic:  0.22,
			},
		},
		{
			sub: &ms.glass,
			mat: scenemodel.Material{
				Name:      "containership_glass",
				BaseColor: glassColor,
				Roughness: 0.14,
				Metallic:  0.15,
				Emissive:  glassEmissive,
			},
		},
		{
			sub: &ms.lightWhite,
			mat: scenemodel.Material{
				Name:      "containership_light_white",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.94, Z: 0.96, W: 1},
				Roughness: 0.22,
				Metallic:  0.08,
				Emissive:  whiteEmissive,
			},
		},
		{
			sub: &ms.lightPort,
			mat: scenemodel.Material{
				Name:      "containership_light_port",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.09, Z: 0.08, W: 1},
				Roughness: 0.24,
				Metallic:  0.08,
				Emissive:  portEmissive,
			},
		},
		{
			sub: &ms.lightStarboard,
			mat: scenemodel.Material{
				Name:      "containership_light_starboard",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.64, Z: 0.20, W: 1},
				Roughness: 0.24,
				Metallic:  0.08,
				Emissive:  starboardEmissive,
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
	node := scene3d.NewNode("containership")
	if err := root.AddChild(node); err != nil {
		return nil, mcntsReport{}, fmt.Errorf("gen mesh cargoship: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"containership": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "containership",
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

	rep := mcntsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Stacks:    opts.Stacks,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcntsCleanVec3(bMin),
		BoundsMax: mcntsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcntsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcargoship-*.tmp")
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

func mcntsWriteGLB(outPath string, opts mcntsOptions) (mcntsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcntsReport{}, errors.New("gen mesh cargoship: output path is required")
	}

	built, rep, err := mcntsBuildScene(opts)
	if err != nil {
		return mcntsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcntsReport{}, fmt.Errorf("gen mesh cargoship: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcntsReport{}, fmt.Errorf("gen mesh cargoship: mkdir: %w", err)
	}
	if err := mcntsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcntsReport{}, fmt.Errorf("gen mesh cargoship: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
