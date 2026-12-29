package meshwa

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
	mcwgDefaultStyle  = "western"
	mcwgDefaultWidth  = 1.85
	mcwgDefaultDepth  = 3.60
	mcwgDefaultHeight = 2.55
	mcwgDefaultSpokes = 12
	mcwgDefaultHoops  = 5
	mcwgDefaultSeed   = int64(1)

	mcwgMinSpokes = 6
	mcwgMaxSpokes = 24
	mcwgMinHoops  = 3
	mcwgMaxHoops  = 10
)

// mcwgCommand builds the chuck, merchant-covered and caravan styles of kiln gen mesh wagon, the models kiln gen mesh chuckwagon made before it was merged into wagon.
var mcwgCommand = &clikit.Command{
	Name:   "meshwagon",
	Define: mcwgDefine,
}

type mcwgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Spokes int
	Hoops  int
	Seed   int64
}

type mcwgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Spokes    int        `json:"spokes"`
	Hoops     int        `json:"hoops"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcwgResult struct {
	clikit.Result
	mcwgReport
}

func mcwgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		spokes  int
		hoops   int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcwgDefaultStyle, "wagon `style`: western, merchant, or caravan")
	fs.Float64Var(&width, "width", mcwgDefaultWidth, "wagon body `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mcwgDefaultDepth, "wagon body `depth` (length) in meters (> 0)")
	fs.Float64Var(&height, "height", mcwgDefaultHeight, "overall wagon `height` in meters (> 0)")
	fs.IntVar(&spokes, "spokes", mcwgDefaultSpokes, "number of radial wheel `spokes` (6..24)")
	fs.IntVar(&hoops, "hoops", mcwgDefaultHoops, "number of canopy `hoops` or roof ribs (3..10)")
	fs.Int64Var(&seed, "seed", mcwgDefaultSeed, "deterministic PRNG `seed` for prop placement and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wagon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wagon needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcwgValidStyle(style) {
			return clikit.Usagef("-style must be western, merchant, or caravan, got %q", style)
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
		if spokes < mcwgMinSpokes || spokes > mcwgMaxSpokes {
			return clikit.Usagef("-spokes must be in [%d, %d], got %d", mcwgMinSpokes, mcwgMaxSpokes, spokes)
		}
		if hoops < mcwgMinHoops || hoops > mcwgMaxHoops {
			return clikit.Usagef("-hoops must be in [%d, %d], got %d", mcwgMinHoops, mcwgMaxHoops, hoops)
		}

		opts := mcwgOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Spokes: spokes,
			Hoops:  hoops,
			Seed:   seed,
		}

		rep, err := mcwgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcwgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwagon"},
			mcwgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, spokes=%d, hoops=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Spokes, rep.Hoops, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcwgValidStyle(style string) bool {
	switch style {
	case "western", "merchant", "caravan":
		return true
	default:
		return false
	}
}

// mcwgPalette defines PBR material parameters for the 6 wagon submeshes.
type mcwgPalette struct {
	woodColor [3]float32
	woodRough float32
	woodMetal float32

	canvasColor [3]float32
	canvasRough float32
	canvasMetal float32

	ironColor [3]float32
	ironRough float32
	ironMetal float32

	brassColor [3]float32
	brassRough float32
	brassMetal float32

	trimColor [3]float32
	trimRough float32
	trimMetal float32

	glowColor    [3]float32
	glowEmissive [3]float32
	glowRough    float32
	glowMetal    float32
}

func mcwgResolvePalette(style string) mcwgPalette {
	switch style {
	case "merchant":
		return mcwgPalette{
			woodColor:    [3]float32{0.34, 0.23, 0.14},
			woodRough:    0.84,
			woodMetal:    0.02,
			canvasColor:  [3]float32{0.68, 0.62, 0.50},
			canvasRough:  0.92,
			canvasMetal:  0.00,
			ironColor:    [3]float32{0.18, 0.19, 0.21},
			ironRough:    0.48,
			ironMetal:    0.85,
			brassColor:   [3]float32{0.76, 0.58, 0.22},
			brassRough:   0.32,
			brassMetal:   0.88,
			trimColor:    [3]float32{0.58, 0.16, 0.14},
			trimRough:    0.72,
			trimMetal:    0.04,
			glowColor:    [3]float32{1.00, 0.80, 0.40},
			glowEmissive: [3]float32{1.60, 1.05, 0.35},
			glowRough:    0.18,
			glowMetal:    0.05,
		}
	case "caravan":
		return mcwgPalette{
			woodColor:    [3]float32{0.30, 0.19, 0.13},
			woodRough:    0.74,
			woodMetal:    0.04,
			canvasColor:  [3]float32{0.16, 0.34, 0.36},
			canvasRough:  0.66,
			canvasMetal:  0.06,
			ironColor:    [3]float32{0.16, 0.17, 0.19},
			ironRough:    0.44,
			ironMetal:    0.86,
			brassColor:   [3]float32{0.84, 0.66, 0.24},
			brassRough:   0.26,
			brassMetal:   0.92,
			trimColor:    [3]float32{0.66, 0.14, 0.18},
			trimRough:    0.58,
			trimMetal:    0.08,
			glowColor:    [3]float32{1.00, 0.82, 0.46},
			glowEmissive: [3]float32{1.45, 0.96, 0.38},
			glowRough:    0.16,
			glowMetal:    0.05,
		}
	default: // "western"
		return mcwgPalette{
			woodColor:    [3]float32{0.42, 0.30, 0.19},
			woodRough:    0.84,
			woodMetal:    0.02,
			canvasColor:  [3]float32{0.84, 0.79, 0.69},
			canvasRough:  0.93,
			canvasMetal:  0.00,
			ironColor:    [3]float32{0.19, 0.20, 0.21},
			ironRough:    0.50,
			ironMetal:    0.84,
			brassColor:   [3]float32{0.78, 0.60, 0.25},
			brassRough:   0.30,
			brassMetal:   0.88,
			trimColor:    [3]float32{0.56, 0.22, 0.14},
			trimRough:    0.74,
			trimMetal:    0.04,
			glowColor:    [3]float32{1.00, 0.78, 0.36},
			glowEmissive: [3]float32{1.50, 0.98, 0.32},
			glowRough:    0.18,
			glowMetal:    0.05,
		}
	}
}

// mcwgRNG is a deterministic splitmix64 PRNG so output is identical across platforms.
type mcwgRNG struct {
	state uint64
}

func mcwgNewRNG(seed int64) *mcwgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcwgRNG{state: s}
}

func (r *mcwgRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcwgRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mcwgRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mcwgVec3 struct {
	x, y, z float64
}

func (v mcwgVec3) add(o mcwgVec3) mcwgVec3 { return mcwgVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mcwgVec3) sub(o mcwgVec3) mcwgVec3 { return mcwgVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mcwgVec3) mul(s float64) mcwgVec3  { return mcwgVec3{v.x * s, v.y * s, v.z * s} }
func (v mcwgVec3) dot(o mcwgVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mcwgVec3) cross(o mcwgVec3) mcwgVec3 {
	return mcwgVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mcwgVec3) length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}
func (v mcwgVec3) normalize() mcwgVec3 {
	l := v.length()
	if l < 1e-12 {
		return mcwgVec3{0, 1, 0}
	}
	return mcwgVec3{v.x / l, v.y / l, v.z / l}
}

func mcwgRotateXYZ(v mcwgVec3, rx, ry, rz float64) mcwgVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mcwgVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mcwgVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mcwgVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

func mcwgBasis(dir mcwgVec3) (mcwgVec3, mcwgVec3, mcwgVec3) {
	w := dir.normalize()
	ref := mcwgVec3{0, 1, 0}
	if math.Abs(w.dot(ref)) > 0.95 {
		ref = mcwgVec3{1, 0, 0}
	}
	u := ref.cross(w).normalize()
	v := w.cross(u).normalize()
	return u, v, w
}

type mcwgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcwgSubmesh) addVertex(p, n mcwgVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := n.normalize()
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcwgSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcwgSubmesh) addQuad(p0, p1, p2, p3, n mcwgVec3, u0, v0, u1, v1 float64) {
	i0 := s.addVertex(p0, n, u0, v0)
	i1 := s.addVertex(p1, n, u1, v0)
	i2 := s.addVertex(p2, n, u1, v1)
	i3 := s.addVertex(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

// addBox appends an axis-aligned or Euler-rotated box centered at center with extents size.
func (s *mcwgSubmesh) addBox(center, size mcwgVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xf := func(x, y, z float64) mcwgVec3 {
		return center.add(mcwgRotateXYZ(mcwgVec3{x, y, z}, rx, ry, rz))
	}
	xn := func(x, y, z float64) mcwgVec3 {
		return mcwgRotateXYZ(mcwgVec3{x, y, z}, rx, ry, rz).normalize()
	}

	// +X
	s.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), xn(1, 0, 0), 0, 0, size.z, size.y)
	// -X
	s.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), xn(-1, 0, 0), 0, 0, size.z, size.y)
	// +Y
	s.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), xn(0, 1, 0), 0, 0, size.x, size.z)
	// -Y
	s.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), xn(0, -1, 0), 0, 0, size.x, size.z)
	// +Z
	s.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), xn(0, 0, 1), 0, 0, size.x, size.y)
	// -Z
	s.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), xn(0, 0, -1), 0, 0, size.x, size.y)
}

// addCylinder appends a tapered or straight cylinder from p0 to p1.
func (s *mcwgSubmesh) addCylinder(p0, p1 mcwgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-6 || segs < 3 {
		return
	}
	u, v, w := mcwgBasis(axis)
	dr := r0 - r1
	slope := dr / length

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.mul(ca).add(v.mul(sa))
		norm := radDir.add(w.mul(slope)).normalize()
		q0 := p0.add(radDir.mul(r0))
		q1 := p1.add(radDir.mul(r1))
		s.addVertex(q0, norm, t, 0)
		s.addVertex(q1, norm, t, length)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTri(i0, i2, i3)
		s.addTri(i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := w.mul(-1)
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p0.add(u.mul(ca * r0)).add(v.mul(sa * r0))
			s.addVertex(pt, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p1.add(u.mul(ca * r1)).add(v.mul(sa * r1))
			s.addVertex(pt, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addTorus appends a closed torus centered at center around axis.
func (s *mcwgSubmesh) addTorus(center, axis mcwgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	u, v, w := mcwgBasis(axis)
	baseIdx := uint32(len(s.positions))
	stride := minorSegs + 1

	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := u.mul(ct).add(v.mul(st))
		ringCenter := center.add(radDir.mul(majorR))
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			norm := radDir.mul(cp).add(w.mul(sp)).normalize()
			pt := ringCenter.add(norm.mul(minorR))
			s.addVertex(pt, norm, tu*4, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}
}

// addArchBow appends a tubular semicircular/elliptical arch hoop in the XY plane at z.
func (s *mcwgSubmesh) addArchBow(z, halfW, baseY, archH, radius float64, archSegs, tubeSegs int) {
	if archSegs < 6 || tubeSegs < 4 || halfW <= 1e-6 || archH <= 1e-6 {
		return
	}
	pts := make([]mcwgVec3, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		pts[i] = mcwgVec3{
			x: halfW * math.Cos(ang),
			y: baseY + archH*math.Sin(ang),
			z: z,
		}
	}
	for i := 0; i < archSegs; i++ {
		s.addCylinder(pts[i], pts[i+1], radius, radius, tubeSegs, i == 0, i == archSegs-1)
	}
}

// addBarrel appends a coopered wooden barrel with iron hoops between p0 and p1.
func mcwgAddBarrel(wood, iron *mcwgSubmesh, p0, p1 mcwgVec3, radius float64, segs int) {
	axis := p1.sub(p0)
	length := axis.length()
	if length < 1e-6 || radius < 1e-6 {
		return
	}
	u, v, w := mcwgBasis(axis)
	rings := 6
	baseIdx := uint32(len(wood.positions))
	stride := segs + 1

	for ri := 0; ri <= rings; ri++ {
		tz := float64(ri) / float64(rings)
		// Parabolic stave bulge at the bilge.
		bulge := 1.0 + 0.14*(1.0-4.0*(tz-0.5)*(tz-0.5))
		r := radius * bulge
		drdz := radius * 0.14 * (-8.0 * (tz - 0.5)) / length
		center := p0.add(w.mul(tz * length))
		for si := 0; si <= segs; si++ {
			tu := float64(si) / float64(segs)
			ang := tu * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := u.mul(ca).add(v.mul(sa))
			norm := radDir.sub(w.mul(drdz)).normalize()
			pt := center.add(radDir.mul(r))
			wood.addVertex(pt, norm, tu, tz*length)
		}
	}
	for ri := 0; ri < rings; ri++ {
		for si := 0; si < segs; si++ {
			a := baseIdx + uint32(ri*stride+si)
			b := baseIdx + uint32(ri*stride+si+1)
			c := baseIdx + uint32((ri+1)*stride+si+1)
			d := baseIdx + uint32((ri+1)*stride+si)
			wood.addTri(a, b, c)
			wood.addTri(a, c, d)
		}
	}

	// End caps recessed slightly.
	rEnd := radius * 0.99
	for _, end := range []struct {
		pos mcwgVec3
		n   mcwgVec3
		rev bool
	}{
		{p0, w.mul(-1), true},
		{p1, w, false},
	} {
		cIdx := wood.addVertex(end.pos, end.n, 0.5, 0.5)
		ringStart := uint32(len(wood.positions))
		for si := 0; si <= segs; si++ {
			ang := float64(si) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := end.pos.add(u.mul(ca * rEnd)).add(v.mul(sa * rEnd))
			wood.addVertex(pt, end.n, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for si := 0; si < segs; si++ {
			if end.rev {
				wood.addTri(cIdx, ringStart+uint32(si+1), ringStart+uint32(si))
			} else {
				wood.addTri(cIdx, ringStart+uint32(si), ringStart+uint32(si+1))
			}
		}
	}

	// Four forged iron hoops.
	for _, hz := range []float64{0.10, 0.34, 0.66, 0.90} {
		bulge := 1.0 + 0.14*(1.0-4.0*(hz-0.5)*(hz-0.5))
		r := radius*bulge + 0.008
		hc := p0.add(w.mul(hz * length))
		iron.addTorus(hc, w, r, 0.011, segs, 6)
	}
}

// addCanopyShell appends a volumetric double-sided arched canopy (outer + inner + edges)
// along Z from z0 to z1 with optional scallop sag between hoops.
func (s *mcwgSubmesh) addCanopyShell(z0, z1, halfW, baseY, archH, thickness float64, zSegs, arcSegs, hoops int, sagAmp, flareEnd float64) {
	if zSegs < 2 || arcSegs < 6 {
		return
	}
	eval := func(iz, ia int) (outer, inner, outN mcwgVec3, u, v float64) {
		tz := float64(iz) / float64(zSegs)
		z := z0 + (z1-z0)*tz
		ta := float64(ia) / float64(arcSegs)
		ang := math.Pi * ta // 0 (+X) -> pi (-X)

		// Subtle scallop dip between hoops, zero at hoop stations.
		var sag float64
		if sagAmp > 0 && hoops > 1 {
			phase := tz * float64(hoops-1)
			frac := phase - math.Floor(phase)
			sag = sagAmp * math.Sin(math.Pi*frac) * math.Sin(ang)
		}
		// Optional slight bell flare at the very front & rear ends (classic prairie schooner silhouette).
		flare := 0.0
		if flareEnd != 0 {
			edge := math.Abs(2*tz - 1) // 0 in middle, 1 at ends
			flare = flareEnd * edge * edge
		}

		rx := halfW + flare*0.45
		ry := archH + flare - sag
		px := rx * math.Cos(ang)
		py := baseY + ry*math.Sin(ang)

		// Analytical outward normal of ellipse (rx cos a, ry sin a).
		nx := ry * math.Cos(ang)
		ny := rx * math.Sin(ang)
		outN = mcwgVec3{nx, ny, 0}.normalize()
		outer = mcwgVec3{px, py, z}
		inner = outer.sub(outN.mul(thickness))
		return outer, inner, outN, tz * (z1 - z0), ta * math.Pi * halfW
	}

	stride := arcSegs + 1
	// Outer surface.
	outerBase := uint32(len(s.positions))
	for iz := 0; iz <= zSegs; iz++ {
		for ia := 0; ia <= arcSegs; ia++ {
			o, _, n, u, v := eval(iz, ia)
			s.addVertex(o, n, u, v)
		}
	}
	for iz := 0; iz < zSegs; iz++ {
		for ia := 0; ia < arcSegs; ia++ {
			a := outerBase + uint32(iz*stride+ia)
			b := outerBase + uint32((iz+1)*stride+ia)
			c := outerBase + uint32((iz+1)*stride+ia+1)
			d := outerBase + uint32(iz*stride+ia+1)
			s.addTri(a, c, b)
			s.addTri(a, d, c)
		}
	}

	// Inner surface (reversed winding & inverted normal).
	innerBase := uint32(len(s.positions))
	for iz := 0; iz <= zSegs; iz++ {
		for ia := 0; ia <= arcSegs; ia++ {
			_, inPt, n, u, v := eval(iz, ia)
			s.addVertex(inPt, n.mul(-1), u, v)
		}
	}
	for iz := 0; iz < zSegs; iz++ {
		for ia := 0; ia < arcSegs; ia++ {
			a := innerBase + uint32(iz*stride+ia)
			b := innerBase + uint32((iz+1)*stride+ia)
			c := innerBase + uint32((iz+1)*stride+ia+1)
			d := innerBase + uint32(iz*stride+ia+1)
			s.addTri(a, b, c)
			s.addTri(a, c, d)
		}
	}

	// Front (+Z, iz=zSegs) and rear (-Z, iz=0) rim caps.
	for _, end := range []struct {
		iz int
		nz float64
	}{
		{0, -1},
		{zSegs, 1},
	} {
		n := mcwgVec3{0, 0, end.nz}
		for ia := 0; ia < arcSegs; ia++ {
			o0, i0, _, _, v0 := eval(end.iz, ia)
			o1, i1, _, _, v1 := eval(end.iz, ia+1)
			if end.nz > 0 {
				s.addQuad(o0, o1, i1, i0, n, 0, v0, thickness, v1)
			} else {
				s.addQuad(o1, o0, i0, i1, n, 0, v0, thickness, v1)
			}
		}
	}

	// Bottom hem caps at ia=0 (+X) and ia=arcSegs (-X).
	for _, side := range []int{0, arcSegs} {
		n := mcwgVec3{0, -1, 0}
		for iz := 0; iz < zSegs; iz++ {
			o0, i0, _, u0, _ := eval(iz, side)
			o1, i1, _, u1, _ := eval(iz+1, side)
			if side == 0 {
				s.addQuad(o1, o0, i0, i1, n, u0, 0, u1, thickness)
			} else {
				s.addQuad(o0, o1, i1, i0, n, u0, 0, u1, thickness)
			}
		}
	}
}

type mcwgBuilder struct {
	wood   *mcwgSubmesh
	canvas *mcwgSubmesh
	iron   *mcwgSubmesh
	brass  *mcwgSubmesh
	trim   *mcwgSubmesh
	glow   *mcwgSubmesh
	rng    *mcwgRNG
}

func mcwgNewBuilder(seed int64) *mcwgBuilder {
	return &mcwgBuilder{
		wood:   &mcwgSubmesh{},
		canvas: &mcwgSubmesh{},
		iron:   &mcwgSubmesh{},
		brass:  &mcwgSubmesh{},
		trim:   &mcwgSubmesh{},
		glow:   &mcwgSubmesh{},
		rng:    mcwgNewRNG(seed),
	}
}

// addSpokedWheel builds an authentic wooden carriage/wagon wheel centered at center
// rotating around the X axis.
func (b *mcwgBuilder) addSpokedWheel(center mcwgVec3, radius, rimThick float64, spokes int, paintedTrim bool) {
	axis := mcwgVec3{1, 0, 0}
	ironThick := math.Max(0.012, rimThick*0.26)
	woodR := radius - ironThick*1.65
	felloeMinor := rimThick * 0.55

	// Forged iron outer tire band.
	b.iron.addTorus(center, axis, radius-ironThick, ironThick, 28, 8)
	// Wooden felloe ring (painted trim on caravan, oak wood otherwise).
	felloeSub := b.wood
	if paintedTrim {
		felloeSub = b.trim
	}
	felloeSub.addTorus(center, axis, woodR, felloeMinor, 28, 8)

	// Turned wooden hub + forged iron hub bands + axle linchpin cap.
	hubHalf := rimThick * 1.45
	hubR := math.Max(0.065, radius*0.17)
	pIn := center.add(mcwgVec3{-hubHalf, 0, 0})
	pOut := center.add(mcwgVec3{hubHalf, 0, 0})
	b.wood.addCylinder(pIn, pOut, hubR*0.86, hubR*0.86, 14, true, true)
	// Central hub bulge.
	b.wood.addCylinder(center.add(mcwgVec3{-hubHalf * 0.45, 0, 0}), center.add(mcwgVec3{hubHalf * 0.45, 0, 0}), hubR, hubR, 14, true, true)
	// Forged iron hub bands.
	b.iron.addTorus(center.add(mcwgVec3{-hubHalf * 0.72, 0, 0}), axis, hubR*0.90, 0.012, 16, 6)
	b.iron.addTorus(center.add(mcwgVec3{hubHalf * 0.72, 0, 0}), axis, hubR*0.90, 0.012, 16, 6)
	// Outer axle cap (on whichever side faces outward from x=0).
	outSign := 1.0
	if center.x < 0 {
		outSign = -1.0
	}
	capStart := center.add(mcwgVec3{outSign * hubHalf, 0, 0})
	capEnd := center.add(mcwgVec3{outSign * (hubHalf + 0.045), 0, 0})
	b.iron.addCylinder(capStart, capEnd, hubR*0.44, hubR*0.30, 10, false, true)

	// Radial tapered spokes.
	spokeSub := b.wood
	if paintedTrim {
		spokeSub = b.trim
	}
	spokeR0 := math.Max(0.014, radius*0.036)
	spokeR1 := spokeR0 * 0.78
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2 * math.Pi
		dir := mcwgVec3{0, math.Cos(ang), math.Sin(ang)}
		sp0 := center.add(dir.mul(hubR * 0.75))
		sp1 := center.add(dir.mul(woodR - felloeMinor*0.5))
		spokeSub.addCylinder(sp0, sp1, spokeR0, spokeR1, 6, false, false)
	}
}

// addLantern builds a hanging brass oil lantern with warm glowing glass at anchorPos (top hook).
func (b *mcwgBuilder) addLantern(anchor mcwgVec3, scale float64) {
	// Top bail ring.
	b.iron.addTorus(anchor.add(mcwgVec3{0, -0.025 * scale, 0}), mcwgVec3{0, 0, 1}, 0.026*scale, 0.006*scale, 12, 6)
	// Brass chimney cap.
	capTop := anchor.add(mcwgVec3{0, -0.05 * scale, 0})
	capBot := anchor.add(mcwgVec3{0, -0.11 * scale, 0})
	b.brass.addCylinder(capTop, capBot, 0.03*scale, 0.085*scale, 10, true, true)
	// Glowing glass globe.
	glassTop := capBot
	glassBot := anchor.add(mcwgVec3{0, -0.25 * scale, 0})
	b.glow.addCylinder(glassTop, glassBot, 0.068*scale, 0.062*scale, 10, false, false)
	// Vertical brass guard struts around glass.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		dx, dz := math.Cos(ang)*0.075*scale, math.Sin(ang)*0.075*scale
		b.brass.addCylinder(
			glassTop.add(mcwgVec3{dx, 0, dz}),
			glassBot.add(mcwgVec3{dx, 0, dz}),
			0.006*scale, 0.006*scale, 5, false, false,
		)
	}
	// Brass oil reservoir base.
	baseBot := anchor.add(mcwgVec3{0, -0.31 * scale, 0})
	b.brass.addCylinder(glassBot, baseBot, 0.082*scale, 0.068*scale, 10, true, true)
}

// addUndercarriage builds axles, wheels, reach pole, springs, and twin front hitch shafts.
func (b *mcwgBuilder) addUndercarriage(opts mcwgOptions, frontWheelR, rearWheelR, wheelTrackHalf, frontZ, rearZ, bedY float64, paintedWheels bool) {
	rimThick := math.Max(0.045, rearWheelR*0.095)

	// Four spoked wheels.
	b.addSpokedWheel(mcwgVec3{-wheelTrackHalf, frontWheelR, frontZ}, frontWheelR, rimThick*0.92, opts.Spokes, paintedWheels)
	b.addSpokedWheel(mcwgVec3{wheelTrackHalf, frontWheelR, frontZ}, frontWheelR, rimThick*0.92, opts.Spokes, paintedWheels)
	b.addSpokedWheel(mcwgVec3{-wheelTrackHalf, rearWheelR, rearZ}, rearWheelR, rimThick, opts.Spokes, paintedWheels)
	b.addSpokedWheel(mcwgVec3{wheelTrackHalf, rearWheelR, rearZ}, rearWheelR, rimThick, opts.Spokes, paintedWheels)

	// Heavy wooden axles + forged iron axle brackets.
	axleSpan := wheelTrackHalf * 2.04
	b.wood.addBox(mcwgVec3{0, frontWheelR, frontZ}, mcwgVec3{axleSpan, 0.11, 0.11}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{0, rearWheelR, rearZ}, mcwgVec3{axleSpan, 0.12, 0.12}, 0, 0, 0)
	b.iron.addBox(mcwgVec3{0, frontWheelR - 0.055, frontZ}, mcwgVec3{axleSpan * 0.92, 0.025, 0.055}, 0, 0, 0)
	b.iron.addBox(mcwgVec3{0, rearWheelR - 0.06, rearZ}, mcwgVec3{axleSpan * 0.92, 0.028, 0.06}, 0, 0, 0)

	// Bolster & suspension blocks connecting axles to bed underside.
	bodyHalfW := opts.Width * 0.44
	for _, side := range []float64{-1, 1} {
		bx := side * bodyHalfW
		// Front bolster & leaf spring stack.
		frontGap := math.Max(0.10, bedY-frontWheelR)
		b.wood.addBox(mcwgVec3{bx, frontWheelR + frontGap*0.5, frontZ}, mcwgVec3{0.10, frontGap, 0.14}, 0, 0, 0)
		b.iron.addBox(mcwgVec3{bx, frontWheelR + frontGap*0.42, frontZ}, mcwgVec3{0.06, 0.045, 0.48}, 0, 0, 0)
		// Rear bolster & leaf spring stack.
		rearGap := math.Max(0.10, bedY-rearWheelR)
		b.wood.addBox(mcwgVec3{bx, rearWheelR + rearGap*0.5, rearZ}, mcwgVec3{0.10, rearGap, 0.14}, 0, 0, 0)
		b.iron.addBox(mcwgVec3{bx, rearWheelR + rearGap*0.42, rearZ}, mcwgVec3{0.06, 0.045, 0.54}, 0, 0, 0)
	}

	// Central longitudinal reach pole connecting front & rear axles.
	b.wood.addCylinder(
		mcwgVec3{0, frontWheelR + 0.02, frontZ},
		mcwgVec3{0, rearWheelR + 0.02, rearZ},
		0.045, 0.045, 8, true, true,
	)
	// Front fifth-wheel turntable iron ring.
	b.iron.addTorus(mcwgVec3{0, bedY - 0.06, frontZ}, mcwgVec3{0, 1, 0}, math.Min(0.32, opts.Width*0.22), 0.022, 18, 6)

	// Twin front hitch shafts extending forward along +Z with doubletree evener bar.
	shaftLen := math.Max(1.15, opts.Depth*0.36)
	shaftSpread := math.Min(0.42, opts.Width*0.24)
	shaftStartZ := frontZ + 0.05
	shaftEndZ := opts.Depth*0.5 + shaftLen
	shaftStartY := frontWheelR + 0.04
	shaftEndY := frontWheelR + 0.18
	for _, side := range []float64{-1, 1} {
		p0 := mcwgVec3{side * shaftSpread, shaftStartY, shaftStartZ}
		p1 := mcwgVec3{side * (shaftSpread * 0.86), shaftEndY, shaftEndZ}
		b.wood.addCylinder(p0, p1, 0.036, 0.026, 8, true, true)
		// Iron hitch ring at shaft tip.
		b.iron.addTorus(p1.add(mcwgVec3{0, 0, 0.025}), mcwgVec3{1, 0, 0}, 0.032, 0.008, 12, 6)
	}
	// Evener / doubletree crossbar.
	barZ := opts.Depth*0.5 + shaftLen*0.32
	barY := shaftStartY + (shaftEndY-shaftStartY)*((barZ-shaftStartZ)/(shaftEndZ-shaftStartZ))
	b.wood.addBox(mcwgVec3{0, barY + 0.02, barZ}, mcwgVec3{shaftSpread * 2.55, 0.055, 0.07}, 0, 0, 0)
	b.iron.addBox(mcwgVec3{0, barY + 0.052, barZ}, mcwgVec3{0.08, 0.025, 0.09}, 0, 0, 0)
}

// buildWestern builds the classic American Old West pioneer covered chuck wagon.
func (b *mcwgBuilder) buildWestern(opts mcwgOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	rearWheelR := math.Min(h*0.25, math.Max(0.42, d*0.165))
	frontWheelR := rearWheelR * 0.82
	bedY := rearWheelR*1.48 + 0.06
	sideH := math.Max(0.46, (h-bedY)*0.34)
	hoopBaseY := bedY + sideH
	archH := math.Max(0.55, h-hoopBaseY)

	frontZ := d * 0.34
	rearZ := -d * 0.34
	wheelTrackHalf := w*0.5 + 0.14

	b.addUndercarriage(opts, frontWheelR, rearWheelR, wheelTrackHalf, frontZ, rearZ, bedY, false)

	// Planked wagon bed floor (individual planks for authentic silhouette & UVs).
	plankCount := 7
	plankW := (w - 0.08) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -w*0.5 + 0.04 + plankW*(float64(i)+0.5)
		b.wood.addBox(mcwgVec3{px, bedY, 0}, mcwgVec3{plankW - 0.008, 0.055, d}, 0, 0, 0)
	}
	// Longitudinal bed sill beams.
	for _, side := range []float64{-1, 1} {
		b.wood.addBox(mcwgVec3{side * (w*0.5 - 0.06), bedY - 0.055, 0}, mcwgVec3{0.08, 0.08, d * 1.02}, 0, 0, 0)
	}

	// Slatted sideboards with vertical stake posts and forged iron corner straps.
	boardThick := 0.045
	slats := 3
	slatH := sideH / float64(slats)
	for _, side := range []float64{-1, 1} {
		sx := side * (w*0.5 - boardThick*0.5)
		for si := 0; si < slats; si++ {
			sy := bedY + 0.03 + slatH*(float64(si)+0.5)
			b.wood.addBox(mcwgVec3{sx, sy, 0}, mcwgVec3{boardThick, slatH - 0.01, d}, 0, 0, 0)
		}
		// Top rub rail.
		b.trim.addBox(mcwgVec3{side * (w*0.5 + 0.01), hoopBaseY, 0}, mcwgVec3{0.06, 0.048, d + 0.04}, 0, 0, 0)

		// Vertical sideboard stakes + iron lashing cleats.
		for hi := 0; hi < opts.Hoops; hi++ {
			tz := float64(hi) / float64(opts.Hoops-1)
			sz := -d*0.44 + tz*(d*0.88)
			b.wood.addBox(mcwgVec3{side * (w*0.5 + 0.025), bedY + sideH*0.5, sz}, mcwgVec3{0.04, sideH + 0.06, 0.055}, 0, 0, 0)
			b.iron.addBox(mcwgVec3{side * (w*0.5 + 0.048), bedY + sideH*0.22, sz}, mcwgVec3{0.018, 0.06, 0.065}, 0, 0, 0)
		}
		// Corner iron straps.
		for _, ez := range []float64{-d * 0.5, d * 0.5} {
			b.iron.addBox(mcwgVec3{side * (w*0.5 + 0.006), bedY + sideH*0.5, ez}, mcwgVec3{0.03, sideH, 0.045}, 0, 0, 0)
		}
	}

	// Front footboard & angled wooden dashboard.
	b.wood.addBox(mcwgVec3{0, bedY + 0.06, d*0.5 + 0.16}, mcwgVec3{w * 0.88, 0.045, 0.32}, 0.18, 0, 0)
	b.wood.addBox(mcwgVec3{0, bedY + sideH*0.48, d * 0.49}, mcwgVec3{w - 0.06, sideH * 0.92, 0.045}, 0, 0, 0)

	// Driver's bench seat at front (+Z) with backrest, armrests, and iron seat springs.
	seatZ := d*0.5 - 0.34
	seatY := hoopBaseY + 0.08
	seatW := w * 0.94
	b.wood.addBox(mcwgVec3{0, seatY, seatZ}, mcwgVec3{seatW, 0.055, 0.38}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{0, seatY + 0.22, seatZ - 0.17}, mcwgVec3{seatW, 0.36, 0.04}, -0.14, 0, 0)
	for _, side := range []float64{-1, 1} {
		// Iron C-spring under bench.
		b.iron.addBox(mcwgVec3{side * (seatW * 0.42), seatY - 0.06, seatZ}, mcwgVec3{0.045, 0.12, 0.26}, 0, 0, 0)
		// Armrest rail.
		b.iron.addCylinder(
			mcwgVec3{side * (seatW * 0.48), seatY + 0.18, seatZ - 0.16},
			mcwgVec3{side * (seatW * 0.48), seatY + 0.18, seatZ + 0.14},
			0.014, 0.014, 6, true, true,
		)
	}

	// Ribbed canvas hoop-top tilt (wooden bows + scalloped sun-bleached canvas shell).
	canopyStartZ := -d * 0.48
	canopyEndZ := d * 0.36
	halfCanopyW := w*0.5 + 0.02
	for hi := 0; hi < opts.Hoops; hi++ {
		tz := float64(hi) / float64(opts.Hoops-1)
		hz := canopyStartZ + tz*(canopyEndZ-canopyStartZ)
		b.wood.addArchBow(hz, halfCanopyW-0.02, hoopBaseY, archH-0.03, 0.022, 16, 6)
	}
	// Longitudinal wood purlins inside the tilt.
	for _, ang := range []float64{math.Pi * 0.25, math.Pi * 0.5, math.Pi * 0.75} {
		px := (halfCanopyW - 0.03) * math.Cos(ang)
		py := hoopBaseY + (archH-0.04)*math.Sin(ang)
		b.wood.addBox(mcwgVec3{px, py, (canopyStartZ + canopyEndZ) * 0.5}, mcwgVec3{0.03, 0.03, canopyEndZ - canopyStartZ}, 0, 0, 0)
	}
	b.canvas.addCanopyShell(canopyStartZ, canopyEndZ, halfCanopyW, hoopBaseY, archH, 0.026, opts.Hoops*4, 18, opts.Hoops, 0.045, 0.08)

	// Side water barrel mounted on the right (+X) sideboard with cradle brackets and brass spigot.
	barrelR := math.Min(0.20, sideH*0.36)
	barrelLen := math.Min(0.68, d*0.20)
	barrelX := w*0.5 + barrelR + 0.05
	barrelY := bedY + sideH*0.55
	barrelZ := d * 0.02
	mcwgAddBarrel(b.wood, b.iron,
		mcwgVec3{barrelX, barrelY, barrelZ - barrelLen*0.5},
		mcwgVec3{barrelX, barrelY, barrelZ + barrelLen*0.5},
		barrelR, 14,
	)
	// Wooden barrel cradle straps.
	for _, bz := range []float64{barrelZ - barrelLen*0.32, barrelZ + barrelLen*0.32} {
		b.iron.addBox(mcwgVec3{w*0.5 + barrelR*0.55, barrelY - barrelR*0.65, bz}, mcwgVec3{barrelR * 1.4, 0.035, 0.045}, 0, 0, 0.28)
	}
	// Brass water spigot at rear face of barrel.
	b.brass.addCylinder(
		mcwgVec3{barrelX, barrelY - barrelR*0.35, barrelZ - barrelLen*0.5},
		mcwgVec3{barrelX, barrelY - barrelR*0.35, barrelZ - barrelLen*0.5 - 0.09},
		0.016, 0.012, 8, true, true,
	)
	b.brass.addCylinder(
		mcwgVec3{barrelX, barrelY - barrelR*0.35, barrelZ - barrelLen*0.5 - 0.08},
		mcwgVec3{barrelX, barrelY - barrelR*0.35 - 0.05, barrelZ - barrelLen*0.5 - 0.08},
		0.012, 0.010, 8, true, true,
	)

	// Fold-down rear chuck-box pantry cupboard (-Z) with shelves, canisters, and fold-out worktable.
	cbW := w * 0.84
	cbH := math.Min(archH*0.72+sideH*0.65, 1.05)
	cbDepth := 0.44
	cbZ := -d*0.5 + cbDepth*0.5
	cbBaseY := bedY + 0.04
	// Back wall, side walls, top panel of pantry cupboard.
	b.wood.addBox(mcwgVec3{0, cbBaseY + cbH*0.5, cbZ + cbDepth*0.5}, mcwgVec3{cbW, cbH, 0.04}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{-cbW * 0.5, cbBaseY + cbH*0.5, cbZ}, mcwgVec3{0.04, cbH, cbDepth}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{cbW * 0.5, cbBaseY + cbH*0.5, cbZ}, mcwgVec3{0.04, cbH, cbDepth}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{0, cbBaseY + cbH, cbZ}, mcwgVec3{cbW + 0.04, 0.04, cbDepth}, 0, 0, 0)
	// Interior pantry shelves + tin canisters & spice jars.
	for _, frac := range []float64{0.34, 0.66} {
		sy := cbBaseY + cbH*frac
		b.wood.addBox(mcwgVec3{0, sy, cbZ}, mcwgVec3{cbW - 0.04, 0.03, cbDepth - 0.04}, 0, 0, 0)
		for ci := 0; ci < 3; ci++ {
			cx := -cbW*0.32 + float64(ci)*(cbW*0.32) + b.rng.rangeFloat(-0.03, 0.03)
			jr := b.rng.rangeFloat(0.042, 0.058)
			jh := b.rng.rangeFloat(0.11, 0.17)
			jarSub := b.trim
			if (ci+int(frac*10))%2 == 0 {
				jarSub = b.brass
			}
			jarSub.addCylinder(
				mcwgVec3{cx, sy + 0.015, cbZ - 0.02},
				mcwgVec3{cx, sy + 0.015 + jh, cbZ - 0.02},
				jr, jr*0.95, 10, true, true,
			)
		}
	}
	// Fold-down worktable door projecting behind the wagon (-Z) with support leg & iron chains.
	tableLen := cbH * 0.78
	tableZ := -d*0.5 - tableLen*0.5
	b.wood.addBox(mcwgVec3{0, cbBaseY + 0.02, tableZ}, mcwgVec3{cbW, 0.04, tableLen}, 0, 0, 0)
	// Hinged wooden support leg under worktable.
	b.wood.addCylinder(
		mcwgVec3{0, cbBaseY, tableZ - tableLen*0.36},
		mcwgVec3{0, 0.02, tableZ - tableLen*0.36},
		0.026, 0.022, 8, true, true,
	)
	// Twin iron support chains from cupboard upper corners to worktable edges.
	for _, side := range []float64{-1, 1} {
		b.iron.addCylinder(
			mcwgVec3{side * (cbW * 0.48), cbBaseY + cbH*0.86, -d * 0.5},
			mcwgVec3{side * (cbW * 0.48), cbBaseY + 0.04, tableZ - tableLen*0.34},
			0.009, 0.009, 6, false, false,
		)
	}

	// Hanging cast-iron skillet & Dutch oven pot on the left (-X) sideboard.
	skilletX := -w*0.5 - 0.055
	skilletY := bedY + sideH*0.56
	skilletZ := -d * 0.05
	// Pan body (flat iron cylinder + rim torus + handle).
	b.iron.addCylinder(
		mcwgVec3{skilletX, skilletY, skilletZ},
		mcwgVec3{skilletX - 0.045, skilletY, skilletZ},
		0.15, 0.14, 16, true, true,
	)
	b.iron.addTorus(mcwgVec3{skilletX - 0.045, skilletY, skilletZ}, mcwgVec3{1, 0, 0}, 0.142, 0.012, 16, 6)
	b.iron.addCylinder(
		mcwgVec3{skilletX - 0.015, skilletY + 0.13, skilletZ},
		mcwgVec3{skilletX - 0.015, skilletY + 0.34, skilletZ},
		0.016, 0.014, 6, true, true,
	)
	// Second hanging iron kettle / Dutch oven nearby.
	potZ := skilletZ + 0.38
	b.iron.addCylinder(
		mcwgVec3{skilletX - 0.06, skilletY - 0.08, potZ},
		mcwgVec3{skilletX - 0.06, skilletY + 0.10, potZ},
		0.11, 0.125, 14, true, true,
	)
	b.iron.addTorus(mcwgVec3{skilletX - 0.06, skilletY + 0.14, potZ}, mcwgVec3{1, 0, 0}, 0.09, 0.009, 12, 6)

	// Hanging brass trail lantern on front-right bow corner.
	lanternAnchor := mcwgVec3{w*0.5 + 0.10, hoopBaseY + archH*0.42, canopyEndZ + 0.04}
	b.iron.addCylinder(
		mcwgVec3{w * 0.5, hoopBaseY + archH*0.42, canopyEndZ},
		lanternAnchor,
		0.010, 0.010, 6, true, true,
	)
	b.addLantern(lanternAnchor, 1.0)
}

// buildMerchant builds the medieval RPG traveling trader's covered cargo wagon.
func (b *mcwgBuilder) buildMerchant(opts mcwgOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	rearWheelR := math.Min(h*0.24, math.Max(0.42, d*0.16))
	frontWheelR := rearWheelR * 0.86
	bedY := rearWheelR*1.46 + 0.06
	sideH := math.Max(0.54, (h-bedY)*0.38)
	hoopBaseY := bedY + sideH
	archH := math.Max(0.52, h-hoopBaseY)

	frontZ := d * 0.33
	rearZ := -d * 0.33
	wheelTrackHalf := w*0.5 + 0.15

	b.addUndercarriage(opts, frontWheelR, rearWheelR, wheelTrackHalf, frontZ, rearZ, bedY, false)

	// Heavy medieval timber bed floor.
	b.wood.addBox(mcwgVec3{0, bedY, 0}, mcwgVec3{w, 0.075, d}, 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		b.wood.addBox(mcwgVec3{side * (w*0.5 - 0.06), bedY - 0.06, 0}, mcwgVec3{0.09, 0.09, d * 1.04}, 0, 0, 0)
	}

	// Cross-braced high wooden sideboards with heavy iron corner angle brackets.
	for _, side := range []float64{-1, 1} {
		sx := side * (w*0.5 - 0.03)
		b.wood.addBox(mcwgVec3{sx, bedY + sideH*0.5, 0}, mcwgVec3{0.055, sideH, d}, 0, 0, 0)
		// Top & bottom trim rails.
		b.trim.addBox(mcwgVec3{side * (w*0.5 + 0.015), hoopBaseY, 0}, mcwgVec3{0.065, 0.06, d + 0.05}, 0, 0, 0)
		// Diagonal medieval timber X-braces along each bay.
		bays := 3
		bayLen := (d - 0.24) / float64(bays)
		for bi := 0; bi < bays; bi++ {
			z0 := -d*0.5 + 0.12 + float64(bi)*bayLen
			z1 := z0 + bayLen
			zm := (z0 + z1) * 0.5
			diagLen := math.Hypot(bayLen*0.86, sideH*0.82)
			ang := math.Atan2(sideH*0.82, bayLen*0.86)
			b.wood.addBox(mcwgVec3{side * (w*0.5 + 0.018), bedY + sideH*0.5, zm}, mcwgVec3{0.032, 0.055, diagLen}, ang, 0, 0)
			b.wood.addBox(mcwgVec3{side * (w*0.5 + 0.018), bedY + sideH*0.5, zm}, mcwgVec3{0.032, 0.055, diagLen}, -ang, 0, 0)
			// Vertical bay divider post.
			b.wood.addBox(mcwgVec3{side * (w*0.5 + 0.025), bedY + sideH*0.5, z0}, mcwgVec3{0.055, sideH + 0.04, 0.065}, 0, 0, 0)
		}
		// Forged iron corner brackets.
		for _, ez := range []float64{-d * 0.5, d * 0.5} {
			b.iron.addBox(mcwgVec3{side * (w*0.5 + 0.012), bedY + sideH*0.5, ez}, mcwgVec3{0.04, sideH + 0.02, 0.06}, 0, 0, 0)
		}
	}

	// Front wooden bulkhead & driver's perch.
	b.wood.addBox(mcwgVec3{0, bedY + sideH*0.5, d * 0.48}, mcwgVec3{w - 0.06, sideH, 0.055}, 0, 0, 0)
	seatZ := d*0.5 - 0.28
	seatY := hoopBaseY + 0.08
	b.wood.addBox(mcwgVec3{0, seatY, seatZ}, mcwgVec3{w * 0.92, 0.06, 0.36}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{0, seatY + 0.20, seatZ - 0.16}, mcwgVec3{w * 0.92, 0.32, 0.045}, -0.10, 0, 0)

	// Half-open rear tailgate lowered slightly with iron chains so cargo is showcased.
	tailH := sideH * 0.65
	b.wood.addBox(mcwgVec3{0, bedY + 0.04, -d*0.5 - tailH*0.42}, mcwgVec3{w - 0.08, 0.045, tailH}, 0.22, 0, 0)
	for _, side := range []float64{-1, 1} {
		b.iron.addCylinder(
			mcwgVec3{side * (w*0.5 - 0.04), hoopBaseY - 0.06, -d * 0.5},
			mcwgVec3{side * (w*0.5 - 0.06), bedY + 0.06, -d*0.5 - tailH*0.72},
			0.010, 0.010, 6, false, false,
		)
	}

	// Arched canvas cargo cover covering the middle/front 70% so rear cargo is visible.
	canopyStartZ := -d * 0.24
	canopyEndZ := d * 0.36
	halfCanopyW := w*0.5 + 0.03
	for hi := 0; hi < opts.Hoops; hi++ {
		tz := float64(hi) / float64(opts.Hoops-1)
		hz := canopyStartZ + tz*(canopyEndZ-canopyStartZ)
		b.wood.addArchBow(hz, halfCanopyW-0.02, hoopBaseY, archH-0.03, 0.024, 16, 6)
	}
	b.canvas.addCanopyShell(canopyStartZ, canopyEndZ, halfCanopyW, hoopBaseY, archH, 0.028, opts.Hoops*3, 18, opts.Hoops, 0.038, 0.04)

	// Packed merchant cargo: wooden crates, coopered barrels, and rolled rugs.
	cargoFloorY := bedY + 0.04
	// 1. Stacked shipping crates with iron corner straps.
	crateSpecs := []struct {
		x, z, sx, sy, sz, rotY float64
	}{
		{-w * 0.22, -d * 0.34, 0.52, 0.48, 0.50, b.rng.rangeFloat(-0.08, 0.08)},
		{-w * 0.20, -d * 0.32, 0.40, 0.36, 0.40, b.rng.rangeFloat(-0.18, 0.18)}, // stacked on top
		{w * 0.22, -d * 0.16, 0.48, 0.46, 0.54, b.rng.rangeFloat(-0.07, 0.07)},
		{0.0, d * 0.04, 0.58, 0.52, 0.56, b.rng.rangeFloat(-0.06, 0.06)},
	}
	for ci, cs := range crateSpecs {
		cy := cargoFloorY + cs.sy*0.5
		if ci == 1 {
			cy = cargoFloorY + crateSpecs[0].sy + cs.sy*0.5
		}
		b.wood.addBox(mcwgVec3{cs.x, cy, cs.z}, mcwgVec3{cs.sx, cs.sy, cs.sz}, 0, cs.rotY, 0)
		// Iron strapping band around crate.
		b.iron.addBox(mcwgVec3{cs.x, cy, cs.z}, mcwgVec3{cs.sx + 0.018, 0.04, cs.sz + 0.018}, 0, cs.rotY, 0)
	}

	// 2. Upright & leaning merchant barrels on the rear right deck.
	bR := math.Min(0.22, w*0.13)
	bH := math.Min(0.68, sideH*1.15)
	mcwgAddBarrel(b.wood, b.iron,
		mcwgVec3{w * 0.24, cargoFloorY, -d * 0.38},
		mcwgVec3{w * 0.24, cargoFloorY + bH, -d * 0.38},
		bR, 14,
	)
	mcwgAddBarrel(b.wood, b.iron,
		mcwgVec3{-w * 0.24, cargoFloorY, -d * 0.06},
		mcwgVec3{-w * 0.24, cargoFloorY + bH*0.95, -d * 0.06},
		bR*0.92, 14,
	)

	// 3. Rolled woven merchant rugs tied along the top of the cargo & side rail.
	for ri := 0; ri < 3; ri++ {
		rx := -w*0.04 + float64(ri)*0.11
		ry := cargoFloorY + 0.56 + float64(ri%2)*0.07
		rugSub := b.trim
		if ri == 1 {
			rugSub = b.canvas
		}
		rugSub.addCylinder(
			mcwgVec3{rx, ry, -d * 0.52},
			mcwgVec3{rx + b.rng.rangeFloat(-0.04, 0.04), ry, -d*0.52 + 1.05},
			0.075, 0.075, 10, true, true,
		)
		// Rope/leather tie bands on each rug.
		b.iron.addTorus(mcwgVec3{rx, ry, -d*0.52 + 0.25}, mcwgVec3{0, 0, 1}, 0.078, 0.008, 12, 5)
		b.iron.addTorus(mcwgVec3{rx, ry, -d*0.52 + 0.80}, mcwgVec3{0, 0, 1}, 0.078, 0.008, 12, 5)
	}

	// Curved forged-iron lantern crane at front-right corner holding a glowing brass oil lantern.
	craneBase := mcwgVec3{w * 0.5, hoopBaseY, d * 0.44}
	craneMid := mcwgVec3{w*0.5 + 0.14, hoopBaseY + 0.52, d*0.44 + 0.10}
	craneTip := mcwgVec3{w*0.5 + 0.26, hoopBaseY + 0.58, d*0.44 + 0.22}
	b.iron.addCylinder(craneBase, craneMid, 0.016, 0.014, 6, true, true)
	b.iron.addCylinder(craneMid, craneTip, 0.014, 0.011, 6, true, true)
	b.addLantern(craneTip, 1.12)
}

// buildCaravan builds the ornate gypsy/fantasy vardo traveling caravan wagon.
func (b *mcwgBuilder) buildCaravan(opts mcwgOptions) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	rearWheelR := math.Min(h*0.23, math.Max(0.40, d*0.155))
	frontWheelR := rearWheelR * 0.82
	bedY := rearWheelR*1.46 + 0.08
	cabinH := math.Max(0.95, (h-bedY)*0.66)
	roofBaseY := bedY + cabinH
	archH := math.Max(0.38, h-roofBaseY)

	frontZ := d * 0.34
	rearZ := -d * 0.32
	wheelTrackHalf := w*0.5 + 0.14

	// Painted ornate spoked wheels on undercarriage.
	b.addUndercarriage(opts, frontWheelR, rearWheelR, wheelTrackHalf, frontZ, rearZ, bedY, true)

	// Floor platform extending slightly forward for driver's porch.
	cabinLen := d * 0.80
	cabinCenterZ := -d * 0.06
	cabinFrontZ := cabinCenterZ + cabinLen*0.5
	cabinRearZ := cabinCenterZ - cabinLen*0.5
	b.wood.addBox(mcwgVec3{0, bedY, 0}, mcwgVec3{w * 0.96, 0.08, d}, 0, 0, 0)

	// Enclosed vardo cabin walls (lower straight skirt + slightly flared upper walls).
	lowerH := cabinH * 0.42
	upperH := cabinH - lowerH
	lowerW := w * 0.92
	upperW := w * 1.04
	wallT := 0.055

	for _, side := range []float64{-1, 1} {
		// Lower cabin wall.
		b.wood.addBox(mcwgVec3{side * (lowerW*0.5 - wallT*0.5), bedY + lowerH*0.5, cabinCenterZ}, mcwgVec3{wallT, lowerH, cabinLen}, 0, 0, 0)
		// Decorative waist rail with brass molding.
		b.trim.addBox(mcwgVec3{side * (upperW * 0.5), bedY + lowerH, cabinCenterZ}, mcwgVec3{0.075, 0.075, cabinLen + 0.06}, 0, 0, 0)
		b.brass.addBox(mcwgVec3{side * (upperW*0.5 + 0.04), bedY + lowerH, cabinCenterZ}, mcwgVec3{0.018, 0.028, cabinLen + 0.08}, 0, 0, 0)

		// Upper cabin wall (slightly wider for bow-top vardo profile).
		b.trim.addBox(mcwgVec3{side * (upperW*0.5 - wallT*0.5), bedY + lowerH + upperH*0.5, cabinCenterZ}, mcwgVec3{wallT, upperH, cabinLen}, 0, 0, 0)
		// Gilded cornice trim under eaves.
		b.brass.addBox(mcwgVec3{side * (upperW*0.5 + 0.03), roofBaseY - 0.03, cabinCenterZ}, mcwgVec3{0.04, 0.045, cabinLen + 0.14}, 0, 0, 0)

		// Corner pilasters.
		for _, pz := range []float64{cabinRearZ + 0.04, cabinFrontZ - 0.04} {
			b.brass.addBox(mcwgVec3{side * (upperW*0.5 + 0.01), bedY + cabinH*0.5, pz}, mcwgVec3{0.045, cabinH, 0.065}, 0, 0, 0)
		}

		// Two shuttered side windows per side with glowing interior glass and open angled shutters.
		winW := math.Min(0.42, cabinLen*0.20)
		winH := math.Min(0.46, upperH*0.64)
		winY := bedY + lowerH + upperH*0.52
		for _, wf := range []float64{-0.26, 0.24} {
			wz := cabinCenterZ + wf*cabinLen
			wx := side * (upperW*0.5 + 0.008)
			// Window frame & mullions.
			b.wood.addBox(mcwgVec3{wx, winY, wz}, mcwgVec3{0.04, winH + 0.07, winW + 0.07}, 0, 0, 0)
			// Glowing warm interior pane.
			b.glow.addBox(mcwgVec3{wx + side*0.015, winY, wz}, mcwgVec3{0.02, winH, winW}, 0, 0, 0)
			// Cross mullions.
			b.brass.addBox(mcwgVec3{wx + side*0.028, winY, wz}, mcwgVec3{0.014, winH, 0.022}, 0, 0, 0)
			b.brass.addBox(mcwgVec3{wx + side*0.028, winY, wz}, mcwgVec3{0.014, 0.022, winW}, 0, 0, 0)
			// Open hinged wooden shutters flanking the window.
			shutterW := winW * 0.48
			for _, szSide := range []float64{-1, 1} {
				hingeZ := wz + szSide*(winW*0.5+0.03)
				openYaw := -side * szSide * 0.35
				shX := wx + side*0.04
				shZ := hingeZ + szSide*(shutterW*0.5)
				b.wood.addBox(mcwgVec3{shX, winY, shZ}, mcwgVec3{0.026, winH + 0.02, shutterW}, 0, openYaw, 0)
				// Forged iron shutter hinges.
				b.iron.addBox(mcwgVec3{wx + side*0.025, winY + winH*0.32, hingeZ}, mcwgVec3{0.02, 0.022, 0.05}, 0, 0, 0)
				b.iron.addBox(mcwgVec3{wx + side*0.025, winY - winH*0.32, hingeZ}, mcwgVec3{0.02, 0.022, 0.05}, 0, 0, 0)
			}
		}
	}

	// Front & rear cabin bulkheads.
	b.wood.addBox(mcwgVec3{0, bedY + cabinH*0.5, cabinFrontZ}, mcwgVec3{upperW - 0.04, cabinH, wallT}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{0, bedY + cabinH*0.5, cabinRearZ}, mcwgVec3{upperW - 0.04, cabinH, wallT}, 0, 0, 0)

	// Arched painted roof overhanging front porch and rear steps with exterior ribs & gilded finials.
	roofStartZ := cabinRearZ - 0.24
	roofEndZ := d*0.5 + 0.08
	roofHalfW := upperW*0.5 + 0.12
	b.canvas.addCanopyShell(roofStartZ, roofEndZ, roofHalfW, roofBaseY, archH, 0.055, opts.Hoops*3, 20, opts.Hoops, 0.0, 0.0)
	// Exterior arched roof ribs.
	for hi := 0; hi < opts.Hoops; hi++ {
		tz := float64(hi) / float64(opts.Hoops-1)
		rz := roofStartZ + 0.04 + tz*(roofEndZ-roofStartZ-0.08)
		b.trim.addArchBow(rz, roofHalfW+0.015, roofBaseY, archH+0.015, 0.024, 18, 6)
	}
	// Gilded front & rear gable arch trim and roof ridge finial bar.
	b.brass.addArchBow(roofEndZ, roofHalfW+0.01, roofBaseY, archH+0.01, 0.028, 18, 6)
	b.brass.addArchBow(roofStartZ, roofHalfW+0.01, roofBaseY, archH+0.01, 0.028, 18, 6)
	b.brass.addCylinder(
		mcwgVec3{0, roofBaseY + archH + 0.04, roofStartZ - 0.08},
		mcwgVec3{0, roofBaseY + archH + 0.04, roofEndZ + 0.08},
		0.024, 0.024, 8, true, true,
	)

	// Tall brass chimney stovepipe rising through the right-rear roof with collar & rain cap.
	chimX := upperW * 0.26
	chimZ := cabinCenterZ - cabinLen*0.18
	chimBaseY := roofBaseY + archH*0.72
	chimTopY := roofBaseY + archH + 0.56
	b.brass.addCylinder(mcwgVec3{chimX, chimBaseY - 0.08, chimZ}, mcwgVec3{chimX, chimTopY, chimZ}, 0.062, 0.056, 12, true, true)
	b.iron.addTorus(mcwgVec3{chimX, chimBaseY + 0.04, chimZ}, mcwgVec3{0, 1, 0}, 0.085, 0.022, 14, 6)
	// Conical rain cap above stovepipe.
	b.brass.addCylinder(mcwgVec3{chimX, chimTopY + 0.06, chimZ}, mcwgVec3{chimX, chimTopY + 0.14, chimZ}, 0.12, 0.015, 12, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2 * math.Pi / 3
		dx, dz := math.Cos(ang)*0.052, math.Sin(ang)*0.052
		b.iron.addCylinder(mcwgVec3{chimX + dx, chimTopY, chimZ + dz}, mcwgVec3{chimX + dx, chimTopY + 0.07, chimZ + dz}, 0.007, 0.007, 5, false, false)
	}

	// Front porch driver's bench seat + twin brass carriage lanterns.
	porchZ := (cabinFrontZ + d*0.5) * 0.5
	seatY := bedY + 0.42
	b.wood.addBox(mcwgVec3{0, seatY, porchZ}, mcwgVec3{w * 0.84, 0.055, 0.34}, 0, 0, 0)
	b.wood.addBox(mcwgVec3{0, bedY + 0.21, porchZ}, mcwgVec3{w * 0.80, 0.38, 0.28}, 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		// Decorative porch support pillars under overhanging roof.
		b.brass.addCylinder(
			mcwgVec3{side * (w * 0.46), bedY + 0.04, d*0.5 - 0.04},
			mcwgVec3{side * (w * 0.46), roofBaseY + 0.02, d*0.5 - 0.04},
			0.024, 0.024, 8, true, true,
		)
		// Twin front carriage lanterns.
		b.addLantern(mcwgVec3{side * (w*0.48 + 0.08), roofBaseY - 0.04, d*0.5 + 0.02}, 0.90)
	}

	// Rear entry doorway with gilded frame + wooden rear entry steps with forged iron handrails.
	doorW := math.Min(0.66, lowerW*0.46)
	doorH := cabinH * 0.84
	b.trim.addBox(mcwgVec3{0, bedY + doorH*0.5 + 0.04, cabinRearZ - 0.032}, mcwgVec3{doorW, doorH, 0.03}, 0, 0, 0)
	b.brass.addBox(mcwgVec3{0, bedY + doorH + 0.05, cabinRearZ - 0.045}, mcwgVec3{doorW + 0.10, 0.05, 0.04}, 0, 0, 0)
	// Warm upper door window pane.
	b.glow.addBox(mcwgVec3{0, bedY + doorH*0.74, cabinRearZ - 0.05}, mcwgVec3{doorW * 0.56, doorH * 0.28, 0.02}, 0, 0, 0)
	// Brass door handle.
	b.brass.addTorus(mcwgVec3{doorW * 0.34, bedY + doorH*0.46, cabinRearZ - 0.065}, mcwgVec3{0, 0, 1}, 0.025, 0.008, 10, 5)

	// 3-step wooden rear staircase descending from cabinRearZ toward the ground.
	steps := 3
	stepW := doorW * 1.05
	stepRun := 0.20
	stepTopY := bedY - 0.02
	stepBotY := math.Max(0.14, bedY*0.24)
	for si := 0; si < steps; si++ {
		t := float64(si) / float64(steps-1)
		sy := stepTopY - t*(stepTopY-stepBotY)
		sz := cabinRearZ - 0.14 - float64(si)*stepRun
		b.wood.addBox(mcwgVec3{0, sy, sz}, mcwgVec3{stepW, 0.042, 0.22}, 0, 0, 0)
	}
	// Side stringers & forged iron handrails for rear steps.
	for _, side := range []float64{-1, 1} {
		sx := side * (stepW * 0.52)
		pTop := mcwgVec3{sx, stepTopY, cabinRearZ - 0.04}
		pBot := mcwgVec3{sx, stepBotY - 0.02, cabinRearZ - 0.14 - float64(steps-1)*stepRun - 0.08}
		b.iron.addCylinder(pTop, pBot, 0.018, 0.018, 6, true, true)
		// Handrail above stringer.
		hrTop := pTop.add(mcwgVec3{0, 0.56, 0.04})
		hrBot := pBot.add(mcwgVec3{0, 0.48, 0})
		b.iron.addCylinder(hrTop, hrBot, 0.014, 0.014, 6, true, true)
		b.iron.addCylinder(pBot, hrBot, 0.012, 0.012, 6, true, true)
	}
}

func mcwgBuild(opts mcwgOptions) (*scenemodel.Built, mcwgReport, error) {
	if !mcwgValidStyle(opts.Style) {
		return nil, mcwgReport{}, fmt.Errorf("gen mesh wagon: invalid style %q", opts.Style)
	}

	b := mcwgNewBuilder(opts.Seed)
	switch opts.Style {
	case "merchant":
		b.buildMerchant(opts)
	case "caravan":
		b.buildCaravan(opts)
	default:
		b.buildWestern(opts)
	}

	pal := mcwgResolvePalette(opts.Style)
	slots := []struct {
		sub *mcwgSubmesh
		mat scenemodel.Material
	}{
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name:      "chuckwagon_wood",
				BaseColor: math3d.Vec4{X: pal.woodColor[0], Y: pal.woodColor[1], Z: pal.woodColor[2], W: 1},
				Roughness: pal.woodRough,
				Metallic:  pal.woodMetal,
			},
		},
		{
			sub: b.canvas,
			mat: scenemodel.Material{
				Name:      "chuckwagon_canvas",
				BaseColor: math3d.Vec4{X: pal.canvasColor[0], Y: pal.canvasColor[1], Z: pal.canvasColor[2], W: 1},
				Roughness: pal.canvasRough,
				Metallic:  pal.canvasMetal,
			},
		},
		{
			sub: b.iron,
			mat: scenemodel.Material{
				Name:      "chuckwagon_iron",
				BaseColor: math3d.Vec4{X: pal.ironColor[0], Y: pal.ironColor[1], Z: pal.ironColor[2], W: 1},
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			sub: b.brass,
			mat: scenemodel.Material{
				Name:      "chuckwagon_brass",
				BaseColor: math3d.Vec4{X: pal.brassColor[0], Y: pal.brassColor[1], Z: pal.brassColor[2], W: 1},
				Roughness: pal.brassRough,
				Metallic:  pal.brassMetal,
			},
		},
		{
			sub: b.trim,
			mat: scenemodel.Material{
				Name:      "chuckwagon_trim",
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: b.glow,
			mat: scenemodel.Material{
				Name:      "chuckwagon_glow",
				BaseColor: math3d.Vec4{X: pal.glowColor[0], Y: pal.glowColor[1], Z: pal.glowColor[2], W: 1},
				Emissive:  math3d.Vec3{X: pal.glowEmissive[0], Y: pal.glowEmissive[1], Z: pal.glowEmissive[2]},
				Roughness: pal.glowRough,
				Metallic:  pal.glowMetal,
			},
		},
	}

	// Ground the assembled wagon cleanly on y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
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
	node := scene3d.NewNode("chuckwagon")
	if err := root.AddChild(node); err != nil {
		return nil, mcwgReport{}, fmt.Errorf("gen mesh wagon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"chuckwagon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chuckwagon",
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

	rep := mcwgReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Spokes:    opts.Spokes,
		Hoops:     opts.Hoops,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcwgCleanVec3(bMin),
		BoundsMax: mcwgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcwgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcwgWriteGLB(outPath string, opts mcwgOptions) (mcwgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcwgReport{}, errors.New("gen mesh wagon: output path is required")
	}

	built, rep, err := mcwgBuild(opts)
	if err != nil {
		return mcwgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcwgReport{}, fmt.Errorf("gen mesh wagon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcwgReport{}, fmt.Errorf("gen mesh wagon: mkdir: %w", err)
	}
	if err := mcwgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcwgReport{}, fmt.Errorf("gen mesh wagon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcwgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwagon-*.tmp")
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
