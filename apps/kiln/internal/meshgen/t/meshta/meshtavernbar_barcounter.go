package meshta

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbrcnDefaultStyle  = "pub"
	mbrcnDefaultWidth  = 3.6
	mbrcnDefaultDepth  = 1.2
	mbrcnDefaultHeight = 1.12
	mbrcnDefaultStools = 3
	mbrcnDefaultLit    = true
	mbrcnDefaultSeed   = int64(1)

	mbrcnMinStools = 0
	mbrcnMaxStools = 5
)

// mbrcnCommand builds the pub, saloon-counter and neon styles of kiln gen mesh tavernbar, the models kiln gen mesh barcounter made before it was merged into tavernbar.
var mbrcnCommand = &clikit.Command{
	Name:   "meshtavernbar",
	Define: mbrcnDefine,
}

type mbrcnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Stools int
	Lit    bool
	Seed   int64
}

type mbrcnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stools    int        `json:"stools"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbrcnResult struct {
	clikit.Result
	mbrcnReport
}

func mbrcnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		stools  int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbrcnDefaultStyle, "bar counter `style`: pub, saloon, or neon")
	fs.Float64Var(&width, "width", mbrcnDefaultWidth, "counter `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mbrcnDefaultDepth, "counter assembly `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mbrcnDefaultHeight, "countertop `height` along +Y in meters (> 0)")
	fs.IntVar(&stools, "stools", mbrcnDefaultStools, "number of barstools lined up along the front rail (0..5)")
	fs.BoolVar(&lit, "lit", mbrcnDefaultLit, "include glowing under-bar LED strips, tap medallions, and signage")
	fs.Int64Var(&seed, "seed", mbrcnDefaultSeed, "deterministic PRNG `seed` for bottle, glass, and stool placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tavernbar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tavernbar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbrcnValidStyle(style) {
			return clikit.Usagef("-style must be pub, saloon, or neon, got %q", style)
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
		if stools < mbrcnMinStools || stools > mbrcnMaxStools {
			return clikit.Usagef("-stools must be in [%d, %d], got %d", mbrcnMinStools, mbrcnMaxStools, stools)
		}

		opts := mbrcnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Stools: stools,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mbrcnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrcnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtavernbar"},
			mbrcnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, stools=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Stools, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbrcnValidStyle(style string) bool {
	switch style {
	case "pub", "saloon", "neon":
		return true
	default:
		return false
	}
}

// mbrcnPalette holds PBR material parameters for the bar counter material channels.
type mbrcnPalette struct {
	bodyColor [3]float32
	bodyRough float32
	bodyMetal float32

	topColor [3]float32
	topRough float32
	topMetal float32

	metalColor [3]float32
	metalRough float32
	metalMetal float32

	cushionColor [3]float32
	cushionRough float32
	cushionMetal float32

	glassColor [3]float32
	glassRough float32
	glassMetal float32

	accentColor [3]float32
	accentRough float32
	accentMetal float32

	glowColor    [3]float32
	glowEmissive [3]float32

	glowAltColor    [3]float32
	glowAltEmissive [3]float32
}

func mbrcnResolvePalette(style string) mbrcnPalette {
	switch style {
	case "saloon":
		return mbrcnPalette{
			bodyColor:       [3]float32{0.34, 0.16, 0.09}, // Weathered Wild-West mahogany
			bodyRough:       0.72,
			bodyMetal:       0.02,
			topColor:        [3]float32{0.44, 0.22, 0.11}, // Worn oiled mahogany bar planks
			topRough:        0.44,
			topMetal:        0.04,
			metalColor:      [3]float32{0.72, 0.54, 0.22}, // Aged tarnished brass rail & spittoon
			metalRough:      0.34,
			metalMetal:      0.88,
			cushionColor:    [3]float32{0.42, 0.26, 0.14}, // Saddle-brown timber/leather seats
			cushionRough:    0.66,
			cushionMetal:    0.02,
			glassColor:      [3]float32{0.58, 0.34, 0.12}, // Amber whiskey bottle glass
			glassRough:      0.14,
			glassMetal:      0.06,
			accentColor:     [3]float32{0.20, 0.14, 0.10}, // Dark wrought iron straps & corks
			accentRough:     0.58,
			accentMetal:     0.52,
			glowColor:       [3]float32{0.98, 0.72, 0.28}, // Warm kerosene lantern amber
			glowEmissive:    [3]float32{1.55, 0.92, 0.24},
			glowAltColor:    [3]float32{0.96, 0.44, 0.16}, // Ember orange accent
			glowAltEmissive: [3]float32{1.35, 0.48, 0.14},
		}
	case "neon":
		return mbrcnPalette{
			bodyColor:       [3]float32{0.07, 0.08, 0.11}, // Sleek dark smoked acrylic fascia
			bodyRough:       0.26,
			bodyMetal:       0.12,
			topColor:        [3]float32{0.10, 0.11, 0.15}, // Glossy obsidian acrylic countertop
			topRough:        0.12,
			topMetal:        0.18,
			metalColor:      [3]float32{0.78, 0.81, 0.85}, // Brushed stainless steel & chrome
			metalRough:      0.20,
			metalMetal:      0.94,
			cushionColor:    [3]float32{0.16, 0.14, 0.22}, // Charcoal-indigo synthetic leather
			cushionRough:    0.46,
			cushionMetal:    0.06,
			glassColor:      [3]float32{0.24, 0.68, 0.78}, // Translucent cyan-tinted barware glass
			glassRough:      0.08,
			glassMetal:      0.08,
			accentColor:     [3]float32{0.14, 0.15, 0.19}, // Matte anodized bar mat & trim
			accentRough:     0.64,
			accentMetal:     0.35,
			glowColor:       [3]float32{0.14, 0.92, 0.98}, // Cyberpunk neon cyan LED
			glowEmissive:    [3]float32{0.20, 1.85, 2.10},
			glowAltColor:    [3]float32{0.96, 0.18, 0.72}, // Cyberpunk neon magenta LED
			glowAltEmissive: [3]float32{1.95, 0.24, 1.45},
		}
	default: // "pub"
		return mbrcnPalette{
			bodyColor:       [3]float32{0.24, 0.14, 0.08}, // Warm dark-oak Victorian wainscoting
			bodyRough:       0.56,
			bodyMetal:       0.03,
			topColor:        [3]float32{0.31, 0.17, 0.09}, // Deep varnished oak countertop
			topRough:        0.24,
			topMetal:        0.05,
			metalColor:      [3]float32{0.84, 0.66, 0.26}, // Gleaming polished brass taps & rail
			metalRough:      0.22,
			metalMetal:      0.92,
			cushionColor:    [3]float32{0.38, 0.09, 0.09}, // Deep oxblood tufted pub leather
			cushionRough:    0.48,
			cushionMetal:    0.04,
			glassColor:      [3]float32{0.22, 0.46, 0.24}, // Classic pub bottle & pint glass tint
			glassRough:      0.12,
			glassMetal:      0.06,
			accentColor:     [3]float32{0.15, 0.11, 0.09}, // Dark walnut tap handles & coasters
			accentRough:     0.42,
			accentMetal:     0.12,
			glowColor:       [3]float32{0.98, 0.78, 0.36}, // Warm amber tap medallion glow
			glowEmissive:    [3]float32{1.50, 1.05, 0.34},
			glowAltColor:    [3]float32{0.88, 0.24, 0.14}, // Warm ruby ale crest glow
			glowAltEmissive: [3]float32{1.30, 0.28, 0.16},
		}
	}
}

// mbrcnRNG is a deterministic splitmix64 PRNG so output is identical across platforms.
type mbrcnRNG struct {
	state uint64
}

func mbrcnNewRNG(seed int64) *mbrcnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbrcnRNG{state: s}
}

func (r *mbrcnRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrcnRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mbrcnRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mbrcnVec3 struct {
	x, y, z float64
}

func (v mbrcnVec3) add(o mbrcnVec3) mbrcnVec3 { return mbrcnVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mbrcnVec3) sub(o mbrcnVec3) mbrcnVec3 { return mbrcnVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mbrcnVec3) mul(s float64) mbrcnVec3   { return mbrcnVec3{v.x * s, v.y * s, v.z * s} }
func (v mbrcnVec3) dot(o mbrcnVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mbrcnVec3) cross(o mbrcnVec3) mbrcnVec3 {
	return mbrcnVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mbrcnVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mbrcnVec3) norm() mbrcnVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mbrcnVec3{0, 1, 0}
	}
	return mbrcnVec3{v.x / l, v.y / l, v.z / l}
}

type mbrcnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbrcnSubmesh) addVertex(p, n mbrcnVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbrcnSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbrcnSubmesh) addFlatQuad(a, b, c, d mbrcnVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mbrcnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mbrcnVec3{cx, cy, cz},
		mbrcnVec3{1, 0, 0},
		mbrcnVec3{0, 1, 0},
		mbrcnVec3{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *mbrcnSubmesh) addOrientedBox(center, ax, ay, az mbrcnVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx := ax.mul(sx * 0.5)
	hy := ay.mul(sy * 0.5)
	hz := az.mul(sz * 0.5)

	pt := func(ix, iy, iz float64) mbrcnVec3 {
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

	// +Z front
	m.addFlatQuad(p001, p101, p111, p011, 0, 0, sx, sy)
	// -Z back
	m.addFlatQuad(p100, p000, p010, p110, 0, 0, sx, sy)
	// +X right
	m.addFlatQuad(p101, p100, p110, p111, 0, 0, sz, sy)
	// -X left
	m.addFlatQuad(p000, p001, p011, p010, 0, 0, sz, sy)
	// +Y top
	m.addFlatQuad(p011, p111, p110, p010, 0, 0, sx, sz)
	// -Y bottom
	m.addFlatQuad(p000, p100, p101, p001, 0, 0, sx, sz)
}

// addTubeSegment appends a tapered cylinder between p0 and p1 with radii r0 and r1.
func (m *mbrcnSubmesh) addTubeSegment(p0, p1 mbrcnVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-7 || segs < 3 {
		return
	}
	dir := axis.mul(1.0 / length)
	ref := mbrcnVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = mbrcnVec3{1, 0, 0}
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

		m.addVertex(q0, n, t*2.0, 0)
		m.addVertex(q1, n, t*2.0, length)
	}

	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i3, i1)
		m.addTri(i0, i2, i3)
	}

	if capEnds && r0 > 1e-6 {
		nBot := dir.mul(-1)
		cIdx := m.addVertex(p0, nBot, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := sideA.mul(ca).add(sideB.mul(sa))
			m.addVertex(p0.add(rad.mul(r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring+uint32(i+1), ring+uint32(i))
		}
	}
	if capEnds && r1 > 1e-6 {
		cIdx := m.addVertex(p1, dir, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := sideA.mul(ca).add(sideB.mul(sa))
			m.addVertex(p1.add(rad.mul(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring+uint32(i), ring+uint32(i+1))
		}
	}
}

// addLathe appends a surface of revolution around the vertical axis at (cx, cz).
// profile holds (radius, y) pairs in ascending Y order.
func (m *mbrcnSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	base := uint32(len(m.positions))

	for ri := 0; ri < rings; ri++ {
		r := profile[ri][0]
		y := profile[ri][1]
		var dr, dy float64
		switch {
		case ri == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case ri == rings-1:
			dr = r - profile[ri-1][0]
			dy = y - profile[ri-1][1]
		default:
			dr = profile[ri+1][0] - profile[ri-1][0]
			dy = profile[ri+1][1] - profile[ri-1][1]
		}
		// Outward radial normal component is dy, vertical is -dr.
		nRad := dy
		nY := -dr
		nLen := math.Sqrt(nRad*nRad + nY*nY)
		if nLen < 1e-9 {
			nRad, nY = 1, 0
		} else {
			nRad /= nLen
			nY /= nLen
		}
		vCoord := float64(ri) / float64(rings-1)

		for si := 0; si <= segs; si++ {
			t := float64(si) / float64(segs)
			ang := t * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mbrcnVec3{cx + r*ca, y, cz + r*sa}
			n := mbrcnVec3{nRad * ca, nY, nRad * sa}
			m.addVertex(p, n, t*2.0, vCoord)
		}
	}

	stride := uint32(segs + 1)
	for ri := 0; ri < rings-1; ri++ {
		for si := 0; si < segs; si++ {
			i0 := base + uint32(ri)*stride + uint32(si)
			i1 := i0 + stride
			i2 := i0 + 1
			i3 := i1 + 1
			m.addTri(i0, i1, i3)
			m.addTri(i0, i3, i2)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		r0, y0 := profile[0][0], profile[0][1]
		cIdx := m.addVertex(mbrcnVec3{cx, y0, cz}, mbrcnVec3{0, -1, 0}, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for si := 0; si <= segs; si++ {
			ang := float64(si) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(mbrcnVec3{cx + r0*ca, y0, cz + r0*sa}, mbrcnVec3{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for si := 0; si < segs; si++ {
			m.addTri(cIdx, ring+uint32(si), ring+uint32(si+1))
		}
	}
	if capTop && profile[rings-1][0] > 1e-6 {
		r1, y1 := profile[rings-1][0], profile[rings-1][1]
		cIdx := m.addVertex(mbrcnVec3{cx, y1, cz}, mbrcnVec3{0, 1, 0}, 0.5, 0.5)
		ring := uint32(len(m.positions))
		for si := 0; si <= segs; si++ {
			ang := float64(si) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(mbrcnVec3{cx + r1*ca, y1, cz + r1*sa}, mbrcnVec3{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for si := 0; si < segs; si++ {
			m.addTri(cIdx, ring+uint32(si+1), ring+uint32(si))
		}
	}
}

// addTorus appends a horizontal ring torus centered at (cx, cy, cz) with major radius R and minor radius r.
func (m *mbrcnSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 3 || minSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rad := majorR + minorR*cp
			p := mbrcnVec3{cx + rad*ct, cy + minorR*sp, cz + rad*st}
			n := mbrcnVec3{cp * ct, sp, cp * st}
			m.addVertex(p, n, u*4.0, v*2.0)
		}
	}
	stride := uint32(minSegs + 1)
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + stride
			i2 := i0 + 1
			i3 := i1 + 1
			m.addTri(i0, i3, i1)
			m.addTri(i0, i2, i3)
		}
	}
}

// mbrcnBuilder aggregates all material submeshes for the procedural bar counter.
type mbrcnBuilder struct {
	opts    mbrcnOptions
	rng     *mbrcnRNG
	body    *mbrcnSubmesh
	top     *mbrcnSubmesh
	metal   *mbrcnSubmesh
	cushion *mbrcnSubmesh
	glass   *mbrcnSubmesh
	accent  *mbrcnSubmesh
	glow    *mbrcnSubmesh
	glowAlt *mbrcnSubmesh
}

func mbrcnNewBuilder(opts mbrcnOptions) *mbrcnBuilder {
	return &mbrcnBuilder{
		opts:    opts,
		rng:     mbrcnNewRNG(opts.Seed),
		body:    &mbrcnSubmesh{},
		top:     &mbrcnSubmesh{},
		metal:   &mbrcnSubmesh{},
		cushion: &mbrcnSubmesh{},
		glass:   &mbrcnSubmesh{},
		accent:  &mbrcnSubmesh{},
		glow:    &mbrcnSubmesh{},
		glowAlt: &mbrcnSubmesh{},
	}
}

// mbrcnLayout holds derived structural dimensions for consistent alignment across parts.
type mbrcnLayout struct {
	w          float64 // total counter width along X
	d          float64 // requested assembly depth along Z
	h          float64 // countertop top height along Y
	bodyDepth  float64 // cabinet body depth
	bodyZ      float64 // cabinet body center Z
	frontZ     float64 // cabinet front apron Z (+Z face)
	rearZ      float64 // cabinet rear edge Z (-Z face)
	topThick   float64 // countertop slab thickness
	overhangF  float64 // front countertop overhang (+Z)
	overhangS  float64 // side countertop overhang
	plinthH    float64 // toe-kick plinth height
	footRailY  float64 // footrail center Y
	footRailZ  float64 // footrail center Z
	hasLReturn bool    // whether left end has a short L-return wing
	returnLen  float64 // L-return extension toward -Z
}

func mbrcnComputeLayout(opts mbrcnOptions) mbrcnLayout {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	bodyDepth := math.Max(0.42, math.Min(d*0.48, 0.78))
	bodyZ := -d * 0.14
	frontZ := bodyZ + bodyDepth*0.5
	rearZ := bodyZ - bodyDepth*0.5
	topThick := math.Max(0.045, h*0.055)
	overhangF := math.Max(0.09, bodyDepth*0.24)
	overhangS := math.Max(0.04, w*0.018)
	plinthH := h * 0.11
	footRailY := h * 0.17
	footRailZ := frontZ + overhangF*0.85
	hasLReturn := opts.Style != "saloon" && w >= 1.6
	returnLen := math.Min(d*0.44, w*0.28)

	return mbrcnLayout{
		w:          w,
		d:          d,
		h:          h,
		bodyDepth:  bodyDepth,
		bodyZ:      bodyZ,
		frontZ:     frontZ,
		rearZ:      rearZ,
		topThick:   topThick,
		overhangF:  overhangF,
		overhangS:  overhangS,
		plinthH:    plinthH,
		footRailY:  footRailY,
		footRailZ:  footRailZ,
		hasLReturn: hasLReturn,
		returnLen:  returnLen,
	}
}

func (b *mbrcnBuilder) buildAll() {
	l := mbrcnComputeLayout(b.opts)

	b.buildCounterCore(l)
	b.buildFrontFacade(l)
	b.buildRearShelves(l)
	b.buildFootRail(l)
	b.buildCountertopProps(l)
	b.buildStyleSpecials(l)
	b.buildBarstools(l)
}

// buildCounterCore constructs the grounded plinth, main counter carcass, L-return wing, and overhanging countertop.
func (b *mbrcnBuilder) buildCounterCore(l mbrcnLayout) {
	cabH := l.h - l.topThick
	wallT := math.Max(0.045, l.bodyDepth*0.10)

	// Recessed toe-kick plinth grounded at y = 0.
	plinthRecess := math.Min(0.05, l.bodyDepth*0.09)
	plinthDepth := l.bodyDepth - plinthRecess
	plinthZ := l.bodyZ - plinthRecess*0.5
	b.accent.addBox(0, l.plinthH*0.5, plinthZ, l.w-0.04, l.plinthH, plinthDepth)

	// Front apron wall (above plinth up to underside of countertop).
	apronH := cabH - l.plinthH
	apronY := l.plinthH + apronH*0.5
	b.body.addBox(0, apronY, l.frontZ-wallT*0.5, l.w, apronH, wallT)

	// Left and right end panels grounded at y = 0.
	b.body.addBox(-l.w*0.5+wallT*0.5, cabH*0.5, l.bodyZ, wallT, cabH, l.bodyDepth)
	b.body.addBox(l.w*0.5-wallT*0.5, cabH*0.5, l.bodyZ, wallT, cabH, l.bodyDepth)

	// Internal floor deck inside the rear shelving cavity.
	b.body.addBox(0, l.plinthH+wallT*0.4, l.bodyZ, l.w-wallT*1.6, wallT*0.8, l.bodyDepth-wallT*0.6)

	// Main overhanging varnished countertop slab.
	topDepth := l.bodyDepth + l.overhangF
	topZ := l.bodyZ + l.overhangF*0.5
	topY := l.h - l.topThick*0.5
	b.top.addBox(0, topY, topZ, l.w+l.overhangS*2, l.topThick, topDepth)

	// Countertop edge trim / bullnose molding along front (+Z).
	frontEdgeZ := topZ + topDepth*0.5
	if b.opts.Style == "pub" {
		// Padded oxblood leather bartender/patron armrest bolster along front edge.
		r := l.topThick * 0.48
		b.cushion.addTubeSegment(
			mbrcnVec3{-l.w*0.5 - l.overhangS, l.h - r*0.85, frontEdgeZ + r*0.35},
			mbrcnVec3{l.w*0.5 + l.overhangS, l.h - r*0.85, frontEdgeZ + r*0.35},
			r, r, 10, true,
		)
		// Subtle under-top molding fillet.
		b.body.addBox(0, l.h-l.topThick-0.022, l.frontZ+l.overhangF*0.35, l.w+l.overhangS*1.4, 0.044, l.overhangF*0.7)
	} else if b.opts.Style == "neon" {
		// Brushed-steel beveled front lip.
		b.metal.addBox(0, topY, frontEdgeZ+0.01, l.w+l.overhangS*2.04, l.topThick*0.55, 0.022)
	} else {
		// Saloon thick bullnose timber lip & corner brass edge guards.
		b.top.addBox(0, topY, frontEdgeZ+0.012, l.w+l.overhangS*2.02, l.topThick*0.82, 0.026)
		b.metal.addBox(-l.w*0.5-l.overhangS, topY, frontEdgeZ+0.012, 0.045, l.topThick*0.92, 0.042)
		b.metal.addBox(l.w*0.5+l.overhangS, topY, frontEdgeZ+0.012, 0.045, l.topThick*0.92, 0.042)
	}

	// Short L-return wing on the -X end for pub & neon.
	if l.hasLReturn {
		wingW := math.Min(l.bodyDepth*0.92, l.w*0.24)
		wingX := -l.w*0.5 + wingW*0.5
		wingZ := l.rearZ - l.returnLen*0.5
		// Wing plinth.
		b.accent.addBox(wingX, l.plinthH*0.5, wingZ, wingW-0.03, l.plinthH, l.returnLen-0.02)
		// Wing body walls.
		b.body.addBox(wingX, apronY, wingZ, wingW, apronH, l.returnLen)
		// Wing overhanging countertop seamlessly meeting the main top.
		b.top.addBox(wingX-l.overhangS*0.5, topY, wingZ-l.overhangS*0.5, wingW+l.overhangS, l.topThick, l.returnLen+l.overhangS)
		if b.opts.Style == "neon" {
			b.metal.addBox(wingX-wingW*0.5-l.overhangS-0.008, topY, wingZ-l.overhangS*0.5, 0.02, l.topThick*0.55, l.returnLen+l.overhangS)
		}
	}
}

// buildFrontFacade adds style-specific architectural paneling, pilasters, ribs, and under-bar lighting.
func (b *mbrcnBuilder) buildFrontFacade(l mbrcnLayout) {
	cabH := l.h - l.topThick
	panelBot := l.plinthH + 0.03
	panelTop := cabH - 0.04
	panelH := panelTop - panelBot
	if panelH <= 0.05 {
		return
	}
	panelMidY := (panelBot + panelTop) * 0.5

	numBays := int(math.Max(2, math.Round(l.w/0.85)))
	if numBays > 6 {
		numBays = 6
	}
	bayW := (l.w - 0.14) / float64(numBays)

	switch b.opts.Style {
	case "pub":
		// Classic Victorian wainscoting: recessed framed panels, fluted pilasters, and corbel brackets.
		for i := 0; i <= numBays; i++ {
			px := -l.w*0.5 + 0.07 + float64(i)*bayW
			// Pilaster plinth & shaft.
			b.body.addBox(px, l.plinthH*0.5, l.frontZ+0.015, 0.085, l.plinthH, 0.035)
			b.body.addBox(px, panelMidY, l.frontZ+0.018, 0.072, panelH+0.04, 0.034)
			// Three vertical flutes (raised dark walnut/oak reeds) on each pilaster.
			for f := -1; f <= 1; f++ {
				b.accent.addBox(px+float64(f)*0.019, panelMidY, l.frontZ+0.036, 0.009, panelH*0.82, 0.008)
			}
			// Decorative corbel bracket supporting the overhanging countertop.
			corbelY := cabH - 0.065
			b.top.addBox(px, corbelY, l.frontZ+l.overhangF*0.42, 0.064, 0.11, l.overhangF*0.82)
			b.metal.addBox(px, panelTop+0.015, l.frontZ+0.028, 0.078, 0.018, 0.022)
		}
		// Recessed wainscoting frame moldings inside each bay.
		for i := 0; i < numBays; i++ {
			bx := -l.w*0.5 + 0.07 + (float64(i)+0.5)*bayW
			innerW := bayW - 0.13
			if innerW > 0.12 {
				// Raised central fielded panel.
				b.top.addBox(bx, panelMidY, l.frontZ+0.010, innerW*0.84, panelH*0.76, 0.018)
				// Top & bottom horizontal rail moldings.
				b.accent.addBox(bx, panelTop-0.025, l.frontZ+0.016, innerW, 0.024, 0.018)
				b.accent.addBox(bx, panelBot+0.025, l.frontZ+0.016, innerW, 0.024, 0.018)
			}
		}
		// Warm under-bar cove lighting strip tucked beneath the overhang when -lit is enabled.
		if b.opts.Lit {
			b.glow.addBox(0, l.h-l.topThick-0.012, l.frontZ+l.overhangF*0.72, l.w-0.16, 0.016, 0.016)
		}

	case "saloon":
		// Weathered Wild-West vertical plank siding, stout corner posts, horizontal batten rails, and iron straps.
		postW := 0.085
		for _, sx := range []float64{-l.w*0.5 + postW*0.45, l.w*0.5 - postW*0.45} {
			b.top.addBox(sx, cabH*0.5, l.frontZ+0.016, postW, cabH, 0.042)
			// Iron/brass corner straps.
			b.accent.addBox(sx, l.plinthH+0.08, l.frontZ+0.038, postW*1.04, 0.036, 0.012)
			b.accent.addBox(sx, cabH-0.09, l.frontZ+0.038, postW*1.04, 0.036, 0.012)
		}
		// Vertical planks with subtle staggered relief.
		plankSpan := l.w - postW*2.1
		nPlanks := int(math.Max(6, math.Round(plankSpan/0.16)))
		plankW := plankSpan / float64(nPlanks)
		for i := 0; i < nPlanks; i++ {
			px := -plankSpan*0.5 + (float64(i)+0.5)*plankW
			relief := 0.010 + b.rng.rangeFloat(-0.003, 0.004)
			b.body.addBox(px, panelMidY, l.frontZ+relief*0.5, plankW-0.008, panelH+0.03, relief)
		}
		// Upper & lower horizontal mahogany batten rails.
		b.top.addBox(0, panelTop+0.008, l.frontZ+0.022, l.w-postW*1.6, 0.045, 0.026)
		b.top.addBox(0, panelBot-0.005, l.frontZ+0.022, l.w-postW*1.6, 0.045, 0.026)
		// Diagonal timber knee braces under the front overhang.
		for i := 0; i < numBays+1; i++ {
			bx := -l.w*0.5 + 0.18 + float64(i)*(l.w-0.36)/float64(numBays)
			b.top.addTubeSegment(
				mbrcnVec3{bx, cabH - 0.14, l.frontZ + 0.01},
				mbrcnVec3{bx, cabH - 0.01, l.frontZ + l.overhangF*0.80},
				0.022, 0.022, 6, true,
			)
		}

	case "neon":
		// Sleek cyberpunk dark-acrylic fascia with brushed-steel horizontal ribs and recessed glowing LED channels.
		// Faceted angled acrylic front cladding panels.
		for i := 0; i < numBays; i++ {
			bx := -l.w*0.5 + 0.06 + (float64(i)+0.5)*bayW
			b.body.addBox(bx, panelMidY, l.frontZ+0.016, bayW-0.04, panelH*0.88, 0.028)
			// Vertical brushed-steel divider fin between bays.
			if i > 0 {
				fx := -l.w*0.5 + 0.06 + float64(i)*bayW
				b.metal.addBox(fx, panelMidY, l.frontZ+0.022, 0.022, panelH+0.02, 0.036)
			}
		}
		// Brushed-steel horizontal trim ribs across the front.
		for _, frac := range []float64{0.22, 0.50, 0.78} {
			ry := panelBot + panelH*frac
			b.metal.addBox(0, ry, l.frontZ+0.032, l.w-0.06, 0.016, 0.014)
		}
		// Glowing cyan & magenta recessed LED strips when -lit is true.
		if b.opts.Lit {
			// Primary cyan LED under countertop overhang.
			b.glow.addBox(0, l.h-l.topThick-0.014, l.frontZ+l.overhangF*0.76, l.w+l.overhangS*1.6, 0.018, 0.018)
			// Secondary magenta LED recessed along the toe-kick plinth.
			b.glowAlt.addBox(0, l.plinthH-0.012, l.frontZ-0.010, l.w-0.08, 0.016, 0.016)
			// Vertical cyan accent strips flanking the outer edges.
			b.glow.addBox(-l.w*0.5+0.032, panelMidY, l.frontZ+0.034, 0.014, panelH*0.86, 0.014)
			b.glow.addBox(l.w*0.5-0.032, panelMidY, l.frontZ+0.034, 0.014, panelH*0.86, 0.014)
		}
	}
}

// buildRearShelves builds the bartender-side under-counter liquor shelves and stocks them with reserve bottles.
func (b *mbrcnBuilder) buildRearShelves(l mbrcnLayout) {
	cabH := l.h - l.topThick
	wallT := math.Max(0.045, l.bodyDepth*0.10)
	shelfSpan := l.w - wallT*2.2
	if shelfSpan <= 0.3 {
		return
	}
	shelfDepth := l.bodyDepth - wallT*1.3
	shelfZ := l.rearZ + shelfDepth*0.5 + 0.015

	// Two internal horizontal shelves.
	shelfYs := []float64{
		l.plinthH + (cabH-l.plinthH)*0.36,
		l.plinthH + (cabH-l.plinthH)*0.68,
	}
	for _, sy := range shelfYs {
		b.body.addBox(0, sy, shelfZ, shelfSpan, 0.026, shelfDepth)
	}

	// Internal vertical dividers.
	nDivs := int(math.Max(1, math.Round(shelfSpan/1.05)))
	for i := 1; i < nDivs; i++ {
		dx := -shelfSpan*0.5 + float64(i)*shelfSpan/float64(nDivs)
		b.body.addBox(dx, (l.plinthH+cabH)*0.5, shelfZ, 0.024, cabH-l.plinthH-0.02, shelfDepth)
	}

	// Stock the lower & upper rear shelves with reserve liquor bottles.
	bottleCount := int(math.Max(4, math.Round(shelfSpan*2.4)))
	if bottleCount > 14 {
		bottleCount = 14
	}
	for si, sy := range shelfYs {
		shelfTopY := sy + 0.013
		for i := 0; i < bottleCount; i++ {
			if (i+si)%3 == 2 {
				continue // Leave natural bartender reach gaps.
			}
			bx := -shelfSpan*0.44 + (float64(i)+0.5)*shelfSpan*0.88/float64(bottleCount)
			bx += b.rng.rangeFloat(-0.015, 0.015)
			bz := shelfZ + b.rng.rangeFloat(-shelfDepth*0.20, shelfDepth*0.15)
			bh := b.rng.rangeFloat(0.20, 0.27)
			br := b.rng.rangeFloat(0.028, 0.038)
			b.addLiquorBottle(bx, shelfTopY, bz, br, bh, b.opts.Style == "neon" && b.opts.Lit)
		}
	}
}

// buildFootRail builds the raised front brass or chrome tubular footrail and floor/kickplate brackets.
func (b *mbrcnBuilder) buildFootRail(l mbrcnLayout) {
	railR := 0.021
	halfLen := l.w*0.5 - 0.06
	if halfLen <= 0.1 {
		return
	}

	// Main horizontal tubular footrail.
	b.metal.addTubeSegment(
		mbrcnVec3{-halfLen, l.footRailY, l.footRailZ},
		mbrcnVec3{halfLen, l.footRailY, l.footRailZ},
		railR, railR, 12, true,
	)

	// Decorative ball/collar end-caps.
	for _, ex := range []float64{-halfLen, halfLen} {
		b.metal.addLathe(ex, l.footRailZ, [][2]float64{
			{railR * 1.25, l.footRailY - railR*1.25},
			{railR * 1.45, l.footRailY},
			{railR * 1.25, l.footRailY + railR*1.25},
		}, 10, true, true)
	}

	// Floor & kickplate mounting brackets evenly spaced along the rail.
	nBrackets := int(math.Max(2, math.Round(l.w/0.85)+1))
	if nBrackets > 6 {
		nBrackets = 6
	}
	for i := 0; i < nBrackets; i++ {
		t := float64(i) / float64(nBrackets-1)
		bx := -halfLen + 0.08 + t*(2*halfLen-0.16)

		// Floor flange grounded at y = 0.
		b.metal.addLathe(bx, l.footRailZ, [][2]float64{
			{0.036, 0.0},
			{0.034, 0.012},
			{0.016, 0.024},
		}, 10, true, true)
		// Vertical post from floor to footrail.
		b.metal.addTubeSegment(
			mbrcnVec3{bx, 0.010, l.footRailZ},
			mbrcnVec3{bx, l.footRailY, l.footRailZ},
			0.013, 0.013, 8, true,
		)
		// Horizontal tie-back strut into the front kickplate/apron.
		b.metal.addTubeSegment(
			mbrcnVec3{bx, l.footRailY, l.footRailZ},
			mbrcnVec3{bx, l.footRailY, l.frontZ - 0.01},
			0.012, 0.012, 8, true,
		)
		// Collar ring around the rail.
		b.metal.addTubeSegment(
			mbrcnVec3{bx - 0.018, l.footRailY, l.footRailZ},
			mbrcnVec3{bx + 0.018, l.footRailY, l.footRailZ},
			railR*1.32, railR*1.32, 10, true,
		)
	}
}

// buildCountertopProps populates the countertop with draft beer taps or cocktail station, bottles, and glasses.
func (b *mbrcnBuilder) buildCountertopProps(l mbrcnLayout) {
	topY := l.h
	midZ := l.bodyZ + l.overhangF*0.18

	switch b.opts.Style {
	case "pub":
		// Gleaming 3-tap Victorian brass draft beer font centered slightly left of middle.
		tapX := -l.w * 0.06
		b.addDraftBeerTower(tapX, topY, midZ, 3)

		// Row of pint glasses on dark wood coasters along the front patron edge.
		nPints := int(math.Max(2, math.Min(4, math.Round(l.w/0.9))))
		for i := 0; i < nPints; i++ {
			gx := l.w*0.14 + float64(i)*0.24
			if gx > l.w*0.44 {
				break
			}
			gz := l.frontZ + l.overhangF*0.32 + b.rng.rangeFloat(-0.04, 0.04)
			b.addPintGlass(gx, topY, gz)
		}

		// Cluster of liquor bottles near the left L-return corner.
		for i := 0; i < 4; i++ {
			bx := -l.w*0.42 + float64(i)*0.095 + b.rng.rangeFloat(-0.01, 0.01)
			bz := l.rearZ + 0.11 + b.rng.rangeFloat(-0.03, 0.03)
			bh := b.rng.rangeFloat(0.24, 0.31)
			br := b.rng.rangeFloat(0.030, 0.038)
			b.addLiquorBottle(bx, topY, bz, br, bh, false)
		}

	case "saloon":
		// Classic Wild-West bartender's whiskey bottle row, shot tumblers, and brass counter bell.
		nBottles := int(math.Max(4, math.Min(7, math.Round(l.w*1.6))))
		for i := 0; i < nBottles; i++ {
			bx := -l.w*0.36 + float64(i)*0.12 + b.rng.rangeFloat(-0.015, 0.015)
			if bx > l.w*0.20 {
				break
			}
			bz := l.rearZ + 0.14 + b.rng.rangeFloat(-0.04, 0.04)
			bh := b.rng.rangeFloat(0.23, 0.30)
			br := b.rng.rangeFloat(0.032, 0.040)
			b.addLiquorBottle(bx, topY, bz, br, bh, false)
		}
		// Whiskey tumblers along the front bar edge.
		for i := 0; i < 3; i++ {
			gx := -l.w*0.18 + float64(i)*0.32 + b.rng.rangeFloat(-0.02, 0.02)
			gz := l.frontZ + l.overhangF*0.25 + b.rng.rangeFloat(-0.03, 0.03)
			b.addWhiskeyTumbler(gx, topY, gz)
		}
		// Vintage brass service bell & tin cocktail shaker on the right side.
		b.addCocktailStation(l.w*0.26, topY, midZ)

	case "neon":
		// Cyberpunk cocktail shaker station near center-right.
		b.addCocktailStation(l.w*0.14, topY, midZ)

		// Stepped backlit translucent liquor bottle display riser along the rear edge.
		riserW := math.Min(l.w*0.44, 1.45)
		riserX := -l.w * 0.16
		riserZ := l.rearZ + 0.14
		riserH := 0.07
		b.accent.addBox(riserX, topY+riserH*0.5, riserZ, riserW, riserH, 0.17)
		if b.opts.Lit {
			// Glowing cyan/magenta backlit diffuser strips embedded into the bottle riser.
			b.glow.addBox(riserX, topY+riserH+0.004, riserZ, riserW-0.04, 0.008, 0.13)
			b.glowAlt.addBox(riserX, topY+riserH*0.5, riserZ+0.088, riserW-0.02, 0.018, 0.008)
		}
		nBottles := int(math.Max(4, math.Round(riserW/0.14)))
		if nBottles > 8 {
			nBottles = 8
		}
		for i := 0; i < nBottles; i++ {
			bx := riserX - riserW*0.42 + (float64(i)+0.5)*riserW*0.84/float64(nBottles)
			bh := b.rng.rangeFloat(0.24, 0.33)
			br := b.rng.rangeFloat(0.028, 0.036)
			b.addLiquorBottle(bx, topY+riserH+0.006, riserZ, br, bh, b.opts.Lit)
		}

		// Sleek cocktail glasses on the patron side.
		for i := 0; i < 3; i++ {
			gx := -l.w*0.24 + float64(i)*0.28 + b.rng.rangeFloat(-0.02, 0.02)
			gz := l.frontZ + l.overhangF*0.30 + b.rng.rangeFloat(-0.03, 0.03)
			b.addPintGlass(gx, topY, gz)
		}
	}
}

// buildStyleSpecials adds signature style props: saloon spittoon & swinging side gate, pub crest plaque, neon sign.
func (b *mbrcnBuilder) buildStyleSpecials(l mbrcnLayout) {
	switch b.opts.Style {
	case "saloon":
		// Brass spittoon grounded on the floor (y = 0) beside the front footrail.
		spitX := l.w * 0.38
		spitZ := l.footRailZ + 0.18
		b.metal.addLathe(spitX, spitZ, [][2]float64{
			{0.088, 0.0},
			{0.105, 0.045},
			{0.068, 0.115},
			{0.095, 0.155},
			{0.118, 0.175},
			{0.082, 0.168},
		}, 16, true, false)

		// Swinging wooden side gate hinged off the +X end of the bar.
		gateH := l.h * 0.72
		gateBot := l.h * 0.18
		gateLen := math.Min(0.56, l.d*0.46)
		gateX := l.w*0.5 + gateLen*0.5 + 0.02
		gateZ := l.bodyZ
		// Outer & inner vertical stiles.
		b.body.addBox(l.w*0.5+0.04, (gateBot+gateH)*0.5, gateZ, 0.036, gateH-gateBot, 0.036)
		b.body.addBox(l.w*0.5+gateLen, (gateBot+gateH)*0.5, gateZ, 0.036, gateH-gateBot, 0.036)
		// Top & bottom gate rails.
		b.top.addBox(gateX, gateH-0.02, gateZ, gateLen, 0.042, 0.038)
		b.top.addBox(gateX, gateBot+0.02, gateZ, gateLen, 0.042, 0.038)
		// Louvered horizontal slats inside the swinging gate.
		nSlats := 5
		for i := 0; i < nSlats; i++ {
			sy := gateBot + 0.08 + float64(i)*(gateH-gateBot-0.16)/float64(nSlats-1)
			b.body.addBox(gateX, sy, gateZ, gateLen-0.06, 0.024, 0.018)
		}
		// Brass barrel hinges attaching the gate to the counter end wall.
		for _, hy := range []float64{gateBot + 0.09, gateH - 0.09} {
			b.metal.addTubeSegment(
				mbrcnVec3{l.w*0.5 + 0.012, hy - 0.032, gateZ},
				mbrcnVec3{l.w*0.5 + 0.012, hy + 0.032, gateZ},
				0.012, 0.012, 8, true,
			)
		}

		// Warm-lit brass saloon counter lamp on the -X corner.
		lampX := -l.w * 0.42
		lampZ := l.bodyZ + l.overhangF*0.10
		b.metal.addLathe(lampX, lampZ, [][2]float64{
			{0.072, l.h},
			{0.064, l.h + 0.025},
			{0.030, l.h + 0.065},
			{0.056, l.h + 0.11},
			{0.038, l.h + 0.14},
		}, 12, true, true)
		if b.opts.Lit {
			// Glowing amber glass lantern chimney.
			b.glow.addLathe(lampX, lampZ, [][2]float64{
				{0.036, l.h + 0.14},
				{0.052, l.h + 0.21},
				{0.034, l.h + 0.29},
				{0.038, l.h + 0.32},
			}, 12, false, true)
		} else {
			b.glass.addLathe(lampX, lampZ, [][2]float64{
				{0.036, l.h + 0.14},
				{0.052, l.h + 0.21},
				{0.034, l.h + 0.29},
				{0.038, l.h + 0.32},
			}, 12, false, true)
		}

	case "pub":
		// Small backlit brass-framed pub crest plaque on the right countertop end when -lit.
		if b.opts.Lit {
			px := l.w * 0.42
			pz := l.rearZ + 0.14
			b.metal.addBox(px, l.h+0.13, pz, 0.18, 0.22, 0.032)
			b.glowAlt.addBox(px, l.h+0.13, pz+0.018, 0.13, 0.16, 0.008)
		}

	case "neon":
		// Compact cyberpunk neon tabletop signage frame on the +X corner when -lit.
		if b.opts.Lit {
			sx := l.w * 0.40
			sz := l.rearZ + 0.14
			// Brushed-steel stand base.
			b.metal.addBox(sx, l.h+0.015, sz, 0.24, 0.03, 0.08)
			// Vertical neon cyan frame bars & horizontal magenta neon tube.
			b.glow.addTubeSegment(mbrcnVec3{sx - 0.10, l.h + 0.03, sz}, mbrcnVec3{sx - 0.10, l.h + 0.32, sz}, 0.010, 0.010, 8, true)
			b.glow.addTubeSegment(mbrcnVec3{sx + 0.10, l.h + 0.03, sz}, mbrcnVec3{sx + 0.10, l.h + 0.32, sz}, 0.010, 0.010, 8, true)
			b.glow.addTubeSegment(mbrcnVec3{sx - 0.10, l.h + 0.32, sz}, mbrcnVec3{sx + 0.10, l.h + 0.32, sz}, 0.010, 0.010, 8, true)
			b.glowAlt.addTubeSegment(mbrcnVec3{sx - 0.08, l.h + 0.21, sz}, mbrcnVec3{sx + 0.08, l.h + 0.21, sz}, 0.011, 0.011, 8, true)
			b.glowAlt.addTubeSegment(mbrcnVec3{sx - 0.06, l.h + 0.13, sz}, mbrcnVec3{sx + 0.06, l.h + 0.13, sz}, 0.010, 0.010, 8, true)
		}
	}
}

// addDraftBeerTower builds a multi-handle brass draft beer font with drip tray and optional glowing medallions.
func (b *mbrcnBuilder) addDraftBeerTower(cx, yBase, cz float64, taps int) {
	if taps < 1 {
		taps = 3
	}
	bridgeW := float64(taps) * 0.13
	towerH := 0.34

	// Recessed brass/steel drip tray with slotted grate on the countertop.
	trayZ := cz + 0.10
	b.metal.addBox(cx, yBase+0.010, trayZ, bridgeW+0.12, 0.020, 0.14)
	b.accent.addBox(cx, yBase+0.021, trayZ, bridgeW+0.08, 0.004, 0.10)

	// Twin vertical brass columns supporting the horizontal T-bridge.
	colOffset := bridgeW * 0.42
	for _, ox := range []float64{-colOffset, colOffset} {
		b.metal.addLathe(cx+ox, cz, [][2]float64{
			{0.044, yBase},
			{0.040, yBase + 0.025},
			{0.026, yBase + 0.050},
			{0.024, yBase + towerH - 0.02},
			{0.032, yBase + towerH},
		}, 12, true, true)
	}

	// Horizontal tubular brass bridge.
	bridgeY := yBase + towerH
	b.metal.addTubeSegment(
		mbrcnVec3{cx - bridgeW*0.54, bridgeY, cz},
		mbrcnVec3{cx + bridgeW*0.54, bridgeY, cz},
		0.034, 0.034, 12, true,
	)

	// Individual beer faucets, tilted tap handles, and backlit brand medallions.
	for i := 0; i < taps; i++ {
		tx := cx - bridgeW*0.35 + float64(i)*bridgeW*0.70/float64(math.Max(1, float64(taps-1)))
		// Faucet shank projecting toward +Z (over drip tray).
		b.metal.addTubeSegment(
			mbrcnVec3{tx, bridgeY, cz + 0.02},
			mbrcnVec3{tx, bridgeY, cz + 0.095},
			0.014, 0.012, 8, true,
		)
		// Downward pouring spout nozzle.
		b.metal.addTubeSegment(
			mbrcnVec3{tx, bridgeY, cz + 0.092},
			mbrcnVec3{tx, bridgeY - 0.055, cz + 0.102},
			0.010, 0.007, 8, true,
		)
		// Tilted dark-wood beer tap handle.
		b.accent.addTubeSegment(
			mbrcnVec3{tx, bridgeY + 0.012, cz + 0.072},
			mbrcnVec3{tx, bridgeY + 0.165, cz + 0.045},
			0.008, 0.016, 8, true,
		)
		// Brass handle ferrule & top finial.
		b.metal.addTubeSegment(
			mbrcnVec3{tx, bridgeY + 0.165, cz + 0.045},
			mbrcnVec3{tx, bridgeY + 0.185, cz + 0.042},
			0.016, 0.010, 8, true,
		)
		// Circular brand medallion on the front of the tap handle (glowing when -lit).
		medP0 := mbrcnVec3{tx, bridgeY + 0.105, cz + 0.068}
		medP1 := mbrcnVec3{tx, bridgeY + 0.105, cz + 0.082}
		if b.opts.Lit {
			b.glow.addTubeSegment(medP0, medP1, 0.024, 0.024, 12, true)
		} else {
			b.metal.addTubeSegment(medP0, medP1, 0.024, 0.024, 12, true)
		}
	}
}

// addCocktailStation builds a bartender's bar mat, Boston shaker tin, jigger, and mixing glass.
func (b *mbrcnBuilder) addCocktailStation(cx, yBase, cz float64) {
	// Matte rubber/leather bar mat.
	b.accent.addBox(cx, yBase+0.005, cz, 0.34, 0.010, 0.20)

	// Brushed-steel / brass cocktail shaker tin + domed strainer cap.
	b.metal.addLathe(cx-0.08, cz-0.02, [][2]float64{
		{0.032, yBase + 0.010},
		{0.044, yBase + 0.145},
		{0.040, yBase + 0.165},
		{0.022, yBase + 0.215},
		{0.020, yBase + 0.232},
	}, 12, true, true)

	// Double-ended hourglass jigger measure.
	b.metal.addLathe(cx+0.02, cz+0.03, [][2]float64{
		{0.020, yBase + 0.010},
		{0.011, yBase + 0.052},
		{0.024, yBase + 0.102},
	}, 10, true, false)

	// Glass mixing beaker with bar spoon.
	b.glass.addLathe(cx+0.10, cz-0.01, [][2]float64{
		{0.034, yBase + 0.010},
		{0.038, yBase + 0.145},
		{0.035, yBase + 0.145},
	}, 12, true, false)
	b.metal.addTubeSegment(
		mbrcnVec3{cx + 0.10, yBase + 0.02, cz - 0.01},
		mbrcnVec3{cx + 0.13, yBase + 0.23, cz + 0.02},
		0.003, 0.003, 6, true,
	)
}

// addLiquorBottle builds a turned glass liquor bottle with shoulder, neck, cork/cap, and label band.
func (b *mbrcnBuilder) addLiquorBottle(cx, yBase, cz, radius, height float64, backlit bool) {
	bodyH := height * 0.56
	shoulderH := height * 0.72
	neckH := height * 0.94

	target := b.glass
	if backlit {
		// Subtle backlit bottle glow uses glass for body + thin emissive base ring.
		b.glow.addLathe(cx, cz, [][2]float64{
			{radius * 0.92, yBase},
			{radius * 0.95, yBase + 0.014},
		}, 10, true, true)
	}

	target.addLathe(cx, cz, [][2]float64{
		{radius * 0.94, yBase},
		{radius, yBase + 0.015},
		{radius, yBase + bodyH},
		{radius * 0.42, yBase + shoulderH},
		{radius * 0.34, yBase + neckH},
		{radius * 0.40, yBase + height*0.97},
	}, 10, true, true)

	// Foil capsule / wooden cork stopper.
	b.accent.addLathe(cx, cz, [][2]float64{
		{radius * 0.36, yBase + neckH},
		{radius * 0.38, yBase + height},
	}, 8, false, true)

	// Front paper/metallic label band around the midsection.
	b.accent.addLathe(cx, cz, [][2]float64{
		{radius * 1.03, yBase + bodyH*0.26},
		{radius * 1.03, yBase + bodyH*0.72},
	}, 10, false, false)
}

// addPintGlass builds a tulip-profile imperial pint glass resting on a coaster.
func (b *mbrcnBuilder) addPintGlass(cx, yBase, cz float64) {
	// Coaster.
	b.accent.addLathe(cx, cz, [][2]float64{
		{0.048, yBase},
		{0.048, yBase + 0.005},
	}, 10, true, true)
	// Pint glass body.
	b.glass.addLathe(cx, cz, [][2]float64{
		{0.030, yBase + 0.005},
		{0.034, yBase + 0.085},
		{0.043, yBase + 0.135},
		{0.040, yBase + 0.165},
	}, 12, true, false)
}

// addWhiskeyTumbler builds a heavy-bottomed rocks/whiskey glass.
func (b *mbrcnBuilder) addWhiskeyTumbler(cx, yBase, cz float64) {
	b.glass.addLathe(cx, cz, [][2]float64{
		{0.032, yBase},
		{0.035, yBase + 0.085},
	}, 10, true, false)
}

// buildBarstools places 0..5 style-matched barstools evenly along the front rail.
func (b *mbrcnBuilder) buildBarstools(l mbrcnLayout) {
	if b.opts.Stools <= 0 {
		return
	}
	seatH := l.h * 0.68
	stoolZ := l.footRailZ + math.Max(0.24, l.d*0.22)
	spanW := l.w * 0.78

	for i := 0; i < b.opts.Stools; i++ {
		var sx float64
		if b.opts.Stools == 1 {
			sx = 0
		} else {
			t := float64(i) / float64(b.opts.Stools-1)
			sx = -spanW*0.5 + t*spanW
		}
		// Subtle deterministic placement jitter so stools feel lived-in without overlapping.
		sx += b.rng.rangeFloat(-0.025, 0.025)
		sz := stoolZ + b.rng.rangeFloat(-0.025, 0.025)
		yaw := b.rng.rangeFloat(-0.22, 0.22)

		switch b.opts.Style {
		case "saloon":
			b.addSaloonTripodStool(sx, sz, seatH, yaw)
		case "neon":
			b.addNeonSwivelStool(sx, sz, seatH, yaw)
		default:
			b.addPubWoodenStool(sx, sz, seatH, yaw)
		}
	}
}

// addPubWoodenStool builds a classic 4-legged turned-wood pub barstool with brass footrest ring and leather cushion.
func (b *mbrcnBuilder) addPubWoodenStool(cx, cz, seatH, yaw float64) {
	seatR := 0.175
	topLegR := 0.125
	botLegR := 0.185
	cushionThick := 0.068
	frameTopY := seatH - cushionThick

	// Four splayed wooden legs grounded at y = 0.
	for i := 0; i < 4; i++ {
		ang := yaw + (float64(i)+0.5)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := mbrcnVec3{cx + botLegR*ca, 0.0, cz + botLegR*sa}
		pTop := mbrcnVec3{cx + topLegR*ca, frameTopY, cz + topLegR*sa}
		b.body.addTubeSegment(pBot, pTop, 0.017, 0.021, 8, true)
	}

	// Lower circular brass footrest ring and upper wood apron ring.
	ringY := seatH * 0.30
	ringR := botLegR + (topLegR-botLegR)*0.30
	b.metal.addTorus(cx, ringY, cz, ringR, 0.011, 16, 8)
	b.body.addLathe(cx, cz, [][2]float64{
		{seatR * 0.92, frameTopY - 0.035},
		{seatR * 0.96, frameTopY},
	}, 16, true, true)

	// Domed oxblood leather cushion.
	b.cushion.addLathe(cx, cz, [][2]float64{
		{seatR, frameTopY},
		{seatR * 1.02, frameTopY + cushionThick*0.45},
		{seatR * 0.90, frameTopY + cushionThick*0.85},
		{seatR * 0.45, seatH},
	}, 16, false, true)
}

// addSaloonTripodStool builds a rustic Wild-West 3-legged wooden barstool with rung stretchers.
func (b *mbrcnBuilder) addSaloonTripodStool(cx, cz, seatH, yaw float64) {
	seatR := 0.170
	seatThick := 0.044
	frameTopY := seatH - seatThick
	topLegR := 0.11
	botLegR := 0.195

	var legBots, legMids [3]mbrcnVec3
	for i := 0; i < 3; i++ {
		ang := yaw + float64(i)*2*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := mbrcnVec3{cx + botLegR*ca, 0.0, cz + botLegR*sa}
		pTop := mbrcnVec3{cx + topLegR*ca, frameTopY, cz + topLegR*sa}
		b.body.addTubeSegment(pBot, pTop, 0.019, 0.023, 8, true)
		legBots[i] = pBot
		legMids[i] = pBot.add(pTop.sub(pBot).mul(0.32))
	}
	// Triangular stretcher rungs between the 3 legs.
	for i := 0; i < 3; i++ {
		next := (i + 1) % 3
		b.body.addTubeSegment(legMids[i], legMids[next], 0.013, 0.013, 6, true)
		_ = legBots[i]
	}

	// Thick beveled round wooden seat.
	b.cushion.addLathe(cx, cz, [][2]float64{
		{seatR * 0.92, frameTopY},
		{seatR, frameTopY + seatThick*0.35},
		{seatR, frameTopY + seatThick*0.75},
		{seatR * 0.94, seatH},
	}, 16, true, true)
}

// addNeonSwivelStool builds a sleek chrome hydraulic pedestal swivel barstool with low contoured backrest.
func (b *mbrcnBuilder) addNeonSwivelStool(cx, cz, seatH, yaw float64) {
	seatR := 0.175
	cushionThick := 0.052
	frameTopY := seatH - cushionThick

	// Weighted circular chrome base plate grounded at y = 0.
	b.metal.addLathe(cx, cz, [][2]float64{
		{0.195, 0.0},
		{0.190, 0.016},
		{0.110, 0.036},
		{0.036, 0.055},
	}, 18, true, true)

	// Central hydraulic chrome column.
	b.metal.addTubeSegment(
		mbrcnVec3{cx, 0.045, cz},
		mbrcnVec3{cx, frameTopY, cz},
		0.028, 0.024, 12, true,
	)

	// Circular chrome footrest ring + twin spokes.
	footY := seatH * 0.34
	footR := 0.155
	b.metal.addTorus(cx, footY, cz, footR, 0.011, 18, 8)
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	b.metal.addTubeSegment(
		mbrcnVec3{cx - footR*ca, footY, cz - footR*sa},
		mbrcnVec3{cx + footR*ca, footY, cz + footR*sa},
		0.009, 0.009, 8, true,
	)

	// Upholstered swivel seat pan.
	b.cushion.addLathe(cx, cz, [][2]float64{
		{seatR * 0.88, frameTopY},
		{seatR, frameTopY + cushionThick*0.5},
		{seatR * 0.96, seatH},
	}, 16, true, true)

	// Low contoured backrest on the +Z (away from counter) side.
	backDir := mbrcnVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	rightDir := mbrcnVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	backCenter := mbrcnVec3{cx, seatH + 0.085, cz}.add(backDir.mul(seatR * 0.86))
	b.cushion.addOrientedBox(backCenter, rightDir, mbrcnVec3{0, 1, 0}, backDir, seatR*1.45, 0.12, 0.042)
	// Chrome backrest support spine.
	b.metal.addTubeSegment(
		mbrcnVec3{cx, frameTopY, cz}.add(backDir.mul(seatR*0.65)),
		backCenter.sub(mbrcnVec3{0, 0.03, 0}),
		0.012, 0.012, 8, true,
	)
}

func mbrcnBuild(opts mbrcnOptions) (*scenemodel.Built, mbrcnReport, error) {
	if !mbrcnValidStyle(opts.Style) {
		return nil, mbrcnReport{}, fmt.Errorf("gen mesh tavernbar: invalid style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 ||
		math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 ||
		math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return nil, mbrcnReport{}, errors.New("gen mesh tavernbar: width, depth, and height must be finite and > 0")
	}
	if opts.Stools < mbrcnMinStools || opts.Stools > mbrcnMaxStools {
		return nil, mbrcnReport{}, fmt.Errorf("gen mesh tavernbar: stools must be in [%d, %d]", mbrcnMinStools, mbrcnMaxStools)
	}

	b := mbrcnNewBuilder(opts)
	b.buildAll()

	pal := mbrcnResolvePalette(opts.Style)

	type mbrcnSlot struct {
		sub *mbrcnSubmesh
		mat scenemodel.Material
	}

	glowEmissive := math3d.Vec3{}
	glowAltEmissive := math3d.Vec3{}
	if opts.Lit {
		glowEmissive = math3d.Vec3{X: pal.glowEmissive[0], Y: pal.glowEmissive[1], Z: pal.glowEmissive[2]}
		glowAltEmissive = math3d.Vec3{X: pal.glowAltEmissive[0], Y: pal.glowAltEmissive[1], Z: pal.glowAltEmissive[2]}
	}

	slots := []mbrcnSlot{
		{
			sub: b.body,
			mat: scenemodel.Material{
				Name:      "barcounter_body",
				BaseColor: math3d.Vec4{X: pal.bodyColor[0], Y: pal.bodyColor[1], Z: pal.bodyColor[2], W: 1},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			sub: b.top,
			mat: scenemodel.Material{
				Name:      "barcounter_top",
				BaseColor: math3d.Vec4{X: pal.topColor[0], Y: pal.topColor[1], Z: pal.topColor[2], W: 1},
				Roughness: pal.topRough,
				Metallic:  pal.topMetal,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      "barcounter_metal",
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: b.cushion,
			mat: scenemodel.Material{
				Name:      "barcounter_cushion",
				BaseColor: math3d.Vec4{X: pal.cushionColor[0], Y: pal.cushionColor[1], Z: pal.cushionColor[2], W: 1},
				Roughness: pal.cushionRough,
				Metallic:  pal.cushionMetal,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:      "barcounter_glass",
				BaseColor: math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: 1},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      "barcounter_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: b.glow,
			mat: scenemodel.Material{
				Name:      "barcounter_glow",
				BaseColor: math3d.Vec4{X: pal.glowColor[0], Y: pal.glowColor[1], Z: pal.glowColor[2], W: 1},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  glowEmissive,
			},
		},
		{
			sub: b.glowAlt,
			mat: scenemodel.Material{
				Name:      "barcounter_glow_alt",
				BaseColor: math3d.Vec4{X: pal.glowAltColor[0], Y: pal.glowAltColor[1], Z: pal.glowAltColor[2], W: 1},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  glowAltEmissive,
			},
		},
	}

	// Ground mesh cleanly on y = 0 if any rounding drifted minY slightly.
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
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("barcounter")
	if err := root.AddChild(node); err != nil {
		return nil, mbrcnReport{}, fmt.Errorf("gen mesh tavernbar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"barcounter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "barcounter",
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

	rep := mbrcnReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Stools:    opts.Stools,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbrcnCleanVec3(bMin),
		BoundsMax: mbrcnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbrcnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbrcnWriteGLB(outPath string, opts mbrcnOptions) (mbrcnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbrcnReport{}, errors.New("gen mesh tavernbar: output path is required")
	}

	built, rep, err := mbrcnBuild(opts)
	if err != nil {
		return mbrcnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbrcnReport{}, fmt.Errorf("gen mesh tavernbar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbrcnReport{}, fmt.Errorf("gen mesh tavernbar: mkdir: %w", err)
	}
	if err := mbrcnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbrcnReport{}, fmt.Errorf("gen mesh tavernbar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbrcnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtavernbar-*.tmp")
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
