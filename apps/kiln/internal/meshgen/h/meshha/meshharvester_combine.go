package meshha

import (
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

// mcmbnCommand builds the grain, corn-head and tracked styles of kiln gen mesh harvester, the models kiln gen mesh combine made before it was merged into harvester.
var mcmbnCommand = &clikit.Command{
	Name:   "meshharvester",
	Define: mcmbnCombineDefine,
}

const (
	mcmbnDefaultStyle = "grain"
	mcmbnDefaultSeed  = int64(1)
)

type mcmbnOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Auger  bool
	Lit    bool
	Seed   int64
}

type mcmbnReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Auger     bool       `json:"auger"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mcmbnCombineResult struct {
	clikit.Result
	mcmbnReport
}

func mcmbnCombineDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		auger   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcmbnDefaultStyle, "combine harvester `style`: grain, corn, or tracked")
	fs.Float64Var(&width, "width", 0, "overall `width` along X in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` along Z in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` along Y in meters (0 uses style default)")
	fs.BoolVar(&auger, "auger", false, "swing the side grain unloading auger pipe outward")
	fs.BoolVar(&lit, "lit", false, "illuminate cab roof work floodlights and amber warning beacons")
	fs.Int64Var(&seed, "seed", mcmbnDefaultSeed, "deterministic PRNG `seed` for grain mound and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh harvester takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh harvester needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcmbnValidStyle(style) {
			return clikit.Usagef("-style must be grain, corn, or tracked, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mcmbnOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Auger:  auger,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mcmbnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcmbnCombineResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshharvester"},
			mcmbnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, auger=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.Auger, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcmbnValidStyle(s string) bool {
	switch s {
	case "grain", "corn", "tracked":
		return true
	default:
		return false
	}
}

// mcmbnVec3 is an internal float64 3D vector for deterministic geometry construction.
type mcmbnVec3 struct {
	x, y, z float64
}

func mcmbnV(x, y, z float64) mcmbnVec3          { return mcmbnVec3{x: x, y: y, z: z} }
func mcmbnAdd(a, b mcmbnVec3) mcmbnVec3         { return mcmbnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcmbnSub(a, b mcmbnVec3) mcmbnVec3         { return mcmbnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcmbnMul(a mcmbnVec3, s float64) mcmbnVec3 { return mcmbnVec3{a.x * s, a.y * s, a.z * s} }
func mcmbnDot(a, b mcmbnVec3) float64           { return a.x*b.x + a.y*b.y + a.z*b.z }
func mcmbnLen(a mcmbnVec3) float64              { return math.Sqrt(mcmbnDot(a, a)) }
func mcmbnCross(a, b mcmbnVec3) mcmbnVec3 {
	return mcmbnVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mcmbnNorm(a mcmbnVec3) mcmbnVec3 {
	l := mcmbnLen(a)
	if l < 1e-12 {
		return mcmbnVec3{0, 1, 0}
	}
	return mcmbnVec3{a.x / l, a.y / l, a.z / l}
}

func mcmbnRotX(v mcmbnVec3, rad float64) mcmbnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmbnVec3{x: v.x, y: v.y*c - v.z*s, z: v.y*s + v.z*c}
}

func mcmbnRotY(v mcmbnVec3, rad float64) mcmbnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmbnVec3{x: v.x*c + v.z*s, y: v.y, z: -v.x*s + v.z*c}
}

func mcmbnRotZ(v mcmbnVec3, rad float64) mcmbnVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcmbnVec3{x: v.x*c - v.y*s, y: v.x*s + v.y*c, z: v.z}
}

type mcmbnXform struct {
	pos  mcmbnVec3
	rotX float64
	rotY float64
	rotZ float64
}

func (xf mcmbnXform) applyPoint(p mcmbnVec3) mcmbnVec3 {
	v := p
	if xf.rotZ != 0 {
		v = mcmbnRotZ(v, xf.rotZ)
	}
	if xf.rotX != 0 {
		v = mcmbnRotX(v, xf.rotX)
	}
	if xf.rotY != 0 {
		v = mcmbnRotY(v, xf.rotY)
	}
	return mcmbnAdd(v, xf.pos)
}

func (xf mcmbnXform) applyDir(d mcmbnVec3) mcmbnVec3 {
	v := d
	if xf.rotZ != 0 {
		v = mcmbnRotZ(v, xf.rotZ)
	}
	if xf.rotX != 0 {
		v = mcmbnRotX(v, xf.rotX)
	}
	if xf.rotY != 0 {
		v = mcmbnRotY(v, xf.rotY)
	}
	return mcmbnNorm(v)
}

// mcmbnRNG is a deterministic SplitMix64-based PRNG.
type mcmbnRNG struct {
	state uint64
}

func mcmbnNewRNG(seed int64) *mcmbnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mcmbnRNG{state: s}
}

func (r *mcmbnRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcmbnRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcmbnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mcmbnSubmesh accumulates indexed triangles for a single PBR material slot.
type mcmbnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcmbnSubmesh) addVertex(p, n mcmbnVec3, u, v float64) uint32 {
	nn := mcmbnNorm(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcmbnSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcmbnSubmesh) addFlatQuad(p0, p1, p2, p3 mcmbnVec3, u0, v0, u1, v1 float64) {
	n := mcmbnCross(mcmbnSub(p1, p0), mcmbnSub(p2, p0))
	if mcmbnLen(n) < 1e-12 {
		n = mcmbnCross(mcmbnSub(p2, p0), mcmbnSub(p3, p0))
	}
	if mcmbnLen(n) < 1e-12 {
		return
	}
	n = mcmbnNorm(n)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	if mcmbnLen(mcmbnCross(mcmbnSub(p1, p0), mcmbnSub(p2, p0))) > 1e-12 {
		m.addTri(i0, i1, i2)
	}
	if mcmbnLen(mcmbnCross(mcmbnSub(p2, p0), mcmbnSub(p3, p0))) > 1e-12 {
		m.addTri(i0, i2, i3)
	}
}

func (m *mcmbnSubmesh) addFlatTri(p0, p1, p2 mcmbnVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := mcmbnCross(mcmbnSub(p1, p0), mcmbnSub(p2, p0))
	if mcmbnLen(n) < 1e-12 {
		return
	}
	n = mcmbnNorm(n)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.addTri(i0, i1, i2)
}

// mcmbnMatSlots holds the eight PBR material submeshes for a combine harvester.
type mcmbnMatSlots struct {
	paint  *mcmbnSubmesh
	accent *mcmbnSubmesh
	steel  *mcmbnSubmesh
	rubber *mcmbnSubmesh
	glass  *mcmbnSubmesh
	grain  *mcmbnSubmesh
	light  *mcmbnSubmesh
	beacon *mcmbnSubmesh
}

func mcmbnNewMatSlots() *mcmbnMatSlots {
	return &mcmbnMatSlots{
		paint:  &mcmbnSubmesh{},
		accent: &mcmbnSubmesh{},
		steel:  &mcmbnSubmesh{},
		rubber: &mcmbnSubmesh{},
		glass:  &mcmbnSubmesh{},
		grain:  &mcmbnSubmesh{},
		light:  &mcmbnSubmesh{},
		beacon: &mcmbnSubmesh{},
	}
}

func (s *mcmbnMatSlots) all() []*mcmbnSubmesh {
	return []*mcmbnSubmesh{s.paint, s.accent, s.steel, s.rubber, s.glass, s.grain, s.light, s.beacon}
}

// mcmbnAddBox appends an oriented box centered at xf.pos with extents (sx, sy, sz).
func mcmbnAddBox(sub *mcmbnSubmesh, xf mcmbnXform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c := [8]mcmbnVec3{
		xf.applyPoint(mcmbnV(-hx, -hy, hz)),  // 0: L B F
		xf.applyPoint(mcmbnV(hx, -hy, hz)),   // 1: R B F
		xf.applyPoint(mcmbnV(hx, hy, hz)),    // 2: R T F
		xf.applyPoint(mcmbnV(-hx, hy, hz)),   // 3: L T F
		xf.applyPoint(mcmbnV(-hx, -hy, -hz)), // 4: L B K
		xf.applyPoint(mcmbnV(hx, -hy, -hz)),  // 5: R B K
		xf.applyPoint(mcmbnV(hx, hy, -hz)),   // 6: R T K
		xf.applyPoint(mcmbnV(-hx, hy, -hz)),  // 7: L T K
	}
	// Front (+Z)
	sub.addFlatQuad(c[0], c[1], c[2], c[3], 0, 0, sx, sy)
	// Back (-Z)
	sub.addFlatQuad(c[5], c[4], c[7], c[6], 0, 0, sx, sy)
	// Right (+X)
	sub.addFlatQuad(c[1], c[5], c[6], c[2], 0, 0, sz, sy)
	// Left (-X)
	sub.addFlatQuad(c[4], c[0], c[3], c[7], 0, 0, sz, sy)
	// Top (+Y)
	sub.addFlatQuad(c[3], c[2], c[6], c[7], 0, 0, sx, sz)
	// Bottom (-Y)
	sub.addFlatQuad(c[4], c[5], c[1], c[0], 0, 0, sx, sz)
}

// mcmbnAddTaperBox appends a tapered frustum box from bottom (bx, bz) at y=-h/2 to top (tx, tz) at y=+h/2,
// with optional top center shift (shiftX, shiftZ).
func mcmbnAddTaperBox(sub *mcmbnSubmesh, xf mcmbnXform, bx, bz, tx, tz, h, shiftX, shiftZ float64) {
	hbx, hbz := bx*0.5, bz*0.5
	htx, htz := tx*0.5, tz*0.5
	hy := h * 0.5
	c := [8]mcmbnVec3{
		xf.applyPoint(mcmbnV(-hbx, -hy, hbz)),
		xf.applyPoint(mcmbnV(hbx, -hy, hbz)),
		xf.applyPoint(mcmbnV(htx+shiftX, hy, htz+shiftZ)),
		xf.applyPoint(mcmbnV(-htx+shiftX, hy, htz+shiftZ)),
		xf.applyPoint(mcmbnV(-hbx, -hy, -hbz)),
		xf.applyPoint(mcmbnV(hbx, -hy, -hbz)),
		xf.applyPoint(mcmbnV(htx+shiftX, hy, -htz+shiftZ)),
		xf.applyPoint(mcmbnV(-htx+shiftX, hy, -htz+shiftZ)),
	}
	sub.addFlatQuad(c[0], c[1], c[2], c[3], 0, 0, 1, 1)
	sub.addFlatQuad(c[5], c[4], c[7], c[6], 0, 0, 1, 1)
	sub.addFlatQuad(c[1], c[5], c[6], c[2], 0, 0, 1, 1)
	sub.addFlatQuad(c[4], c[0], c[3], c[7], 0, 0, 1, 1)
	sub.addFlatQuad(c[3], c[2], c[6], c[7], 0, 0, 1, 1)
	sub.addFlatQuad(c[4], c[5], c[1], c[0], 0, 0, 1, 1)
}

// mcmbnAddCylinder appends a smooth-sided cylinder/frustum along local Y from -length/2 to +length/2.
func mcmbnAddCylinder(sub *mcmbnSubmesh, xf mcmbnXform, rBot, rTop, length float64, segs int, capBot, capTop bool) {
	if segs < 3 || length <= 0 {
		return
	}
	hy := length * 0.5
	slopeY := (rBot - rTop) / length

	botPos := make([]mcmbnVec3, segs)
	topPos := make([]mcmbnVec3, segs)
	sideNorm := make([]mcmbnVec3, segs)
	for j := 0; j < segs; j++ {
		theta := 2.0 * math.Pi * float64(j) / float64(segs)
		cs, sn := math.Cos(theta), math.Sin(theta)
		botPos[j] = xf.applyPoint(mcmbnV(rBot*cs, -hy, -rBot*sn))
		topPos[j] = xf.applyPoint(mcmbnV(rTop*cs, hy, -rTop*sn))
		sideNorm[j] = xf.applyDir(mcmbnV(cs, slopeY, -sn))
	}

	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		u0 := float64(j) / float64(segs)
		u1 := float64(j+1) / float64(segs)
		i0 := sub.addVertex(botPos[j], sideNorm[j], u0, 0)
		i1 := sub.addVertex(botPos[jn], sideNorm[jn], u1, 0)
		i2 := sub.addVertex(topPos[jn], sideNorm[jn], u1, 1)
		i3 := sub.addVertex(topPos[j], sideNorm[j], u0, 1)
		sub.addTri(i0, i1, i2)
		sub.addTri(i0, i2, i3)
	}

	if capTop && rTop > 1e-6 {
		center := xf.applyPoint(mcmbnV(0, hy, 0))
		nTop := xf.applyDir(mcmbnV(0, 1, 0))
		ic := sub.addVertex(center, nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			ring[j] = sub.addVertex(topPos[j], nTop, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			sub.addTri(ic, ring[j], ring[jn])
		}
	}

	if capBot && rBot > 1e-6 {
		center := xf.applyPoint(mcmbnV(0, -hy, 0))
		nBot := xf.applyDir(mcmbnV(0, -1, 0))
		ic := sub.addVertex(center, nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			ring[j] = sub.addVertex(botPos[j], nBot, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			sub.addTri(ic, ring[jn], ring[j])
		}
	}
}

// mcmbnAddTubeSegment connects two world-space endpoints p0->p1 with a smooth tapered tube.
func mcmbnAddTubeSegment(sub *mcmbnSubmesh, p0, p1 mcmbnVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	delta := mcmbnSub(p1, p0)
	length := mcmbnLen(delta)
	if segs < 3 || length < 1e-6 {
		return
	}
	dir := mcmbnMul(delta, 1.0/length)
	ref := mcmbnV(0, 1, 0)
	if math.Abs(mcmbnDot(dir, ref)) > 0.95 {
		ref = mcmbnV(1, 0, 0)
	}
	right := mcmbnNorm(mcmbnCross(ref, dir))
	up := mcmbnNorm(mcmbnCross(dir, right))

	ring0 := make([]mcmbnVec3, segs)
	ring1 := make([]mcmbnVec3, segs)
	norms := make([]mcmbnVec3, segs)
	slope := (r0 - r1) / length

	for j := 0; j < segs; j++ {
		theta := 2.0 * math.Pi * float64(j) / float64(segs)
		cs, sn := math.Cos(theta), math.Sin(theta)
		rad := mcmbnAdd(mcmbnMul(right, cs), mcmbnMul(up, sn))
		ring0[j] = mcmbnAdd(p0, mcmbnMul(rad, r0))
		ring1[j] = mcmbnAdd(p1, mcmbnMul(rad, r1))
		norms[j] = mcmbnNorm(mcmbnAdd(rad, mcmbnMul(dir, slope)))
	}

	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		u0 := float64(j) / float64(segs)
		u1 := float64(j+1) / float64(segs)
		i0 := sub.addVertex(ring0[j], norms[j], u0, 0)
		i1 := sub.addVertex(ring0[jn], norms[jn], u1, 0)
		i2 := sub.addVertex(ring1[jn], norms[jn], u1, 1)
		i3 := sub.addVertex(ring1[j], norms[j], u0, 1)
		sub.addTri(i0, i1, i2)
		sub.addTri(i0, i2, i3)
	}

	if cap1 && r1 > 1e-6 {
		ic := sub.addVertex(p1, dir, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			capRing[j] = sub.addVertex(ring1[j], dir, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			sub.addTri(ic, capRing[j], capRing[jn])
		}
	}

	if cap0 && r0 > 1e-6 {
		negDir := mcmbnMul(dir, -1)
		ic := sub.addVertex(p0, negDir, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			capRing[j] = sub.addVertex(ring0[j], negDir, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			sub.addTri(ic, capRing[jn], capRing[j])
		}
	}
}

// mcmbnAddWheel constructs an agricultural tire with deep chevron tread lugs, rim dish, and hub cap.
func mcmbnAddWheel(slots *mcmbnMatSlots, center mcmbnVec3, radius, width float64, lugs int, side float64) {
	// Tire carcass cylinder oriented along X axis.
	xfTire := mcmbnXform{pos: center, rotZ: math.Pi * 0.5}
	tireCoreR := radius * 0.93
	mcmbnAddCylinder(slots.rubber, xfTire, tireCoreR, tireCoreR, width, 24, true, true)

	// Sidewall shoulder bevels.
	mcmbnAddCylinder(slots.rubber, mcmbnXform{
		pos:  mcmbnV(center.x+side*(width*0.5+0.025), center.y, center.z),
		rotZ: math.Pi * 0.5,
	}, tireCoreR*0.92, tireCoreR*0.64, 0.05, 20, false, true)

	// Accent painted wheel rim dish.
	rimR := radius * 0.56
	mcmbnAddCylinder(slots.accent, mcmbnXform{
		pos:  mcmbnV(center.x, center.y, center.z),
		rotZ: math.Pi * 0.5,
	}, rimR, rimR, width+0.06, 18, true, true)

	// Steel central hub & lug-bolt ring on outer side.
	hubX := center.x + side*(width*0.5+0.055)
	mcmbnAddCylinder(slots.steel, mcmbnXform{
		pos:  mcmbnV(hubX, center.y, center.z),
		rotZ: math.Pi * 0.5,
	}, rimR*0.42, rimR*0.36, 0.08, 12, true, true)

	for b := 0; b < 8; b++ {
		ang := 2.0 * math.Pi * float64(b) / 8.0
		bx := hubX + side*0.02
		by := center.y + math.Cos(ang)*rimR*0.64
		bz := center.z + math.Sin(ang)*rimR*0.64
		mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(bx, by, bz)}, 0.04, 0.045, 0.045)
	}

	// Deep agricultural chevron tread lugs around circumference (reaching exact radius).
	lugThick := radius - tireCoreR
	lugW := width * 0.46
	lugLen := (2.0 * math.Pi * radius / float64(lugs)) * 0.38
	for i := 0; i < lugs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(lugs)
		// Staggered left/right chevron pair.
		for _, half := range []float64{-1.0, 1.0} {
			a := ang
			if half > 0 {
				a += math.Pi / float64(lugs)
			}
			rMid := tireCoreR + lugThick*0.5
			ly := center.y + math.Cos(a)*rMid
			lz := center.z + math.Sin(a)*rMid
			lx := center.x + half*(width*0.23)
			mcmbnAddBox(slots.rubber, mcmbnXform{
				pos:  mcmbnV(lx, ly, lz),
				rotX: a,
				rotY: half * 0.24,
			}, lugW, lugThick*1.02, lugLen)
		}
	}
}

// mcmbnAddCrawlerTrack constructs a triangular front rubber crawler track assembly resting at y = 0.
func mcmbnAddCrawlerTrack(slots *mcmbnMatSlots, xCenter, zCenter, trackWidth float64, side float64) {
	// Triangular geometry: elevated drive sprocket, front idler, rear idler.
	// Bottom belt thickness = 0.08, bottom of belt sits at y = 0.0.
	beltThick := 0.08
	sprocketY := 1.12
	sprocketR := 0.34
	idlerY := 0.36
	idlerR := 0.28
	zFront := zCenter + 0.92
	zRear := zCenter - 0.92

	// Heavy steel triangular bogie frame.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(xCenter, 0.44, zCenter)}, trackWidth*0.62, 0.24, 1.72)
	mcmbnAddTubeSegment(slots.steel, mcmbnV(xCenter, 0.46, zFront-0.1), mcmbnV(xCenter, sprocketY, zCenter), 0.12, 0.14, 10, true, true)
	mcmbnAddTubeSegment(slots.steel, mcmbnV(xCenter, 0.46, zRear+0.1), mcmbnV(xCenter, sprocketY, zCenter), 0.12, 0.14, 10, true, true)

	// Top drive sprocket, front and rear idlers, and 3 lower bogie rollers.
	xfAxis := mcmbnXform{rotZ: math.Pi * 0.5}
	xfAxis.pos = mcmbnV(xCenter, sprocketY, zCenter)
	mcmbnAddCylinder(slots.accent, xfAxis, sprocketR, sprocketR, trackWidth*0.86, 18, true, true)
	xfAxis.pos = mcmbnV(xCenter+side*(trackWidth*0.44), sprocketY, zCenter)
	mcmbnAddCylinder(slots.steel, xfAxis, sprocketR*0.45, sprocketR*0.45, 0.08, 12, true, true)

	xfAxis.pos = mcmbnV(xCenter, idlerY, zFront)
	mcmbnAddCylinder(slots.accent, xfAxis, idlerR, idlerR, trackWidth*0.84, 16, true, true)
	xfAxis.pos = mcmbnV(xCenter, idlerY, zRear)
	mcmbnAddCylinder(slots.accent, xfAxis, idlerR, idlerR, trackWidth*0.84, 16, true, true)

	for _, rz := range []float64{-0.46, 0.0, 0.46} {
		xfAxis.pos = mcmbnV(xCenter, 0.26, zCenter+rz)
		mcmbnAddCylinder(slots.steel, xfAxis, 0.18, 0.18, trackWidth*0.82, 12, true, true)
	}

	// Continuous rubber track belt segments: bottom flat run (at y = 0..beltThick),
	// front/rear rounded idler wraps, and sloped upper runs to the top drive sprocket.
	// Bottom ground-contact belt run.
	mcmbnAddBox(slots.rubber, mcmbnXform{pos: mcmbnV(xCenter, beltThick*0.5, zCenter)}, trackWidth, beltThick, (zFront-zRear)+0.16)

	// Front and rear sloped belt runs connecting idlers to top sprocket.
	pTopF := mcmbnV(xCenter, sprocketY+sprocketR*0.86, zCenter+sprocketR*0.48)
	pTopR := mcmbnV(xCenter, sprocketY+sprocketR*0.86, zCenter-sprocketR*0.48)
	pIdlF := mcmbnV(xCenter, idlerY+idlerR*0.80, zFront+idlerR*0.55)
	pIdlR := mcmbnV(xCenter, idlerY+idlerR*0.80, zRear-idlerR*0.55)

	mcmbnAddTrackBeltRun(slots.rubber, pIdlF, pTopF, trackWidth, beltThick)
	mcmbnAddTrackBeltRun(slots.rubber, pTopR, pIdlR, trackWidth, beltThick)

	// Wrap-around belt caps at top sprocket, front idler, and rear idler.
	mcmbnAddCylinder(slots.rubber, mcmbnXform{pos: mcmbnV(xCenter, sprocketY, zCenter), rotZ: math.Pi * 0.5},
		sprocketR+beltThick*0.85, sprocketR+beltThick*0.85, trackWidth, 18, false, false)
	mcmbnAddCylinder(slots.rubber, mcmbnXform{pos: mcmbnV(xCenter, idlerY, zFront), rotZ: math.Pi * 0.5},
		idlerR+beltThick*0.85, idlerR+beltThick*0.85, trackWidth, 16, false, false)
	mcmbnAddCylinder(slots.rubber, mcmbnXform{pos: mcmbnV(xCenter, idlerY, zRear), rotZ: math.Pi * 0.5},
		idlerR+beltThick*0.85, idlerR+beltThick*0.85, trackWidth, 16, false, false)

	// Transverse rubber grouser bars along the bottom contact patch.
	for g := -5; g <= 5; g++ {
		gz := zCenter + float64(g)*0.175
		mcmbnAddBox(slots.rubber, mcmbnXform{pos: mcmbnV(xCenter, 0.015, gz)}, trackWidth*0.98, 0.03, 0.055)
	}
}

func mcmbnAddTrackBeltRun(sub *mcmbnSubmesh, a, b mcmbnVec3, width, thick float64) {
	mid := mcmbnMul(mcmbnAdd(a, b), 0.5)
	d := mcmbnSub(b, a)
	length := mcmbnLen(d)
	if length < 1e-6 {
		return
	}
	pitch := -math.Atan2(d.y, d.z)
	mcmbnAddBox(sub, mcmbnXform{pos: mid, rotX: pitch}, width, thick, length+0.06)
}

// mcmbnAddChassis builds the core combine harvester body, engine deck, straw chopper, cab, hopper,
// ladders, lights/beacons, and unloading auger common across all three styles.
func mcmbnAddChassis(slots *mcmbnMatSlots, rng *mcmbnRNG, style string, augerOut bool) {
	// 1. Undercarriage: axles, chassis rails, wheels or front crawler tracks.
	if style == "tracked" {
		// Heavy front crawler drive axle & triangular rubber tracks.
		mcmbnAddTubeSegment(slots.steel, mcmbnV(-1.55, 1.12, 1.55), mcmbnV(1.55, 1.12, 1.55), 0.14, 0.14, 12, true, true)
		mcmbnAddCrawlerTrack(slots, -1.58, 1.55, 0.72, -1)
		mcmbnAddCrawlerTrack(slots, 1.58, 1.55, 0.72, 1)

		// Rear heavy steering axle & wide rear tires (radius = 0.68, resting at y = 0).
		mcmbnAddTubeSegment(slots.steel, mcmbnV(-1.42, 0.68, -2.85), mcmbnV(1.42, 0.68, -2.85), 0.11, 0.11, 10, true, true)
		mcmbnAddWheel(slots, mcmbnV(-1.42, 0.68, -2.85), 0.68, 0.52, 14, -1)
		mcmbnAddWheel(slots, mcmbnV(1.42, 0.68, -2.85), 0.68, 0.52, 14, 1)
	} else {
		// Oversized front drive tires (radius = 0.92, resting at y = 0).
		mcmbnAddTubeSegment(slots.steel, mcmbnV(-1.50, 0.92, 1.55), mcmbnV(1.50, 0.92, 1.55), 0.14, 0.14, 12, true, true)
		mcmbnAddWheel(slots, mcmbnV(-1.50, 0.92, 1.55), 0.92, 0.68, 18, -1)
		mcmbnAddWheel(slots, mcmbnV(1.50, 0.92, 1.55), 0.92, 0.68, 18, 1)

		// Smaller rear steering tires (radius = 0.62, resting at y = 0).
		mcmbnAddTubeSegment(slots.steel, mcmbnV(-1.34, 0.62, -2.75), mcmbnV(1.34, 0.62, -2.75), 0.10, 0.10, 10, true, true)
		mcmbnAddWheel(slots, mcmbnV(-1.34, 0.62, -2.75), 0.62, 0.44, 14, -1)
		mcmbnAddWheel(slots, mcmbnV(1.34, 0.62, -2.75), 0.62, 0.44, 14, 1)
	}

	// Longitudinal steel chassis frame rails & lower transmission belly.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(-0.88, 1.06, -0.75)}, 0.18, 0.24, 5.45)
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0.88, 1.06, -0.75)}, 0.18, 0.24, 5.45)
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, 1.02, 0.45)}, 1.65, 0.34, 2.45)

	// Front mudguards / wheel arches.
	for _, s := range []float64{-1.0, 1.0} {
		mcmbnAddBox(slots.rubber, mcmbnXform{pos: mcmbnV(s*1.52, 1.98, 1.55)}, 0.68, 0.06, 1.25)
	}

	// 2. Main Threshing & Separator Body.
	bodyW := 2.76
	if style == "tracked" {
		bodyW = 2.92
	}
	// Lower main hull.
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, 1.98, -1.10)}, bodyW, 1.58, 5.10)
	// Beveled upper body shoulder.
	mcmbnAddTaperBox(slots.paint, mcmbnXform{pos: mcmbnV(0, 2.89, -1.10)}, bodyW, 5.10, bodyW-0.22, 4.92, 0.24, 0, 0)

	// Side accent stripes along both flanks.
	for _, s := range []float64{-1.0, 1.0} {
		mcmbnAddBox(slots.accent, mcmbnXform{pos: mcmbnV(s*(bodyW*0.5+0.015), 2.38, -1.05)}, 0.03, 0.22, 4.75)
		// Side service access door seams / louver panels.
		for k := 0; k < 3; k++ {
			lz := -2.85 + float64(k)*1.35
			mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(s*(bodyW*0.5+0.02), 1.82, lz)}, 0.04, 0.68, 0.88)
		}
	}

	// Right-side belt drive pulley guard housing.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(bodyW*0.5+0.09, 1.75, -0.35)}, 0.16, 0.85, 1.65)
	mcmbnAddCylinder(slots.accent, mcmbnXform{pos: mcmbnV(bodyW*0.5+0.16, 1.78, 0.15), rotZ: math.Pi * 0.5}, 0.26, 0.26, 0.08, 14, true, true)
	mcmbnAddCylinder(slots.accent, mcmbnXform{pos: mcmbnV(bodyW*0.5+0.16, 1.70, -0.85), rotZ: math.Pi * 0.5}, 0.20, 0.20, 0.08, 14, true, true)

	// 3. Rear Engine Deck, Radiator Cooling Box & Exhaust Stack.
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, 3.06, -2.92)}, bodyW-0.36, 0.62, 1.55)
	// Radiator rotary screen drum on right-rear engine deck.
	mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(bodyW*0.5-0.16, 3.06, -2.92), rotZ: math.Pi * 0.5}, 0.42, 0.42, 0.14, 16, true, true)
	// Top cooling louver grille.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, 3.39, -2.92)}, bodyW-0.68, 0.05, 1.15)
	// Vertical dark steel exhaust stack with angled rain tip.
	exX := bodyW*0.5 - 0.52
	mcmbnAddTubeSegment(slots.steel, mcmbnV(exX, 3.32, -2.55), mcmbnV(exX, 4.02, -2.55), 0.085, 0.075, 12, true, false)
	mcmbnAddTubeSegment(slots.steel, mcmbnV(exX, 4.02, -2.55), mcmbnV(exX+0.12, 4.14, -2.68), 0.075, 0.070, 12, false, true)
	// Air intake pre-cleaner stack on left-rear.
	mcmbnAddTubeSegment(slots.steel, mcmbnV(-exX, 3.32, -2.55), mcmbnV(-exX, 3.82, -2.55), 0.07, 0.07, 10, true, true)
	mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(-exX, 3.86, -2.55)}, 0.14, 0.12, 0.14, 12, true, true)

	// 4. Rear Straw Chopper & Spreader Hood.
	hoodDepth := 0.72
	if style == "corn" || style == "tracked" {
		hoodDepth = 0.92
	}
	mcmbnAddTaperBox(slots.steel, mcmbnXform{pos: mcmbnV(0, 1.65, -3.65-hoodDepth*0.45)}, bodyW-0.44, hoodDepth, bodyW-0.66, hoodDepth*0.65, 1.05, 0, 0.12)
	// Twin under-hood residue spreader discs.
	for _, s := range []float64{-0.52, 0.52} {
		mcmbnAddCylinder(slots.accent, mcmbnXform{pos: mcmbnV(s, 1.12, -3.72-hoodDepth*0.35)}, 0.34, 0.34, 0.06, 12, true, true)
	}
	// Rear bumper bar & taillights.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, 1.18, -3.68-hoodDepth*0.72)}, bodyW-0.30, 0.12, 0.14)
	for _, s := range []float64{-1.0, 1.0} {
		mcmbnAddBox(slots.beacon, mcmbnXform{pos: mcmbnV(s*(bodyW*0.5-0.32), 1.32, -3.74-hoodDepth*0.72)}, 0.24, 0.10, 0.06)
	}

	// 5. Open Top Grain Hopper (Grain Tank) + Golden Harvested Grain Mound.
	hopW := bodyW - 0.16
	hopZCenter := -0.58
	hopD := 3.05
	hopBaseY := 2.98
	hopWallH := 0.78
	if style == "tracked" {
		hopWallH = 0.88
	}
	// Four flared sheet-metal hopper extension walls.
	// Front & back walls.
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, hopBaseY+hopWallH*0.5, hopZCenter+hopD*0.5+0.06), rotX: 0.16}, hopW+0.12, hopWallH, 0.07)
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, hopBaseY+hopWallH*0.5, hopZCenter-hopD*0.5-0.06), rotX: -0.16}, hopW+0.12, hopWallH, 0.07)
	// Left & right walls.
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(-hopW*0.5-0.06, hopBaseY+hopWallH*0.5, hopZCenter), rotZ: 0.16}, 0.07, hopWallH, hopD+0.12)
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(hopW*0.5+0.06, hopBaseY+hopWallH*0.5, hopZCenter), rotZ: -0.16}, 0.07, hopWallH, hopD+0.12)

	// Accent top rim lip and internal filling cross-auger tube.
	mcmbnAddBox(slots.accent, mcmbnXform{pos: mcmbnV(0, hopBaseY+hopWallH+0.02, hopZCenter+hopD*0.5+0.12)}, hopW+0.26, 0.06, 0.09)
	mcmbnAddBox(slots.accent, mcmbnXform{pos: mcmbnV(0, hopBaseY+hopWallH+0.02, hopZCenter-hopD*0.5-0.12)}, hopW+0.26, 0.06, 0.09)
	mcmbnAddBox(slots.accent, mcmbnXform{pos: mcmbnV(-hopW*0.5-0.12, hopBaseY+hopWallH+0.02, hopZCenter)}, 0.09, 0.06, hopD+0.26)
	mcmbnAddBox(slots.accent, mcmbnXform{pos: mcmbnV(hopW*0.5+0.12, hopBaseY+hopWallH+0.02, hopZCenter)}, 0.09, 0.06, hopD+0.26)
	mcmbnAddTubeSegment(slots.steel, mcmbnV(-hopW*0.42, hopBaseY+hopWallH-0.12, hopZCenter), mcmbnV(hopW*0.42, hopBaseY+hopWallH-0.12, hopZCenter), 0.08, 0.08, 10, true, true)

	// Sculpted golden harvested grain mound inside the open hopper.
	mcmbnAddGrainMound(slots.grain, rng, mcmbnV(0, hopBaseY+0.14, hopZCenter), hopW*0.92, hopD*0.92, hopWallH*0.76)

	// 6. Elevated Panoramic Glass Cab.
	cabW := 1.78
	if style == "corn" || style == "tracked" {
		cabW = 1.94
	}
	cabZ := 1.88
	cabD := 1.48
	cabFloorY := 2.08
	cabH := 1.42
	// Cab floor platform & front deck step.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, cabFloorY-0.08, cabZ)}, cabW+0.42, 0.16, cabD+0.35)
	// Lower cab cowling skirt.
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, cabFloorY+0.18, cabZ)}, cabW, 0.36, cabD)
	// Panoramic tinted glass core (forward-raked frustum).
	mcmbnAddTaperBox(slots.glass, mcmbnXform{pos: mcmbnV(0, cabFloorY+0.36+cabH*0.36, cabZ+0.04)},
		cabW-0.06, cabD-0.08, cabW-0.16, cabD-0.28, cabH*0.72, 0, -0.10)

	// Structural dark steel A/B/C window pillars around the panoramic glass.
	pillarBotY := cabFloorY + 0.34
	pillarTopY := cabFloorY + 0.36 + cabH*0.72
	for _, sx := range []float64{-1.0, 1.0} {
		// Front A-pillars (raked).
		mcmbnAddTubeSegment(slots.steel,
			mcmbnV(sx*(cabW*0.5-0.02), pillarBotY, cabZ+cabD*0.5-0.02),
			mcmbnV(sx*(cabW*0.5-0.07), pillarTopY, cabZ+cabD*0.5-0.18),
			0.045, 0.042, 8, true, true)
		// Rear C-pillars.
		mcmbnAddTubeSegment(slots.steel,
			mcmbnV(sx*(cabW*0.5-0.02), pillarBotY, cabZ-cabD*0.5+0.04),
			mcmbnV(sx*(cabW*0.5-0.07), pillarTopY, cabZ-cabD*0.5+0.08),
			0.055, 0.050, 8, true, true)
		// Side mirrors on extended brackets.
		mirBase := mcmbnV(sx*(cabW*0.5), pillarTopY-0.16, cabZ+cabD*0.32)
		mirTip := mcmbnV(sx*(cabW*0.5+0.36), pillarTopY-0.18, cabZ+cabD*0.42)
		mcmbnAddTubeSegment(slots.steel, mirBase, mirTip, 0.022, 0.022, 6, true, true)
		mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(mirTip.x, mirTip.y-0.12, mirTip.z)}, 0.06, 0.28, 0.14)
	}

	// Sculpted cab roof canopy with overhanging brow.
	roofY := pillarTopY + 0.12
	mcmbnAddTaperBox(slots.paint, mcmbnXform{pos: mcmbnV(0, roofY, cabZ-0.02)}, cabW+0.12, cabD+0.04, cabW-0.12, cabD-0.22, 0.22, 0, -0.04)
	mcmbnAddBox(slots.accent, mcmbnXform{pos: mcmbnV(0, roofY-0.04, cabZ+cabD*0.5+0.02)}, cabW+0.08, 0.06, 0.14)

	// 7. Cab Roof Work Floodlights & Rotating Amber Beacons.
	lightCount := 4
	if style == "tracked" {
		lightCount = 6
	}
	for i := 0; i < lightCount; i++ {
		t := 0.0
		if lightCount > 1 {
			t = (float64(i)/float64(lightCount-1))*2.0 - 1.0
		}
		lx := t * (cabW * 0.40)
		lz := cabZ + cabD*0.5 + 0.06
		mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(lx, roofY-0.02, lz-0.03)}, 0.17, 0.10, 0.08)
		mcmbnAddBox(slots.light, mcmbnXform{pos: mcmbnV(lx, roofY-0.02, lz+0.015)}, 0.14, 0.075, 0.03)
	}
	// Twin cab roof amber warning beacons.
	for _, s := range []float64{-1.0, 1.0} {
		bx := s * (cabW*0.5 - 0.18)
		bz := cabZ - 0.15
		mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(bx, roofY+0.18, bz)}, 0.035, 0.035, 0.14, 8, true, true)
		mcmbnAddCylinder(slots.beacon, mcmbnXform{pos: mcmbnV(bx, roofY+0.32, bz)}, 0.075, 0.062, 0.16, 12, true, true)
	}
	// Rear engine deck beacon on corn & tracked styles.
	if style == "corn" || style == "tracked" {
		mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(0, 3.48, -3.45)}, 0.03, 0.03, 0.16, 8, true, true)
		mcmbnAddCylinder(slots.beacon, mcmbnXform{pos: mcmbnV(0, 3.62, -3.45)}, 0.07, 0.058, 0.15, 12, true, true)
	}

	// 8. Side Cab Access Ladder & Handrails (+ Rear Service Ladder).
	mcmbnAddLadder(slots, mcmbnV(-(cabW*0.5+0.26), 0.42, cabZ+0.32), 1.72, 0.42, 6, 0)
	// Upper platform safety handrail along cab left deck.
	mcmbnAddTubeSegment(slots.accent, mcmbnV(-(cabW*0.5+0.18), cabFloorY+0.02, cabZ+0.55), mcmbnV(-(cabW*0.5+0.18), cabFloorY+0.92, cabZ+0.55), 0.022, 0.022, 6, true, true)
	mcmbnAddTubeSegment(slots.accent, mcmbnV(-(cabW*0.5+0.18), cabFloorY+0.02, cabZ-0.45), mcmbnV(-(cabW*0.5+0.18), cabFloorY+0.92, cabZ-0.45), 0.022, 0.022, 6, true, true)
	mcmbnAddTubeSegment(slots.accent, mcmbnV(-(cabW*0.5+0.18), cabFloorY+0.92, cabZ+0.55), mcmbnV(-(cabW*0.5+0.18), cabFloorY+0.92, cabZ-0.45), 0.022, 0.022, 6, true, true)

	// Rear access ladder on tracked and grain styles.
	if style == "tracked" || style == "grain" {
		mcmbnAddLadder(slots, mcmbnV(-bodyW*0.5+0.38, 0.55, -3.72-hoodDepth*0.68), 2.55, 0.44, 8, math.Pi*0.5)
	}

	// 9. Side Grain Unloading Auger Pipe (stowed along left flank or swung outward).
	augerPivot := mcmbnV(-(bodyW*0.5 + 0.10), 2.94, 0.62)
	// Pivot turret housing.
	mcmbnAddCylinder(slots.steel, mcmbnXform{pos: augerPivot}, 0.24, 0.22, 0.36, 14, true, true)
	augerLen := 4.45
	if style == "tracked" {
		augerLen = 5.15
	}
	if augerOut {
		// Swung ~74 deg outward to the left (-X) and pitched slightly upward.
		yaw := 74.0 * math.Pi / 180.0
		pitch := 11.0 * math.Pi / 180.0
		dx := -math.Sin(yaw) * math.Cos(pitch) * augerLen
		dy := math.Sin(pitch) * augerLen
		dz := -math.Cos(yaw) * math.Cos(pitch) * augerLen
		augerTip := mcmbnAdd(augerPivot, mcmbnV(dx, dy, dz))
		mcmbnAddTubeSegment(slots.paint, augerPivot, augerTip, 0.16, 0.15, 14, true, true)
		// Articulated downward rubber discharge boot at tip.
		bootEnd := mcmbnAdd(augerTip, mcmbnV(-0.14, -0.58, 0))
		mcmbnAddTubeSegment(slots.rubber, augerTip, bootEnd, 0.16, 0.19, 12, true, true)
		// Hydraulic swing actuator cylinder.
		mcmbnAddTubeSegment(slots.steel,
			mcmbnV(-(bodyW*0.5-0.05), 2.66, 0.05),
			mcmbnAdd(augerPivot, mcmbnV(dx*0.32, dy*0.32-0.12, dz*0.32)),
			0.055, 0.042, 8, true, true)
	} else {
		// Stowed neatly back along the left side of the body.
		augerTip := mcmbnV(augerPivot.x-0.06, augerPivot.y+0.12, augerPivot.z-augerLen)
		mcmbnAddTubeSegment(slots.paint, augerPivot, augerTip, 0.16, 0.15, 14, true, true)
		// Downturned rubber discharge boot.
		bootEnd := mcmbnAdd(augerTip, mcmbnV(0, -0.44, -0.10))
		mcmbnAddTubeSegment(slots.rubber, augerTip, bootEnd, 0.16, 0.18, 12, true, true)
		// Rear auger rest cradle bracket.
		mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(augerPivot.x+0.04, augerPivot.y-0.12, -2.65)}, 0.34, 0.18, 0.24)
	}

	// 10. Sloped Dark Steel Feeder House Throat + Twin Lift Cylinders.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, 1.46, 2.38), rotX: 0.30}, 1.54, 0.88, 1.98)
	// Top access cover plate on feeder house.
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, 1.92, 2.35), rotX: 0.30}, 1.38, 0.08, 1.42)
	// Twin hydraulic header lift cylinders under feeder house.
	for _, s := range []float64{-0.62, 0.62} {
		mcmbnAddTubeSegment(slots.steel, mcmbnV(s, 0.94, 1.62), mcmbnV(s, 1.24, 2.78), 0.065, 0.050, 8, true, true)
	}
}

// mcmbnAddLadder builds a steel ladder with vertical side rails and horizontal rungs.
// rotY=0 faces left (-X); rotY=pi/2 faces rear (-Z).
func mcmbnAddLadder(slots *mcmbnMatSlots, base mcmbnVec3, height, width float64, rungs int, rotY float64) {
	xf := mcmbnXform{pos: base, rotY: rotY}
	hw := width * 0.5
	// Two vertical rails.
	mcmbnAddTubeSegment(slots.steel, xf.applyPoint(mcmbnV(0, 0, -hw)), xf.applyPoint(mcmbnV(0, height, -hw)), 0.022, 0.022, 6, true, true)
	mcmbnAddTubeSegment(slots.steel, xf.applyPoint(mcmbnV(0, 0, hw)), xf.applyPoint(mcmbnV(0, height, hw)), 0.022, 0.022, 6, true, true)
	for i := 0; i < rungs; i++ {
		ry := (float64(i) + 0.5) * (height / float64(rungs))
		mcmbnAddTubeSegment(slots.steel, xf.applyPoint(mcmbnV(0, ry, -hw)), xf.applyPoint(mcmbnV(0, ry, hw)), 0.016, 0.016, 6, true, true)
	}
}

// mcmbnAddGrainMound builds a faceted golden grain pile inside the open grain tank with deterministic ripples.
func mcmbnAddGrainMound(sub *mcmbnSubmesh, rng *mcmbnRNG, center mcmbnVec3, w, d, peakH float64) {
	nx, nz := 10, 12
	grid := make([][]mcmbnVec3, nx+1)
	p1 := rng.rangeF(0, 2*math.Pi)
	p2 := rng.rangeF(0, 2*math.Pi)

	for ix := 0; ix <= nx; ix++ {
		grid[ix] = make([]mcmbnVec3, nz+1)
		ux := float64(ix)/float64(nx)*2.0 - 1.0
		for iz := 0; iz <= nz; iz++ {
			uz := float64(iz)/float64(nz)*2.0 - 1.0
			// Smooth dome falloff to 0 at tank edges.
			falloff := math.Max(0, (1.0-ux*ux)*(1.0-uz*uz))
			h := peakH * math.Pow(falloff, 0.65)
			if falloff > 0.05 {
				ripple := 0.035 * math.Sin(ux*4.5+p1) * math.Cos(uz*5.0+p2) * falloff
				h += ripple
			}
			grid[ix][iz] = mcmbnV(
				center.x+ux*w*0.5,
				center.y+h,
				center.z+uz*d*0.5,
			)
		}
	}

	for ix := 0; ix < nx; ix++ {
		u0 := float64(ix) / float64(nx)
		u1 := float64(ix+1) / float64(nx)
		for iz := 0; iz < nz; iz++ {
			v0 := float64(iz) / float64(nz)
			v1 := float64(iz+1) / float64(nz)
			// Order vertices for +Y upward normal: (ix,iz+1) -> (ix+1,iz+1) -> (ix+1,iz) -> (ix,iz).
			sub.addFlatQuad(grid[ix][iz+1], grid[ix+1][iz+1], grid[ix+1][iz], grid[ix][iz], u0, v0, u1, v1)
		}
	}
}

// mcmbnAddGrainHeader constructs a wide grain cutting platform with spiral intake auger,
// sickle cutterbar, crop dividers, and a 6-bat rotating pickup reel with tines.
func mcmbnAddGrainHeader(slots *mcmbnMatSlots, headerW float64, isDraper bool) {
	zBack := 3.18
	zFront := 4.26
	troughD := zFront - zBack
	floorY := 0.34
	backH := 0.84

	// Dark steel header trough floor and painted back shield wall.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, floorY, (zBack+zFront)*0.5)}, headerW, 0.09, troughD)
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, floorY+backH*0.5, zBack)}, headerW, backH, 0.10)
	// Top beam across header back.
	mcmbnAddBox(slots.accent, mcmbnXform{pos: mcmbnV(0, floorY+backH+0.05, zBack+0.04)}, headerW+0.04, 0.10, 0.16)

	// Side end-plates and pointed crop divider shields.
	for _, s := range []float64{-1.0, 1.0} {
		ex := s * (headerW*0.5 + 0.04)
		mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(ex, floorY+0.40, (zBack+zFront)*0.5)}, 0.08, 0.80, troughD+0.12)
		// Forward-pointing torpedo crop divider cone.
		mcmbnAddTubeSegment(slots.accent,
			mcmbnV(ex, floorY+0.14, zFront+0.02),
			mcmbnV(ex+s*0.04, floorY+0.06, zFront+0.78),
			0.11, 0.025, 10, true, true)
	}

	// Leading-edge sickle cutterbar and evenly spaced knife guards.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, floorY-0.02, zFront+0.06)}, headerW+0.02, 0.055, 0.14)
	guardCount := int(headerW * 3.5)
	for i := 0; i < guardCount; i++ {
		gx := -headerW*0.49 + (headerW*0.98)*float64(i)/float64(guardCount-1)
		mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(gx, floorY-0.02, zFront+0.16)}, 0.035, 0.032, 0.12)
	}

	if isDraper {
		// Flat rubber left/right draper conveyor belts feeding a central feed drum.
		beltW := (headerW - 1.50) * 0.5
		for _, s := range []float64{-1.0, 1.0} {
			bx := s * (0.75 + beltW*0.5)
			mcmbnAddBox(slots.rubber, mcmbnXform{pos: mcmbnV(bx, floorY+0.06, (zBack+zFront)*0.5+0.04)}, beltW, 0.04, troughD*0.76)
			// Slatted rubber conveyor cleats.
			cleats := 9
			for c := 0; c < cleats; c++ {
				cx := bx - beltW*0.45 + beltW*0.90*float64(c)/float64(cleats-1)
				mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(cx, floorY+0.085, (zBack+zFront)*0.5+0.04)}, 0.03, 0.02, troughD*0.72)
			}
		}
		// Central intake feed drum.
		mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(0, floorY+0.30, zBack+0.42), rotZ: math.Pi * 0.5}, 0.24, 0.24, 1.48, 16, true, true)
	} else {
		// Full-width spiral intake auger drum with helical flighting ribs.
		augerY := floorY + 0.34
		augerZ := zBack + 0.44
		mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(0, augerY, augerZ), rotZ: math.Pi * 0.5}, 0.20, 0.20, headerW-0.16, 16, true, true)
		flights := 18
		for f := 0; f < flights; f++ {
			fx := -(headerW * 0.46) + (headerW*0.92)*float64(f)/float64(flights-1)
			if math.Abs(fx) < 0.65 {
				continue // central retractable finger zone
			}
			mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(fx, augerY, augerZ), rotZ: math.Pi * 0.5}, 0.30, 0.30, 0.035, 14, true, true)
		}
	}

	// 6-Bat Rotating Pickup Reel suspended ahead of the trough on hydraulic lift arms.
	reelY := 1.24
	reelZ := zFront - 0.14
	reelR := 0.54
	reelW := headerW - 0.18

	// Reel support arms (2 for grain, 3 with center split arm for wide tracked draper).
	armXs := []float64{-(headerW*0.5 + 0.02), headerW*0.5 + 0.02}
	if isDraper {
		armXs = append(armXs, 0.0)
	}
	for _, ax := range armXs {
		mcmbnAddTubeSegment(slots.steel,
			mcmbnV(ax, floorY+backH-0.06, zBack+0.06),
			mcmbnV(ax, reelY, reelZ),
			0.055, 0.048, 8, true, true)
	}

	// Central reel drive shaft.
	mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(0, reelY, reelZ), rotZ: math.Pi * 0.5}, 0.085, 0.085, reelW, 12, true, true)

	// Radial spider-spoke hubs along the reel width.
	spokeCount := 5
	if isDraper {
		spokeCount = 6
	}
	for s := 0; s < spokeCount; s++ {
		sx := -reelW*0.48 + reelW*0.96*float64(s)/float64(spokeCount-1)
		for b := 0; b < 6; b++ {
			ang := 2.0 * math.Pi * float64(b) / 6.0
			tip := mcmbnV(sx, reelY+math.Cos(ang)*reelR, reelZ+math.Sin(ang)*reelR)
			mcmbnAddTubeSegment(slots.accent, mcmbnV(sx, reelY, reelZ), tip, 0.022, 0.018, 6, true, true)
		}
	}

	// 6 Horizontal painted-accent reel bat bars + rows of dark steel pickup tines.
	tinesPerBat := int(reelW * 3.0)
	for b := 0; b < 6; b++ {
		ang := 2.0 * math.Pi * float64(b) / 6.0
		by := reelY + math.Cos(ang)*reelR
		bz := reelZ + math.Sin(ang)*reelR
		mcmbnAddCylinder(slots.accent, mcmbnXform{pos: mcmbnV(0, by, bz), rotZ: math.Pi * 0.5}, 0.028, 0.028, reelW, 8, true, true)
		// Downward-hanging pickup tines along each bat.
		for ti := 0; ti < tinesPerBat; ti++ {
			tx := -reelW*0.48 + reelW*0.96*float64(ti)/float64(tinesPerBat-1)
			mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(tx, by-0.085, bz), rotX: 0.18}, 0.014, 0.15, 0.014)
		}
	}
}

// mcmbnAddCornHeader constructs a multi-row corn head with 9 pointed gathering snouts (8 row channels),
// snapping roll troughs, back trash-screen, and intake cross-auger.
func mcmbnAddCornHeader(slots *mcmbnMatSlots, headerW float64) {
	zBack := 3.16
	zFrameFront := 3.92
	floorY := 0.36
	backH := 0.96

	// Heavy rear frame box & elevated perforated trash-screen backstop.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, floorY+0.34, zBack+0.34)}, headerW, 0.68, 0.72)
	mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(0, floorY+backH*0.52, zBack)}, headerW, backH, 0.10)
	// Top trash-guard rail.
	mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(0, floorY+backH+0.14, zBack+0.04)}, headerW, 0.22, 0.06)

	// Horizontal intake cross-auger drum inside rear trough.
	mcmbnAddCylinder(slots.steel, mcmbnXform{pos: mcmbnV(0, floorY+0.36, zBack+0.44), rotZ: math.Pi * 0.5}, 0.19, 0.19, headerW-0.14, 14, true, true)

	// 9 Pointed conical/wedge corn gathering snouts forming 8 row channels.
	snoutCount := 9
	snoutSpan := headerW - 0.36
	rowPitch := snoutSpan / float64(snoutCount-1)

	for i := 0; i < snoutCount; i++ {
		sx := -snoutSpan*0.5 + float64(i)*rowPitch
		isOuter := i == 0 || i == snoutCount-1
		snoutW := rowPitch * 0.62
		if isOuter {
			snoutW = rowPitch * 0.50
		}

		// Rear sloped snout hood body (painted sheet-metal).
		mcmbnAddTaperBox(slots.paint, mcmbnXform{
			pos:  mcmbnV(sx, floorY+0.26, zFrameFront+0.36),
			rotX: math.Pi * 0.5,
		}, snoutW, 0.44, snoutW*0.34, 0.16, 0.92, 0, -0.10)

		// Forward-pointing tapered gathering snout nose tip (accent wear cone).
		mcmbnAddTubeSegment(slots.accent,
			mcmbnV(sx, floorY+0.20, zFrameFront+0.78),
			mcmbnV(sx, floorY+0.06, zFrameFront+1.36),
			snoutW*0.24, 0.028, 8, true, true)

		// Tall ear-saver side deflector ear on outer dividers.
		if isOuter {
			side := -1.0
			if i == snoutCount-1 {
				side = 1.0
			}
			mcmbnAddBox(slots.paint, mcmbnXform{pos: mcmbnV(sx+side*snoutW*0.42, floorY+0.62, zFrameFront+0.12)}, 0.06, 0.66, 0.92)
		}

		// Exposed dark steel snapping-roll & gathering-chain channel between adjacent snouts.
		if i < snoutCount-1 {
			chanX := sx + rowPitch*0.5
			mcmbnAddBox(slots.steel, mcmbnXform{pos: mcmbnV(chanX, floorY+0.08, zFrameFront+0.32)}, rowPitch*0.28, 0.08, 0.88)
			// Twin snapping rolls inside each row slot.
			for _, rs := range []float64{-0.06, 0.06} {
				mcmbnAddTubeSegment(slots.steel,
					mcmbnV(chanX+rs, floorY+0.14, zFrameFront-0.05),
					mcmbnV(chanX+rs, floorY+0.10, zFrameFront+0.72),
					0.036, 0.032, 6, true, true)
			}
		}
	}
}

func mcmbnMaterialPalette(style string, lit bool) [8]scenemodel.Material {
	var paintColor, accentColor [3]float32
	switch style {
	case "corn":
		// Classic crimson red body with cream-white trim.
		paintColor = [3]float32{0.68, 0.11, 0.10}
		accentColor = [3]float32{0.84, 0.82, 0.76}
	case "tracked":
		// Heavy-duty harvest yellow-gold with dark forest-green accent trim.
		paintColor = [3]float32{0.84, 0.64, 0.09}
		accentColor = [3]float32{0.16, 0.36, 0.16}
	default: // grain
		// Iconic agricultural green with bright harvest yellow trim.
		paintColor = [3]float32{0.13, 0.44, 0.14}
		accentColor = [3]float32{0.92, 0.74, 0.08}
	}

	lightColor := math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.85, W: 1.0}
	lightEmit := math3d.Vec3{}
	beaconColor := math3d.Vec4{X: 0.76, Y: 0.38, Z: 0.06, W: 1.0}
	beaconEmit := math3d.Vec3{}
	if lit {
		lightColor = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.84, W: 1.0}
		lightEmit = math3d.Vec3{X: 3.2, Y: 2.9, Z: 2.2}
		beaconColor = math3d.Vec4{X: 1.0, Y: 0.56, Z: 0.06, W: 1.0}
		beaconEmit = math3d.Vec3{X: 3.0, Y: 1.45, Z: 0.12}
	}

	return [8]scenemodel.Material{
		{
			Name:      "combine_paint",
			BaseColor: math3d.Vec4{X: paintColor[0], Y: paintColor[1], Z: paintColor[2], W: 1.0},
			Metallic:  0.22,
			Roughness: 0.36,
		},
		{
			Name:      "combine_accent",
			BaseColor: math3d.Vec4{X: accentColor[0], Y: accentColor[1], Z: accentColor[2], W: 1.0},
			Metallic:  0.18,
			Roughness: 0.38,
		},
		{
			Name:      "combine_steel",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			Metallic:  0.78,
			Roughness: 0.44,
		},
		{
			Name:        "combine_rubber",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: 0.09, Y: 0.095, Z: 0.10, W: 1.0},
			Metallic:    0.04,
			Roughness:   0.86,
		},
		{
			Name:      "combine_glass",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.18, W: 1.0},
			Metallic:  0.12,
			Roughness: 0.08,
		},
		{
			Name:      "combine_grain",
			BaseColor: math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.22, W: 1.0},
			Metallic:  0.0,
			Roughness: 0.88,
		},
		{
			Name:      "combine_light",
			BaseColor: lightColor,
			Emissive:  lightEmit,
			Metallic:  0.05,
			Roughness: 0.18,
		},
		{
			Name:      "combine_beacon",
			BaseColor: beaconColor,
			Emissive:  beaconEmit,
			Metallic:  0.05,
			Roughness: 0.20,
		},
	}
}

// mcmbnBuildScene constructs the procedural combine harvester scene, optionally scales requested axes,
// and grounds the mesh cleanly at y = 0.
func mcmbnBuildScene(opts mcmbnOptions) (*scenemodel.Built, mcmbnReport, error) {
	rng := mcmbnNewRNG(opts.Seed)
	slots := mcmbnNewMatSlots()

	mcmbnAddChassis(slots, rng, opts.Style, opts.Auger)
	switch opts.Style {
	case "corn":
		mcmbnAddCornHeader(slots, 6.80)
	case "tracked":
		mcmbnAddGrainHeader(slots, 8.40, true)
	default: // grain
		mcmbnAddGrainHeader(slots, 7.60, false)
	}

	// Measure raw canonical bounds.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range slots.all() {
		for _, v := range sub.positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	rawW := math.Max(rawMax[0]-rawMin[0], 1e-6)
	rawH := math.Max(rawMax[1]-rawMin[1], 1e-6)
	rawD := math.Max(rawMax[2]-rawMin[2], 1e-6)

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / rawD
	}

	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	for _, sub := range slots.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - rawMin[1]) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if sx != 1.0 || sy != 1.0 || sz != 1.0 {
				n := sub.normals[i]
				nn := mcmbnNorm(mcmbnV(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ))
				sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
			}
		}
	}

	palette := mcmbnMaterialPalette(opts.Style, opts.Lit)
	subs := slots.all()
	parts := make([]scenemodel.Part, 0, len(subs))
	matNames := make([]string, 0, len(subs))
	for i, sub := range subs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   palette[i],
		})
		matNames = append(matNames, palette[i].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("combine_harvester")
	if err := root.AddChild(node); err != nil {
		return nil, mcmbnReport{}, fmt.Errorf("gen mesh harvester: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"combine_harvester": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "combine_harvester",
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

	rep := mcmbnReport{
		Style:     opts.Style,
		Width:     mcmbnRound6(bMax[0] - bMin[0]),
		Height:    mcmbnRound6(bMax[1] - bMin[1]),
		Depth:     mcmbnRound6(bMax[2] - bMin[2]),
		Auger:     opts.Auger,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcmbnCleanVec3(bMin),
		BoundsMax: mcmbnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcmbnRound6(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mcmbnCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = mcmbnRound6(v[i])
	}
	return v
}

func mcmbnWriteGLB(outPath string, opts mcmbnOptions) (mcmbnReport, error) {
	built, rep, err := mcmbnBuildScene(opts)
	if err != nil {
		return mcmbnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcmbnReport{}, fmt.Errorf("gen mesh harvester: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcmbnReport{}, fmt.Errorf("gen mesh harvester: mkdir: %w", err)
	}
	if err := mcmbnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcmbnReport{}, fmt.Errorf("gen mesh harvester: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcmbnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshharvester-*.tmp")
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
