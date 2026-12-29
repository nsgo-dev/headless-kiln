package meshsc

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
	mscbDefaultPreset = "stadium"
	mscbDefaultTheme  = "classic"
	mscbDefaultHome   = 24
	mscbDefaultAway   = 17
	mscbDefaultTruss  = true
	mscbDefaultSeed   = int64(1)
)

var MeshscoreboardCommand = &clikit.Command{
	Name:    "meshscoreboard",
	Summary: "Generate procedural stadium, arena jumbotron, baseball, gym, esports, and tabletop scoreboard GLBs",
	Define:  mscbDefine,
}

type mscbOptions struct {
	Preset      string
	Width       float64
	BoardHeight float64
	Home        int
	Away        int
	Truss       bool
	Theme       string
	Seed        int64
}

type mscbReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Theme       string     `json:"theme"`
	Width       float64    `json:"width"`
	BoardHeight float64    `json:"boardHeight"`
	Home        int        `json:"home"`
	Away        int        `json:"away"`
	Truss       bool       `json:"truss"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mscbResult struct {
	clikit.Result
	mscbReport
}

func mscbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		preset      string
		width       float64
		boardHeight float64
		homeScore   int
		awayScore   int
		truss       bool
		theme       string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mscbDefaultPreset, "scoreboard `style`: stadium, jumbotron, baseball, gym, esports, or tabletop")
	fs.Float64Var(&width, "width", 0, "scoreboard cabinet `width` in meters (0 uses style default)")
	fs.Float64Var(&boardHeight, "board-height", 0, "scoreboard cabinet `height` in meters (0 uses style default)")
	fs.IntVar(&homeScore, "home", mscbDefaultHome, "home team `score` displayed on LED/flip panels (0..99)")
	fs.IntVar(&awayScore, "away", mscbDefaultAway, "away team `score` displayed on LED/flip panels (0..99)")
	fs.BoolVar(&truss, "truss", mscbDefaultTruss, "include structural steel support truss, pylons, or rigging frame")
	fs.StringVar(&theme, "theme", mscbDefaultTheme, "color `theme`: classic, modern, retro, or esports")
	fs.Int64Var(&seed, "seed", mscbDefaultSeed, "deterministic PRNG `seed` for clock time, innings, and indicator variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh scoreboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh scoreboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "stadium", "jumbotron", "baseball", "gym", "esports", "tabletop":
		default:
			return clikit.Usagef("-style must be stadium, jumbotron, baseball, gym, esports, or tabletop, got %q", preset)
		}

		theme = strings.ToLower(strings.TrimSpace(theme))
		switch theme {
		case "classic", "modern", "retro", "esports":
		default:
			return clikit.Usagef("-theme must be classic, modern, retro, or esports, got %q", theme)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(boardHeight) || math.IsInf(boardHeight, 0) || boardHeight < 0 {
			return clikit.Usagef("-board-height must be finite and >= 0, got %v", boardHeight)
		}
		if homeScore < 0 || homeScore > 99 {
			return clikit.Usagef("-home must be in [0, 99], got %d", homeScore)
		}
		if awayScore < 0 || awayScore > 99 {
			return clikit.Usagef("-away must be in [0, 99], got %d", awayScore)
		}

		opts := mscbOptions{
			Preset:      preset,
			Width:       width,
			BoardHeight: boardHeight,
			Home:        homeScore,
			Away:        awayScore,
			Truss:       truss,
			Theme:       theme,
			Seed:        seed,
		}

		rep, err := mscbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mscbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshscoreboard"},
			mscbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, theme=%s, width=%.2f, boardHeight=%.2f, score=%02d-%02d, truss=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Theme, rep.Width, rep.BoardHeight, rep.Home, rep.Away, rep.Truss, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mscbPalette struct {
	enclosure     [3]float64
	truss         [3]float64
	screen        [3]float64
	digits        [3]float64
	digitEmissive float64
	trim          [3]float64
	accent        [3]float64
	accentGlow    float64
}

func mscbPaletteFor(preset, theme string) mscbPalette {
	var p mscbPalette
	switch theme {
	case "modern":
		p = mscbPalette{
			enclosure:     [3]float64{0.11, 0.13, 0.16},
			truss:         [3]float64{0.52, 0.56, 0.60},
			screen:        [3]float64{0.03, 0.035, 0.045},
			digits:        [3]float64{1.0, 0.28, 0.12},
			digitEmissive: 2.2,
			trim:          [3]float64{0.88, 0.90, 0.92},
			accent:        [3]float64{0.12, 0.42, 0.82},
			accentGlow:    0.15,
		}
	case "retro":
		p = mscbPalette{
			enclosure:     [3]float64{0.14, 0.27, 0.18},
			truss:         [3]float64{0.34, 0.37, 0.35},
			screen:        [3]float64{0.05, 0.07, 0.06},
			digits:        [3]float64{1.0, 0.78, 0.26},
			digitEmissive: 1.5,
			trim:          [3]float64{0.92, 0.89, 0.80},
			accent:        [3]float64{0.68, 0.18, 0.14},
			accentGlow:    0.0,
		}
	case "esports":
		p = mscbPalette{
			enclosure:     [3]float64{0.08, 0.09, 0.12},
			truss:         [3]float64{0.24, 0.26, 0.30},
			screen:        [3]float64{0.02, 0.025, 0.04},
			digits:        [3]float64{0.16, 0.90, 1.0},
			digitEmissive: 2.6,
			trim:          [3]float64{0.82, 0.86, 0.94},
			accent:        [3]float64{0.92, 0.18, 0.62},
			accentGlow:    1.4,
		}
	default: // classic
		p = mscbPalette{
			enclosure:     [3]float64{0.13, 0.16, 0.20},
			truss:         [3]float64{0.58, 0.61, 0.64},
			screen:        [3]float64{0.035, 0.035, 0.04},
			digits:        [3]float64{1.0, 0.62, 0.10},
			digitEmissive: 2.0,
			trim:          [3]float64{0.92, 0.92, 0.90},
			accent:        [3]float64{0.76, 0.15, 0.14},
			accentGlow:    0.08,
		}
	}

	// Preset-specific signature overrides when using classic theme.
	if theme == "classic" {
		switch preset {
		case "baseball":
			p.enclosure = [3]float64{0.12, 0.29, 0.18}
			p.digits = [3]float64{0.96, 0.86, 0.42}
			p.digitEmissive = 1.3
			p.accent = [3]float64{0.72, 0.18, 0.14}
		case "esports":
			p.digits = [3]float64{0.20, 0.88, 1.0}
			p.accent = [3]float64{0.88, 0.20, 0.58}
			p.accentGlow = 1.1
		case "gym":
			p.digits = [3]float64{1.0, 0.22, 0.10}
			p.accent = [3]float64{0.86, 0.62, 0.10}
		}
	}
	return p
}

func mscbDefaultDims(preset string) (width, boardHeight float64) {
	switch preset {
	case "jumbotron":
		return 5.2, 3.4
	case "baseball":
		return 11.0, 5.2
	case "gym":
		return 3.6, 1.8
	case "esports":
		return 9.6, 3.2
	case "tabletop":
		return 0.72, 0.38
	default: // stadium
		return 10.0, 4.8
	}
}

type mscbRNG struct {
	state uint64
}

func mscbNewRNG(seed int64) *mscbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mscbRNG{state: s}
}

func (r *mscbRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mscbRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

type mscbVec3 struct {
	x, y, z float64
}

func (v mscbVec3) add(o mscbVec3) mscbVec3 {
	return mscbVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mscbVec3) sub(o mscbVec3) mscbVec3 {
	return mscbVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mscbVec3) scale(s float64) mscbVec3 {
	return mscbVec3{v.x * s, v.y * s, v.z * s}
}

func (v mscbVec3) cross(o mscbVec3) mscbVec3 {
	return mscbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mscbVec3) norm() mscbVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return mscbVec3{0, 1, 0}
	}
	return mscbVec3{v.x / l, v.y / l, v.z / l}
}

type mscbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mscbSubmesh) addVertex(p, n mscbVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mscbSubmesh) addQuad(p0, p1, p2, p3, n mscbVec3) {
	v0 := m.addVertex(p0, n, 0, 0)
	v1 := m.addVertex(p1, n, 1, 0)
	v2 := m.addVertex(p2, n, 1, 1)
	v3 := m.addVertex(p3, n, 0, 1)
	m.indices = append(m.indices, v0, v1, v2, v0, v2, v3)
}

// addBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (m *mscbSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	c := mscbVec3{(x0 + x1) * 0.5, (y0 + y1) * 0.5, (z0 + z1) * 0.5}
	m.addOrientedBox(c, mscbVec3{1, 0, 0}, mscbVec3{0, 1, 0}, mscbVec3{0, 0, 1}, x1-x0, y1-y0, z1-z0)
}

// addOrientedBox appends a box centered at c with orthonormal axes (right, up, fwd) and extents (sx, sy, sz).
func (m *mscbSubmesh) addOrientedBox(c, right, up, fwd mscbVec3, sx, sy, sz float64) {
	if sx < 1e-6 || sy < 1e-6 || sz < 1e-6 {
		return
	}
	rx := right.scale(sx * 0.5)
	uy := up.scale(sy * 0.5)
	fz := fwd.scale(sz * 0.5)

	// 8 corners: l/r (right), b/t (up), k/f (back/front)
	lbf := c.sub(rx).sub(uy).add(fz)
	rbf := c.add(rx).sub(uy).add(fz)
	rtf := c.add(rx).add(uy).add(fz)
	ltf := c.sub(rx).add(uy).add(fz)

	lbk := c.sub(rx).sub(uy).sub(fz)
	rbk := c.add(rx).sub(uy).sub(fz)
	rtk := c.add(rx).add(uy).sub(fz)
	ltk := c.sub(rx).add(uy).sub(fz)

	// +fwd (front)
	m.addQuad(lbf, rbf, rtf, ltf, fwd)
	// -fwd (back)
	m.addQuad(rbk, lbk, ltk, rtk, fwd.scale(-1))
	// +right
	m.addQuad(rbf, rbk, rtk, rtf, right)
	// -right
	m.addQuad(lbk, lbf, ltf, ltk, right.scale(-1))
	// +up
	m.addQuad(ltf, rtf, rtk, ltk, up)
	// -up
	m.addQuad(lbk, rbk, rbf, lbf, up.scale(-1))
}

// addStrut appends a square-section structural beam connecting p0 to p1.
func (m *mscbSubmesh) addStrut(p0, p1 mscbVec3, thickness float64) {
	d := p1.sub(p0)
	length := math.Sqrt(d.x*d.x + d.y*d.y + d.z*d.z)
	if length < 1e-5 || thickness < 1e-5 {
		return
	}
	up := d.scale(1.0 / length)
	ref := mscbVec3{0, 0, 1}
	if math.Abs(up.z) > 0.9 {
		ref = mscbVec3{1, 0, 0}
	}
	right := ref.cross(up).norm()
	fwd := up.cross(right).norm()
	center := p0.add(p1).scale(0.5)
	m.addOrientedBox(center, right, up, fwd, thickness, length, thickness)
}

// addCylinder appends a closed cylinder along axis from p0 to p1 with radius r and radial sides.
func (m *mscbSubmesh) addCylinder(p0, p1 mscbVec3, r float64, sides int) {
	if sides < 6 {
		sides = 6
	}
	d := p1.sub(p0)
	length := math.Sqrt(d.x*d.x + d.y*d.y + d.z*d.z)
	if length < 1e-5 || r < 1e-5 {
		return
	}
	axis := d.scale(1.0 / length)
	ref := mscbVec3{0, 0, 1}
	if math.Abs(axis.z) > 0.9 {
		ref = mscbVec3{1, 0, 0}
	}
	uDir := ref.cross(axis).norm()
	vDir := axis.cross(uDir).norm()

	for i := 0; i < sides; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(sides)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(sides)
		n0 := uDir.scale(math.Cos(a0)).add(vDir.scale(math.Sin(a0)))
		n1 := uDir.scale(math.Cos(a1)).add(vDir.scale(math.Sin(a1)))
		b0 := p0.add(n0.scale(r))
		b1 := p0.add(n1.scale(r))
		t0 := p1.add(n0.scale(r))
		t1 := p1.add(n1.scale(r))

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		v0 := m.addVertex(b0, n0, u0, 0)
		v1 := m.addVertex(b1, n1, u1, 0)
		v2 := m.addVertex(t1, n1, u1, 1)
		v3 := m.addVertex(t0, n0, u0, 1)
		m.indices = append(m.indices, v0, v1, v2, v0, v2, v3)

		// Top cap (+axis)
		ct := m.addVertex(p1, axis, 0.5, 0.5)
		ct0 := m.addVertex(t0, axis, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		ct1 := m.addVertex(t1, axis, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.indices = append(m.indices, ct, ct0, ct1)

		// Bottom cap (-axis)
		negAxis := axis.scale(-1)
		cb := m.addVertex(p0, negAxis, 0.5, 0.5)
		cb0 := m.addVertex(b0, negAxis, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		cb1 := m.addVertex(b1, negAxis, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.indices = append(m.indices, cb, cb1, cb0)
	}
}

type mscbMaterials struct {
	enclosure *mscbSubmesh
	truss     *mscbSubmesh
	screen    *mscbSubmesh
	digits    *mscbSubmesh
	trim      *mscbSubmesh
	accent    *mscbSubmesh
}

func (m *mscbMaterials) all() []*mscbSubmesh {
	return []*mscbSubmesh{m.enclosure, m.truss, m.screen, m.digits, m.trim, m.accent}
}

// 7-segment bitmask: bit 0=a(top), 1=b(up-right), 2=c(dn-right), 3=d(bottom), 4=e(dn-left), 5=f(up-left), 6=g(mid).
var mscbSevenSegMasks = [10]uint8{
	0b0111111, // 0
	0b0000110, // 1
	0b1011011, // 2
	0b1001111, // 3
	0b1100110, // 4
	0b1101101, // 5
	0b1111101, // 6
	0b0000111, // 7
	0b1111111, // 8
	0b1101111, // 9
}

// mscbAddSevenSegDigit draws one 7-segment LED digit centered at center on the oriented plane (right, up, fwd).
func mscbAddSevenSegDigit(mats *mscbMaterials, digit int, center, right, up, fwd mscbVec3, w, h, depth float64) {
	if digit < 0 {
		digit = 0
	}
	digit %= 10
	mask := mscbSevenSegMasks[digit]
	thick := math.Min(w, h) * 0.16
	hBarLen := w - thick*1.15
	vBarLen := h*0.5 - thick*0.95
	halfW := (w - thick) * 0.5
	halfH := (h - thick) * 0.5
	qH := h * 0.25

	type segSpec struct {
		bit    uint8
		dx, dy float64
		sx, sy float64
	}
	segs := []segSpec{
		{0, 0, halfH, hBarLen, thick},
		{1, halfW, qH, thick, vBarLen},
		{2, halfW, -qH, thick, vBarLen},
		{3, 0, -halfH, hBarLen, thick},
		{4, -halfW, -qH, thick, vBarLen},
		{5, -halfW, qH, thick, vBarLen},
		{6, 0, 0, hBarLen, thick},
	}

	for _, s := range segs {
		pos := center.add(right.scale(s.dx)).add(up.scale(s.dy))
		if (mask & (1 << s.bit)) != 0 {
			mats.digits.addOrientedBox(pos.add(fwd.scale(depth*0.5)), right, up, fwd, s.sx, s.sy, depth)
		} else {
			// Unlit dark segment housing for authentic LED panel depth.
			mats.enclosure.addOrientedBox(pos.add(fwd.scale(depth*0.2)), right, up, fwd, s.sx*0.92, s.sy*0.92, depth*0.4)
		}
	}
}

// mscbAddNumber draws a multi-digit integer centered at center.
func mscbAddNumber(mats *mscbMaterials, value, numDigits int, center, right, up, fwd mscbVec3, digitW, digitH, depth float64) {
	if numDigits < 1 {
		numDigits = 1
	}
	gap := digitW * 0.28
	totalW := float64(numDigits)*digitW + float64(numDigits-1)*gap
	startX := -totalW*0.5 + digitW*0.5
	if value < 0 {
		value = 0
	}
	div := 1
	for i := 1; i < numDigits; i++ {
		div *= 10
	}
	for i := 0; i < numDigits; i++ {
		d := (value / div) % 10
		div /= 10
		cx := startX + float64(i)*(digitW+gap)
		pos := center.add(right.scale(cx))
		mscbAddSevenSegDigit(mats, d, pos, right, up, fwd, digitW, digitH, depth)
	}
}

// mscbAddClock draws MM:SS in 7-segment LED digits centered at center.
func mscbAddClock(mats *mscbMaterials, minutes, seconds int, center, right, up, fwd mscbVec3, digitW, digitH, depth float64) {
	colonW := digitW * 0.45
	pairW := digitW*2 + digitW*0.24
	offset := pairW*0.5 + colonW*0.5

	mscbAddNumber(mats, minutes, 2, center.sub(right.scale(offset)), right, up, fwd, digitW, digitH, depth)
	mscbAddNumber(mats, seconds, 2, center.add(right.scale(offset)), right, up, fwd, digitW, digitH, depth)

	dotSize := math.Min(digitW, digitH) * 0.18
	mats.digits.addOrientedBox(center.add(up.scale(digitH*0.22)).add(fwd.scale(depth*0.5)), right, up, fwd, dotSize, dotSize, depth)
	mats.digits.addOrientedBox(center.sub(up.scale(digitH*0.22)).add(fwd.scale(depth*0.5)), right, up, fwd, dotSize, dotSize, depth)
}

// mscbAddFrameBorder adds a 4-bar rectangular border around a panel on the oriented plane.
func mscbAddFrameBorder(sub *mscbSubmesh, center, right, up, fwd mscbVec3, w, h, barThick, barDepth float64) {
	halfW := w * 0.5
	halfH := h * 0.5
	c := center.add(fwd.scale(barDepth * 0.5))
	// Top and bottom bars
	sub.addOrientedBox(c.add(up.scale(halfH-barThick*0.5)), right, up, fwd, w, barThick, barDepth)
	sub.addOrientedBox(c.sub(up.scale(halfH-barThick*0.5)), right, up, fwd, w, barThick, barDepth)
	// Left and right bars
	innerH := math.Max(1e-4, h-2*barThick)
	sub.addOrientedBox(c.sub(right.scale(halfW-barThick*0.5)), right, up, fwd, barThick, innerH, barDepth)
	sub.addOrientedBox(c.add(right.scale(halfW-barThick*0.5)), right, up, fwd, barThick, innerH, barDepth)
}

// mscbAddLatticeColumn builds a 4-chord steel truss column from y0 to y1 centered at (cx, cz).
func mscbAddLatticeColumn(sub *mscbSubmesh, cx, cz, y0, y1, colW, colD, chordThick float64, bays int) {
	if bays < 1 {
		bays = 1
	}
	hx := colW * 0.5
	hz := colD * 0.5
	corners := [4][2]float64{
		{cx - hx, cz - hz},
		{cx + hx, cz - hz},
		{cx + hx, cz + hz},
		{cx - hx, cz + hz},
	}
	// Vertical chords
	for _, c := range corners {
		sub.addBox(c[0]-chordThick*0.5, y0, c[1]-chordThick*0.5, c[0]+chordThick*0.5, y1, c[1]+chordThick*0.5)
	}
	braceThick := chordThick * 0.65
	bayH := (y1 - y0) / float64(bays)
	for b := 0; b <= bays; b++ {
		y := y0 + float64(b)*bayH
		// Horizontal tie ring
		for i := 0; i < 4; i++ {
			j := (i + 1) % 4
			p0 := mscbVec3{corners[i][0], y, corners[i][1]}
			p1 := mscbVec3{corners[j][0], y, corners[j][1]}
			sub.addStrut(p0, p1, braceThick)
		}
		// X-bracing on all 4 faces
		if b < bays {
			yNext := y + bayH
			for i := 0; i < 4; i++ {
				j := (i + 1) % 4
				p00 := mscbVec3{corners[i][0], y, corners[i][1]}
				p10 := mscbVec3{corners[j][0], y, corners[j][1]}
				p01 := mscbVec3{corners[i][0], yNext, corners[i][1]}
				p11 := mscbVec3{corners[j][0], yNext, corners[j][1]}
				sub.addStrut(p00, p11, braceThick*0.85)
				sub.addStrut(p10, p01, braceThick*0.85)
			}
		}
	}
}

// mscbBuildStadium builds a tall dual-pylon outdoor steel truss stadium scoreboard.
func mscbBuildStadium(opts mscbOptions, rng *mscbRNG, mats *mscbMaterials) {
	w := opts.Width
	bh := opts.BoardHeight
	depth := math.Max(0.75, math.Min(1.4, w*0.11))

	pylonH := bh * 0.95
	if !opts.Truss {
		pylonH = math.Max(0.35, bh*0.12)
	}
	boardY0 := pylonH
	boardY1 := boardY0 + bh
	boardMidY := (boardY0 + boardY1) * 0.5

	// Main dark steel cabinet enclosure
	mats.enclosure.addBox(-w*0.5, boardY0, -depth*0.5, w*0.5, boardY1, depth*0.5)

	// Front recessed LED face
	frontZ := depth * 0.5
	marginX := w * 0.04
	marginY := bh * 0.06
	mats.screen.addBox(-w*0.5+marginX, boardY0+marginY, frontZ-0.02, w*0.5-marginX, boardY1-marginY, frontZ+0.03)

	right := mscbVec3{1, 0, 0}
	up := mscbVec3{0, 1, 0}
	fwd := mscbVec3{0, 0, 1}
	faceCenter := mscbVec3{0, boardMidY, frontZ + 0.03}

	// White outer painted border trim
	borderThick := math.Max(0.06, math.Min(w, bh)*0.022)
	mscbAddFrameBorder(mats.trim, faceCenter, right, up, fwd, w-marginX*1.6, bh-marginY*1.6, borderThick, 0.05)

	// Vertical section dividers separating HOME | CLOCK | AWAY
	divX := w * 0.19
	mats.trim.addOrientedBox(faceCenter.sub(right.scale(divX)).add(fwd.scale(0.02)), right, up, fwd, borderThick*0.7, bh*0.74, 0.04)
	mats.trim.addOrientedBox(faceCenter.add(right.scale(divX)).add(fwd.scale(0.02)), right, up, fwd, borderThick*0.7, bh*0.74, 0.04)

	// Top sponsor fascia crown
	fasciaH := bh * 0.22
	fasciaY0 := boardY1
	fasciaY1 := fasciaY0 + fasciaH
	mats.enclosure.addBox(-w*0.44, fasciaY0, -depth*0.42, w*0.44, fasciaY1, depth*0.46)
	mats.accent.addBox(-w*0.41, fasciaY0+fasciaH*0.14, depth*0.45, w*0.41, fasciaY1-fasciaH*0.14, depth*0.51)
	mscbAddFrameBorder(mats.trim, mscbVec3{0, (fasciaY0 + fasciaY1) * 0.5, depth * 0.51}, right, up, fwd, w*0.84, fasciaH*0.82, borderThick*0.8, 0.04)

	// Lower team/sponsor banner strip
	bannerH := bh * 0.14
	mats.accent.addBox(-w*0.46, boardY0-bannerH, -depth*0.35, w*0.46, boardY0, depth*0.46)
	mats.trim.addBox(-w*0.46, boardY0-bannerH-0.04, -depth*0.35, w*0.46, boardY0-bannerH, depth*0.48)

	// HOME and AWAY score panels
	scoreDigitH := bh * 0.36
	scoreDigitW := math.Min(w*0.10, scoreDigitH*0.58)
	scoreY := boardMidY + bh*0.03
	homeCenter := mscbVec3{-w * 0.32, scoreY, frontZ + 0.03}
	awayCenter := mscbVec3{w * 0.32, scoreY, frontZ + 0.03}
	mscbAddNumber(mats, opts.Home, 2, homeCenter, right, up, fwd, scoreDigitW, scoreDigitH, 0.06)
	mscbAddNumber(mats, opts.Away, 2, awayCenter, right, up, fwd, scoreDigitW, scoreDigitH, 0.06)

	// Score header accent bars above HOME & AWAY
	barW := scoreDigitW * 2.1
	barH := bh * 0.06
	mats.accent.addOrientedBox(homeCenter.add(up.scale(scoreDigitH*0.66)).add(fwd.scale(0.025)), right, up, fwd, barW, barH, 0.04)
	mats.accent.addOrientedBox(awayCenter.add(up.scale(scoreDigitH*0.66)).add(fwd.scale(0.025)), right, up, fwd, barW, barH, 0.04)

	// Center game clock (MM:SS) + Quarter/Period digit
	mins := 1 + rng.intN(14)
	secs := rng.intN(60)
	clockDigitH := bh * 0.24
	clockDigitW := math.Min(w*0.055, clockDigitH*0.56)
	clockCenter := mscbVec3{0, boardMidY + bh*0.16, frontZ + 0.03}
	mscbAddClock(mats, mins, secs, clockCenter, right, up, fwd, clockDigitW, clockDigitH, 0.06)
	mscbAddFrameBorder(mats.trim, clockCenter, right, up, fwd, clockDigitW*5.4, clockDigitH*1.45, borderThick*0.65, 0.04)

	// Period / Quarter box below clock
	period := 1 + rng.intN(4)
	periodCenter := mscbVec3{0, boardMidY - bh*0.19, frontZ + 0.03}
	mscbAddSevenSegDigit(mats, period, periodCenter, right, up, fwd, clockDigitW*1.15, clockDigitH*0.95, 0.06)
	mscbAddFrameBorder(mats.trim, periodCenter, right, up, fwd, clockDigitW*2.2, clockDigitH*1.3, borderThick*0.6, 0.04)

	// Timeout / down indicator pips under HOME and AWAY
	for side := -1; side <= 1; side += 2 {
		baseX := float64(side) * w * 0.32
		for p := 0; p < 3; p++ {
			px := baseX + (float64(p)-1.0)*scoreDigitW*0.7
			py := boardMidY - bh*0.26
			sub := mats.digits
			if p == 2 && rng.intN(2) == 0 {
				sub = mats.enclosure
			}
			sub.addBox(px-0.08, py-0.05, frontZ+0.02, px+0.08, py+0.05, frontZ+0.07)
		}
	}

	// Structural support pylons, rear truss, and service catwalk
	pylonX := w * 0.30
	if opts.Truss {
		colW := math.Max(0.45, w*0.065)
		colD := math.Max(0.45, depth*0.65)
		chord := math.Max(0.055, colW*0.12)
		bays := int(math.Max(3, math.Round(pylonH/1.1)))
		for _, sx := range []float64{-pylonX, pylonX} {
			// Anchor baseplate at y=0
			mats.truss.addBox(sx-colW*0.85, 0, -colD*0.85, sx+colW*0.85, 0.16, colD*0.85)
			mscbAddLatticeColumn(mats.truss, sx, 0, 0.16, boardY1-bh*0.08, colW, colD, chord, bays)
		}
		// Horizontal cross-beam between pylons
		midPylonY := pylonH * 0.55
		mats.truss.addStrut(mscbVec3{-pylonX, midPylonY, 0}, mscbVec3{pylonX, midPylonY, 0}, chord*1.6)
		mats.truss.addStrut(mscbVec3{-pylonX, pylonH * 0.15, 0}, mscbVec3{pylonX, midPylonY, 0}, chord*1.1)
		mats.truss.addStrut(mscbVec3{pylonX, pylonH * 0.15, 0}, mscbVec3{-pylonX, midPylonY, 0}, chord*1.1)

		// Rear service catwalk deck + handrail
		catZ0 := -depth*0.5 - 0.85
		catZ1 := -depth * 0.5
		catY := boardY0 + bh*0.18
		mats.truss.addBox(-w*0.48, catY-0.06, catZ0, w*0.48, catY, catZ1)
		// Handrail posts & top/mid rails
		railH := 1.0
		numPosts := 6
		for i := 0; i < numPosts; i++ {
			px := -w*0.46 + float64(i)*(w*0.92)/float64(numPosts-1)
			mats.trim.addBox(px-0.025, catY, catZ0, px+0.025, catY+railH, catZ0+0.05)
			// Under-catwalk diagonal knee brace
			mats.truss.addStrut(mscbVec3{px, catY - 0.55, catZ1}, mscbVec3{px, catY - 0.04, catZ0 + 0.08}, 0.045)
		}
		mats.trim.addBox(-w*0.46, catY+railH-0.04, catZ0, w*0.46, catY+railH, catZ0+0.05)
		mats.trim.addBox(-w*0.46, catY+railH*0.5-0.03, catZ0, w*0.46, catY+railH*0.5, catZ0+0.04)
	} else {
		// Compact steel pedestal feet grounded at y=0
		footW := math.Max(0.45, w*0.09)
		for _, sx := range []float64{-pylonX, pylonX} {
			mats.truss.addBox(sx-footW*0.5, 0, -depth*0.55, sx+footW*0.5, boardY0, depth*0.55)
		}
	}
}

// mscbBuildJumbotron builds a 4-sided center-hung arena LED video cube with upper/lower ribbon rings.
func mscbBuildJumbotron(opts mscbOptions, rng *mscbRNG, mats *mscbMaterials) {
	w := opts.Width
	bh := opts.BoardHeight
	halfW := w * 0.5

	// Bottom speaker/camera pod grounded at y=0
	podH := bh * 0.16
	lowerRingY0 := podH
	lowerRingH := bh * 0.14
	cubeY0 := lowerRingY0 + lowerRingH
	cubeY1 := cubeY0 + bh
	cubeMidY := (cubeY0 + cubeY1) * 0.5
	upperRingY0 := cubeY1
	upperRingH := bh * 0.14
	upperRingY1 := upperRingY0 + upperRingH

	// Lower center pod
	mats.enclosure.addBox(-halfW*0.52, 0, -halfW*0.52, halfW*0.52, podH, halfW*0.52)
	mats.truss.addBox(-halfW*0.58, 0, -halfW*0.58, halfW*0.58, 0.08, halfW*0.58)

	// Lower and upper LED ribbon rings
	for _, ring := range []struct {
		y0, y1, scale float64
	}{
		{lowerRingY0, lowerRingY0 + lowerRingH, 0.90},
		{upperRingY0, upperRingY1, 1.04},
	} {
		rw := halfW * ring.scale
		mats.enclosure.addBox(-rw, ring.y0+0.02, -rw, rw, ring.y1-0.02, rw) // ends inside the accent strips that cap it
		// Ribbon screen face band on all 4 sides
		bandH := (ring.y1 - ring.y0) * 0.68
		bandY0 := (ring.y0+ring.y1)*0.5 - bandH*0.5
		bandY1 := bandY0 + bandH
		mats.screen.addBox(-rw*0.94, bandY0, rw-0.01, rw*0.94, bandY1, rw+0.03)
		mats.screen.addBox(-rw*0.94, bandY0, -rw-0.03, rw*0.94, bandY1, -rw+0.01)
		mats.screen.addBox(rw-0.01, bandY0, -rw*0.94, rw+0.03, bandY1, rw*0.94)
		mats.screen.addBox(-rw-0.03, bandY0, -rw*0.94, -rw+0.01, bandY1, rw*0.94)
		// Accent trim strips on top and bottom of ring
		mats.accent.addBox(-rw-0.03, ring.y0, -rw-0.03, rw+0.03, ring.y0+0.06, rw+0.03)
		mats.accent.addBox(-rw-0.03, ring.y1-0.06, -rw-0.03, rw+0.03, ring.y1, rw+0.03)
	}

	// Main 4-sided cube core
	mats.enclosure.addBox(-halfW, cubeY0, -halfW, halfW, cubeY1, halfW)

	// 4 beveled corner vertical columns
	cornerW := w * 0.08
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (halfW - cornerW*0.35)
			cz := sz * (halfW - cornerW*0.35)
			mats.trim.addBox(cx-cornerW*0.5, cubeY0-0.04, cz-cornerW*0.5, cx+cornerW*0.5, cubeY1+0.04, cz+cornerW*0.5)
		}
	}

	mins := 1 + rng.intN(11)
	secs := rng.intN(60)
	period := 1 + rng.intN(4)

	// Build all 4 cardinal screen faces (+Z, -Z, +X, -X)
	faces := []struct {
		right mscbVec3
		fwd   mscbVec3
	}{
		{mscbVec3{1, 0, 0}, mscbVec3{0, 0, 1}},
		{mscbVec3{-1, 0, 0}, mscbVec3{0, 0, -1}},
		{mscbVec3{0, 0, -1}, mscbVec3{1, 0, 0}},
		{mscbVec3{0, 0, 1}, mscbVec3{-1, 0, 0}},
	}
	up := mscbVec3{0, 1, 0}
	screenW := w * 0.80
	screenH := bh * 0.82
	borderT := math.Max(0.05, w*0.015)

	for _, f := range faces {
		fc := mscbVec3{0, cubeMidY, 0}.add(f.fwd.scale(halfW + 0.02))
		// Matte black LED screen
		mats.screen.addOrientedBox(fc, f.right, up, f.fwd, screenW, screenH, 0.04)
		// White outer bezel
		mscbAddFrameBorder(mats.trim, fc.add(f.fwd.scale(0.02)), f.right, up, f.fwd, screenW+borderT*1.6, screenH+borderT*1.6, borderT, 0.05)

		// Upper video highlight bar (accent)
		mats.accent.addOrientedBox(fc.add(up.scale(screenH*0.38)).add(f.fwd.scale(0.03)), f.right, up, f.fwd, screenW*0.92, screenH*0.12, 0.03)

		// Score digits: HOME left, AWAY right, Clock top-center, Period bottom-center
		digitH := screenH * 0.30
		digitW := math.Min(screenW*0.11, digitH*0.56)
		scoreC := fc.add(f.fwd.scale(0.025))
		mscbAddNumber(mats, opts.Home, 2, scoreC.sub(f.right.scale(screenW*0.28)).sub(up.scale(screenH*0.04)), f.right, up, f.fwd, digitW, digitH, 0.05)
		mscbAddNumber(mats, opts.Away, 2, scoreC.add(f.right.scale(screenW*0.28)).sub(up.scale(screenH*0.04)), f.right, up, f.fwd, digitW, digitH, 0.05)

		clockH := screenH * 0.20
		clockW := math.Min(screenW*0.06, clockH*0.55)
		mscbAddClock(mats, mins, secs, scoreC.add(up.scale(screenH*0.14)), f.right, up, f.fwd, clockW, clockH, 0.05)
		mscbAddSevenSegDigit(mats, period, scoreC.sub(up.scale(screenH*0.22)), f.right, up, f.fwd, clockW*1.1, clockH*0.95, 0.05)
	}

	// Overhead rigging truss crown when enabled
	if opts.Truss {
		rigH := bh * 0.42
		rigTopY := upperRingY1 + rigH
		rigSpan := halfW * 0.72
		beamT := math.Max(0.07, w*0.018)
		// 4 corner vertical suspension posts + diagonal rigging struts
		for _, sx := range []float64{-rigSpan, rigSpan} {
			for _, sz := range []float64{-rigSpan, rigSpan} {
				mats.truss.addStrut(mscbVec3{sx, upperRingY1, sz}, mscbVec3{sx, rigTopY, sz}, beamT)
				mats.truss.addStrut(mscbVec3{sx, upperRingY1, sz}, mscbVec3{0, rigTopY, 0}, beamT*0.75)
			}
		}
		// Top rectangular rigging ring
		mats.truss.addStrut(mscbVec3{-rigSpan, rigTopY, -rigSpan}, mscbVec3{rigSpan, rigTopY, -rigSpan}, beamT)
		mats.truss.addStrut(mscbVec3{rigSpan, rigTopY, -rigSpan}, mscbVec3{rigSpan, rigTopY, rigSpan}, beamT)
		mats.truss.addStrut(mscbVec3{rigSpan, rigTopY, rigSpan}, mscbVec3{-rigSpan, rigTopY, rigSpan}, beamT)
		mats.truss.addStrut(mscbVec3{-rigSpan, rigTopY, rigSpan}, mscbVec3{-rigSpan, rigTopY, -rigSpan}, beamT)
		// Central hoist hub
		mats.truss.addCylinder(mscbVec3{0, rigTopY - 0.12, 0}, mscbVec3{0, rigTopY + 0.22, 0}, beamT*2.2, 12)
	}
}

// mscbBuildBaseball builds a vintage green-wall manual inning-by-inning scoreboard with top analog clock.
func mscbBuildBaseball(opts mscbOptions, rng *mscbRNG, mats *mscbMaterials) {
	w := opts.Width
	bh := opts.BoardHeight
	depth := math.Max(0.65, w*0.075)
	baseH := math.Max(0.32, bh*0.08)

	// Heavy plinth foundation grounded at y=0
	mats.truss.addBox(-w*0.52, 0, -depth*0.65, w*0.52, baseH, depth*0.65)

	boardY0 := baseH
	boardY1 := boardY0 + bh
	frontZ := depth * 0.5

	// Main vintage green-wall enclosure
	mats.enclosure.addBox(-w*0.5, boardY0, -depth*0.5, w*0.5, boardY1, depth*0.5)

	right := mscbVec3{1, 0, 0}
	up := mscbVec3{0, 1, 0}
	fwd := mscbVec3{0, 0, 1}

	// White classic outer frame trim
	borderT := math.Max(0.08, math.Min(w, bh)*0.022)
	mscbAddFrameBorder(mats.trim, mscbVec3{0, (boardY0 + boardY1) * 0.5, frontZ + 0.01}, right, up, fwd, w*0.97, bh*0.95, borderT, 0.06)

	// Architectural top pediment housing an analog stadium clock
	pedW := w * 0.34
	pedH := bh * 0.28
	pedY0 := boardY1
	pedY1 := pedY0 + pedH
	mats.enclosure.addBox(-pedW*0.5, pedY0, -depth*0.44, pedW*0.5, pedY1, depth*0.48)
	mats.trim.addBox(-pedW*0.53, pedY1-0.06, -depth*0.48, pedW*0.53, pedY1+0.06, depth*0.54)

	// Analog clock dial on pediment front
	clockR := math.Min(pedW*0.26, pedH*0.42)
	clockCY := pedY0 + pedH*0.50
	clockZ := depth * 0.48
	mats.trim.addCylinder(mscbVec3{0, clockCY, clockZ}, mscbVec3{0, clockCY, clockZ + 0.06}, clockR*1.08, 20)
	mats.screen.addCylinder(mscbVec3{0, clockCY, clockZ + 0.05}, mscbVec3{0, clockCY, clockZ + 0.08}, clockR*0.96, 20)
	// 12 clock hour ticks
	for h := 0; h < 12; h++ {
		ang := float64(h) * math.Pi / 6.0
		tx := math.Sin(ang) * clockR * 0.80
		ty := math.Cos(ang) * clockR * 0.80
		tickDir := mscbVec3{math.Sin(ang), math.Cos(ang), 0}
		tickRight := mscbVec3{math.Cos(ang), -math.Sin(ang), 0}
		mats.digits.addOrientedBox(mscbVec3{tx, clockCY + ty, clockZ + 0.095}, tickRight, tickDir, fwd, clockR*0.06, clockR*0.16, 0.02)
	}
	// Hour & minute clock hands
	hourAng := float64(1+rng.intN(11)) * math.Pi / 6.0
	minAng := float64(rng.intN(12)) * math.Pi / 6.0
	hEnd := mscbVec3{math.Sin(hourAng) * clockR * 0.48, clockCY + math.Cos(hourAng)*clockR*0.48, clockZ + 0.11}
	mEnd := mscbVec3{math.Sin(minAng) * clockR * 0.72, clockCY + math.Cos(minAng)*clockR*0.72, clockZ + 0.12}
	mats.trim.addStrut(mscbVec3{0, clockCY, clockZ + 0.11}, hEnd, clockR*0.07)
	mats.accent.addStrut(mscbVec3{0, clockCY, clockZ + 0.12}, mEnd, clockR*0.05)

	// Inning-by-inning grid (9 innings + R, H, E = 12 columns, 2 rows: AWAY top, HOME bottom)
	gridW := w * 0.86
	gridH := bh * 0.46
	gridX0 := -gridW * 0.5
	gridY0 := boardY0 + bh*0.36
	gridY1 := gridY0 + gridH
	cols := 12
	colW := gridW / float64(cols)
	rowH := gridH * 0.5

	// Header accent bar above grid
	mats.accent.addBox(gridX0, gridY1+0.06, frontZ, gridX0+gridW, gridY1+bh*0.10, frontZ+0.05)

	// Horizontal divider lines
	for r := 0; r <= 2; r++ {
		ry := gridY0 + float64(r)*rowH
		mats.trim.addBox(gridX0, ry-0.025, frontZ+0.01, gridX0+gridW, ry+0.025, frontZ+0.055)
	}
	// Vertical column dividers + recessed manual number slots
	for c := 0; c <= cols; c++ {
		cx := gridX0 + float64(c)*colW
		divW := 0.025
		if c == 9 {
			divW = 0.045 // thicker divider before R/H/E
		}
		mats.trim.addBox(cx-divW, gridY0, frontZ+0.01, cx+divW, gridY1, frontZ+0.055)

		if c < cols {
			slotCX := cx + colW*0.5
			slotW := colW * 0.74
			slotH := rowH * 0.72
			for row := 0; row < 2; row++ {
				slotCY := gridY0 + (float64(row)+0.5)*rowH
				mats.screen.addBox(slotCX-slotW*0.5, slotCY-slotH*0.5, frontZ-0.01, slotCX+slotW*0.5, slotCY+slotH*0.5, frontZ+0.03)
				// Populate R (col 9) with actual HOME/AWAY totals, other innings with deterministic single digits
				if c == 9 {
					val := opts.Home
					if row == 1 {
						val = opts.Away
					}
					dW := slotW * 0.36
					dH := slotH * 0.72
					mscbAddNumber(mats, val, 2, mscbVec3{slotCX, slotCY, frontZ + 0.03}, right, up, fwd, dW, dH, 0.04)
				} else if c < 7 || c > 9 {
					d := rng.intN(4)
					if c >= 10 {
						d = rng.intN(10)
					}
					mscbAddSevenSegDigit(mats, d, mscbVec3{slotCX, slotCY, frontZ + 0.03}, right, up, fwd, slotW*0.52, slotH*0.68, 0.04)
				}
			}
		}
	}

	// Lower Ball / Strike / Out indicator strip
	bsoY := boardY0 + bh*0.18
	bsoPanelW := w * 0.58
	mats.screen.addBox(-bsoPanelW*0.5, bsoY-bh*0.09, frontZ, bsoPanelW*0.5, bsoY+bh*0.09, frontZ+0.035)
	mscbAddFrameBorder(mats.trim, mscbVec3{0, bsoY, frontZ + 0.035}, right, up, fwd, bsoPanelW, bh*0.18, borderT*0.6, 0.04)
	lampR := math.Min(bh*0.042, w*0.015)
	groups := [3]int{3, 2, 2} // Balls (3), Strikes (2), Outs (2)
	groupX := [3]float64{-bsoPanelW * 0.30, 0, bsoPanelW * 0.30}
	for g := 0; g < 3; g++ {
		lit := rng.intN(groups[g] + 1)
		for i := 0; i < groups[g]; i++ {
			lx := groupX[g] + (float64(i)-float64(groups[g]-1)*0.5)*lampR*3.0
			sub := mats.enclosure
			if i < lit {
				sub = mats.digits
			}
			sub.addCylinder(mscbVec3{lx, bsoY, frontZ + 0.03}, mscbVec3{lx, bsoY, frontZ + 0.08}, lampR, 10)
		}
	}

	// Rear structural bracing & roof floodlight stanchions when truss is enabled
	if opts.Truss {
		braceCount := 4
		for i := 0; i < braceCount; i++ {
			bx := -w*0.40 + float64(i)*(w*0.80)/float64(braceCount-1)
			mats.truss.addStrut(mscbVec3{bx, baseH, -depth*0.5 - 1.25}, mscbVec3{bx, boardY1 - bh*0.15, -depth * 0.5}, 0.09)
			mats.truss.addBox(bx-0.16, 0, -depth*0.5-1.40, bx+0.16, baseH, -depth*0.5-1.10)
			// Top floodlight arm
			mats.truss.addStrut(mscbVec3{bx, boardY1, 0}, mscbVec3{bx, boardY1 + bh*0.16, depth * 0.75}, 0.055)
			mats.accent.addBox(bx-0.16, boardY1+bh*0.13, depth*0.65, bx+0.16, boardY1+bh*0.21, depth*0.86)
		}
	}
}

// mscbBuildGym builds a wall-mounted indoor basketball/volleyball scoreboard with horn bezel.
func mscbBuildGym(opts mscbOptions, rng *mscbRNG, mats *mscbMaterials) {
	w := opts.Width
	bh := opts.BoardHeight
	depth := math.Max(0.22, math.Min(0.40, w*0.085))
	frontZ := depth * 0.5

	// Main rectangular cabinet grounded at y=0
	mats.enclosure.addBox(-w*0.5, 0, -depth*0.5, w*0.5, bh, depth*0.5)

	right := mscbVec3{1, 0, 0}
	up := mscbVec3{0, 1, 0}
	fwd := mscbVec3{0, 0, 1}
	midY := bh * 0.5

	// Recessed matte black LED panel face
	mats.screen.addBox(-w*0.46, bh*0.07, frontZ-0.01, w*0.46, bh*0.93, frontZ+0.02)
	borderT := math.Max(0.03, math.Min(w, bh)*0.025)
	mscbAddFrameBorder(mats.trim, mscbVec3{0, midY, frontZ + 0.02}, right, up, fwd, w*0.93, bh*0.88, borderT, 0.03)

	// Top-mounted horn/buzzer bezel
	hornW := w * 0.22
	hornH := bh * 0.14
	mats.enclosure.addBox(-hornW*0.5, bh, -depth*0.38, hornW*0.5, bh+hornH, depth*0.42)
	mats.accent.addBox(-hornW*0.42, bh+hornH*0.18, depth*0.41, hornW*0.42, bh+hornH*0.82, depth*0.46)
	// Grille louvers across horn bezel
	for i := 0; i < 3; i++ {
		ly := bh + hornH*(0.30+float64(i)*0.20)
		mats.trim.addBox(-hornW*0.38, ly-0.01, depth*0.45, hornW*0.38, ly+0.01, depth*0.48)
	}

	// Center game clock (top center)
	mins := 1 + rng.intN(12)
	secs := rng.intN(60)
	clockH := bh * 0.28
	clockW := math.Min(w*0.068, clockH*0.56)
	clockC := mscbVec3{0, bh * 0.69, frontZ + 0.02}
	mscbAddClock(mats, mins, secs, clockC, right, up, fwd, clockW, clockH, 0.035)
	mscbAddFrameBorder(mats.trim, clockC, right, up, fwd, clockW*5.5, clockH*1.32, borderT*0.6, 0.025)

	// HOME (left) & GUEST/AWAY (right) scores
	scoreH := bh * 0.34
	scoreW := math.Min(w*0.095, scoreH*0.56)
	homeC := mscbVec3{-w * 0.31, bh * 0.38, frontZ + 0.02}
	awayC := mscbVec3{w * 0.31, bh * 0.38, frontZ + 0.02}
	mscbAddNumber(mats, opts.Home, 2, homeC, right, up, fwd, scoreW, scoreH, 0.035)
	mscbAddNumber(mats, opts.Away, 2, awayC, right, up, fwd, scoreW, scoreH, 0.035)

	// Accent label strips above HOME & GUEST
	mats.accent.addOrientedBox(homeC.add(up.scale(scoreH*0.66)).add(fwd.scale(0.015)), right, up, fwd, scoreW*2.2, bh*0.06, 0.025)
	mats.accent.addOrientedBox(awayC.add(up.scale(scoreH*0.66)).add(fwd.scale(0.015)), right, up, fwd, scoreW*2.2, bh*0.06, 0.025)

	// Period digit (bottom center) + Bonus/Possession indicator bars
	period := 1 + rng.intN(4)
	perC := mscbVec3{0, bh * 0.28, frontZ + 0.02}
	mscbAddSevenSegDigit(mats, period, perC, right, up, fwd, clockW*1.15, clockH*0.92, 0.035)
	mscbAddFrameBorder(mats.trim, perC, right, up, fwd, clockW*2.1, clockH*1.25, borderT*0.55, 0.025)

	// Possession indicators left/right of period
	possSide := -1.0
	if rng.intN(2) == 1 {
		possSide = 1.0
	}
	mats.digits.addBox(possSide*w*0.12-0.05, bh*0.25, frontZ+0.02, possSide*w*0.12+0.05, bh*0.31, frontZ+0.05)

	// Wall-mount Unistrut steel rails on the rear
	if opts.Truss {
		for _, sy := range []float64{bh * 0.22, bh * 0.78} {
			mats.truss.addBox(-w*0.48, sy-0.04, -depth*0.5-0.08, w*0.48, sy+0.04, -depth*0.5)
		}
		for _, sx := range []float64{-w * 0.42, w * 0.42} {
			mats.truss.addBox(sx-0.04, 0.04, -depth*0.5-0.09, sx+0.04, bh-0.04, -depth*0.5)
		}
	} else {
		// Minimal rear mounting cleats
		for _, sx := range []float64{-w * 0.36, w * 0.36} {
			mats.truss.addBox(sx-0.05, bh*0.45, -depth*0.5-0.04, sx+0.05, bh*0.55, -depth*0.5)
		}
	}
}

// mscbBuildEsports builds a wide angled multi-screen esports stage scoreboard gantry with neon strips.
func mscbBuildEsports(opts mscbOptions, rng *mscbRNG, mats *mscbMaterials) {
	w := opts.Width
	bh := opts.BoardHeight
	depth := math.Max(0.32, w*0.045)

	elevY := bh * 0.62
	if !opts.Truss {
		elevY = math.Max(0.28, bh*0.14)
	}
	midY := elevY + bh*0.5

	// 3-panel angled screen bank: center panel (44% width) + 2 canted wing panels (28% each)
	centerW := w * 0.44
	wingW := w * 0.28
	wingAngle := 18.0 * math.Pi / 180.0
	up := mscbVec3{0, 1, 0}

	type panelSpec struct {
		center mscbVec3
		right  mscbVec3
		fwd    mscbVec3
		pw, ph float64
		kind   string // "center", "left", "right"
	}

	// Left wing pivots inward around (-centerW*0.5, midY, 0)
	lRight := mscbVec3{math.Cos(wingAngle), 0, -math.Sin(wingAngle)}
	lFwd := mscbVec3{math.Sin(wingAngle), 0, math.Cos(wingAngle)}
	lCenter := mscbVec3{-centerW * 0.5, midY, 0}.sub(lRight.scale(wingW * 0.5))

	// Right wing pivots inward around (+centerW*0.5, midY, 0)
	rRight := mscbVec3{math.Cos(wingAngle), 0, math.Sin(wingAngle)}
	rFwd := mscbVec3{-math.Sin(wingAngle), 0, math.Cos(wingAngle)}
	rCenter := mscbVec3{centerW * 0.5, midY, 0}.add(rRight.scale(wingW * 0.5))

	panels := []panelSpec{
		{mscbVec3{0, midY, 0}, mscbVec3{1, 0, 0}, mscbVec3{0, 0, 1}, centerW, bh, "center"},
		{lCenter, lRight, lFwd, wingW, bh * 0.88, "left"},
		{rCenter, rRight, rFwd, wingW, bh * 0.88, "right"},
	}

	mins := 1 + rng.intN(45)
	secs := rng.intN(60)
	borderT := math.Max(0.05, bh*0.025)

	for _, p := range panels {
		// Slim dark metallic enclosure
		mats.enclosure.addOrientedBox(p.center, p.right, up, p.fwd, p.pw, p.ph, depth)
		// Matte LED screen face
		fc := p.center.add(p.fwd.scale(depth*0.5 + 0.015))
		mats.screen.addOrientedBox(fc, p.right, up, p.fwd, p.pw*0.93, p.ph*0.88, 0.03)
		// Top & bottom neon accent strips
		mats.accent.addOrientedBox(p.center.add(up.scale(p.ph*0.5+0.04)).add(p.fwd.scale(depth*0.35)), p.right, up, p.fwd, p.pw*0.98, 0.07, 0.08)
		mats.accent.addOrientedBox(p.center.sub(up.scale(p.ph*0.5+0.04)).add(p.fwd.scale(depth*0.35)), p.right, up, p.fwd, p.pw*0.98, 0.07, 0.08)
		// Thin metallic inner trim
		mscbAddFrameBorder(mats.trim, fc.add(p.fwd.scale(0.015)), p.right, up, p.fwd, p.pw*0.94, p.ph*0.89, borderT*0.7, 0.035)

		switch p.kind {
		case "center":
			// Match clock + center VS score readout
			clockH := p.ph * 0.28
			clockW := math.Min(p.pw*0.095, clockH*0.55)
			mscbAddClock(mats, mins, secs, fc.add(up.scale(p.ph*0.16)).add(p.fwd.scale(0.02)), p.right, up, p.fwd, clockW, clockH, 0.045)
			// Score comparison on lower half of center screen
			scH := p.ph * 0.24
			scW := math.Min(p.pw*0.09, scH*0.56)
			mscbAddNumber(mats, opts.Home, 2, fc.sub(p.right.scale(p.pw*0.24)).sub(up.scale(p.ph*0.18)).add(p.fwd.scale(0.02)), p.right, up, p.fwd, scW, scH, 0.045)
			mscbAddNumber(mats, opts.Away, 2, fc.add(p.right.scale(p.pw*0.24)).sub(up.scale(p.ph*0.18)).add(p.fwd.scale(0.02)), p.right, up, p.fwd, scW, scH, 0.045)
			// Center dash separator
			mats.accent.addOrientedBox(fc.sub(up.scale(p.ph*0.18)).add(p.fwd.scale(0.03)), p.right, up, p.fwd, scW*0.7, scH*0.14, 0.04)
		case "left":
			// Large HOME team score + round pips
			dH := p.ph * 0.40
			dW := math.Min(p.pw*0.24, dH*0.56)
			mscbAddNumber(mats, opts.Home, 2, fc.add(up.scale(p.ph*0.05)).add(p.fwd.scale(0.02)), p.right, up, p.fwd, dW, dH, 0.045)
			for i := 0; i < 5; i++ {
				px := (float64(i) - 2.0) * p.pw * 0.14
				sub := mats.digits
				if i >= 3 && rng.intN(2) == 0 {
					sub = mats.enclosure
				}
				sub.addOrientedBox(fc.add(p.right.scale(px)).sub(up.scale(p.ph*0.28)).add(p.fwd.scale(0.025)), p.right, up, p.fwd, p.pw*0.09, p.ph*0.06, 0.04)
			}
		case "right":
			// Large AWAY team score + round pips
			dH := p.ph * 0.40
			dW := math.Min(p.pw*0.24, dH*0.56)
			mscbAddNumber(mats, opts.Away, 2, fc.add(up.scale(p.ph*0.05)).add(p.fwd.scale(0.02)), p.right, up, p.fwd, dW, dH, 0.045)
			for i := 0; i < 5; i++ {
				px := (float64(i) - 2.0) * p.pw * 0.14
				sub := mats.digits
				if i >= 3 && rng.intN(2) == 0 {
					sub = mats.enclosure
				}
				sub.addOrientedBox(fc.add(p.right.scale(px)).sub(up.scale(p.ph*0.28)).add(p.fwd.scale(0.025)), p.right, up, p.fwd, p.pw*0.09, p.ph*0.06, 0.04)
			}
		}
	}

	// Overhead stage gantry truss arch or grounded floor plinth
	gantryX := centerW*0.5 + wingW*math.Cos(wingAngle)*0.88
	gantryZ := -wingW * math.Sin(wingAngle) * 0.12
	if opts.Truss {
		towerW := math.Max(0.38, w*0.045)
		chord := math.Max(0.045, towerW*0.12)
		topY := elevY + bh + bh*0.28
		bays := int(math.Max(4, math.Round(topY/0.95)))
		for _, sx := range []float64{-gantryX, gantryX} {
			mats.truss.addBox(sx-towerW*0.85, 0, gantryZ-towerW*0.85, sx+towerW*0.85, 0.12, gantryZ+towerW*0.85)
			mscbAddLatticeColumn(mats.truss, sx, gantryZ, 0.12, topY, towerW, towerW, chord, bays)
		}
		// Overhead horizontal box-truss span
		beamH := towerW * 0.85
		mats.truss.addBox(-gantryX, topY-beamH, gantryZ-towerW*0.45, gantryX, topY-beamH+chord, gantryZ+towerW*0.45)
		mats.truss.addBox(-gantryX, topY-chord, gantryZ-towerW*0.45, gantryX, topY, gantryZ+towerW*0.45)
		// Diagonal web members along overhead truss
		spans := 8
		spanW := (2 * gantryX) / float64(spans)
		for i := 0; i < spans; i++ {
			x0 := -gantryX + float64(i)*spanW
			x1 := x0 + spanW
			mats.truss.addStrut(mscbVec3{x0, topY - beamH, gantryZ}, mscbVec3{x1, topY, gantryZ}, chord*0.8)
			mats.truss.addStrut(mscbVec3{x1, topY - beamH, gantryZ}, mscbVec3{x0, topY, gantryZ}, chord*0.8)
		}
		// Stage light pods hanging from overhead truss
		for i := 0; i < 4; i++ {
			lx := -centerW*0.42 + float64(i)*(centerW*0.84)/3.0
			mats.enclosure.addBox(lx-0.12, topY-beamH-0.18, gantryZ+0.05, lx+0.12, topY-beamH, gantryZ+0.26)
			mats.digits.addBox(lx-0.08, topY-beamH-0.16, gantryZ+0.25, lx+0.08, topY-beamH-0.04, gantryZ+0.29)
		}
	} else {
		// Low grounded stage plinth under the display bank
		mats.truss.addBox(-centerW*0.52, 0, -depth*0.9, centerW*0.52, elevY, depth*0.9)
	}
}

// mscbBuildTabletop builds a portable tabletop scorer's board with raised shot clock.
func mscbBuildTabletop(opts mscbOptions, rng *mscbRNG, mats *mscbMaterials) {
	w := opts.Width
	bh := opts.BoardHeight
	depth := math.Max(0.14, w*0.24)
	footH := math.Max(0.014, bh*0.04)

	// 4 rubberized/metal feet grounded at y=0
	for _, sx := range []float64{-w * 0.42, w * 0.42} {
		for _, sz := range []float64{-depth * 0.38, depth * 0.38} {
			mats.truss.addCylinder(mscbVec3{sx, 0, sz}, mscbVec3{sx, footH, sz}, math.Max(0.016, w*0.026), 10)
		}
	}

	// Main angled A-frame / wedge console body
	bodyY0 := footH
	bodyMidY := bodyY0 + bh*0.5
	tilt := 14.0 * math.Pi / 180.0
	right := mscbVec3{1, 0, 0}
	up := mscbVec3{0, math.Cos(tilt), -math.Sin(tilt)}
	fwd := mscbVec3{0, math.Sin(tilt), math.Cos(tilt)}

	bodyCenter := mscbVec3{0, bodyMidY, 0}
	mats.enclosure.addOrientedBox(bodyCenter, right, up, fwd, w, bh, depth*0.58)
	// Base tray connecting feet to angled housing
	mats.enclosure.addBox(-w*0.48, bodyY0, -depth*0.46, w*0.48, bodyY0+bh*0.14, depth*0.46)

	// Front recessed scorer's face
	fc := bodyCenter.add(fwd.scale(depth*0.29 + 0.005))
	mats.screen.addOrientedBox(fc, right, up, fwd, w*0.90, bh*0.82, 0.012)
	borderT := math.Max(0.012, math.Min(w, bh)*0.032)
	mscbAddFrameBorder(mats.trim, fc.add(fwd.scale(0.006)), right, up, fwd, w*0.92, bh*0.84, borderT, 0.014)

	// HOME & AWAY score digits
	dH := bh * 0.44
	dW := math.Min(w*0.125, dH*0.56)
	homeC := fc.sub(right.scale(w * 0.27)).add(fwd.scale(0.008))
	awayC := fc.add(right.scale(w * 0.27)).add(fwd.scale(0.008))
	mscbAddNumber(mats, opts.Home, 2, homeC, right, up, fwd, dW, dH, 0.014)
	mscbAddNumber(mats, opts.Away, 2, awayC, right, up, fwd, dW, dH, 0.014)

	// Flip-card ring/header accent bars
	mats.accent.addOrientedBox(homeC.add(up.scale(dH*0.68)).add(fwd.scale(0.006)), right, up, fwd, dW*2.2, bh*0.09, 0.012)
	mats.accent.addOrientedBox(awayC.add(up.scale(dH*0.68)).add(fwd.scale(0.006)), right, up, fwd, dW*2.2, bh*0.09, 0.012)

	// Center period digit
	period := 1 + rng.intN(4)
	mscbAddSevenSegDigit(mats, period, fc.add(fwd.scale(0.008)), right, up, fwd, dW*0.85, dH*0.72, 0.014)

	// Top-mounted 24-second shot clock module
	shotW := w * 0.34
	shotH := bh * 0.42
	shotD := depth * 0.36
	shotCenter := bodyCenter.add(up.scale(bh*0.5 + shotH*0.5 + 0.01))
	mats.enclosure.addOrientedBox(shotCenter, right, up, fwd, shotW, shotH, shotD)
	shotFC := shotCenter.add(fwd.scale(shotD*0.5 + 0.004))
	mats.screen.addOrientedBox(shotFC, right, up, fwd, shotW*0.86, shotH*0.76, 0.010)
	mscbAddFrameBorder(mats.trim, shotFC.add(fwd.scale(0.005)), right, up, fwd, shotW*0.88, shotH*0.78, borderT*0.75, 0.012)
	shotClockVal := 5 + rng.intN(20)
	mscbAddNumber(mats, shotClockVal, 2, shotFC.add(fwd.scale(0.006)), right, up, fwd, shotW*0.28, shotH*0.58, 0.012)

	// Optional folding rear support easel & carry handle when truss is enabled
	if opts.Truss {
		strutT := math.Max(0.010, w*0.016)
		for _, sx := range []float64{-w * 0.34, w * 0.34} {
			pTop := bodyCenter.add(right.scale(sx)).add(up.scale(bh * 0.32)).sub(fwd.scale(depth * 0.28))
			pBot := mscbVec3{sx, footH, -depth * 0.44}
			mats.truss.addStrut(pTop, pBot, strutT)
		}
		// Side carry handle loop on top
		handleY := bodyY0 + bh + shotH + 0.04
		mats.truss.addStrut(mscbVec3{-shotW * 0.38, handleY - 0.04, -0.02}, mscbVec3{-shotW * 0.38, handleY, -0.02}, strutT)
		mats.truss.addStrut(mscbVec3{shotW * 0.38, handleY - 0.04, -0.02}, mscbVec3{shotW * 0.38, handleY, -0.02}, strutT)
		mats.truss.addStrut(mscbVec3{-shotW * 0.38, handleY, -0.02}, mscbVec3{shotW * 0.38, handleY, -0.02}, strutT)
	}
}

func mscbBuildScene(opts mscbOptions) (*scenemodel.Built, mscbReport, error) {
	defW, defH := mscbDefaultDims(opts.Preset)
	if opts.Width <= 0 {
		opts.Width = defW
	}
	if opts.BoardHeight <= 0 {
		opts.BoardHeight = defH
	}

	mats := &mscbMaterials{
		enclosure: &mscbSubmesh{},
		truss:     &mscbSubmesh{},
		screen:    &mscbSubmesh{},
		digits:    &mscbSubmesh{},
		trim:      &mscbSubmesh{},
		accent:    &mscbSubmesh{},
	}
	rng := mscbNewRNG(opts.Seed)

	switch opts.Preset {
	case "stadium":
		mscbBuildStadium(opts, rng, mats)
	case "jumbotron":
		mscbBuildJumbotron(opts, rng, mats)
	case "baseball":
		mscbBuildBaseball(opts, rng, mats)
	case "gym":
		mscbBuildGym(opts, rng, mats)
	case "esports":
		mscbBuildEsports(opts, rng, mats)
	case "tabletop":
		mscbBuildTabletop(opts, rng, mats)
	default:
		return nil, mscbReport{}, fmt.Errorf("gen mesh scoreboard: unknown style %q", opts.Preset)
	}

	// Ground every style cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mscbPaletteFor(opts.Preset, opts.Theme)
	matDefs := []struct {
		sub *mscbSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.enclosure,
			mat: scenemodel.Material{
				Name:      "scoreboard_enclosure",
				BaseColor: math3d.Vec4{X: float32(pal.enclosure[0]), Y: float32(pal.enclosure[1]), Z: float32(pal.enclosure[2]), W: 1},
				Roughness: 0.48,
				Metallic:  0.55,
			},
		},
		{
			sub: mats.truss,
			mat: scenemodel.Material{
				Name:      "scoreboard_truss",
				BaseColor: math3d.Vec4{X: float32(pal.truss[0]), Y: float32(pal.truss[1]), Z: float32(pal.truss[2]), W: 1},
				Roughness: 0.42,
				Metallic:  0.85,
			},
		},
		{
			sub: mats.screen,
			mat: scenemodel.Material{
				Name:      "scoreboard_screen",
				BaseColor: math3d.Vec4{X: float32(pal.screen[0]), Y: float32(pal.screen[1]), Z: float32(pal.screen[2]), W: 1},
				Roughness: 0.28,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.digits,
			mat: scenemodel.Material{
				Name:      "scoreboard_digits",
				BaseColor: math3d.Vec4{X: float32(pal.digits[0]), Y: float32(pal.digits[1]), Z: float32(pal.digits[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.digits[0] * pal.digitEmissive),
					Y: float32(pal.digits[1] * pal.digitEmissive),
					Z: float32(pal.digits[2] * pal.digitEmissive),
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "scoreboard_trim",
				BaseColor: math3d.Vec4{X: float32(pal.trim[0]), Y: float32(pal.trim[1]), Z: float32(pal.trim[2]), W: 1},
				Roughness: 0.55,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "scoreboard_accent",
				BaseColor: math3d.Vec4{X: float32(pal.accent[0]), Y: float32(pal.accent[1]), Z: float32(pal.accent[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(pal.accent[0] * pal.accentGlow),
					Y: float32(pal.accent[1] * pal.accentGlow),
					Z: float32(pal.accent[2] * pal.accentGlow),
				},
				Roughness: 0.35,
				Metallic:  0.20,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("scoreboard")
	if err := root.AddChild(node); err != nil {
		return nil, mscbReport{}, fmt.Errorf("gen mesh scoreboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"scoreboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "scoreboard",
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

	rep := mscbReport{
		Preset:      opts.Preset,
		Theme:       opts.Theme,
		Width:       opts.Width,
		BoardHeight: opts.BoardHeight,
		Home:        opts.Home,
		Away:        opts.Away,
		Truss:       opts.Truss,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mscbCleanVec3(bMin),
		BoundsMax:   mscbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mscbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mscbWriteGLB(outPath string, opts mscbOptions) (mscbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mscbReport{}, errors.New("gen mesh scoreboard: output path is required")
	}

	built, rep, err := mscbBuildScene(opts)
	if err != nil {
		return mscbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mscbReport{}, fmt.Errorf("gen mesh scoreboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mscbReport{}, fmt.Errorf("gen mesh scoreboard: mkdir: %w", err)
	}
	if err := mscbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mscbReport{}, fmt.Errorf("gen mesh scoreboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mscbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshscoreboard-*.tmp")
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
