package meshgo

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
	mgotbDefaultStyle  = "goban"
	mgotbDefaultWidth  = 1.10
	mgotbDefaultDepth  = 0.95
	mgotbDefaultHeight = 0.36
	mgotbDefaultStones = true
	mgotbDefaultSeed   = int64(1)

	mgotbGridLines = 19
)

var MeshgoatableCommand = &clikit.Command{
	Name:    "meshgoboard",
	Summary: "Generate procedural East-Asian Go/Weiqi board tables (floor goban, scholar courtyard table, and tournament table)",
	Define:  mgotbDefine,
}

type mgotbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Stones bool
	Seed   int64
}

type mgotbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stones    bool       `json:"stones"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgotbResult struct {
	clikit.Result
	mgotbReport
}

func mgotbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		stones  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgotbDefaultStyle, "Go table `style`: goban, scholar, or tournament")
	fs.Float64Var(&width, "width", mgotbDefaultWidth, "overall footprint `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mgotbDefaultDepth, "overall footprint `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mgotbDefaultHeight, "board or tabletop `height` along +Y in meters (> 0)")
	fs.BoolVar(&stones, "stones", mgotbDefaultStones, "include mid-game black & white biconvex Go stones and stone bowls")
	fs.Int64Var(&seed, "seed", mgotbDefaultSeed, "deterministic PRNG `seed` for mid-game stone layout and subtle placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh goboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh goboard needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mgotbValidStyle(style) {
			return clikit.Usagef("-style must be goban, scholar, or tournament, got %q", style)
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

		opts := mgotbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Stones: stones,
			Seed:   seed,
		}

		rep, err := mgotbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgotbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgoboard"},
			mgotbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, stones=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stones, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgotbValidStyle(style string) bool {
	switch style {
	case "goban", "scholar", "tournament":
		return true
	default:
		return false
	}
}

// mgotbPalette holds PBR material parameters for the seven Go table material channels.
type mgotbPalette struct {
	boardColor [3]float32
	boardRough float32
	boardMetal float32

	frameColor [3]float32
	frameRough float32
	frameMetal float32

	gridColor [3]float32
	gridRough float32
	gridMetal float32

	blackStoneColor [3]float32
	blackStoneRough float32
	blackStoneMetal float32

	whiteStoneColor [3]float32
	whiteStoneRough float32
	whiteStoneMetal float32

	accentColor [3]float32
	accentRough float32
	accentMetal float32

	metalColor [3]float32
	metalRough float32
	metalMetal float32
}

func mgotbResolvePalette(style string) mgotbPalette {
	switch style {
	case "scholar":
		return mgotbPalette{
			boardColor:      [3]float32{0.62, 0.41, 0.22}, // Warm huanghuali honey-rosewood playing surface
			boardRough:      0.34,
			boardMetal:      0.03,
			frameColor:      [3]float32{0.24, 0.10, 0.07}, // Deep carved zitan/rosewood frame & legs
			frameRough:      0.36,
			frameMetal:      0.04,
			gridColor:       [3]float32{0.08, 0.06, 0.05}, // Dark inlaid lacquer grid & ink
			gridRough:       0.28,
			gridMetal:       0.02,
			blackStoneColor: [3]float32{0.06, 0.06, 0.07}, // Polished Yunnan black glass/slate stones
			blackStoneRough: 0.20,
			blackStoneMetal: 0.04,
			whiteStoneColor: [3]float32{0.90, 0.89, 0.84}, // Warm jade-white Yunnan stones
			whiteStoneRough: 0.22,
			whiteStoneMetal: 0.02,
			accentColor:     [3]float32{0.58, 0.68, 0.59}, // Celadon porcelain teacup & bamboo fan
			accentRough:     0.24,
			accentMetal:     0.03,
			metalColor:      [3]float32{0.76, 0.59, 0.26}, // Antique engraved brass corner fittings
			metalRough:      0.30,
			metalMetal:      0.88,
		}
	case "tournament":
		return mgotbPalette{
			boardColor:      [3]float32{0.78, 0.60, 0.30}, // Satin championship golden kaya board
			boardRough:      0.32,
			boardMetal:      0.02,
			frameColor:      [3]float32{0.22, 0.18, 0.15}, // Matte dark walnut championship surround
			frameRough:      0.46,
			frameMetal:      0.04,
			gridColor:       [3]float32{0.07, 0.07, 0.08}, // Crisp black grid & clock housing
			gridRough:       0.32,
			gridMetal:       0.05,
			blackStoneColor: [3]float32{0.05, 0.05, 0.06}, // Nachiguro black slate stones
			blackStoneRough: 0.24,
			blackStoneMetal: 0.03,
			whiteStoneColor: [3]float32{0.93, 0.91, 0.86}, // Hamaguri white clamshell stones
			whiteStoneRough: 0.20,
			whiteStoneMetal: 0.02,
			accentColor:     [3]float32{0.84, 0.88, 0.82}, // Backlit clock LCD & score notepad
			accentRough:     0.38,
			accentMetal:     0.02,
			metalColor:      [3]float32{0.68, 0.70, 0.73}, // Brushed anodized steel legs & clock trim
			metalRough:      0.26,
			metalMetal:      0.88,
		}
	default: // "goban"
		return mgotbPalette{
			boardColor:      [3]float32{0.80, 0.61, 0.29}, // Classic golden Hyuga kaya wood block
			boardRough:      0.30,
			boardMetal:      0.02,
			frameColor:      [3]float32{0.34, 0.16, 0.08}, // Lacquered keyaki/chestnut goke bowls & feet collar
			frameRough:      0.34,
			frameMetal:      0.04,
			gridColor:       [3]float32{0.06, 0.05, 0.05}, // Tachi-mori urushi lacquer grid lines
			gridRough:       0.24,
			gridMetal:       0.02,
			blackStoneColor: [3]float32{0.05, 0.05, 0.06}, // Nachiguro black slate stones
			blackStoneRough: 0.24,
			blackStoneMetal: 0.03,
			whiteStoneColor: [3]float32{0.94, 0.91, 0.85}, // Hamaguri clamshell white stones
			whiteStoneRough: 0.18,
			whiteStoneMetal: 0.02,
			accentColor:     [3]float32{0.16, 0.24, 0.42}, // Woven indigo silk zabuton floor cushions
			accentRough:     0.82,
			accentMetal:     0.02,
			metalColor:      [3]float32{0.80, 0.64, 0.24}, // Gold maki-e rim bands & cushion tassel rings
			metalRough:      0.28,
			metalMetal:      0.86,
		}
	}
}

// mgotbRNG is a deterministic splitmix64 PRNG so output is identical across platforms.
type mgotbRNG struct {
	state uint64
}

func mgotbNewRNG(seed int64) *mgotbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgotbRNG{state: s}
}

func (r *mgotbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgotbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mgotbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func (r *mgotbRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

type mgotbVec3 struct {
	x, y, z float64
}

func (v mgotbVec3) add(o mgotbVec3) mgotbVec3 { return mgotbVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mgotbVec3) sub(o mgotbVec3) mgotbVec3 { return mgotbVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mgotbVec3) mul(s float64) mgotbVec3   { return mgotbVec3{v.x * s, v.y * s, v.z * s} }
func (v mgotbVec3) dot(o mgotbVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mgotbVec3) cross(o mgotbVec3) mgotbVec3 {
	return mgotbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mgotbVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mgotbVec3) norm() mgotbVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mgotbVec3{0, 1, 0}
	}
	return mgotbVec3{v.x / l, v.y / l, v.z / l}
}

type mgotbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgotbSubmesh) addVertex(p, n mgotbVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgotbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgotbSubmesh) addFlatQuad(a, b, c, d mgotbVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mgotbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mgotbVec3{cx, cy, cz},
		mgotbVec3{1, 0, 0},
		mgotbVec3{0, 1, 0},
		mgotbVec3{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *mgotbSubmesh) addOrientedBox(center, ax, ay, az mgotbVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx := ax.mul(sx * 0.5)
	hy := ay.mul(sy * 0.5)
	hz := az.mul(sz * 0.5)

	pt := func(ix, iy, iz float64) mgotbVec3 {
		return center.add(hx.mul(ix)).add(hy.mul(iy)).add(hz.mul(iz))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.addFlatQuad(p001, p101, p111, p011, 0, 0, sx, sy)
	m.addFlatQuad(p100, p000, p010, p110, 0, 0, sx, sy)
	m.addFlatQuad(p101, p100, p110, p111, 0, 0, sz, sy)
	m.addFlatQuad(p000, p001, p011, p010, 0, 0, sz, sy)
	m.addFlatQuad(p011, p111, p110, p010, 0, 0, sx, sz)
	m.addFlatQuad(p000, p100, p101, p001, 0, 0, sx, sz)
}

// addBeveledBox appends a chamfered rectangular block centered at (cx, cy, cz).
func (m *mgotbSubmesh) addBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.22
	b := math.Min(bevel, maxB)
	if b <= 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// Core body + top/bottom tapered caps for clean chamfered edges.
	y0 := cy - sy*0.5
	y1 := cy + sy*0.5
	m.addBox(cx, cy, cz, sx, sy-2*b, sz)
	m.addFrustumBox(cx, y1-b, y1, cz, sx, sz, sx-2*b, sz-2*b, false, true)
	m.addFrustumBox(cx, y0, y0+b, cz, sx-2*b, sz-2*b, sx, sz, true, false)
}

// addFrustumBox appends a rectangular frustum from y0 (sx0, sz0) to y1 (sx1, sz1).
func (m *mgotbSubmesh) addFrustumBox(cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64, capBottom, capTop bool) {
	if y1 <= y0 || sx0 <= 0 || sz0 <= 0 || sx1 <= 0 || sz1 <= 0 {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := mgotbVec3{cx - hx0, y0, cz - hz0}
	b10 := mgotbVec3{cx + hx0, y0, cz - hz0}
	b11 := mgotbVec3{cx + hx0, y0, cz + hz0}
	b01 := mgotbVec3{cx - hx0, y0, cz + hz0}

	t00 := mgotbVec3{cx - hx1, y1, cz - hz1}
	t10 := mgotbVec3{cx + hx1, y1, cz - hz1}
	t11 := mgotbVec3{cx + hx1, y1, cz + hz1}
	t01 := mgotbVec3{cx - hx1, y1, cz + hz1}

	h := y1 - y0
	m.addFlatQuad(b01, b11, t11, t01, 0, 0, sx0, h)
	m.addFlatQuad(b10, b00, t00, t10, 0, 0, sx0, h)
	m.addFlatQuad(b11, b10, t10, t11, 0, 0, sz0, h)
	m.addFlatQuad(b00, b01, t01, t00, 0, 0, sz0, h)

	if capTop {
		m.addFlatQuad(t01, t11, t10, t00, 0, 0, sx1, sz1)
	}
	if capBottom {
		m.addFlatQuad(b00, b10, b11, b01, 0, 0, sx0, sz0)
	}
}

type mgotbProfilePt struct {
	r float64
	y float64
}

// addLathe revolves a vertical (r, y) profile around (cx, cz).
// Set flipNormals=true for inward-facing cavities.
func (m *mgotbSubmesh) addLathe(cx, cz float64, profile []mgotbProfilePt, segs int, flipNormals bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	base := uint32(len(m.positions))

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)

		for j := 0; j < rings; j++ {
			pt := profile[j]
			p := mgotbVec3{cx + pt.r*ca, pt.y, cz + pt.r*sa}

			// Compute smooth profile tangent along the curve.
			var dr, dy float64
			if j == 0 {
				dr = profile[1].r - profile[0].r
				dy = profile[1].y - profile[0].y
			} else if j == rings-1 {
				dr = profile[rings-1].r - profile[rings-2].r
				dy = profile[rings-1].y - profile[rings-2].y
			} else {
				dr = profile[j+1].r - profile[j-1].r
				dy = profile[j+1].y - profile[j-1].y
			}
			// Outward normal for ascending profile (dy > 0) has radial component +dy and vertical -dr.
			nr, ny := dy, -dr
			if flipNormals {
				nr, ny = -nr, -ny
			}
			n := mgotbVec3{nr * ca, ny, nr * sa}.norm()
			vCoord := float64(j) / float64(rings-1)
			m.addVertex(p, n, t, vCoord)
		}
	}

	for i := 0; i < segs; i++ {
		for j := 0; j < rings-1; j++ {
			a := base + uint32(i*rings+j)
			b := base + uint32((i+1)*rings+j)
			c := base + uint32((i+1)*rings+j+1)
			d := base + uint32(i*rings+j+1)
			if flipNormals {
				m.addTri(a, c, b)
				m.addTri(a, d, c)
			} else {
				m.addTri(a, c, b)
				m.addTri(a, d, c)
			}
		}
	}
}

// addCylinder appends a vertical frustum/cylinder between y0 and y1 with optional end caps.
func (m *mgotbSubmesh) addCylinder(cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	m.addLathe(cx, cz, []mgotbProfilePt{{r: r0, y: y0}, {r: r1, y: y1}}, segs, false)
	if capBottom && r0 > 1e-6 {
		cIdx := m.addVertex(mgotbVec3{cx, y0, cz}, mgotbVec3{0, -1, 0}, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(mgotbVec3{cx + r0*ca, y0, cz + r0*sa}, mgotbVec3{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := m.addVertex(mgotbVec3{cx, y1, cz}, mgotbVec3{0, 1, 0}, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(mgotbVec3{cx + r1*ca, y1, cz + r1*sa}, mgotbVec3{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addTubeSegment appends a tapered cylindrical strut between p0 and p1.
func (m *mgotbSubmesh) addTubeSegment(p0, p1 mgotbVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-7 || segs < 3 {
		return
	}
	dir := axis.mul(1.0 / length)
	ref := mgotbVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mgotbVec3{1, 0, 0}
	}
	sideA := dir.cross(ref).norm()
	sideB := dir.cross(sideA).norm()

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := sideA.mul(ca).add(sideB.mul(sa))

		q0 := p0.add(rad.mul(r0))
		q1 := p1.add(rad.mul(r1))
		slope := (r0 - r1) / length
		n := rad.add(dir.mul(slope)).norm()

		m.addVertex(q0, n, t, 0)
		m.addVertex(q1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i3, i1)
		m.addTri(i0, i2, i3)
	}

	if capEnds {
		if r0 > 1e-6 {
			c0 := m.addVertex(p0, dir.mul(-1), 0.5, 0.5)
			rStart := uint32(len(m.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := sideA.mul(ca).add(sideB.mul(sa))
				m.addVertex(p0.add(rad.mul(r0)), dir.mul(-1), 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c0, rStart+uint32(i+1), rStart+uint32(i))
			}
		}
		if r1 > 1e-6 {
			c1 := m.addVertex(p1, dir, 0.5, 0.5)
			rStart := uint32(len(m.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := sideA.mul(ca).add(sideB.mul(sa))
				m.addVertex(p1.add(rad.mul(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c1, rStart+uint32(i), rStart+uint32(i+1))
			}
		}
	}
}

// addBiconvexStone appends an authentic lens-shaped Go stone resting at y = baseY.
func (m *mgotbSubmesh) addBiconvexStone(cx, baseY, cz, radius, thickness float64, segs int) {
	if radius <= 1e-5 || thickness <= 1e-5 || segs < 6 {
		return
	}
	cy := baseY + thickness*0.5
	halfT := thickness * 0.5
	profile := []mgotbProfilePt{
		{r: 0.0001, y: baseY},
		{r: radius * 0.45, y: baseY + halfT*0.18},
		{r: radius * 0.82, y: baseY + halfT*0.52},
		{r: radius, y: cy},
		{r: radius * 0.82, y: cy + halfT*0.48},
		{r: radius * 0.45, y: cy + halfT*0.82},
		{r: 0.0001, y: baseY + thickness},
	}
	m.addLathe(cx, cz, profile, segs, false)
}

type mgotbBuilder struct {
	opts       mgotbOptions
	rng        *mgotbRNG
	board      *mgotbSubmesh
	frame      *mgotbSubmesh
	grid       *mgotbSubmesh
	blackStone *mgotbSubmesh
	whiteStone *mgotbSubmesh
	accent     *mgotbSubmesh
	metal      *mgotbSubmesh
}

func mgotbNewBuilder(opts mgotbOptions) *mgotbBuilder {
	return &mgotbBuilder{
		opts:       opts,
		rng:        mgotbNewRNG(opts.Seed),
		board:      &mgotbSubmesh{},
		frame:      &mgotbSubmesh{},
		grid:       &mgotbSubmesh{},
		blackStone: &mgotbSubmesh{},
		whiteStone: &mgotbSubmesh{},
		accent:     &mgotbSubmesh{},
		metal:      &mgotbSubmesh{},
	}
}

// addGridAndHoshi builds the 19x19 inlaid lacquer grid lines, border, and 9 star points (hoshi) on top of the board.
func (b *mgotbBuilder) addGridAndHoshi(cx, topY, cz, boardW, boardD float64) (gridW, gridD, stepX, stepZ float64) {
	marginX := boardW * 0.055
	marginZ := boardD * 0.055
	gridW = boardW - 2*marginX
	gridD = boardD - 2*marginZ
	stepX = gridW / float64(mgotbGridLines-1)
	stepZ = gridD / float64(mgotbGridLines-1)

	lineH := math.Max(0.0009, math.Min(stepX, stepZ)*0.045)
	lineW := math.Max(0.0012, math.Min(stepX, stepZ)*0.068)
	borderW := lineW * 1.45
	lineY := topY + lineH*0.5

	x0 := cx - gridW*0.5
	z0 := cz - gridD*0.5

	for i := 0; i < mgotbGridLines; i++ {
		w := lineW
		if i == 0 || i == mgotbGridLines-1 {
			w = borderW
		}
		// Vertical line along Z.
		x := x0 + float64(i)*stepX
		b.grid.addBox(x, lineY, cz, w, lineH, gridD+borderW)
		// Horizontal line along X.
		z := z0 + float64(i)*stepZ
		b.grid.addBox(cx, lineY, z, gridW+borderW, lineH, w)
	}

	// Nine star points (hoshi) at 4-4, 4-10, 10-10 intersections.
	hoshiIdx := []int{3, 9, 15}
	hoshiR := math.Max(0.0022, math.Min(stepX, stepZ)*0.15)
	for _, ix := range hoshiIdx {
		for _, iz := range hoshiIdx {
			hx := x0 + float64(ix)*stepX
			hz := z0 + float64(iz)*stepZ
			b.grid.addCylinder(hx, hz, topY, topY+lineH*1.15, hoshiR, hoshiR, 10, false, true)
		}
	}
	return gridW, gridD, stepX, stepZ
}

// addMidGameStones places a deterministic, realistic mid-game distribution of black & white biconvex stones.
func (b *mgotbBuilder) addMidGameStones(cx, topY, cz, gridW, gridD, stepX, stepZ float64) {
	x0 := cx - gridW*0.5
	z0 := cz - gridD*0.5
	stoneR := math.Min(stepX, stepZ) * 0.46
	stoneT := stoneR * 0.88

	var occupied [mgotbGridLines][mgotbGridLines]bool

	type mgotbMove struct {
		col   int
		row   int
		black bool
	}

	// Classic opening joseki & mid-game fighting pattern across corners and sides.
	baseMoves := []mgotbMove{
		// Top-right corner enclosure & approach
		{15, 3, true}, {13, 2, true}, {16, 5, true}, {15, 6, false}, {13, 4, false}, {12, 3, false}, {14, 5, true}, {16, 7, false},
		// Bottom-left star-point joseki
		{3, 15, false}, {5, 16, true}, {2, 13, true}, {3, 12, false}, {4, 13, true}, {5, 13, false}, {3, 14, true}, {2, 15, false},
		// Top-left shimari & invasion
		{3, 3, true}, {5, 2, true}, {2, 5, false}, {3, 6, false}, {4, 5, true}, {4, 6, false}, {5, 5, true},
		// Bottom-right fighting cluster
		{15, 15, false}, {13, 16, false}, {16, 13, true}, {15, 12, true}, {14, 14, true}, {14, 15, false}, {13, 14, false}, {15, 13, true},
		// Right & bottom side extensions
		{16, 9, true}, {15, 10, false}, {16, 11, true}, {9, 15, true}, {10, 16, false}, {8, 16, false},
		// Center-left influence skirmish
		{9, 9, true}, {8, 9, false}, {9, 10, false}, {10, 9, true}, {10, 8, false}, {8, 8, true}, {7, 9, true}, {7, 10, false},
		// Left & top side probes
		{3, 9, false}, {4, 9, true}, {9, 3, false}, {9, 4, true}, {10, 3, true}, {8, 3, false},
	}

	place := func(col, row int, isBlack bool) {
		if col < 0 || col >= mgotbGridLines || row < 0 || row >= mgotbGridLines {
			return
		}
		if occupied[row][col] {
			return
		}
		occupied[row][col] = true
		jx := b.rng.rangeFloat(-stepX*0.045, stepX*0.045)
		jz := b.rng.rangeFloat(-stepZ*0.045, stepZ*0.045)
		px := x0 + float64(col)*stepX + jx
		pz := z0 + float64(row)*stepZ + jz
		if isBlack {
			b.blackStone.addBiconvexStone(px, topY, pz, stoneR, stoneT, 10)
		} else {
			b.whiteStone.addBiconvexStone(px, topY, pz, stoneR, stoneT, 10)
		}
	}

	// Deterministic rotation/mirroring derived from seed so different seeds yield distinct board positions.
	rot := b.rng.intn(4)
	for _, mv := range baseMoves {
		c, r := mv.col, mv.row
		for k := 0; k < rot; k++ {
			c, r = (mgotbGridLines-1)-r, c
		}
		place(c, r, mv.black)
	}

	// Add 10 seed-driven mid-game follow-up moves near existing stones.
	for i := 0; i < 10; i++ {
		c := 2 + b.rng.intn(mgotbGridLines-4)
		r := 2 + b.rng.intn(mgotbGridLines-4)
		place(c, r, i%2 == 0)
	}
}

// addGokeBowlAndLid builds a turned wooden Go stone bowl (goke) filled with stones plus an upturned lid with captured stones.
func (b *mgotbBuilder) addGokeBowlAndLid(bowlX, baseY, bowlZ, lidX, lidZ, radius float64, isBlackBowl bool, stoneR float64) {
	bowlH := radius * 1.18
	bellyR := radius * 1.06
	rimR := radius * 0.80
	footR := radius * 0.56
	wallT := radius * 0.09

	// Outer turned wooden goke bowl profile.
	outer := []mgotbProfilePt{
		{r: 0.0001, y: baseY},
		{r: footR, y: baseY},
		{r: footR * 1.05, y: baseY + bowlH*0.10},
		{r: bellyR * 0.88, y: baseY + bowlH*0.28},
		{r: bellyR, y: baseY + bowlH*0.54},
		{r: bellyR * 0.94, y: baseY + bowlH*0.78},
		{r: rimR * 1.04, y: baseY + bowlH*0.95},
		{r: rimR, y: baseY + bowlH},
		{r: rimR - wallT, y: baseY + bowlH},
		{r: rimR - wallT*1.1, y: baseY + bowlH*0.86},
		{r: bellyR * 0.72, y: baseY + bowlH*0.64},
		{r: 0.0001, y: baseY + bowlH*0.58},
	}
	b.frame.addLathe(bowlX, bowlZ, outer, 18, false)

	// Decorative gold/brass lacquer band around the shoulder.
	bandProfile := []mgotbProfilePt{
		{r: bellyR * 0.97, y: baseY + bowlH*0.74},
		{r: bellyR * 0.95, y: baseY + bowlH*0.79},
	}
	b.metal.addLathe(bowlX, bowlZ, bandProfile, 18, false)

	// Mound of stones peeking inside the open bowl.
	fillSub := b.whiteStone
	capSub := b.blackStone
	if isBlackBowl {
		fillSub = b.blackStone
		capSub = b.whiteStone
	}
	stoneT := stoneR * 0.86
	moundY := baseY + bowlH*0.76
	// Base fill disc of stones + clustered top biconvex stones.
	fillSub.addCylinder(bowlX, bowlZ, baseY+bowlH*0.64, moundY, rimR*0.82, rimR*0.74, 14, false, true)
	fillSub.addBiconvexStone(bowlX, moundY-stoneT*0.1, bowlZ, stoneR*1.05, stoneT, 10)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + b.rng.rangeFloat(-0.12, 0.12)
		dist := rimR * 0.44
		sx := bowlX + math.Cos(ang)*dist
		sz := bowlZ + math.Sin(ang)*dist
		sy := moundY - stoneT*0.25 + b.rng.rangeFloat(0, stoneT*0.2)
		fillSub.addBiconvexStone(sx, sy, sz, stoneR*0.98, stoneT, 8)
	}

	// Upturned domed lid (futa) sitting beside the bowl to hold captured opponent stones.
	lidR := rimR * 0.96
	lidH := bowlH * 0.24
	lidProfile := []mgotbProfilePt{
		{r: 0.0001, y: baseY},
		{r: lidR * 0.52, y: baseY},
		{r: lidR * 0.84, y: baseY + lidH*0.42},
		{r: lidR, y: baseY + lidH},
		{r: lidR * 0.90, y: baseY + lidH},
		{r: lidR * 0.72, y: baseY + lidH*0.36},
		{r: 0.0001, y: baseY + lidH*0.24},
	}
	b.frame.addLathe(lidX, lidZ, lidProfile, 16, false)

	// 3 captured opponent stones resting inside the upturned lid.
	capY := baseY + lidH*0.26
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.4
		dist := lidR * 0.30
		cx := lidX + math.Cos(ang)*dist
		cz := lidZ + math.Sin(ang)*dist
		capSub.addBiconvexStone(cx, capY, cz, stoneR*0.96, stoneT, 8)
	}
}

// addKuchinashiLeg builds a traditional carved gardenia-fruit (kuchinashi) goban foot from y=0 to y=topY.
func (b *mgotbBuilder) addKuchinashiLeg(cx, cz, topY, maxR float64) {
	if topY <= 0.01 {
		return
	}
	// Octagonal sculpted gardenia-fruit profile: flared base, pinched ankle, bulbous body, tapered neck, plinth.
	profile := []mgotbProfilePt{
		{r: 0.0001, y: 0},
		{r: maxR * 0.62, y: 0},
		{r: maxR * 0.68, y: topY * 0.08},
		{r: maxR * 0.50, y: topY * 0.22},
		{r: maxR * 0.96, y: topY * 0.48},
		{r: maxR, y: topY * 0.62},
		{r: maxR * 0.78, y: topY * 0.78},
		{r: maxR * 0.46, y: topY * 0.88},
		{r: maxR * 0.64, y: topY * 0.95},
		{r: maxR * 0.64, y: topY},
		{r: 0.0001, y: topY},
	}
	b.board.addLathe(cx, cz, profile, 8, false)

	// Subtle dark lacquered collar ring where the leg meets the underside of the goban.
	b.frame.addCylinder(cx, cz, topY*0.91, topY, maxR*0.66, maxR*0.66, 8, true, false)
}

// addZabutonCushion builds a plump folded silk Japanese floor cushion grounded at y=0.
func (b *mgotbBuilder) addZabutonCushion(cx, cz, w, d, h float64) {
	// Main plump beveled cushion body.
	b.accent.addBeveledBox(cx, h*0.5, cz, w, h, d, h*0.36)
	// Slightly domed upper pad layer for soft silhouette.
	b.accent.addBeveledBox(cx, h*0.86, cz, w*0.86, h*0.28, d*0.86, h*0.12)
	// Center silk tuft button.
	b.metal.addCylinder(cx, cz, h*0.92, h*1.04, w*0.032, w*0.022, 10, false, true)

	// Four corner silk tassels with gold thread rings.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tx := cx + sx*w*0.49
			tz := cz + sz*d*0.49
			b.metal.addCylinder(tx, tz, h*0.22, h*0.36, w*0.018, w*0.018, 8, true, true)
			b.accent.addCylinder(tx+sx*0.012, tz+sz*0.012, 0.002, h*0.24, w*0.024, w*0.012, 8, true, true)
		}
	}
}

// buildGoban constructs the traditional Japanese floor kaya-wood goban with kuchinashi legs, bowls, and zabuton cushions.
func (b *mgotbBuilder) buildGoban() {
	W, D, H := b.opts.Width, b.opts.Depth, b.opts.Height

	// Authentic Japanese goban proportions: board width ~0.424m, depth ~0.454m, scaled to fit footprint with cushions & bowls.
	boardW := math.Min(W*0.44, D*0.44)
	boardD := math.Min(D*0.48, boardW*1.075)
	if boardW < 0.22 {
		boardW = W * 0.65
		boardD = D * 0.65
	}

	legH := H * 0.42
	blockH := H - legH
	blockMidY := legH + blockH*0.5

	// Thick solid golden kaya-wood goban block with chamfered edges.
	b.board.addBeveledBox(0, blockMidY, 0, boardW, blockH, boardD, math.Min(blockH*0.08, 0.010))

	// Subtle recessed acoustic frame (heso trim) on the underside of the block.
	b.frame.addBox(0, legH-0.002, 0, boardW*0.30, 0.004, boardD*0.30)

	// Four carved gardenia-fruit (kuchinashi) legs.
	legR := math.Min(boardW, boardD) * 0.11
	lx := boardW*0.5 - legR*1.45
	lz := boardD*0.5 - legR*1.45
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addKuchinashiLeg(sx*lx, sz*lz, legH, legR)
		}
	}

	// 19x19 inlaid urushi lacquer grid & star points.
	gridW, gridD, stepX, stepZ := b.addGridAndHoshi(0, H, 0, boardW, boardD)

	// Flanking floor-set goke stone bowls & upturned lids + mid-game biconvex stones.
	if b.opts.Stones {
		b.addMidGameStones(0, H, 0, gridW, gridD, stepX, stepZ)

		bowlR := math.Min(boardW*0.18, (W-boardW)*0.22)
		if bowlR < 0.035 {
			bowlR = 0.035
		}
		stoneR := math.Min(stepX, stepZ) * 0.46
		bx := boardW*0.5 + bowlR*1.35
		bz := boardD * 0.24
		// South player's black bowl on +X, +Z; upturned lid slightly behind it.
		b.addGokeBowlAndLid(bx, 0, bz, bx+bowlR*0.25, bz-bowlR*2.05, bowlR, true, stoneR)
		// North player's white bowl on -X, -Z; upturned lid slightly forward of it.
		b.addGokeBowlAndLid(-bx, 0, -bz, -bx-bowlR*0.25, -bz+bowlR*2.05, bowlR, false, stoneR)
	}

	// Two folded silk zabuton floor cushions on the -Z and +Z player sides.
	cushW := math.Min(W*0.52, boardW*1.25)
	cushD := math.Max(0.10, (D-boardD)*0.44)
	cushH := math.Min(0.068, H*0.20)
	cushZ := boardD*0.5 + cushD*0.54
	b.addZabutonCushion(0, cushZ, cushW, cushD, cushH)
	b.addZabutonCushion(0, -cushZ, cushW, cushD, cushH)
}

func mgotbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// buildScholar constructs an elevated Chinese carved rosewood courtyard weiqi table with pierced cloud-scroll apron, brass fittings, tea cup, and bamboo fan.
func (b *mgotbBuilder) buildScholar() {
	W, D, H := b.opts.Width, b.opts.Depth, b.opts.Height

	topT := mgotbClamp(H*0.075, 0.028, 0.058)
	if topT > H*0.20 {
		topT = H * 0.20
	}
	topBottomY := H - topT
	apronH := mgotbClamp(H*0.14, 0.04, 0.11)
	if apronH > topBottomY*0.38 {
		apronH = topBottomY * 0.38
	}
	apronY := topBottomY - apronH*0.5

	// Outer carved rosewood tabletop frame with stepped molding.
	b.frame.addBeveledBox(0, H-topT*0.5, 0, W, topT, D, topT*0.18)
	// Underside waist molding (shuyao — traditional Chinese recessed waist).
	b.frame.addBox(0, topBottomY-topT*0.16, 0, W*0.94, topT*0.32, D*0.94)

	// Inlaid central Go board panel slightly proud of the tabletop surround.
	boardW := math.Min(W*0.52, D*0.78)
	boardD := math.Min(D*0.84, boardW*1.06)
	boardLift := 0.005
	b.board.addBeveledBox(0, H+boardLift*0.5-0.001, 0, boardW, boardLift+0.002, boardD, 0.0015)

	// Mitered rosewood bead frame around the inlaid board.
	beadW := 0.012
	beadH := boardLift + 0.003
	b.frame.addBox(0, H+beadH*0.5-0.001, boardD*0.5+beadW*0.5, boardW+2*beadW, beadH, beadW)
	b.frame.addBox(0, H+beadH*0.5-0.001, -(boardD*0.5 + beadW*0.5), boardW+2*beadW, beadH, beadW)
	b.frame.addBox(boardW*0.5+beadW*0.5, H+beadH*0.5-0.001, 0, beadW, beadH, boardD)
	b.frame.addBox(-(boardW*0.5 + beadW*0.5), H+beadH*0.5-0.001, 0, beadW, beadH, boardD)

	// Four Ming/Qing horse-hoof (mati) legs.
	legW := mgotbClamp(math.Min(W, D)*0.068, 0.036, 0.065)
	legInsetX := W*0.5 - legW*0.85
	legInsetZ := D*0.5 - legW*0.85
	hoofH := math.Min(0.055, topBottomY*0.16)

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legInsetX
			lz := sz * legInsetZ
			// Main tapered shaft.
			b.frame.addFrustumBox(lx, hoofH, topBottomY, lz, legW*0.82, legW*0.82, legW, legW, false, true)
			// Inward-curved horse-hoof (mati) foot pad grounded at y=0.
			b.frame.addFrustumBox(lx-sx*legW*0.08, 0, hoofH, lz-sz*legW*0.08, legW*1.04, legW*1.04, legW*0.82, legW*0.82, true, false)
			// Antique brass foot sabot collar.
			b.metal.addFrustumBox(lx-sx*legW*0.05, hoofH*0.08, hoofH*0.52, lz-sz*legW*0.05, legW*1.08, legW*1.08, legW*0.96, legW*0.96, false, false)

			// Antique brass corner bracket on the tabletop corner.
			brLen := legW * 1.45
			brT := 0.004
			b.metal.addBox(sx*(W*0.5-brLen*0.5), H-topT*0.5, sz*(D*0.5+brT*0.3), brLen, topT*0.72, brT)
			b.metal.addBox(sx*(W*0.5+brT*0.3), H-topT*0.5, sz*(D*0.5-brLen*0.5), brT, topT*0.72, brLen)
			// Brass corner top plate.
			b.metal.addBox(sx*(W*0.5-brLen*0.42), H+0.001, sz*(D*0.5-brLen*0.42), brLen*0.84, 0.002, brLen*0.84)
		}
	}

	// Pierced cloud-scroll (yunwen) apron rails on all 4 sides.
	railT := legW * 0.42
	spanX := 2*legInsetX - legW
	spanZ := 2*legInsetZ - legW
	for _, sz := range []float64{-1, 1} {
		az := sz * legInsetZ
		// Upper & lower horizontal bars of the pierced apron.
		b.frame.addBox(0, topBottomY-apronH*0.18, az, spanX, apronH*0.28, railT)
		b.frame.addBox(0, topBottomY-apronH*0.86, az, spanX, apronH*0.24, railT)
		// Carved cloud-scroll vertical frets & brass central medallion.
		frets := 5
		for i := 0; i < frets; i++ {
			fx := -spanX*0.38 + float64(i)*(spanX*0.76/float64(frets-1))
			b.frame.addBox(fx, apronY, az, railT*1.1, apronH*0.72, railT*0.9)
			// Scroll volute bars.
			b.frame.addBox(fx, apronY+apronH*0.10, az, railT*2.6, apronH*0.16, railT*0.75)
		}
		b.metal.addCylinder(0, az+sz*railT*0.52, apronY-apronH*0.16, apronY+apronH*0.16, apronH*0.18, apronH*0.18, 10, true, true)
	}
	for _, sx := range []float64{-1, 1} {
		ax := sx * legInsetX
		b.frame.addBox(ax, topBottomY-apronH*0.18, 0, railT, apronH*0.28, spanZ)
		b.frame.addBox(ax, topBottomY-apronH*0.86, 0, railT, apronH*0.24, spanZ)
		frets := 3
		for i := 0; i < frets; i++ {
			fz := -spanZ*0.30 + float64(i)*(spanZ*0.60/float64(frets-1))
			b.frame.addBox(ax, apronY, fz, railT*0.9, apronH*0.72, railT*1.1)
			b.frame.addBox(ax, apronY+apronH*0.10, fz, railT*0.75, apronH*0.16, railT*2.6)
		}
	}

	// Lower box stretchers connecting the legs for structural strength.
	stretcherY := hoofH + (topBottomY-apronH-hoofH)*0.22
	stretcherH := legW * 0.50
	stretcherT := legW * 0.48
	if stretcherY > hoofH+stretcherH {
		for _, sz := range []float64{-1, 1} {
			b.frame.addBox(0, stretcherY, sz*legInsetZ, spanX, stretcherH, stretcherT)
		}
		for _, sx := range []float64{-1, 1} {
			b.frame.addBox(sx*legInsetX, stretcherY, 0, stretcherT, stretcherH, spanZ)
		}
	}

	// 19x19 grid & star points on the inlaid board.
	boardTopY := H + boardLift
	gridW, gridD, stepX, stepZ := b.addGridAndHoshi(0, boardTopY, 0, boardW, boardD)

	// Flanking goke stone bowls & mid-game stones.
	wingX := boardW*0.5 + (W*0.5-boardW*0.5)*0.52
	if b.opts.Stones {
		b.addMidGameStones(0, boardTopY, 0, gridW, gridD, stepX, stepZ)

		bowlR := math.Min((W*0.5-boardW*0.5)*0.34, D*0.11)
		if bowlR < 0.032 {
			bowlR = 0.032
		}
		stoneR := math.Min(stepX, stepZ) * 0.46
		b.addGokeBowlAndLid(wingX, H, D*0.20, wingX, D*0.20-bowlR*2.05, bowlR, true, stoneR)
		b.addGokeBowlAndLid(-wingX, H, -D*0.20, -wingX, -D*0.20+bowlR*2.05, bowlR, false, stoneR)
	}

	// Scholar prop 1: Celadon ceramic tea cup on saucer (+X, -Z wing).
	cupX := wingX
	cupZ := -D * 0.28
	cupR := math.Min(0.036, (W*0.5-boardW*0.5)*0.24)
	if cupR >= 0.015 {
		// Saucer.
		saucerProf := []mgotbProfilePt{
			{r: 0.0001, y: H},
			{r: cupR * 0.95, y: H},
			{r: cupR * 1.45, y: H + cupR*0.22},
			{r: cupR * 1.38, y: H + cupR*0.24},
			{r: cupR * 0.85, y: H + cupR*0.08},
			{r: 0.0001, y: H + cupR*0.08},
		}
		b.accent.addLathe(cupX, cupZ, saucerProf, 16, false)
		// Teacup body.
		cupH := cupR * 1.45
		cupBaseY := H + cupR*0.07
		cupProf := []mgotbProfilePt{
			{r: 0.0001, y: cupBaseY},
			{r: cupR * 0.58, y: cupBaseY},
			{r: cupR * 0.82, y: cupBaseY + cupH*0.30},
			{r: cupR * 0.96, y: cupBaseY + cupH*0.72},
			{r: cupR * 1.04, y: cupBaseY + cupH},
			{r: cupR * 0.94, y: cupBaseY + cupH},
			{r: cupR * 0.78, y: cupBaseY + cupH*0.36},
			{r: 0.0001, y: cupBaseY + cupH*0.26},
		}
		b.accent.addLathe(cupX, cupZ, cupProf, 16, false)
		// Subtle gold lip rim.
		b.metal.addCylinder(cupX, cupZ, cupBaseY+cupH*0.95, cupBaseY+cupH*1.01, cupR*1.04, cupR*1.05, 16, false, false)
	}

	// Scholar prop 2: Partially opened bamboo folding fan (-X, +Z wing).
	fanX := -wingX
	fanZ := D * 0.28
	fanLen := math.Min(0.18, (W*0.5-boardW*0.5)*0.72)
	if fanLen >= 0.05 {
		fanY := H + 0.004
		// Pivot pin.
		b.metal.addCylinder(fanX, fanZ, H, H+0.010, 0.005, 0.005, 8, true, true)
		// Radiating bamboo ribs & pleated silk fan leaf.
		ribs := 7
		spread := 0.95 // radians
		baseAng := -0.45
		for i := 0; i < ribs; i++ {
			t := float64(i) / float64(ribs-1)
			ang := baseAng + (t-0.5)*spread
			dir := mgotbVec3{math.Cos(ang), 0, math.Sin(ang)}
			side := mgotbVec3{-dir.z, 0, dir.x}
			pMid := mgotbVec3{fanX, fanY, fanZ}.add(dir.mul(fanLen * 0.5))
			if i == 0 || i == ribs-1 {
				// Outer rosewood guard sticks.
				b.frame.addOrientedBox(pMid, dir, mgotbVec3{0, 1, 0}, side, fanLen, 0.005, 0.009)
			} else {
				// Inner bamboo/celadon fan ribs and pleated paper wedges.
				b.accent.addOrientedBox(pMid.add(dir.mul(fanLen*0.18)), dir, mgotbVec3{0, 1, 0}, side, fanLen*0.64, 0.003, fanLen*0.16)
			}
		}
	}
}

// buildTournament constructs a modern championship wood-and-steel Go table with digital game clock and score notepad.
func (b *mgotbBuilder) buildTournament() {
	W, D, H := b.opts.Width, b.opts.Depth, b.opts.Height

	topT := mgotbClamp(H*0.068, 0.026, 0.050)
	if topT > H*0.18 {
		topT = H * 0.18
	}
	topBottomY := H - topT

	// Sleek matte walnut championship tabletop.
	b.frame.addBeveledBox(0, H-topT*0.5, 0, W, topT, D, topT*0.16)

	// Flush-inlaid golden kaya Go board with thin brushed-steel bezel.
	boardW := math.Min(W*0.48, D*0.78)
	boardD := math.Min(D*0.84, boardW*1.06)
	boardLift := 0.004
	b.board.addBeveledBox(0, H+boardLift*0.5-0.001, 0, boardW, boardLift+0.002, boardD, 0.0012)

	bezelW := 0.008
	bezelH := boardLift + 0.0015
	b.metal.addBox(0, H+bezelH*0.5-0.001, boardD*0.5+bezelW*0.5, boardW+2*bezelW, bezelH, bezelW)
	b.metal.addBox(0, H+bezelH*0.5-0.001, -(boardD*0.5 + bezelW*0.5), boardW+2*bezelW, bezelH, bezelW)
	b.metal.addBox(boardW*0.5+bezelW*0.5, H+bezelH*0.5-0.001, 0, bezelW, bezelH, boardD)
	b.metal.addBox(-(boardW*0.5 + bezelW*0.5), H+bezelH*0.5-0.001, 0, bezelW, bezelH, boardD)

	// Under-table steel apron frame & twin architectural steel leg assemblies.
	legR := mgotbClamp(math.Min(W, D)*0.024, 0.014, 0.028)
	legX := W*0.5 - legR*3.2
	legZ := D*0.5 - legR*3.0
	padH := math.Min(0.016, topBottomY*0.08)

	// Under-table steel support rails.
	railH := math.Min(0.036, topBottomY*0.14)
	b.metal.addBox(0, topBottomY-railH*0.5, legZ*0.72, legX*2, railH, legR*1.4)
	b.metal.addBox(0, topBottomY-railH*0.5, -legZ*0.72, legX*2, railH, legR*1.4)

	for _, sx := range []float64{-1, 1} {
		lx := sx * legX
		// Top cross-bar connecting front & back leg columns.
		b.metal.addBox(lx, topBottomY-railH*0.5, 0, legR*1.8, railH, legZ*2)
		// Bottom floor sled runner bar connecting front & back leveling pads.
		b.metal.addBox(lx, padH+legR*0.6, 0, legR*1.8, legR*1.2, legZ*2)

		for _, sz := range []float64{-1, 1} {
			lz := sz * legZ
			// Sleek slightly-splayed tubular steel leg column.
			pTop := mgotbVec3{lx, topBottomY - railH*0.4, lz * 0.86}
			pBot := mgotbVec3{lx, padH + legR*0.6, lz}
			b.metal.addTubeSegment(pBot, pTop, legR, legR*1.05, 12, true)
			// Adjustable rubber-and-steel floor leveling pad grounded at y=0.
			b.grid.addCylinder(lx, lz, 0, padH*0.65, legR*1.55, legR*1.45, 12, true, true)
			b.metal.addCylinder(lx, lz, padH*0.65, padH, legR*1.15, legR*1.05, 12, false, true)
		}
	}

	// Central brushed-steel tension crossbar tying left and right leg frames.
	crossY := padH + (topBottomY-padH)*0.28
	b.metal.addBox(0, crossY, 0, legX*2, legR*1.3, legR*1.3)

	// 19x19 inlaid grid & star points.
	boardTopY := H + boardLift
	gridW, gridD, stepX, stepZ := b.addGridAndHoshi(0, boardTopY, 0, boardW, boardD)

	wingX := boardW*0.5 + (W*0.5-boardW*0.5)*0.52
	if b.opts.Stones {
		b.addMidGameStones(0, boardTopY, 0, gridW, gridD, stepX, stepZ)

		bowlR := math.Min((W*0.5-boardW*0.5)*0.34, D*0.11)
		if bowlR < 0.032 {
			bowlR = 0.032
		}
		stoneR := math.Min(stepX, stepZ) * 0.46
		b.addGokeBowlAndLid(wingX, H, D*0.22, wingX, D*0.22-bowlR*2.05, bowlR, true, stoneR)
		b.addGokeBowlAndLid(-wingX, H, -D*0.22, -wingX, -D*0.22+bowlR*2.05, bowlR, false, stoneR)
	}

	// Tournament prop 1: Dual-display digital Go game clock on +X, -Z wing.
	clkX := wingX
	clkZ := -D * 0.22
	clkW := math.Min(0.068, (W*0.5-boardW*0.5)*0.48)
	clkD := math.Min(0.175, D*0.22)
	clkH := math.Min(0.056, clkD*0.34)
	if clkW >= 0.025 && clkD >= 0.06 {
		// Sloped main dark clock body.
		b.grid.addFrustumBox(clkX, H, H+clkH, clkZ, clkW, clkD, clkW*0.78, clkD*0.94, true, true)
		// Brushed steel front bezel trim.
		b.metal.addBox(clkX-clkW*0.44, H+clkH*0.50, clkZ, 0.004, clkH*0.72, clkD*0.86)
		// Dual backlit LCD display screens (one for each player).
		scrH := clkH * 0.50
		scrD := clkD * 0.34
		b.accent.addBox(clkX-clkW*0.46, H+clkH*0.52, clkZ-clkD*0.22, 0.003, scrH, scrD)
		b.accent.addBox(clkX-clkW*0.46, H+clkH*0.52, clkZ+clkD*0.22, 0.003, scrH, scrD)
		// Twin top rocker plunger buttons (one pressed, one raised).
		b.metal.addBox(clkX, H+clkH+0.004, clkZ-clkD*0.25, clkW*0.54, 0.008, clkD*0.32)
		b.metal.addBox(clkX, H+clkH+0.008, clkZ+clkD*0.25, clkW*0.54, 0.016, clkD*0.32)
		// Center pause/reset button.
		b.accent.addCylinder(clkX, clkZ, H+clkH, H+clkH+0.005, clkW*0.14, clkW*0.14, 10, false, true)
	}

	// Tournament prop 2: Official kifu score notepad & metallic pen on -X, +Z wing.
	padX := -wingX
	padZ := D * 0.24
	padW := math.Min(0.13, (W*0.5-boardW*0.5)*0.68)
	padD := math.Min(0.17, D*0.22)
	if padW >= 0.04 && padD >= 0.05 {
		// Rigid dark clipboard backing.
		b.frame.addBox(padX, H+0.002, padZ, padW, 0.004, padD)
		// Crisp white kifu record sheets.
		b.accent.addBox(padX, H+0.0055, padZ, padW*0.92, 0.004, padD*0.92)
		// Top steel clipboard clip.
		b.metal.addBox(padX, H+0.009, padZ-padD*0.42, padW*0.38, 0.005, padD*0.08)
		// Dark header rule line on the sheet.
		b.grid.addBox(padX, H+0.0078, padZ-padD*0.24, padW*0.76, 0.0008, 0.002)
		// Metallic pen resting diagonally across the notepad.
		p0 := mgotbVec3{padX - padW*0.28, H + 0.011, padZ + padD*0.26}
		p1 := mgotbVec3{padX + padW*0.32, H + 0.011, padZ - padD*0.14}
		b.metal.addTubeSegment(p0, p1, 0.0038, 0.0038, 8, true)
		// Pen nib tip.
		tip := p1.add(p1.sub(p0).norm().mul(0.012))
		b.grid.addTubeSegment(p1, tip, 0.0036, 0.0008, 8, true)
	}
}

func mgotbBuild(opts mgotbOptions) (*scenemodel.Built, mgotbReport, error) {
	if !mgotbValidStyle(opts.Style) {
		return nil, mgotbReport{}, fmt.Errorf("gen mesh goboard: invalid style %q", opts.Style)
	}
	if opts.Width <= 0 || opts.Depth <= 0 || opts.Height <= 0 {
		return nil, mgotbReport{}, fmt.Errorf("gen mesh goboard: dimensions must be > 0")
	}

	b := mgotbNewBuilder(opts)
	switch opts.Style {
	case "scholar":
		b.buildScholar()
	case "tournament":
		b.buildTournament()
	default:
		b.buildGoban()
	}

	pal := mgotbResolvePalette(opts.Style)
	type mgotbSlot struct {
		sub *mgotbSubmesh
		mat scenemodel.Material
	}
	slots := []mgotbSlot{
		{
			sub: b.board,
			mat: scenemodel.Material{
				Name:      "goatable_board",
				BaseColor: math3d.Vec4{X: pal.boardColor[0], Y: pal.boardColor[1], Z: pal.boardColor[2], W: 1},
				Roughness: pal.boardRough,
				Metallic:  pal.boardMetal,
			},
		},
		{
			sub: b.frame,
			mat: scenemodel.Material{
				Name:      "goatable_frame",
				BaseColor: math3d.Vec4{X: pal.frameColor[0], Y: pal.frameColor[1], Z: pal.frameColor[2], W: 1},
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			sub: b.grid,
			mat: scenemodel.Material{
				Name:      "goatable_grid",
				BaseColor: math3d.Vec4{X: pal.gridColor[0], Y: pal.gridColor[1], Z: pal.gridColor[2], W: 1},
				Roughness: pal.gridRough,
				Metallic:  pal.gridMetal,
			},
		},
		{
			sub: b.blackStone,
			mat: scenemodel.Material{
				Name:      "goatable_stone_black",
				BaseColor: math3d.Vec4{X: pal.blackStoneColor[0], Y: pal.blackStoneColor[1], Z: pal.blackStoneColor[2], W: 1},
				Roughness: pal.blackStoneRough,
				Metallic:  pal.blackStoneMetal,
			},
		},
		{
			sub: b.whiteStone,
			mat: scenemodel.Material{
				Name:      "goatable_stone_white",
				BaseColor: math3d.Vec4{X: pal.whiteStoneColor[0], Y: pal.whiteStoneColor[1], Z: pal.whiteStoneColor[2], W: 1},
				Roughness: pal.whiteStoneRough,
				Metallic:  pal.whiteStoneMetal,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      "goatable_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      "goatable_metal",
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
	}

	// Ground mesh cleanly on y=0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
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
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("goatable")
	if err := root.AddChild(node); err != nil {
		return nil, mgotbReport{}, fmt.Errorf("gen mesh goboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"goatable": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "goatable",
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

	rep := mgotbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Stones:    opts.Stones,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgotbCleanVec3(bMin),
		BoundsMax: mgotbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgotbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mgotbWriteGLB(outPath string, opts mgotbOptions) (mgotbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgotbReport{}, errors.New("gen mesh goboard: output path is required")
	}

	built, rep, err := mgotbBuild(opts)
	if err != nil {
		return mgotbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgotbReport{}, fmt.Errorf("gen mesh goboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgotbReport{}, fmt.Errorf("gen mesh goboard: mkdir: %w", err)
	}
	if err := mgotbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgotbReport{}, fmt.Errorf("gen mesh goboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgotbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgoatable-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
