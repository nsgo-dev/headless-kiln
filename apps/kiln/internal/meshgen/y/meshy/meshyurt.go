package meshy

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
	myrtDefaultStyle    = "steppe"
	myrtDefaultWidth    = 5.4
	myrtDefaultDepth    = 5.4
	myrtDefaultHeight   = 3.4
	myrtDefaultSegments = 24
	myrtDefaultRopes    = true
	myrtDefaultChimney  = true
	myrtDefaultBanners  = true
	myrtDefaultSeed     = int64(1)

	myrtMinSegments = 12
	myrtMaxSegments = 48
)

var MeshyurtCommand = &clikit.Command{
	Name:    "meshyurt",
	Summary: "Generate procedural nomadic yurt dwellings, warlord command pavilions, and nordic turf-roof huts",
	Define:  myrtDefine,
}

type myrtOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Segments int
	Ropes    bool
	Chimney  bool
	Banners  bool
	Seed     int64
}

type myrtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Segments  int        `json:"segments"`
	Ropes     bool       `json:"ropes"`
	Chimney   bool       `json:"chimney"`
	Banners   bool       `json:"banners"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type myrtResult struct {
	clikit.Result
	myrtReport
}

func myrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		segments int
		ropes    bool
		chimney  bool
		banners  bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", myrtDefaultStyle, "yurt `style`: steppe, warlord, or nordic")
	fs.Float64Var(&width, "width", myrtDefaultWidth, "footprint `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", myrtDefaultDepth, "footprint `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", myrtDefaultHeight, "overall roof `height` along +Y in meters (> 0)")
	fs.IntVar(&segments, "segments", myrtDefaultSegments, "radial wall and roof tessellation `segments` (12..48)")
	fs.BoolVar(&ropes, "ropes", myrtDefaultRopes, "include tensioned belly ropes, guy-lines, and ground stakes")
	fs.BoolVar(&chimney, "chimney", myrtDefaultChimney, "include protruding stovepipe chimney and rain cap")
	fs.BoolVar(&banners, "banners", myrtDefaultBanners, "include flanking banner poles or decorative entrance pennants")
	fs.Int64Var(&seed, "seed", myrtDefaultSeed, "deterministic PRNG `seed` for organic cloth, stone, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh yurt takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh yurt needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !myrtValidStyle(style) {
			return clikit.Usagef("-style must be steppe, warlord, or nordic, got %q", style)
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
		if segments < myrtMinSegments || segments > myrtMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", myrtMinSegments, myrtMaxSegments, segments)
		}

		opts := myrtOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Segments: segments,
			Ropes:    ropes,
			Chimney:  chimney,
			Banners:  banners,
			Seed:     seed,
		}

		rep, err := myrtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := myrtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshyurt"},
			myrtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, segments=%d, ropes=%t, chimney=%t, banners=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Segments, rep.Ropes, rep.Chimney, rep.Banners, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func myrtValidStyle(style string) bool {
	switch style {
	case "steppe", "warlord", "nordic":
		return true
	default:
		return false
	}
}

// myrtPalette holds PBR material parameters for the six yurt material channels.
type myrtPalette struct {
	feltColor [3]float32
	feltRough float32
	feltMetal float32

	timberColor [3]float32
	timberRough float32
	timberMetal float32

	ropeColor [3]float32
	ropeRough float32
	ropeMetal float32

	trimColor [3]float32
	trimRough float32
	trimMetal float32

	metalColor [3]float32
	metalRough float32
	metalMetal float32

	stoneColor [3]float32
	stoneRough float32
	stoneMetal float32
}

func myrtResolvePalette(style string) myrtPalette {
	switch style {
	case "warlord":
		return myrtPalette{
			feltColor:   [3]float32{0.48, 0.08, 0.07}, // Imperial crimson wool felt
			feltRough:   0.86,
			feltMetal:   0.02,
			timberColor: [3]float32{0.22, 0.10, 0.07}, // Dark lacquered mahogany
			timberRough: 0.48,
			timberMetal: 0.06,
			ropeColor:   [3]float32{0.18, 0.14, 0.11}, // Dark braided horsehair rope
			ropeRough:   0.92,
			ropeMetal:   0.00,
			trimColor:   [3]float32{0.84, 0.64, 0.18}, // Imperial gold brocade trim
			trimRough:   0.38,
			trimMetal:   0.48,
			metalColor:  [3]float32{0.76, 0.56, 0.22}, // Burnished bronze fittings & finial
			metalRough:  0.28,
			metalMetal:  0.88,
			stoneColor:  [3]float32{0.34, 0.32, 0.30}, // Dressed dark steppe basalt
			stoneRough:  0.86,
			stoneMetal:  0.04,
		}
	case "nordic":
		return myrtPalette{
			feltColor:   [3]float32{0.26, 0.30, 0.19}, // Mossy turf & weathered hide roof
			feltRough:   0.93,
			feltMetal:   0.00,
			timberColor: [3]float32{0.32, 0.22, 0.14}, // Weathered Nordic pine logs
			timberRough: 0.78,
			timberMetal: 0.02,
			ropeColor:   [3]float32{0.46, 0.37, 0.25}, // Coarse hemp lashing
			ropeRough:   0.94,
			ropeMetal:   0.00,
			trimColor:   [3]float32{0.44, 0.31, 0.21}, // Stitched reindeer hide & bark trim
			trimRough:   0.82,
			trimMetal:   0.02,
			metalColor:  [3]float32{0.22, 0.23, 0.24}, // Soot-darkened forged iron
			metalRough:  0.46,
			metalMetal:  0.84,
			stoneColor:  [3]float32{0.42, 0.43, 0.41}, // Dry-laid weathered tundra granite
			stoneRough:  0.90,
			stoneMetal:  0.03,
		}
	default: // "steppe"
		return myrtPalette{
			feltColor:   [3]float32{0.86, 0.82, 0.74}, // Natural cream Mongolian wool felt
			feltRough:   0.90,
			feltMetal:   0.00,
			timberColor: [3]float32{0.68, 0.24, 0.12}, // Vermilion-painted carved larch timber
			timberRough: 0.62,
			timberMetal: 0.03,
			ropeColor:   [3]float32{0.34, 0.26, 0.18}, // Braided dark horsehair & hemp rope
			ropeRough:   0.92,
			ropeMetal:   0.00,
			trimColor:   [3]float32{0.16, 0.32, 0.56}, // Cobalt & ochre woven geometric frieze
			trimRough:   0.72,
			trimMetal:   0.05,
			metalColor:  [3]float32{0.28, 0.27, 0.26}, // Hand-forged iron hardware & stovepipe
			metalRough:  0.42,
			metalMetal:  0.86,
			stoneColor:  [3]float32{0.54, 0.50, 0.44}, // Sun-bleached steppe limestone
			stoneRough:  0.88,
			stoneMetal:  0.03,
		}
	}
}

// myrtRNG is a deterministic splitmix64 PRNG so output is identical across platforms.
type myrtRNG struct {
	state uint64
}

func myrtNewRNG(seed int64) *myrtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &myrtRNG{state: s}
}

func (r *myrtRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *myrtRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *myrtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type myrtVec3 struct {
	x, y, z float64
}

func (v myrtVec3) add(o myrtVec3) myrtVec3 { return myrtVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v myrtVec3) sub(o myrtVec3) myrtVec3 { return myrtVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v myrtVec3) mul(s float64) myrtVec3  { return myrtVec3{v.x * s, v.y * s, v.z * s} }
func (v myrtVec3) dot(o myrtVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v myrtVec3) cross(o myrtVec3) myrtVec3 {
	return myrtVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v myrtVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v myrtVec3) norm() myrtVec3 {
	l := v.len()
	if l <= 1e-12 {
		return myrtVec3{0, 1, 0}
	}
	return myrtVec3{v.x / l, v.y / l, v.z / l}
}

type myrtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *myrtSubmesh) addVertex(p, n myrtVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *myrtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *myrtSubmesh) addFlatTri(a, b, c myrtVec3, au, av, bu, bv, cu, cv float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, au, av)
	ib := m.addVertex(b, n, bu, bv)
	ic := m.addVertex(c, n, cu, cv)
	m.addTri(ia, ib, ic)
}

func (m *myrtSubmesh) addFlatQuad(a, b, c, d myrtVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *myrtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		myrtVec3{cx, cy, cz},
		myrtVec3{1, 0, 0},
		myrtVec3{0, 1, 0},
		myrtVec3{0, 0, 1},
		sx, sy, sz,
	)
}

// addOrientedBox appends an oriented rectangular prism centered at center.
func (m *myrtSubmesh) addOrientedBox(center, ax, ay, az myrtVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx := ax.mul(sx * 0.5)
	hy := ay.mul(sy * 0.5)
	hz := az.mul(sz * 0.5)

	pt := func(ix, iy, iz float64) myrtVec3 {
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

// addEllipticalFrustum appends a smooth elliptical frustum between y0 and y1 with optional caps.
func (m *myrtSubmesh) addEllipticalFrustum(cx, cz, y0, y1, rx0, rz0, rx1, rz1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	dy := y1 - y0
	base := uint32(len(m.positions))

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)

		p0 := myrtVec3{cx + rx0*ca, y0, cz + rz0*sa}
		p1 := myrtVec3{cx + rx1*ca, y1, cz + rz1*sa}

		// Outward normal for elliptical frustum.
		drx := rx0 - rx1
		drz := rz0 - rz1
		rmAvg := 0.5 * (rx0 + rx1 + rz0 + rz1) * 0.5
		if rmAvg < 1e-6 {
			rmAvg = 1e-6
		}
		slopeY := (drx*ca*ca + drz*sa*sa) / dy
		n := myrtVec3{ca / math.Max(rx0+rx1, 1e-4), slopeY / math.Max(rmAvg, 1e-4) * 0.5, sa / math.Max(rz0+rz1, 1e-4)}
		// Compute exact tangent-based normal when non-degenerate.
		tangU := myrtVec3{-0.5 * (rx0 + rx1) * sa, 0, 0.5 * (rz0 + rz1) * ca}
		tangV := p1.sub(p0)
		if tangU.len() > 1e-9 && tangV.len() > 1e-9 {
			n = tangV.cross(tangU).norm()
		} else {
			n = n.norm()
		}

		u := t * 4.0
		m.addVertex(p0, n, u, 0)
		m.addVertex(p1, n, u, dy)
	}

	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i1, i3)
		m.addTri(i0, i3, i2)
	}

	if capBottom && rx0 > 1e-6 && rz0 > 1e-6 {
		cIdx := m.addVertex(myrtVec3{cx, y0, cz}, myrtVec3{0, -1, 0}, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(myrtVec3{cx + rx0*ca, y0, cz + rz0*sa}, myrtVec3{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && rx1 > 1e-6 && rz1 > 1e-6 {
		cIdx := m.addVertex(myrtVec3{cx, y1, cz}, myrtVec3{0, 1, 0}, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(myrtVec3{cx + rx1*ca, y1, cz + rz1*sa}, myrtVec3{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addTubeSegment appends a tapered cylindrical strut between p0 and p1 with radii r0 and r1.
func (m *myrtSubmesh) addTubeSegment(p0, p1 myrtVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length <= 1e-7 || segs < 3 {
		return
	}
	dir := axis.mul(1.0 / length)
	ref := myrtVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = myrtVec3{1, 0, 0}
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

// addEllipticalRing appends a torus-like horizontal rope or trim ring around an ellipse at height y.
func (m *myrtSubmesh) addEllipticalRing(cx, cz, y, rx, rz, tubeR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 3 || tubeR <= 1e-6 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)

	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		a := u * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		center := myrtVec3{cx + rx*ca, y, cz + rz*sa}
		// Outward horizontal normal on the ellipse.
		tang := myrtVec3{-rx * sa, 0, rz * ca}
		outDir := myrtVec3{tang.z, 0, -tang.x}.norm()
		upDir := myrtVec3{0, 1, 0}

		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			b := v * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := outDir.mul(cb).add(upDir.mul(sb)).norm()
			pos := center.add(n.mul(tubeR))
			m.addVertex(pos, n, u*6.0, v)
		}
	}

	for i := 0; i < majorSegs; i++ {
		row0 := base + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minorSegs; j++ {
			a := row0 + uint32(j)
			b := row1 + uint32(j)
			c := row1 + uint32(j+1)
			d := row0 + uint32(j+1)
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

// addUVSphere appends a UV sphere centered at center with radius r.
func (m *myrtSubmesh) addUVSphere(center myrtVec3, r float64, stacks, slices int) {
	if r <= 1e-6 || stacks < 2 || slices < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(slices + 1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			n := myrtVec3{sp * ct, cp, sp * st}.norm()
			p := center.add(n.mul(r))
			m.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		r0 := base + uint32(i)*stride
		r1 := r0 + stride
		for j := 0; j < slices; j++ {
			a := r0 + uint32(j)
			b := r1 + uint32(j)
			c := r1 + uint32(j+1)
			d := r0 + uint32(j+1)
			if i > 0 {
				m.addTri(a, d, b)
			}
			if i < stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// addWavyBanner appends a double-sided fluttering swallowtail banner hanging from topY downward.
func (m *myrtSubmesh) addWavyBanner(anchor myrtVec3, width, height, waveAmp float64, phase float64, rows int) {
	if rows < 2 || width <= 1e-5 || height <= 1e-5 {
		return
	}
	// Front face and back face with slight thickness separation for clean shading.
	thick := 0.008
	cols := 4
	pts := make([][]myrtVec3, rows+1)
	for r := 0; r <= rows; r++ {
		tv := float64(r) / float64(rows)
		pts[r] = make([]myrtVec3, cols+1)
		// Taper slight inward, down to a swallowtail notch at the bottom row.
		for c := 0; c <= cols; c++ {
			tu := float64(c) / float64(cols)
			xOff := (tu - 0.5) * width * (1.0 - 0.12*tv)
			// The notch is taken up over all the rows, so the bottom row never rises above the one before it.
			centerDist := math.Abs(tu-0.5) * 2.0 // 0 at center, 1 at edges
			notch := (1.0 - centerDist) * height * 0.20
			yOff := -tv * (height - notch)
			zOff := math.Sin(tv*math.Pi*2.2+phase)*waveAmp*tv + math.Cos(tu*math.Pi+phase)*waveAmp*0.25*tv
			pts[r][c] = myrtVec3{anchor.x + xOff, anchor.y + yOff, anchor.z + zOff}
		}
	}

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			a := pts[r][c]
			b := pts[r+1][c]
			cc := pts[r+1][c+1]
			d := pts[r][c+1]
			u0, u1 := float64(c)/float64(cols), float64(c+1)/float64(cols)
			v0, v1 := float64(r)/float64(rows), float64(r+1)/float64(rows)
			n := b.sub(a).cross(cc.sub(a)).norm()
			off := n.mul(thick * 0.5)
			// Front
			m.addFlatQuad(a.add(off), b.add(off), cc.add(off), d.add(off), u0, v0, u1, v1)
			// Back (reversed winding)
			m.addFlatQuad(d.sub(off), cc.sub(off), b.sub(off), a.sub(off), u0, v0, u1, v1)
		}
	}
}

type myrtBuilder struct {
	felt   *myrtSubmesh
	timber *myrtSubmesh
	rope   *myrtSubmesh
	trim   *myrtSubmesh
	metal  *myrtSubmesh
	stone  *myrtSubmesh
}

func myrtNewBuilder() *myrtBuilder {
	return &myrtBuilder{
		felt:   &myrtSubmesh{},
		timber: &myrtSubmesh{},
		rope:   &myrtSubmesh{},
		trim:   &myrtSubmesh{},
		metal:  &myrtSubmesh{},
		stone:  &myrtSubmesh{},
	}
}

// myrtBuildSteppe constructs a traditional Central Asian / Mongolian felt ger yurt.
func myrtBuildSteppe(b *myrtBuilder, opts myrtOptions, rng *myrtRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	rMean := 0.5 * (rx + rz)
	H := opts.Height
	segs := opts.Segments

	baseH := math.Min(0.14, H*0.045)
	wallH := H * 0.46
	eaveY := baseH + wallH
	crownY := H * 0.90
	crownRX := rx * 0.24
	crownRZ := rz * 0.24

	// 1. Grounded stone & timber plinth floor.
	b.stone.addEllipticalFrustum(0, 0, 0, baseH*0.55, rx*1.045, rz*1.045, rx*1.03, rz*1.03, segs, true, true)
	b.timber.addEllipticalFrustum(0, 0, baseH*0.55, baseH, rx*1.015, rz*1.015, rx*1.005, rz*1.005, segs, false, true)

	// 2. Cylindrical felt wall with subtle two-segment taper & felt hem skirt.
	b.felt.addEllipticalFrustum(0, 0, baseH*0.85, baseH+wallH*0.18, rx*1.018, rz*1.018, rx*1.004, rz*1.004, segs, false, false)
	b.felt.addEllipticalFrustum(0, 0, baseH+wallH*0.18, eaveY, rx*1.004, rz*1.004, rx*0.992, rz*0.992, segs, false, false)

	// Subtle vertical felt overlap seam ribs (khana wall joints).
	seamCount := 12
	for i := 0; i < seamCount; i++ {
		ang := float64(i) / float64(seamCount) * 2 * math.Pi
		// Leave doorway clear around +Z (ang ~ pi/2).
		if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.34 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := myrtVec3{rx * 1.008 * ca, baseH + 0.04, rz * 1.008 * sa}
		p1 := myrtVec3{rx * 0.996 * ca, eaveY - 0.04, rz * 0.996 * sa}
		b.felt.addTubeSegment(p0, p1, 0.022, 0.018, 5, false)
	}

	// 3. Decorative woven geometric border frieze band around upper wall & eaves.
	friezeH := wallH * 0.14
	b.trim.addEllipticalFrustum(0, 0, eaveY-friezeH, eaveY+0.02, rx*1.012, rz*1.012, rx*1.022, rz*1.022, segs, false, true)
	// Ornamental diamond/medallion studs along the frieze band.
	medallions := segs
	for i := 0; i < medallions; i++ {
		ang := (float64(i) + 0.5) / float64(medallions) * 2 * math.Pi
		if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.30 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		out := myrtVec3{ca, 0, sa}.norm()
		tang := myrtVec3{-sa, 0, ca}.norm()
		up := myrtVec3{0, 1, 0}
		center := myrtVec3{rx * 1.022 * ca, eaveY - friezeH*0.5, rz * 1.022 * sa}
		b.timber.addOrientedBox(center, tang, up, out, rMean*0.045, friezeH*0.55, 0.024)
	}

	// 4. Conical felt roof sloping smoothly up to the spoked crown (toono).
	midRoofY := eaveY + (crownY-eaveY)*0.52
	midRoofRX := rx*0.64 + (crownRX-rx*0.64)*0.02
	midRoofRZ := rz*0.64 + (crownRZ-rz*0.64)*0.02
	// Slightly flared eave lip then gentle conical slope.
	b.felt.addEllipticalFrustum(0, 0, eaveY-0.02, midRoofY, rx*1.032, rz*1.032, midRoofRX, midRoofRZ, segs, true, false)
	b.felt.addEllipticalFrustum(0, 0, midRoofY, crownY, midRoofRX, midRoofRZ, crownRX*1.04, crownRZ*1.04, segs, false, false)

	// Decorative scalloped trim collar near the crown roof edge.
	b.trim.addEllipticalFrustum(0, 0, crownY-H*0.045, crownY+0.01, crownRX*1.18, crownRZ*1.18, crownRX*1.06, crownRZ*1.06, segs, false, true)

	// 5. Carved wooden crown skylight (toono) with arched spokes and folded-back felt smoke flap (orkh).
	crownTopY := H * 0.965
	b.timber.addEllipticalRing(0, 0, crownY+0.04, crownRX, crownRZ, math.Max(0.045, rMean*0.022), segs, 8)
	b.timber.addEllipticalRing(0, 0, crownTopY-0.03, crownRX*0.72, crownRZ*0.72, math.Max(0.030, rMean*0.015), segs, 6)

	// Radiating wooden crown spokes & criss-crossing roof arch ribs.
	spokeCount := 8
	for i := 0; i < spokeCount; i++ {
		ang := float64(i) / float64(spokeCount) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pOuter := myrtVec3{crownRX * ca, crownY + 0.04, crownRZ * sa}
		pMid := myrtVec3{crownRX * 0.70 * ca, crownTopY - 0.02, crownRZ * 0.70 * sa}
		pApex := myrtVec3{0, H, 0}
		b.timber.addTubeSegment(pOuter, pMid, 0.026, 0.022, 6, true)
		b.timber.addTubeSegment(pMid, pApex, 0.022, 0.018, 6, true)
	}
	// Central carved wooden finial boss at the crown apex.
	b.timber.addUVSphere(myrtVec3{0, H - 0.02, 0}, math.Max(0.06, rMean*0.026), 8, 10)

	// Folded-back triangular/trapezoidal felt smoke flap (orkh) resting across the rear half of the crown.
	flapBack0 := myrtVec3{-crownRX * 0.85, crownY + 0.05, -crownRZ * 0.55}
	flapBack1 := myrtVec3{crownRX * 0.85, crownY + 0.05, -crownRZ * 0.55}
	flapTop1 := myrtVec3{crownRX * 0.55, crownTopY + 0.02, -crownRZ * 0.05}
	flapTop0 := myrtVec3{-crownRX * 0.55, crownTopY + 0.02, -crownRZ * 0.05}
	b.felt.addFlatQuad(flapBack1, flapBack0, flapTop0, flapTop1, 1, 0, 0, 1)
	b.trim.addTubeSegment(flapTop0, flapTop1, 0.018, 0.018, 5, true)

	// 6. Painted carved timber doorway frame facing +Z.
	doorW := math.Min(rx*0.58, math.Max(0.95, rMean*0.42))
	doorH := math.Min(wallH*0.86, H*0.42)
	doorZ := rz * 0.99
	doorY0 := baseH
	myrtAddSteppeDoorway(b, doorW, doorH, doorY0, doorZ)

	// 7. Tensioned horsehair/hemp belly ropes, roof cross-cords, and ground stakes.
	if opts.Ropes {
		ropeTube := math.Max(0.018, rMean*0.0085)
		for _, frac := range []float64{0.22, 0.52, 0.80} {
			ry := baseH + wallH*frac
			b.rope.addEllipticalRing(0, 0, ry, rx*1.016, rz*1.016, ropeTube, segs, 6)
		}
		// Diagonal roof tension ropes from crown to eave belly band.
		roofRopeCount := 8
		for i := 0; i < roofRopeCount; i++ {
			ang := (float64(i) + 0.5) / float64(roofRopeCount) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pTop := myrtVec3{crownRX * 1.05 * ca, crownY + 0.02, crownRZ * 1.05 * sa}
			pEave := myrtVec3{rx * 1.032 * ca, eaveY - 0.02, rz * 1.032 * sa}
			b.rope.addTubeSegment(pTop, pEave, ropeTube*0.75, ropeTube*0.75, 5, false)

			// Angled guy-line down to wooden stake in ground (skip directly in front of doorway).
			if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.42 {
				continue
			}
			jitter := rng.rangeFloat(-0.05, 0.05)
			stakeDist := 1.24 + rng.rangeFloat(-0.03, 0.04)
			saJ := math.Sin(ang + jitter)
			caJ := math.Cos(ang + jitter)
			stakeBase := myrtVec3{rx * stakeDist * caJ, 0, rz * stakeDist * saJ}
			stakeTop := myrtVec3{rx * (stakeDist + 0.03) * caJ, 0.28 + rng.rangeFloat(-0.03, 0.04), rz * (stakeDist + 0.03) * saJ}
			b.timber.addTubeSegment(stakeBase, stakeTop, 0.032, 0.022, 6, true)
			b.rope.addTubeSegment(pEave, stakeTop.add(myrtVec3{0, -0.05, 0}), ropeTube*0.65, ropeTube*0.65, 5, false)
			// Anchor stone beside stake.
			b.stone.addBox(stakeBase.x*0.97, 0.05, stakeBase.z*0.97, 0.14, 0.10, 0.12)
		}
	}

	// 8. Protruding iron stovepipe chimney with rain cap.
	if opts.Chimney {
		chimX := -crownRX * 0.42
		chimZ := -crownRZ * 0.25
		chimR := math.Max(0.055, rMean*0.024)
		chimTopY := H + math.Max(0.55, H*0.18)
		myrtAddStovepipe(b, chimX, chimZ, crownY-0.08, chimTopY, chimR)
	}

	// 9. Entrance wind-horse / steppe prayer pennants flanking the doorway.
	if opts.Banners {
		for _, side := range []float64{-1, 1} {
			px := side * (doorW*0.76 + 0.18)
			pz := doorZ + 0.24
			poleH := eaveY + H*0.26 + rng.rangeFloat(-0.06, 0.06)
			b.timber.addTubeSegment(myrtVec3{px, 0, pz}, myrtVec3{px, poleH, pz}, 0.032, 0.020, 8, true)
			b.metal.addTubeSegment(myrtVec3{px, poleH, pz}, myrtVec3{px, poleH + 0.18, pz}, 0.024, 0.004, 6, true)
			b.trim.addWavyBanner(myrtVec3{px, poleH - 0.08, pz + 0.02}, 0.26, 0.72, 0.045, rng.rangeFloat(0, math.Pi), 6)
		}
	}
}

func myrtAddSteppeDoorway(b *myrtBuilder, doorW, doorH, y0, zFront float64) {
	frameDepth := 0.26
	postW := 0.13
	// Stone threshold slab at y=0..y0.
	b.stone.addBox(0, y0*0.5, zFront+0.18, doorW+0.50, y0, 0.56)
	// Wooden threshold sill.
	b.timber.addBox(0, y0+0.045, zFront+0.06, doorW+postW*2, 0.09, frameDepth)
	// Left & right carved door jambs.
	for _, side := range []float64{-1, 1} {
		b.timber.addBox(side*(doorW*0.5+postW*0.5), y0+doorH*0.5, zFront+0.06, postW, doorH, frameDepth)
		// Decorative painted trim strip on jamb face.
		b.trim.addBox(side*(doorW*0.5+postW*0.5), y0+doorH*0.5, zFront+0.06+frameDepth*0.5+0.008, postW*0.52, doorH*0.82, 0.018)
	}
	// Stepped carved lintel header.
	b.timber.addBox(0, y0+doorH+0.08, zFront+0.07, doorW+postW*2+0.18, 0.16, frameDepth+0.06)
	b.trim.addBox(0, y0+doorH+0.18, zFront+0.08, doorW+postW*2+0.30, 0.07, frameDepth+0.10)
	// Recessed wooden door leaf with central split and raised carved panels.
	b.timber.addBox(0, y0+doorH*0.5, zFront+0.02, doorW, doorH-0.06, 0.07)
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(side*doorW*0.24, y0+doorH*0.66, zFront+0.062, doorW*0.34, doorH*0.26, 0.022)
		b.trim.addBox(side*doorW*0.24, y0+doorH*0.30, zFront+0.062, doorW*0.34, doorH*0.24, 0.022)
	}
	// Forged iron strap hinges and ring door pull.
	for _, hy := range []float64{0.25, 0.74} {
		b.metal.addBox(-doorW*0.36, y0+doorH*hy, zFront+0.068, doorW*0.26, 0.045, 0.022)
		b.metal.addBox(doorW*0.36, y0+doorH*hy, zFront+0.068, doorW*0.26, 0.045, 0.022)
	}
	b.metal.addUVSphere(myrtVec3{doorW * 0.10, y0 + doorH*0.48, zFront + 0.085}, 0.04, 6, 8)
	b.metal.addUVSphere(myrtVec3{-doorW * 0.10, y0 + doorH*0.48, zFront + 0.085}, 0.04, 6, 8)
}

// myrtBuildWarlord constructs a grand khan's crimson-and-gold double-tiered steppe war pavilion yurt.
func myrtBuildWarlord(b *myrtBuilder, opts myrtOptions, rng *myrtRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	rMean := 0.5 * (rx + rz)
	H := opts.Height
	segs := opts.Segments

	daisH := math.Min(0.30, H*0.085)
	wallH := H * 0.40
	eave1Y := daisH + wallH
	tierGapY := eave1Y + H*0.18
	upperEaveY := tierGapY + H*0.06
	roofPeakY := H * 0.88

	// 1. Stepped stone & timber ceremonial dais grounded at y=0.
	b.stone.addEllipticalFrustum(0, 0, 0, daisH*0.55, rx*1.12, rz*1.12, rx*1.09, rz*1.09, segs, true, true)
	b.stone.addEllipticalFrustum(0, 0, daisH*0.55, daisH*0.92, rx*1.05, rz*1.05, rx*1.03, rz*1.03, segs, false, true)
	b.timber.addEllipticalFrustum(0, 0, daisH*0.92, daisH, rx*1.02, rz*1.02, rx*1.01, rz*1.01, segs, false, true)

	// 2. Crimson pavilion cylindrical wall with gilded vertical pillar ribs.
	b.felt.addEllipticalFrustum(0, 0, daisH, eave1Y, rx*1.00, rz*1.00, rx*0.985, rz*0.985, segs, false, false)
	pillarCount := 16
	for i := 0; i < pillarCount; i++ {
		ang := float64(i) / float64(pillarCount) * 2 * math.Pi
		if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.36 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := myrtVec3{rx * 1.005 * ca, daisH, rz * 1.005 * sa}
		p1 := myrtVec3{rx * 0.992 * ca, eave1Y, rz * 0.992 * sa}
		b.timber.addTubeSegment(p0, p1, 0.042, 0.036, 6, true)
		// Gilded bronze collar halfway up each exterior rib.
		mid := p0.add(p1).mul(0.5)
		b.metal.addUVSphere(mid, 0.052, 6, 8)
	}

	// 3. Imperial gold frieze band and lower flared pagoda eaves.
	b.trim.addEllipticalFrustum(0, 0, eave1Y-wallH*0.16, eave1Y+0.02, rx*1.01, rz*1.01, rx*1.025, rz*1.025, segs, false, true)
	// Lower flared crimson roof skirt.
	b.felt.addEllipticalFrustum(0, 0, eave1Y-0.06, tierGapY, rx*1.16, rz*1.16, rx*0.68, rz*0.68, segs, true, true)
	// Gilded lower eave trim ring.
	b.trim.addEllipticalRing(0, 0, eave1Y-0.05, rx*1.16, rz*1.16, math.Max(0.035, rMean*0.015), segs, 6)

	// Upturned gilded eave brackets around the lower tier.
	bracketCount := 12
	for i := 0; i < bracketCount; i++ {
		ang := float64(i) / float64(bracketCount) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := myrtVec3{rx * 0.98 * ca, eave1Y - 0.16, rz * 0.98 * sa}
		pOut := myrtVec3{rx * 1.18 * ca, eave1Y - 0.03, rz * 1.18 * sa}
		b.timber.addTubeSegment(pIn, pOut, 0.035, 0.024, 6, true)
		b.metal.addUVSphere(pOut, 0.042, 6, 8)
	}

	// 4. Upper lantern drum and second-tier imperial conical canopy.
	b.timber.addEllipticalFrustum(0, 0, tierGapY-0.02, upperEaveY, rx*0.64, rz*0.64, rx*0.64, rz*0.64, segs, false, false)
	b.trim.addEllipticalFrustum(0, 0, tierGapY+0.02, upperEaveY-0.02, rx*0.655, rz*0.655, rx*0.655, rz*0.655, segs, false, false)

	// Upper flared roof cone.
	midUpperY := upperEaveY + (roofPeakY-upperEaveY)*0.48
	b.felt.addEllipticalFrustum(0, 0, upperEaveY-0.03, midUpperY, rx*0.74, rz*0.74, rx*0.36, rz*0.36, segs, true, false)
	b.felt.addEllipticalFrustum(0, 0, midUpperY, roofPeakY, rx*0.36, rz*0.36, rx*0.08, rz*0.08, segs, false, true)
	b.trim.addEllipticalRing(0, 0, upperEaveY-0.02, rx*0.74, rz*0.74, math.Max(0.028, rMean*0.012), segs, 6)

	// 5. Bronze imperial roof finial spire (tiered golden dome + spearhead reaching H).
	b.metal.addEllipticalFrustum(0, 0, roofPeakY-0.02, roofPeakY+H*0.035, rx*0.11, rz*0.11, rx*0.05, rz*0.05, 12, false, true)
	b.metal.addUVSphere(myrtVec3{0, roofPeakY + H*0.05, 0}, math.Max(0.085, rMean*0.036), 8, 12)
	b.metal.addTubeSegment(myrtVec3{0, roofPeakY + H*0.05, 0}, myrtVec3{0, H, 0}, 0.032, 0.005, 8, true)
	b.metal.addEllipticalRing(0, 0, roofPeakY+H*0.075, 0.08, 0.08, 0.014, 10, 5)

	// 6. Grand iron-studded double doors and peaked war-pavilion entrance portico (+Z).
	doorW := math.Min(rx*0.66, math.Max(1.25, rMean*0.50))
	doorH := math.Min(wallH*0.92, H*0.40)
	doorZ := rz * 1.00
	myrtAddWarlordPortico(b, doorW, doorH, daisH, doorZ)

	// 7. Heavy braided horsehair tension bands & guy ropes.
	if opts.Ropes {
		ropeR := math.Max(0.022, rMean*0.009)
		for _, frac := range []float64{0.25, 0.56} {
			b.rope.addEllipticalRing(0, 0, daisH+wallH*frac, rx*1.018, rz*1.018, ropeR, segs, 6)
		}
		guyCount := 8
		for i := 0; i < guyCount; i++ {
			ang := (float64(i) + 0.5) / float64(guyCount) * 2 * math.Pi
			if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.52 {
				continue
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			pEave := myrtVec3{rx * 1.15 * ca, eave1Y - 0.05, rz * 1.15 * sa}
			dist := 1.32 + rng.rangeFloat(-0.02, 0.03)
			pBase := myrtVec3{rx * dist * ca, 0, rz * dist * sa}
			pStake := myrtVec3{rx * (dist + 0.02) * ca, 0.34, rz * (dist + 0.02) * sa}
			b.timber.addTubeSegment(pBase, pStake, 0.038, 0.026, 6, true)
			b.metal.addUVSphere(pStake, 0.034, 6, 6)
			b.rope.addTubeSegment(pEave, pStake.add(myrtVec3{0, -0.05, 0}), ropeR*0.72, ropeR*0.72, 5, false)
		}
	}

	// 8. Optional bronze-collared stovepipe chimney tucked behind upper tier.
	if opts.Chimney {
		chimX := -rx * 0.40
		chimZ := -rz * 0.28
		chimR := math.Max(0.06, rMean*0.024)
		myrtAddStovepipe(b, chimX, chimZ, tierGapY-0.05, roofPeakY+0.25, chimR)
	}

	// 9. Flanking horsetail banner poles (tugh / suld) beside the entrance.
	if opts.Banners {
		for _, side := range []float64{-1, 1} {
			bx := side * (doorW*0.80 + 0.35)
			bz := doorZ + 0.52
			poleH := H*0.94 + rng.rangeFloat(-0.08, 0.08)
			// Stone banner socket base.
			b.stone.addEllipticalFrustum(bx, bz, 0, 0.20, 0.16, 0.16, 0.12, 0.12, 8, true, true)
			// Lacquered war lance shaft.
			b.timber.addTubeSegment(myrtVec3{bx, 0.18, bz}, myrtVec3{bx, poleH, bz}, 0.042, 0.028, 8, true)
			// Bronze trident/spearhead tip.
			b.metal.addTubeSegment(myrtVec3{bx, poleH, bz}, myrtVec3{bx, poleH + 0.32, bz}, 0.036, 0.005, 6, true)
			b.metal.addEllipticalRing(bx, bz, poleH-0.02, 0.09, 0.09, 0.018, 10, 6)
			// Conical braided horsetail tuft below the spearhead.
			b.rope.addEllipticalFrustum(bx, bz, poleH-0.42, poleH-0.04, 0.16, 0.16, 0.055, 0.055, 10, true, true)
			// Crossbar + fluttering imperial gold/crimson war banner.
			barY := poleH - 0.52
			b.timber.addTubeSegment(myrtVec3{bx - 0.24, barY, bz + 0.04}, myrtVec3{bx + 0.24, barY, bz + 0.04}, 0.018, 0.018, 6, true)
			b.trim.addWavyBanner(myrtVec3{bx, barY - 0.01, bz + 0.05}, 0.44, 1.25, 0.06, rng.rangeFloat(0, math.Pi), 7)
		}
	}
}

func myrtAddWarlordPortico(b *myrtBuilder, doorW, doorH, daisH, zFront float64) {
	// Ceremonial stepped stone entrance stair grounded at y=0.
	b.stone.addBox(0, daisH*0.25, zFront+0.54, doorW+0.90, daisH*0.50, 0.52)
	b.stone.addBox(0, daisH*0.50, zFront+0.28, doorW+0.72, daisH, 0.48)

	postW := 0.16
	frameD := 0.34
	// Heavy lacquered entrance pillars.
	for _, side := range []float64{-1, 1} {
		px := side * (doorW*0.5 + postW*0.5)
		b.timber.addBox(px, daisH+doorH*0.5, zFront+0.12, postW, doorH, frameD)
		b.metal.addBox(px, daisH+0.10, zFront+0.12, postW+0.03, 0.18, frameD+0.03)
		b.trim.addBox(px, daisH+doorH-0.12, zFront+0.12, postW+0.04, 0.14, frameD+0.04)
	}
	// Heavy lintel + peaked war-pavilion entrance canopy.
	b.timber.addBox(0, daisH+doorH+0.10, zFront+0.18, doorW+postW*2+0.36, 0.18, frameD+0.26)
	b.trim.addBox(0, daisH+doorH+0.22, zFront+0.22, doorW+postW*2+0.48, 0.08, frameD+0.34)
	// Bronze central medallion on lintel.
	b.metal.addUVSphere(myrtVec3{0, daisH + doorH + 0.12, zFront + 0.34}, 0.11, 8, 10)

	// Double wooden doors with bronze studs and strap hinges.
	b.timber.addBox(0, daisH+doorH*0.5, zFront+0.04, doorW, doorH-0.04, 0.09)
	b.metal.addBox(0, daisH+doorH*0.5, zFront+0.092, 0.04, doorH-0.06, 0.02)
	for _, side := range []float64{-1, 1} {
		// 3x2 grid of bronze dome studs per door leaf.
		for _, rowY := range []float64{0.22, 0.50, 0.78} {
			for _, colX := range []float64{0.16, 0.36} {
				b.metal.addUVSphere(myrtVec3{side * doorW * colX, daisH + doorH*rowY, zFront + 0.095}, 0.032, 6, 6)
			}
		}
		// Ring handle.
		b.metal.addUVSphere(myrtVec3{side * doorW * 0.11, daisH + doorH*0.46, zFront + 0.115}, 0.045, 6, 8)
	}
}

// myrtBuildNordic constructs a rustic Viking/tundra circular timber-and-turf hunter's yurt lodge.
func myrtBuildNordic(b *myrtBuilder, opts myrtOptions, rng *myrtRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	rMean := 0.5 * (rx + rz)
	H := opts.Height
	segs := opts.Segments

	stoneH := math.Min(0.46, H*0.14)
	wallH := H * 0.28
	eaveY := stoneH + wallH
	roofApexY := H

	// 1. Dry-laid weathered stone hearth/foundation base grounded at y=0.
	b.stone.addEllipticalFrustum(0, 0, 0, stoneH, rx*1.06, rz*1.06, rx*1.02, rz*1.02, segs, true, true)
	// Irregular outer foundation boulders around the stone base ring.
	boulderCount := segs
	for i := 0; i < boulderCount; i++ {
		ang := float64(i) / float64(boulderCount) * 2 * math.Pi
		if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.38 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		out := myrtVec3{ca, 0, sa}.norm()
		tang := myrtVec3{-sa, 0, ca}.norm()
		up := myrtVec3{0, 1, 0}
		bw := (2 * math.Pi * rMean / float64(boulderCount)) * rng.rangeFloat(0.75, 0.96)
		bh := stoneH * rng.rangeFloat(0.62, 0.95)
		bd := rng.rangeFloat(0.14, 0.22)
		center := myrtVec3{rx * 1.045 * ca, bh * 0.5, rz * 1.045 * sa}
		b.stone.addOrientedBox(center, tang, up, out, bw, bh, bd)
	}

	// 2. Vertical split-log stave timber lower wall above the stone ring.
	b.timber.addEllipticalFrustum(0, 0, stoneH*0.92, eaveY, rx*0.99, rz*0.99, rx*0.97, rz*0.97, segs, false, false)
	staveCount := segs
	for i := 0; i < staveCount; i++ {
		ang := float64(i) / float64(staveCount) * 2 * math.Pi
		if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.36 {
			continue
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := myrtVec3{rx * 0.995 * ca, stoneH - 0.02, rz * 0.995 * sa}
		p1 := myrtVec3{rx * 0.978 * ca, eaveY + 0.02, rz * 0.978 * sa}
		logR := math.Max(0.05, (rMean*math.Pi/float64(staveCount))*0.55)
		b.timber.addTubeSegment(p0, p1, logR, logR*0.94, 6, true)
	}

	// Forged iron structural barrel hoop banding the timber wall.
	b.metal.addEllipticalRing(0, 0, stoneH+wallH*0.52, rx*1.01, rz*1.01, 0.024, segs, 6)

	// 3. Steep conical layered turf-and-hide roof with protruding timber rafters under the eaves.
	midY := eaveY + (roofApexY-eaveY)*0.46
	upperY := eaveY + (roofApexY-eaveY)*0.84
	b.felt.addEllipticalFrustum(0, 0, eaveY-0.08, midY, rx*1.12, rz*1.12, rx*0.64, rz*0.64, segs, true, false)
	b.felt.addEllipticalFrustum(0, 0, midY-0.04, upperY, rx*0.66, rz*0.66, rx*0.22, rz*0.22, segs, true, false)
	b.felt.addEllipticalFrustum(0, 0, upperY-0.03, roofApexY-0.08, rx*0.24, rz*0.24, rx*0.08, rz*0.08, segs, true, true)
	// Hide/bark ridge cap collar near apex.
	b.trim.addEllipticalFrustum(0, 0, upperY-0.02, roofApexY-0.02, rx*0.26, rz*0.26, rx*0.10, rz*0.10, segs, false, true)
	// Crossed Nordic roof apex timber poles poking out of the smoke hole.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := myrtVec3{-0.04 * ca, roofApexY - 0.35, -0.04 * sa}
		p1 := myrtVec3{0.26 * ca, roofApexY, 0.26 * sa}
		b.timber.addTubeSegment(p0, p1, 0.038, 0.026, 6, true)
	}

	// Exposed radiating timber rafters under the turf eaves.
	rafterCount := 12
	for i := 0; i < rafterCount; i++ {
		ang := float64(i) / float64(rafterCount) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		pIn := myrtVec3{rx * 0.90 * ca, eaveY + 0.04, rz * 0.90 * sa}
		pOut := myrtVec3{rx * 1.15 * ca, eaveY - 0.14, rz * 1.15 * sa}
		b.timber.addTubeSegment(pIn, pOut, 0.042, 0.034, 6, true)
	}

	// 4. Timber-framed gabled entrance porch projecting toward +Z.
	doorW := math.Min(rx*0.52, math.Max(0.92, rMean*0.40))
	doorH := math.Min((eaveY-0.06)*0.92, H*0.40)
	doorZ := rz * 0.98
	myrtAddNordicPorch(b, doorW, doorH, stoneH*0.30, doorZ)

	// 5. Stacked split firewood rack tucked beside the entrance porch on the +X side.
	myrtAddFirewoodStack(b, rx*0.76, rz*0.80, rng)

	// 6. Heavy hemp lashing ropes & turf hold-down cords.
	if opts.Ropes {
		ropeR := math.Max(0.020, rMean*0.008)
		b.rope.addEllipticalRing(0, 0, eaveY-0.08, rx*1.015, rz*1.015, ropeR, segs, 6)
		// Weighted roof turf-hold ropes with hanging stone weights.
		weightCount := 8
		for i := 0; i < weightCount; i++ {
			ang := (float64(i) + 0.5) / float64(weightCount) * 2 * math.Pi
			if math.Abs(myrtAngleDiff(ang, math.Pi*0.5)) < 0.45 {
				continue
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			pTop := myrtVec3{rx * 0.24 * ca, upperY, rz * 0.24 * sa}
			pEave := myrtVec3{rx * 1.13 * ca, eaveY - 0.08, rz * 1.13 * sa}
			pHang := myrtVec3{rx * 1.14 * ca, eaveY - 0.42 - rng.rangeFloat(0, 0.08), rz * 1.14 * sa}
			b.rope.addTubeSegment(pTop, pEave, ropeR*0.72, ropeR*0.72, 5, false)
			b.rope.addTubeSegment(pEave, pHang, ropeR*0.65, ropeR*0.65, 5, false)
			b.stone.addUVSphere(pHang, 0.075, 6, 6)
		}
	}

	// 7. Prominent protruding iron stovepipe chimney with rain cap.
	if opts.Chimney {
		chimX := -rx * 0.28
		chimZ := -rz * 0.16
		chimR := math.Max(0.07, rMean*0.028)
		myrtAddStovepipe(b, chimX, chimZ, midY, roofApexY+0.42, chimR)
	}

	// 8. Optional carved Norse shield/totem entrance posts.
	if opts.Banners {
		for _, side := range []float64{-1, 1} {
			px := side * (doorW*0.76 + 0.26)
			pz := doorZ + 0.58
			postH := eaveY + 0.35 + rng.rangeFloat(-0.05, 0.05)
			b.timber.addTubeSegment(myrtVec3{px, 0, pz}, myrtVec3{px, postH, pz}, 0.055, 0.044, 7, true)
			// Circular wooden & iron-rimmed Nordic shield mounted on the post.
			shieldY := postH * 0.66
			b.trim.addOrientedBox(myrtVec3{px, shieldY, pz + 0.06}, myrtVec3{1, 0, 0}, myrtVec3{0, 1, 0}, myrtVec3{0, 0, 1}, 0.38, 0.38, 0.04)
			b.metal.addUVSphere(myrtVec3{px, shieldY, pz + 0.09}, 0.065, 6, 8)
		}
	}
}

func myrtAddNordicPorch(b *myrtBuilder, doorW, doorH, stepH, zFront float64) {
	porchD := 0.62
	postR := 0.08
	// Stone entrance threshold slab grounded at y=0.
	b.stone.addBox(0, stepH*0.5, zFront+porchD*0.55, doorW+0.56, stepH, porchD+0.34)
	// Front porch timber posts.
	for _, side := range []float64{-1, 1} {
		px := side * (doorW*0.5 + 0.10)
		b.timber.addTubeSegment(myrtVec3{px, stepH, zFront + porchD}, myrtVec3{px, stepH + doorH, zFront + porchD}, postR, postR*0.92, 7, true)
		// Side porch wall infill boards.
		b.timber.addBox(px, stepH+doorH*0.48, zFront+porchD*0.5, 0.09, doorH*0.94, porchD)
	}
	// Pitched gabled turf porch roof over the doorway.
	roofBaseY := stepH + doorH
	roofPeakY := roofBaseY + 0.44
	halfSpan := doorW*0.5 + 0.28
	zBack := zFront - 0.12
	zTip := zFront + porchD + 0.18
	for _, side := range []float64{-1, 1} {
		p0 := myrtVec3{0, roofPeakY, zBack}
		p1 := myrtVec3{0, roofPeakY, zTip}
		p2 := myrtVec3{side * halfSpan, roofBaseY - 0.06, zTip}
		p3 := myrtVec3{side * halfSpan, roofBaseY - 0.06, zBack}
		if side > 0 {
			b.felt.addFlatQuad(p0, p1, p2, p3, 0, 0, 1, 1)
			b.timber.addFlatQuad(p3.add(myrtVec3{0, -0.06, 0}), p2.add(myrtVec3{0, -0.06, 0}), p1.add(myrtVec3{0, -0.06, 0}), p0.add(myrtVec3{0, -0.06, 0}), 0, 0, 1, 1)
		} else {
			b.felt.addFlatQuad(p3, p2, p1, p0, 0, 0, 1, 1)
			b.timber.addFlatQuad(p0.add(myrtVec3{0, -0.06, 0}), p1.add(myrtVec3{0, -0.06, 0}), p2.add(myrtVec3{0, -0.06, 0}), p3.add(myrtVec3{0, -0.06, 0}), 0, 0, 1, 1)
		}
	}
	// Ridge beam and gable fascia trim.
	b.timber.addTubeSegment(myrtVec3{0, roofPeakY - 0.03, zBack}, myrtVec3{0, roofPeakY - 0.03, zTip + 0.12}, 0.055, 0.05, 6, true)

	// Heavy planked wooden door with forged iron strap hinges and ring latch.
	b.timber.addBox(0, stepH+doorH*0.5, zFront+0.06, doorW, doorH, 0.09)
	for _, hy := range []float64{0.26, 0.74} {
		b.metal.addBox(-doorW*0.18, stepH+doorH*hy, zFront+0.115, doorW*0.62, 0.055, 0.025)
	}
	b.metal.addUVSphere(myrtVec3{doorW * 0.34, stepH + doorH*0.48, zFront + 0.125}, 0.042, 6, 8)
}

func myrtAddFirewoodStack(b *myrtBuilder, cx, cz float64, rng *myrtRNG) {
	// Timber rack frame grounded at y=0.
	rackW := 0.84
	rackH := 0.62
	b.timber.addBox(cx, 0.035, cz, rackW, 0.07, 0.34)
	for _, side := range []float64{-1, 1} {
		b.timber.addBox(cx+side*(rackW*0.46), rackH*0.5, cz, 0.055, rackH, 0.30)
	}
	// Stacked horizontal split firewood logs.
	logR := 0.052
	rows := 4
	for r := 0; r < rows; r++ {
		count := 5 - (r % 2)
		y := 0.07 + logR + float64(r)*(logR*1.75)
		span := rackW - 0.22
		for c := 0; c < count; c++ {
			t := 0.0
			if count > 1 {
				t = float64(c)/float64(count-1) - 0.5
			}
			lx := cx + t*span + rng.rangeFloat(-0.01, 0.01)
			lz0 := cz - 0.19 + rng.rangeFloat(-0.02, 0.02)
			lz1 := cz + 0.19 + rng.rangeFloat(-0.02, 0.02)
			b.timber.addTubeSegment(myrtVec3{lx, y, lz0}, myrtVec3{lx, y, lz1}, logR, logR*0.95, 6, true)
		}
	}
}

func myrtAddStovepipe(b *myrtBuilder, cx, cz, y0, y1, r float64) {
	// Roof flashing collar.
	b.metal.addEllipticalFrustum(cx, cz, y0, y0+0.10, r*1.75, r*1.75, r*1.15, r*1.15, 10, false, true)
	// Main vertical stovepipe shaft.
	b.metal.addEllipticalFrustum(cx, cz, y0, y1, r, r, r, r, 12, false, true)
	// Pipe seam rings.
	midY := 0.5 * (y0 + y1)
	b.metal.addEllipticalRing(cx, cz, midY, r*1.04, r*1.04, r*0.14, 12, 5)
	// Conical rain cap held by 3 slender struts above the pipe mouth.
	capBaseY := y1 + r*1.15
	capTopY := capBaseY + r*1.25
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2 * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.metal.addTubeSegment(
			myrtVec3{cx + r*0.92*ca, y1 - 0.02, cz + r*0.92*sa},
			myrtVec3{cx + r*1.25*ca, capBaseY + 0.01, cz + r*1.25*sa},
			0.008, 0.008, 4, false,
		)
	}
	b.metal.addEllipticalFrustum(cx, cz, capBaseY, capTopY, r*1.85, r*1.85, r*0.08, r*0.08, 12, true, true)
}

func myrtAngleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return d - math.Pi
}

func myrtBuild(opts myrtOptions) (*scenemodel.Built, myrtReport, error) {
	rng := myrtNewRNG(opts.Seed)
	b := myrtNewBuilder()

	switch opts.Style {
	case "steppe":
		myrtBuildSteppe(b, opts, rng)
	case "warlord":
		myrtBuildWarlord(b, opts, rng)
	case "nordic":
		myrtBuildNordic(b, opts, rng)
	default:
		return nil, myrtReport{}, fmt.Errorf("gen mesh yurt: unsupported style %q", opts.Style)
	}

	pal := myrtResolvePalette(opts.Style)
	type slot struct {
		sub *myrtSubmesh
		mat scenemodel.Material
	}
	slots := []slot{
		{
			sub: b.felt,
			mat: scenemodel.Material{
				Name:      "yurt_felt",
				BaseColor: math3d.Vec4{X: pal.feltColor[0], Y: pal.feltColor[1], Z: pal.feltColor[2], W: 1},
				Roughness: pal.feltRough,
				Metallic:  pal.feltMetal,
			},
		},
		{
			sub: b.timber,
			mat: scenemodel.Material{
				Name:        "yurt_timber",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: pal.timberColor[0], Y: pal.timberColor[1], Z: pal.timberColor[2], W: 1},
				Roughness:   pal.timberRough,
				Metallic:    pal.timberMetal,
			},
		},
		{
			sub: b.rope,
			mat: scenemodel.Material{
				Name:      "yurt_rope",
				BaseColor: math3d.Vec4{X: pal.ropeColor[0], Y: pal.ropeColor[1], Z: pal.ropeColor[2], W: 1},
				Roughness: pal.ropeRough,
				Metallic:  pal.ropeMetal,
			},
		},
		{
			sub: b.trim,
			mat: scenemodel.Material{
				Name:      "yurt_trim",
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      "yurt_metal",
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			sub: b.stone,
			mat: scenemodel.Material{
				Name:      "yurt_stone",
				BaseColor: math3d.Vec4{X: pal.stoneColor[0], Y: pal.stoneColor[1], Z: pal.stoneColor[2], W: 1},
				Roughness: pal.stoneRough,
				Metallic:  pal.stoneMetal,
			},
		},
	}

	// Ground mesh cleanly on y=0 if any rounding drifted minY slightly.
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
	node := scene3d.NewNode("yurt")
	if err := root.AddChild(node); err != nil {
		return nil, myrtReport{}, fmt.Errorf("gen mesh yurt: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"yurt": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "yurt",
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

	rep := myrtReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Segments:  opts.Segments,
		Ropes:     opts.Ropes,
		Chimney:   opts.Chimney,
		Banners:   opts.Banners,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: myrtCleanVec3(bMin),
		BoundsMax: myrtCleanVec3(bMax),
	}
	return built, rep, nil
}

func myrtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func myrtWriteGLB(outPath string, opts myrtOptions) (myrtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return myrtReport{}, errors.New("gen mesh yurt: output path is required")
	}

	built, rep, err := myrtBuild(opts)
	if err != nil {
		return myrtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return myrtReport{}, fmt.Errorf("gen mesh yurt: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return myrtReport{}, fmt.Errorf("gen mesh yurt: mkdir: %w", err)
	}
	if err := myrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return myrtReport{}, fmt.Errorf("gen mesh yurt: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func myrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshyurt-*.tmp")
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
