package meshan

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	manvfDefaultStyle = "blacksmith"
	manvfDefaultTools = true
	manvfDefaultLit   = true
	manvfDefaultSeed  = int64(1)
	manvfMinDim       = 0.2
	manvfMaxDim       = 20.0
)

var MeshanvilforgeCommand = &clikit.Command{
	Name:    "meshanvilforge",
	Summary: "Generate procedural blacksmith anvil crafting station GLBs (London-pattern oak-stump anvil, Dwarven runic stone-plinth anvil, and camp field anvil)",
	Define:  manvfDefine,
}

type manvfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tools  bool
	Lit    bool
	Seed   int64
}

type manvfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tools     bool       `json:"tools"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type manvfResult struct {
	clikit.Result
	manvfReport
}

func manvfStyles() []string {
	return []string{"blacksmith", "dwarven", "camp"}
}

func manvfDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "dwarven":
		return 1.40, 0.95, 1.08
	case "camp":
		return 1.05, 0.78, 0.88
	default: // blacksmith
		return 1.15, 0.85, 0.96
	}
}

func manvfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tools   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", manvfDefaultStyle,
		fmt.Sprintf("anvil forge station `style`: %s", strings.Join(manvfStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "overall X `width` in metres (0 uses style default; else in [0.2, 20])")
	fs.Float64Var(&depth, "depth", 0, "overall Z `depth` in metres (0 uses style default; else in [0.2, 20])")
	fs.Float64Var(&height, "height", 0, "overall Y `height` in metres (0 uses style default; else in [0.2, 20])")
	fs.BoolVar(&tools, "tools", manvfDefaultTools, "include blacksmith cross-peen hammer, iron tongs, and forged steel billet on the anvil face")
	fs.BoolVar(&lit, "lit", manvfDefaultLit, "enable glowing red-hot forged steel billet and forge ember accents")
	fs.Int64Var(&seed, "seed", manvfDefaultSeed, "deterministic PRNG `seed` for bark, coal, and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh anvilforge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh anvilforge needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "blacksmith", "dwarven", "camp":
		default:
			return clikit.Usagef("-style must be blacksmith, dwarven, or camp, got %q", style)
		}

		if err := manvfValidateDim("width", width); err != nil {
			return err
		}
		if err := manvfValidateDim("depth", depth); err != nil {
			return err
		}
		if err := manvfValidateDim("height", height); err != nil {
			return err
		}

		opts := manvfOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tools:  tools,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := manvfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := manvfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshanvilforge"},
			manvfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, tools=%t, lit=%t, size=%.3gx%.3gx%.3gm, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Tools, rep.Lit,
				rep.Width, rep.Depth, rep.Height,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func manvfValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < manvfMinDim || v > manvfMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%.1f, %.1f], got %v", name, manvfMinDim, manvfMaxDim, v)
	}
	return nil
}

// --- Deterministic PRNG (xorshift64*) ---

type manvfRNG struct {
	state uint64
}

func manvfNewRNG(seed int64) *manvfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &manvfRNG{state: s}
}

func (r *manvfRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *manvfRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *manvfRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Vector math ---

type manvfVec3 struct {
	x, y, z float64
}

func manvfV3(x, y, z float64) manvfVec3 { return manvfVec3{x, y, z} }

func (v manvfVec3) add(o manvfVec3) manvfVec3 { return manvfVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v manvfVec3) sub(o manvfVec3) manvfVec3 { return manvfVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v manvfVec3) mul(s float64) manvfVec3   { return manvfVec3{v.x * s, v.y * s, v.z * s} }
func (v manvfVec3) dot(o manvfVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v manvfVec3) cross(o manvfVec3) manvfVec3 {
	return manvfVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v manvfVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v manvfVec3) norm() manvfVec3 {
	l := v.len()
	if l < 1e-12 {
		return manvfVec3{0, 1, 0}
	}
	return manvfVec3{v.x / l, v.y / l, v.z / l}
}
func (v manvfVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// --- Submesh accumulator ---

type manvfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *manvfSubmesh) addVertex(p, n manvfVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *manvfSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *manvfSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *manvfSubmesh) addFlatQuad(p0, p1, p2, p3 manvfVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.addQuad(i0, i1, i2, i3)
}

func (sm *manvfSubmesh) addFlatTri(p0, p1, p2 manvfVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v1)
	i2 := sm.addVertex(p2, n, u2, v2)
	sm.addTri(i0, i1, i2)
}

func (sm *manvfSubmesh) transformBounds(shiftX, shiftY, shiftZ, sx, sy, sz float64) {
	invSX := 1.0 / math.Max(sx, 1e-6)
	invSY := 1.0 / math.Max(sy, 1e-6)
	invSZ := 1.0 / math.Max(sz, 1e-6)
	for i := range sm.positions {
		p := sm.positions[i]
		sm.positions[i] = math3d.Vec3{
			X: float32((float64(p.X) + shiftX) * sx),
			Y: float32((float64(p.Y) + shiftY) * sy),
			Z: float32((float64(p.Z) + shiftZ) * sz),
		}
		n := sm.normals[i]
		nv := manvfV3(float64(n.X)*invSX, float64(n.Y)*invSY, float64(n.Z)*invSZ).norm()
		sm.normals[i] = nv.to32()
	}
}

// --- Geometry primitives ---

func manvfAddBox(sm *manvfSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	sm.addFlatQuad(manvfV3(x0, y0, z1), manvfV3(x1, y0, z1), manvfV3(x1, y1, z1), manvfV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	sm.addFlatQuad(manvfV3(x1, y0, z0), manvfV3(x0, y0, z0), manvfV3(x0, y1, z0), manvfV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	sm.addFlatQuad(manvfV3(x1, y0, z1), manvfV3(x1, y0, z0), manvfV3(x1, y1, z0), manvfV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	sm.addFlatQuad(manvfV3(x0, y0, z0), manvfV3(x0, y0, z1), manvfV3(x0, y1, z1), manvfV3(x0, y1, z0), 0, 0, sz, sy)
	// +Y top
	sm.addFlatQuad(manvfV3(x0, y1, z1), manvfV3(x1, y1, z1), manvfV3(x1, y1, z0), manvfV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	sm.addFlatQuad(manvfV3(x0, y0, z0), manvfV3(x1, y0, z0), manvfV3(x1, y0, z1), manvfV3(x0, y0, z1), 0, 0, sx, sz)
}

// manvfAddOrientedBox adds a box centered at center with orthogonal unit axes ux, uy, uz and full sizes sx, sy, sz.
func manvfAddOrientedBox(sm *manvfSubmesh, center, ux, uy, uz manvfVec3, sx, sy, sz float64) {
	ux = ux.norm()
	uy = uy.norm()
	uz = ux.cross(uy).norm()
	uy = uz.cross(ux).norm()

	ex := ux.mul(sx * 0.5)
	ey := uy.mul(sy * 0.5)
	ez := uz.mul(sz * 0.5)

	c000 := center.sub(ex).sub(ey).sub(ez)
	c100 := center.add(ex).sub(ey).sub(ez)
	c110 := center.add(ex).add(ey).sub(ez)
	c010 := center.sub(ex).add(ey).sub(ez)
	c001 := center.sub(ex).sub(ey).add(ez)
	c101 := center.add(ex).sub(ey).add(ez)
	c111 := center.add(ex).add(ey).add(ez)
	c011 := center.sub(ex).add(ey).add(ez)

	sm.addFlatQuad(c001, c101, c111, c011, 0, 0, sx, sy) // +uz
	sm.addFlatQuad(c100, c000, c010, c110, 0, 0, sx, sy) // -uz
	sm.addFlatQuad(c101, c100, c110, c111, 0, 0, sz, sy) // +ux
	sm.addFlatQuad(c000, c001, c011, c010, 0, 0, sz, sy) // -ux
	sm.addFlatQuad(c011, c111, c110, c010, 0, 0, sx, sz) // +uy
	sm.addFlatQuad(c000, c100, c101, c001, 0, 0, sx, sz) // -uy
}

// manvfAddTaperedBox lofts between a bottom rectangle (y0, w0, d0) and top rectangle (y1, w1, d1).
func manvfAddTaperedBox(sm *manvfSubmesh, cx, cz, y0, y1, w0, d0, w1, d1 float64, capBot, capTop bool) {
	b0 := manvfV3(cx-w0*0.5, y0, cz+d0*0.5)
	b1 := manvfV3(cx+w0*0.5, y0, cz+d0*0.5)
	b2 := manvfV3(cx+w0*0.5, y0, cz-d0*0.5)
	b3 := manvfV3(cx-w0*0.5, y0, cz-d0*0.5)

	t0 := manvfV3(cx-w1*0.5, y1, cz+d1*0.5)
	t1 := manvfV3(cx+w1*0.5, y1, cz+d1*0.5)
	t2 := manvfV3(cx+w1*0.5, y1, cz-d1*0.5)
	t3 := manvfV3(cx-w1*0.5, y1, cz-d1*0.5)

	h := math.Abs(y1 - y0)
	sm.addFlatQuad(b0, b1, t1, t0, 0, 0, w0, h)
	sm.addFlatQuad(b1, b2, t2, t1, 0, 0, d0, h)
	sm.addFlatQuad(b2, b3, t3, t2, 0, 0, w0, h)
	sm.addFlatQuad(b3, b0, t0, t3, 0, 0, d0, h)
	if capTop {
		sm.addFlatQuad(t0, t1, t2, t3, 0, 0, w1, d1)
	}
	if capBot {
		sm.addFlatQuad(b3, b2, b1, b0, 0, 0, w0, d0)
	}
}

// manvfAddBeam adds a rectangular strut from p0 to p1 with thickness w (horizontal) and h (perpendicular).
func manvfAddBeam(sm *manvfSubmesh, p0, p1 manvfVec3, w, h float64) {
	delta := p1.sub(p0)
	length := delta.len()
	if length < 1e-6 {
		return
	}
	ux := delta.mul(1.0 / length)
	ref := manvfV3(0, 1, 0)
	if math.Abs(ux.dot(ref)) > 0.95 {
		ref = manvfV3(0, 0, 1)
	}
	uz := ux.cross(ref).norm()
	uy := uz.cross(ux).norm()
	center := p0.add(p1).mul(0.5)
	manvfAddOrientedBox(sm, center, ux, uy, uz, length, h, w)
}

// manvfAddTube adds a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func manvfAddTube(sm *manvfSubmesh, p0, p1 manvfVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	delta := p1.sub(p0)
	length := delta.len()
	if length < 1e-6 {
		return
	}
	dir := delta.mul(1.0 / length)
	ref := manvfV3(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = manvfV3(1, 0, 0)
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()

	slope := (r0 - r1) / length
	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := uAxis.mul(ca).add(vAxis.mul(sa))
		n := rad.add(dir.mul(slope)).norm()
		sm.addVertex(p0.add(rad.mul(r0)), n, u, 0)
		sm.addVertex(p1.add(rad.mul(r1)), n, u, length)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.addQuad(i0, i2, i3, i1)
	}
	if capEnds {
		if r0 > 1e-6 {
			n0 := dir.mul(-1)
			c0 := sm.addVertex(p0, n0, 0.5, 0.5)
			rStart := uint32(len(sm.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := uAxis.mul(ca).add(vAxis.mul(sa))
				sm.addVertex(p0.add(rad.mul(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sm.addTri(c0, rStart+uint32(i+1), rStart+uint32(i))
			}
		}
		if r1 > 1e-6 {
			c1 := sm.addVertex(p1, dir, 0.5, 0.5)
			rStart := uint32(len(sm.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := uAxis.mul(ca).add(vAxis.mul(sa))
				sm.addVertex(p1.add(rad.mul(r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				sm.addTri(c1, rStart+uint32(i), rStart+uint32(i+1))
			}
		}
	}
}

// manvfAddPolyPrism adds a vertical regular N-sided prism (flat-shaded) from y0 (r0) to y1 (r1).
func manvfAddPolyPrism(sm *manvfSubmesh, cx, cz, y0, y1, r0, r1, rotOffset float64, sides int, capBot, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	h := math.Abs(y1 - y0)
	botPts := make([]manvfVec3, sides)
	topPts := make([]manvfVec3, sides)
	for i := 0; i < sides; i++ {
		ang := rotOffset + float64(i)/float64(sides)*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		botPts[i] = manvfV3(cx+r0*ca, y0, cz+r0*sa)
		topPts[i] = manvfV3(cx+r1*ca, y1, cz+r1*sa)
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		sm.addFlatQuad(botPts[i], botPts[j], topPts[j], topPts[i], 0, 0, 1, h)
	}
	if capTop && r1 > 1e-6 {
		c := manvfV3(cx, y1, cz)
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			sm.addFlatTri(c, topPts[j], topPts[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	if capBot && r0 > 1e-6 {
		c := manvfV3(cx, y0, cz)
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			sm.addFlatTri(c, botPts[i], botPts[j], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

// manvfAddRingBand adds a flat-sided annular hoop/band around Y axis from y0 to y1 with inner radius rIn and outer radius rOut.
func manvfAddRingBand(sm *manvfSubmesh, cx, cz, y0, y1, rIn, rOut float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := manvfV3(cx+rOut*c0, y0, cz+rOut*s0)
		ob1 := manvfV3(cx+rOut*c1, y0, cz+rOut*s1)
		ot0 := manvfV3(cx+rOut*c0, y1, cz+rOut*s0)
		ot1 := manvfV3(cx+rOut*c1, y1, cz+rOut*s1)

		ib0 := manvfV3(cx+rIn*c0, y0, cz+rIn*s0)
		ib1 := manvfV3(cx+rIn*c1, y0, cz+rIn*s1)
		it0 := manvfV3(cx+rIn*c0, y1, cz+rIn*s0)
		it1 := manvfV3(cx+rIn*c1, y1, cz+rIn*s1)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// outer wall
		sm.addFlatQuad(ob0, ob1, ot1, ot0, u0, 0, u1, y1-y0)
		// inner wall
		sm.addFlatQuad(ib1, ib0, it0, it1, u0, 0, u1, y1-y0)
		// top rim
		sm.addFlatQuad(ot0, ot1, it1, it0, u0, 0, u1, rOut-rIn)
		// bottom rim
		sm.addFlatQuad(ib0, ib1, ob1, ob0, u0, 0, u1, rOut-rIn)
	}
}

// manvfAddEllipticalHorn lofts a smooth tapered conical horn along X from xStart to xEnd.
// The horn cross-section at each ring t in [0,1] is an ellipse centered at (x(t), cy(t), cz)
// with vertical half-axis ry(t) and lateral half-axis rz(t).
func manvfAddEllipticalHorn(sm *manvfSubmesh, xStart, xEnd, cz, cyStart, cyEnd, ryStart, ryEnd, rzStart, rzEnd float64, rings, segs int) {
	if rings < 2 {
		rings = 2
	}
	if segs < 8 {
		segs = 8
	}
	dirSign := 1.0
	if xEnd < xStart {
		dirSign = -1.0
	}

	ringVerts := make([][]manvfVec3, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		// Gentle quadratic taper for realistic forged horn profile.
		taper := 1.0 - 0.88*t - 0.12*t*t
		if taper < 0 {
			taper = 0
		}
		x := xStart + (xEnd-xStart)*t
		cy := cyStart + (cyEnd-cyStart)*math.Pow(t, 0.85)
		ry := ryEnd + (ryStart-ryEnd)*taper
		rz := rzEnd + (rzStart-rzEnd)*taper

		pts := make([]manvfVec3, segs)
		for s := 0; s < segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			pts[s] = manvfV3(x, cy+ry*math.Sin(ang), cz+rz*math.Cos(ang))
		}
		ringVerts[r] = pts
	}

	for r := 0; r < rings; r++ {
		u0 := float64(r) / float64(rings)
		u1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			p00 := ringVerts[r][s]
			p01 := ringVerts[r][ns]
			p11 := ringVerts[r+1][ns]
			p10 := ringVerts[r+1][s]
			if dirSign > 0 {
				sm.addFlatQuad(p00, p10, p11, p01, u0, float64(s)/float64(segs), u1, float64(s+1)/float64(segs))
			} else {
				sm.addFlatQuad(p00, p01, p11, p10, u0, float64(s)/float64(segs), u1, float64(s+1)/float64(segs))
			}
		}
	}

	// Cap tip
	tip := manvfV3(xEnd, cyEnd, cz)
	last := ringVerts[rings]
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		if dirSign > 0 {
			sm.addFlatTri(tip, last[ns], last[s], 0.5, 0.5, 1, 0, 0, 0)
		} else {
			sm.addFlatTri(tip, last[s], last[ns], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

// manvfAddFacetedRock adds a seed-perturbed angular chunk (used for forge coal and embers).
func manvfAddFacetedRock(sm *manvfSubmesh, center manvfVec3, rx, ry, rz float64, rng *manvfRNG) {
	latSegs := 4
	lonSegs := 6
	pts := make([][]manvfVec3, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		phi := float64(i)/float64(latSegs)*math.Pi - math.Pi*0.5
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]manvfVec3, lonSegs)
		for j := 0; j < lonSegs; j++ {
			theta := float64(j) / float64(lonSegs) * 2 * math.Pi
			jitter := rng.rangeFloat(0.76, 1.24)
			if i == 0 || i == latSegs {
				jitter = 0.95
			}
			row[j] = manvfV3(
				center.x+rx*cp*math.Cos(theta)*jitter,
				center.y+ry*sp*jitter,
				center.z+rz*cp*math.Sin(theta)*jitter,
			)
		}
		pts[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			nj := (j + 1) % lonSegs
			p00 := pts[i][j]
			p01 := pts[i][nj]
			p11 := pts[i+1][nj]
			p10 := pts[i+1][j]
			if i == 0 {
				sm.addFlatTri(p00, p11, p10, 0, 0, 1, 1, 0, 1)
			} else if i == latSegs-1 {
				sm.addFlatTri(p00, p01, p10, 0, 0, 1, 0, 0.5, 1)
			} else {
				sm.addFlatQuad(p00, p01, p11, p10, 0, 0, 1, 1)
			}
		}
	}
}

// --- Mesh set & materials ---

type manvfMeshSet struct {
	forgedSteel   *manvfSubmesh
	polishedSteel *manvfSubmesh
	wroughtIron   *manvfSubmesh
	oakTimber     *manvfSubmesh
	hickoryWood   *manvfSubmesh
	carvedGranite *manvfSubmesh
	gildedBronze  *manvfSubmesh
	quenchWater   *manvfSubmesh
	forgeCoal     *manvfSubmesh
	hotBillet     *manvfSubmesh
	emberGlow     *manvfSubmesh
}

func manvfNewMeshSet() *manvfMeshSet {
	return &manvfMeshSet{
		forgedSteel:   &manvfSubmesh{},
		polishedSteel: &manvfSubmesh{},
		wroughtIron:   &manvfSubmesh{},
		oakTimber:     &manvfSubmesh{},
		hickoryWood:   &manvfSubmesh{},
		carvedGranite: &manvfSubmesh{},
		gildedBronze:  &manvfSubmesh{},
		quenchWater:   &manvfSubmesh{},
		forgeCoal:     &manvfSubmesh{},
		hotBillet:     &manvfSubmesh{},
		emberGlow:     &manvfSubmesh{},
	}
}

func (ms *manvfMeshSet) all() []*manvfSubmesh {
	return []*manvfSubmesh{
		ms.forgedSteel,
		ms.polishedSteel,
		ms.wroughtIron,
		ms.oakTimber,
		ms.hickoryWood,
		ms.carvedGranite,
		ms.gildedBronze,
		ms.quenchWater,
		ms.forgeCoal,
		ms.hotBillet,
		ms.emberGlow,
	}
}

func manvfBuildMaterials(opts manvfOptions) map[string]scenemodel.Material {
	billetBase := math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.26, W: 1.0}
	billetEmit := math3d.Vec3{}
	billetRough := float32(0.46)
	billetMetal := float32(0.86)

	emberBase := math3d.Vec4{X: 0.14, Y: 0.12, Z: 0.11, W: 1.0}
	emberEmit := math3d.Vec3{}
	emberRough := float32(0.75)

	if opts.Lit {
		billetBase = math3d.Vec4{X: 0.96, Y: 0.30, Z: 0.05, W: 1.0}
		billetEmit = math3d.Vec3{X: 3.10, Y: 0.72, Z: 0.10}
		billetRough = 0.34
		billetMetal = 0.28

		emberBase = math3d.Vec4{X: 1.00, Y: 0.62, Z: 0.16, W: 1.0}
		emberEmit = math3d.Vec3{X: 4.20, Y: 1.65, Z: 0.28}
		emberRough = 0.24
	}

	return map[string]scenemodel.Material{
		"forged_steel": {
			Name:      "forged_steel",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.88,
		},
		"polished_steel": {
			Name:      "polished_steel",
			BaseColor: math3d.Vec4{X: 0.70, Y: 0.73, Z: 0.76, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.94,
		},
		"wrought_iron": {
			Name:      "wrought_iron",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.15, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.82,
		},
		"oak_timber": {
			Name:      "oak_timber",
			BaseColor: math3d.Vec4{X: 0.32, Y: 0.22, Z: 0.13, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.02,
		},
		"hickory_wood": {
			Name:      "hickory_wood",
			BaseColor: math3d.Vec4{X: 0.52, Y: 0.36, Z: 0.20, W: 1.0},
			Roughness: 0.66,
			Metallic:  0.02,
		},
		"carved_granite": {
			Name:      "carved_granite",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.37, Z: 0.39, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.04,
		},
		"gilded_bronze": {
			Name:      "gilded_bronze",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.22, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.90,
		},
		"quench_water": {
			Name:      "quench_water",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.18, Z: 0.22, W: 1.0},
			Roughness: 0.12,
			Metallic:  0.08,
		},
		"forge_coal": {
			Name:      "forge_coal",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
			Roughness: 0.92,
			Metallic:  0.05,
		},
		"hot_billet": {
			Name:      "hot_billet",
			BaseColor: billetBase,
			Emissive:  billetEmit,
			Roughness: billetRough,
			Metallic:  billetMetal,
		},
		"ember_glow": {
			Name:      "ember_glow",
			BaseColor: emberBase,
			Emissive:  emberEmit,
			Roughness: emberRough,
			Metallic:  0.10,
		},
	}
}

// --- Shared anvil and tool builders ---

// manvfAddLondonAnvil builds a classic forged-steel London-pattern anvil resting on baseY, centered at (cx, cz).
// Returns the Y coordinate of the hardened top face.
func manvfAddLondonAnvil(ms *manvfMeshSet, cx, baseY, cz, scale float64) float64 {
	s := scale
	// 1. Flared bolted foot with central arch recess.
	footH := 0.055 * s
	footW := 0.36 * s
	footD := 0.22 * s
	manvfAddTaperedBox(ms.forgedSteel, cx, cz, baseY, baseY+footH, footW, footD, footW*0.86, footD*0.84, true, true)

	// Corner mounting flanges & forged bolts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := cx + sx*footW*0.44
			bz := cz + sz*footD*0.42
			manvfAddBox(ms.forgedSteel, bx, baseY+0.018*s, bz, 0.055*s, 0.036*s, 0.048*s)
			// Hold-down iron staple / spike over the foot flange.
			manvfAddPolyPrism(ms.wroughtIron, bx, bz, baseY+0.036*s, baseY+0.058*s, 0.014*s, 0.013*s, 0, 6, false, true)
		}
	}

	// Side clamping U-staples straddling the waist base.
	for _, sz := range []float64{-1, 1} {
		szPos := cz + sz*(footD*0.48)
		manvfAddBox(ms.wroughtIron, cx, baseY+0.046*s, szPos, 0.095*s, 0.018*s, 0.022*s)
		manvfAddBox(ms.wroughtIron, cx-0.040*s, baseY+0.022*s, szPos, 0.018*s, 0.048*s, 0.022*s)
		manvfAddBox(ms.wroughtIron, cx+0.040*s, baseY+0.022*s, szPos, 0.018*s, 0.048*s, 0.022*s)
	}

	// 2. Sculpted hourglass waist (two-stage loft: narrowing to narrowest neck, then flaring to chest).
	waistMidY := baseY + 0.145*s
	chestY := baseY + 0.225*s
	manvfAddTaperedBox(ms.forgedSteel, cx, cz, baseY+footH, waistMidY, footW*0.76, footD*0.74, 0.22*s, 0.115*s, false, false)
	manvfAddTaperedBox(ms.forgedSteel, cx, cz, waistMidY, chestY, 0.22*s, 0.115*s, 0.34*s, 0.165*s, false, true)

	// Decorative forged boss / handling hole ring on front and back of waist.
	for _, sz := range []float64{-1, 1} {
		manvfAddBox(ms.wroughtIron, cx, waistMidY, cz+sz*0.060*s, 0.036*s, 0.036*s, 0.012*s)
	}

	// 3. Upper body block & cantilevered stepped heel (+X is heel, -X is bick horn).
	bodyTopY := baseY + 0.305*s
	bodyW := 0.44 * s
	bodyD := 0.172 * s
	bodyCX := cx + 0.035*s
	manvfAddTaperedBox(ms.forgedSteel, bodyCX, cz, chestY, bodyTopY, 0.36*s, 0.160*s, bodyW, bodyD, true, true)

	// Tapered cantilevered heel extension (+X).
	heelStartX := bodyCX + bodyW*0.5
	heelLen := 0.14 * s
	heelCX := heelStartX + heelLen*0.5 - 0.01*s
	manvfAddTaperedBox(ms.forgedSteel, heelCX, cz, bodyTopY-0.062*s, bodyTopY, heelLen*0.75, bodyD*0.86, heelLen, bodyD*0.98, true, true)

	// 4. Hardened polished steel top face plate spanning body + heel.
	faceH := 0.024 * s
	faceY0 := bodyTopY
	faceY1 := bodyTopY + faceH
	faceMinX := bodyCX - bodyW*0.5
	faceMaxX := heelStartX + heelLen - 0.01*s
	faceW := faceMaxX - faceMinX
	faceCX := 0.5 * (faceMinX + faceMaxX)
	manvfAddTaperedBox(ms.polishedSteel, faceCX, cz, faceY0, faceY1, faceW, bodyD*1.02, faceW*0.985, bodyD*0.96, true, true)

	// Hardy hole (square recess) and pritchel hole (round recess) near the heel end of the face.
	hardyX := faceMaxX - 0.095*s
	pritchelX := faceMaxX - 0.042*s
	manvfAddBox(ms.wroughtIron, hardyX, faceY1+0.001*s, cz, 0.028*s, 0.004*s, 0.028*s)
	manvfAddPolyPrism(ms.wroughtIron, pritchelX, cz, faceY1-0.001*s, faceY1+0.003*s, 0.010*s, 0.010*s, 0, 10, false, true)

	// 5. Cutting table (step) between body and bick horn (-X).
	stepW := 0.075 * s
	stepCX := faceMinX - stepW*0.48
	stepTopY := faceY0 - 0.012*s
	manvfAddTaperedBox(ms.forgedSteel, stepCX, cz, chestY+0.01*s, stepTopY, stepW*0.85, bodyD*0.82, stepW, bodyD*0.88, true, true)
	manvfAddBox(ms.polishedSteel, stepCX, stepTopY+0.005*s, cz, stepW*0.92, 0.010*s, bodyD*0.84)

	// 6. Tapered conical bick horn extending toward -X.
	hornStartX := faceMinX - stepW*0.88
	hornEndX := hornStartX - 0.27*s
	manvfAddEllipticalHorn(
		ms.forgedSteel,
		hornStartX, hornEndX, cz,
		stepTopY-0.048*s, stepTopY-0.010*s,
		0.056*s, 0.009*s,
		0.058*s, 0.009*s,
		8, 14,
	)
	// Polished upper ridge along the bick horn.
	manvfAddTube(
		ms.polishedSteel,
		manvfV3(hornStartX-0.01*s, stepTopY-0.002*s, cz),
		manvfV3(hornEndX+0.012*s, stepTopY-0.006*s, cz),
		0.016*s, 0.007*s, 8, true,
	)

	return faceY1
}

// manvfAddDwarvenAnvil builds a massive double-horned dark-steel anvil with gilded bronze chevron inlays.
func manvfAddDwarvenAnvil(ms *manvfMeshSet, cx, baseY, cz, scale float64, lit bool) float64 {
	s := scale
	// 1. Heavy stepped dwarven foot with beveled buttresses.
	footH := 0.070 * s
	footW := 0.48 * s
	footD := 0.28 * s
	manvfAddTaperedBox(ms.forgedSteel, cx, cz, baseY, baseY+footH, footW, footD, footW*0.88, footD*0.86, true, true)

	// Corner anchor clamps + gilded bronze corner medallions.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := cx + sx*footW*0.46
			bz := cz + sz*footD*0.44
			manvfAddBox(ms.wroughtIron, bx, baseY+0.028*s, bz, 0.068*s, 0.056*s, 0.058*s)
			manvfAddPolyPrism(ms.gildedBronze, bx, bz, baseY+0.056*s, baseY+0.074*s, 0.018*s, 0.014*s, math.Pi/8, 8, false, true)
		}
	}

	// 2. Buttressed hourglass waist.
	waistMidY := baseY + 0.165*s
	chestY := baseY + 0.255*s
	manvfAddTaperedBox(ms.forgedSteel, cx, cz, baseY+footH, waistMidY, footW*0.78, footD*0.74, 0.30*s, 0.155*s, false, false)
	manvfAddTaperedBox(ms.forgedSteel, cx, cz, waistMidY, chestY, 0.30*s, 0.155*s, 0.46*s, 0.210*s, false, true)

	// Vertical angular buttress ribs on front/back.
	for _, sx := range []float64{-0.11 * s, 0.11 * s} {
		for _, sz := range []float64{-1, 1} {
			manvfAddBeam(
				ms.forgedSteel,
				manvfV3(cx+sx, baseY+footH, cz+sz*footD*0.38),
				manvfV3(cx+sx*1.15, chestY, cz+sz*0.105*s),
				0.032*s, 0.032*s,
			)
		}
	}

	// Gilded bronze chevron inlays on front & back waist faces.
	for _, sz := range []float64{-1, 1} {
		fz := cz + sz*0.088*s
		manvfAddBeam(ms.gildedBronze, manvfV3(cx-0.11*s, waistMidY+0.038*s, fz), manvfV3(cx, waistMidY-0.025*s, fz+sz*0.008*s), 0.016*s, 0.022*s)
		manvfAddBeam(ms.gildedBronze, manvfV3(cx+0.11*s, waistMidY+0.038*s, fz), manvfV3(cx, waistMidY-0.025*s, fz+sz*0.008*s), 0.016*s, 0.022*s)
		// Runic diamond core in center of chevron.
		runeMat := ms.gildedBronze
		if lit {
			runeMat = ms.emberGlow
		}
		manvfAddOrientedBox(
			runeMat,
			manvfV3(cx, waistMidY+0.015*s, fz+sz*0.010*s),
			manvfV3(0.7071, 0.7071, 0),
			manvfV3(-0.7071, 0.7071, 0),
			manvfV3(0, 0, 1),
			0.032*s, 0.032*s, 0.014*s,
		)
	}

	// 3. Massive upper anvil block with gilded bronze side bands.
	bodyTopY := baseY + 0.345*s
	bodyW := 0.50 * s
	bodyD := 0.220 * s
	manvfAddTaperedBox(ms.forgedSteel, cx, cz, chestY, bodyTopY, 0.45*s, 0.205*s, bodyW, bodyD, true, true)
	manvfAddBox(ms.gildedBronze, cx, bodyTopY-0.026*s, cz, bodyW*1.015, 0.018*s, bodyD*1.025)

	// Hardened polished face crown.
	faceH := 0.028 * s
	faceY1 := bodyTopY + faceH
	manvfAddTaperedBox(ms.polishedSteel, cx, cz, bodyTopY, faceY1, bodyW*1.01, bodyD*1.02, bodyW*0.97, bodyD*0.95, true, true)

	// Hardy & pritchel holes.
	manvfAddBox(ms.wroughtIron, cx+0.165*s, faceY1+0.001*s, cz, 0.032*s, 0.004*s, 0.032*s)
	manvfAddPolyPrism(ms.wroughtIron, cx-0.165*s, cz, faceY1-0.001*s, faceY1+0.003*s, 0.012*s, 0.012*s, 0, 10, false, true)

	// 4. Double opposed horns: left (-X) conical bick horn, right (+X) faceted pyramidal horn.
	leftRootX := cx - bodyW*0.49
	rightRootX := cx + bodyW*0.49
	// Gilded bronze collar rings at horn roots.
	manvfAddBox(ms.gildedBronze, leftRootX-0.010*s, bodyTopY-0.048*s, cz, 0.024*s, 0.110*s, bodyD*0.76)
	manvfAddBox(ms.gildedBronze, rightRootX+0.010*s, bodyTopY-0.048*s, cz, 0.024*s, 0.110*s, bodyD*0.76)

	// Left conical horn (-X).
	manvfAddEllipticalHorn(
		ms.forgedSteel,
		leftRootX-0.018*s, leftRootX-0.31*s, cz,
		bodyTopY-0.048*s, bodyTopY-0.004*s,
		0.062*s, 0.010*s,
		0.066*s, 0.010*s,
		8, 14,
	)
	manvfAddTube(
		ms.polishedSteel,
		manvfV3(leftRootX-0.02*s, bodyTopY+0.004*s, cz),
		manvfV3(leftRootX-0.29*s, bodyTopY-0.002*s, cz),
		0.016*s, 0.007*s, 8, true,
	)

	// Right faceted pyramidal horn (+X, 4-sided diamond/square profile).
	manvfAddEllipticalHorn(
		ms.forgedSteel,
		rightRootX+0.018*s, rightRootX+0.29*s, cz,
		bodyTopY-0.046*s, bodyTopY-0.004*s,
		0.064*s, 0.012*s,
		0.070*s, 0.014*s,
		6, 4,
	)
	manvfAddBeam(
		ms.polishedSteel,
		manvfV3(rightRootX+0.02*s, bodyTopY+0.004*s, cz),
		manvfV3(rightRootX+0.27*s, bodyTopY-0.002*s, cz),
		0.028*s, 0.014*s,
	)

	return faceY1
}

// manvfAddTools places the blacksmith cross-peen hammer, articulated iron tongs, and hot forged steel billet on the anvil face.
func manvfAddTools(ms *manvfMeshSet, cx, faceY, cz, scale float64, lit bool) {
	s := scale

	// 1. Hot forged steel billet / rough blade blank resting diagonally across the anvil face.
	billetCenter := manvfV3(cx+0.02*s, faceY+0.011*s, cz-0.005*s)
	bDir := manvfV3(0.94, 0, -0.34).norm()
	bUp := manvfV3(0, 1, 0)
	bSide := bDir.cross(bUp).norm()
	manvfAddOrientedBox(ms.hotBillet, billetCenter, bDir, bUp, bSide, 0.22*s, 0.020*s, 0.042*s)
	// Tapered glowing forged blade tip.
	tipCenter := billetCenter.add(bDir.mul(0.125 * s))
	manvfAddOrientedBox(ms.hotBillet, tipCenter, bDir, bUp, bSide, 0.055*s, 0.014*s, 0.028*s)
	if lit {
		// Incandescent white-orange core along the worked section of the billet.
		coreCenter := billetCenter.add(bDir.mul(0.055 * s)).add(manvfV3(0, 0.004*s, 0))
		manvfAddOrientedBox(ms.emberGlow, coreCenter, bDir, bUp, bSide, 0.105*s, 0.016*s, 0.024*s)
	}

	// 2. Blacksmith iron tongs gripping the rear end of the billet.
	gripPt := billetCenter.sub(bDir.mul(0.10 * s))
	pivotPt := gripPt.sub(bDir.mul(0.055 * s)).add(manvfV3(0, 0.004*s, 0))
	// Rivet boss at pivot.
	manvfAddPolyPrism(ms.wroughtIron, pivotPt.x, pivotPt.z, pivotPt.y-0.012*s, pivotPt.y+0.014*s, 0.014*s, 0.014*s, 0, 8, true, true)
	// Twin curved jaws clamping the billet.
	for _, side := range []float64{-1, 1} {
		jawTip := gripPt.add(bSide.mul(side * 0.026 * s))
		jawMid := pivotPt.add(bDir.mul(0.028 * s)).add(bSide.mul(side * 0.028 * s))
		manvfAddBeam(ms.polishedSteel, pivotPt, jawMid, 0.010*s, 0.012*s)
		manvfAddBeam(ms.polishedSteel, jawMid, jawTip, 0.010*s, 0.012*s)
		// Long forged iron reins extending back and slightly angled out.
		reinEnd := pivotPt.sub(bDir.mul(0.24 * s)).add(bSide.mul(side * 0.036 * s)).add(manvfV3(0, -0.004*s, 0))
		manvfAddTube(ms.wroughtIron, pivotPt, reinEnd, 0.0075*s, 0.006*s, 8, true)
	}

	// 3. Cross-peen blacksmith hammer resting beside the billet on the anvil face.
	headCenter := manvfV3(cx-0.10*s, faceY+0.026*s, cz+0.042*s)
	hAxis := manvfV3(0.45, 0, 0.89).norm() // hammer head axis
	hUp := manvfV3(0, 1, 0)
	hHandleDir := hAxis.cross(hUp).norm() // handle direction extending away from face

	// Forged steel hammer head body.
	manvfAddOrientedBox(ms.forgedSteel, headCenter, hAxis, hUp, hHandleDir, 0.115*s, 0.048*s, 0.048*s)
	// Polished striking face on +hAxis end.
	faceCenter := headCenter.add(hAxis.mul(0.062 * s))
	manvfAddOrientedBox(ms.polishedSteel, faceCenter, hAxis, hUp, hHandleDir, 0.014*s, 0.044*s, 0.044*s)
	// Tapered wedge cross-peen on -hAxis end.
	peenCenter := headCenter.sub(hAxis.mul(0.068 * s))
	manvfAddOrientedBox(ms.forgedSteel, peenCenter, hAxis, hUp, hHandleDir, 0.028*s, 0.036*s, 0.020*s)

	// Turned hickory hammer handle extending out over the edge.
	handleStart := headCenter.sub(hHandleDir.mul(0.018 * s))
	handleEnd := headCenter.add(hHandleDir.mul(0.30 * s)).add(manvfV3(0, -0.008*s, 0))
	manvfAddTube(ms.hickoryWood, handleStart, handleEnd, 0.014*s, 0.018*s, 10, true)
	// Subtle grip pommel cap.
	manvfAddTube(ms.hickoryWood, handleEnd, handleEnd.add(hHandleDir.mul(0.020*s)), 0.018*s, 0.012*s, 10, true)
}

// --- Style 1: Blacksmith (London-pattern anvil on iron-banded oak stump + tool rack + quench bucket) ---

func manvfBuildBlacksmith(ms *manvfMeshSet, opts manvfOptions, rng *manvfRNG) {
	stumpCX, stumpCZ := -0.10, 0.0
	stumpH := 0.58
	baseR := 0.285
	topR := 0.255
	segs := 20
	rings := 5

	// 1. Weathered oak stump with subtle seed-driven bark fluting & root flare.
	barkJitter := make([]float64, segs)
	for s := 0; s < segs; s++ {
		barkJitter[s] = rng.rangeFloat(0.955, 1.045)
	}
	ringPts := make([][]manvfVec3, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		y := t * stumpH
		// Flared root skirt near y=0.
		flare := 0.035 * math.Pow(1.0-t, 3.0)
		rad := baseR + (topR-baseR)*t + flare
		row := make([]manvfVec3, segs)
		for s := 0; s < segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			rr := rad * barkJitter[s]
			row[s] = manvfV3(stumpCX+rr*math.Cos(ang), y, stumpCZ+rr*math.Sin(ang))
		}
		ringPts[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			ms.oakTimber.addFlatQuad(
				ringPts[r][s], ringPts[r][ns], ringPts[r+1][ns], ringPts[r+1][s],
				float64(s)/float64(segs), float64(r)/float64(rings),
				float64(s+1)/float64(segs), float64(r+1)/float64(rings),
			)
		}
	}
	// Flat sawn top & bottom caps (lighter hickory-tone heartwood on top).
	topCenter := manvfV3(stumpCX, stumpH, stumpCZ)
	botCenter := manvfV3(stumpCX, 0, stumpCZ)
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		ms.hickoryWood.addFlatTri(topCenter, ringPts[rings][ns], ringPts[rings][s], 0.5, 0.5, 1, 0, 0, 0)
		ms.oakTimber.addFlatTri(botCenter, ringPts[0][s], ringPts[0][ns], 0.5, 0.5, 0, 0, 1, 0)
	}

	// 2. Three heavy wrought-iron binding hoops with riveted overlap lugs.
	hoopHeights := []struct {
		y, r float64
	}{
		{0.11, 0.296},
		{0.31, 0.282},
		{0.51, 0.272},
	}
	for _, hh := range hoopHeights {
		manvfAddRingBand(ms.wroughtIron, stumpCX, stumpCZ, hh.y-0.022, hh.y+0.022, hh.r-0.012, hh.r+0.008, 22)
		// Overlap seam plate & rivets on front (+Z).
		manvfAddBox(ms.wroughtIron, stumpCX, hh.y, stumpCZ+hh.r+0.008, 0.055, 0.048, 0.012)
		for _, rx := range []float64{-0.016, 0.016} {
			manvfAddBox(ms.forgedSteel, stumpCX+rx, hh.y, stumpCZ+hh.r+0.015, 0.010, 0.010, 0.008)
		}
	}

	// 3. Side iron tool-strap rack mounted on the front-left of the stump with hanging chisels/punches.
	rackZ := stumpCZ + 0.285
	manvfAddBox(ms.wroughtIron, stumpCX-0.02, 0.42, rackZ+0.018, 0.22, 0.026, 0.010)
	manvfAddBox(ms.wroughtIron, stumpCX-0.125, 0.42, rackZ, 0.014, 0.026, 0.038)
	manvfAddBox(ms.wroughtIron, stumpCX+0.085, 0.42, rackZ, 0.014, 0.026, 0.038)
	// Three forged punches/chisels tucked into the strap rack.
	for i, ox := range []float64{-0.075, -0.02, 0.035} {
		px := stumpCX + ox
		manvfAddTube(ms.forgedSteel, manvfV3(px, 0.28+float64(i)*0.015, rackZ+0.004), manvfV3(px, 0.48, rackZ+0.004), 0.008, 0.011, 8, true)
		manvfAddBox(ms.polishedSteel, px, 0.495, rackZ+0.004, 0.024, 0.028, 0.018)
	}

	// 4. Classic London-pattern forged-steel anvil mounted on top of the stump.
	faceY := manvfAddLondonAnvil(ms, stumpCX, stumpH, stumpCZ, 1.0)

	// 5. Optional hammer, tongs & glowing hot steel billet on the anvil face.
	if opts.Tools {
		manvfAddTools(ms, stumpCX, faceY, stumpCZ, 1.0, opts.Lit)
	}

	// 6. Wooden stave quench bucket sitting on the ground beside the stump (+X, +Z).
	buckCX, buckCZ := 0.34, 0.14
	buckH := 0.34
	buckR0, buckR1 := 0.145, 0.175
	staveCount := 14
	for i := 0; i < staveCount; i++ {
		ang := float64(i) / float64(staveCount) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := manvfV3(buckCX+buckR0*ca, 0.0, buckCZ+buckR0*sa)
		p1 := manvfV3(buckCX+buckR1*ca, buckH, buckCZ+buckR1*sa)
		manvfAddBeam(ms.oakTimber, p0, p1, 0.056, 0.022)
	}
	// Bucket bottom disk and iron hoops.
	manvfAddPolyPrism(ms.oakTimber, buckCX, buckCZ, 0.0, 0.025, buckR0*0.95, buckR0*0.95, 0, 14, true, true)
	manvfAddRingBand(ms.wroughtIron, buckCX, buckCZ, 0.06, 0.09, buckR0+0.002, buckR0+0.018, 18)
	manvfAddRingBand(ms.wroughtIron, buckCX, buckCZ, 0.25, 0.28, buckR1-0.008, buckR1+0.012, 18)
	// Dark reflective quench water surface inside bucket.
	manvfAddPolyPrism(ms.quenchWater, buckCX, buckCZ, buckH-0.065, buckH-0.052, buckR1*0.86, buckR1*0.86, 0, 14, false, true)
	// Iron bail handle resting down along the front rim.
	for _, side := range []float64{-1, 1} {
		manvfAddBox(ms.wroughtIron, buckCX+side*(buckR1+0.006), buckH+0.015, buckCZ, 0.016, 0.036, 0.022)
	}
	bailSegs := 10
	for i := 0; i < bailSegs; i++ {
		a0 := float64(i) / float64(bailSegs) * math.Pi
		a1 := float64(i+1) / float64(bailSegs) * math.Pi
		rBail := buckR1 + 0.016
		p0 := manvfV3(buckCX+rBail*math.Cos(a0), buckH+0.015-0.06*math.Sin(a0), buckCZ+rBail*math.Sin(a0)*0.85)
		p1 := manvfV3(buckCX+rBail*math.Cos(a1), buckH+0.015-0.06*math.Sin(a1), buckCZ+rBail*math.Sin(a1)*0.85)
		manvfAddTube(ms.wroughtIron, p0, p1, 0.006, 0.006, 6, true)
	}
}

// --- Style 2: Dwarven (double-horned dark-steel anvil with gilded bronze trim on octagonal carved granite plinth) ---

func manvfBuildDwarven(ms *manvfMeshSet, opts manvfOptions, rng *manvfRNG) {
	rot := math.Pi / 8.0 // flat cardinal faces aligned with X/Z
	// 1. Stepped octagonal carved granite plinth grounded at y=0.
	// Lower plinth step.
	manvfAddPolyPrism(ms.carvedGranite, 0, 0, 0.0, 0.11, 0.44, 0.41, rot, 8, true, true)
	// Bronze molding collar above lower step.
	manvfAddPolyPrism(ms.gildedBronze, 0, 0, 0.11, 0.135, 0.395, 0.385, rot, 8, true, true)
	// Main octagonal granite shaft with slight taper.
	shaftTopY := 0.52
	manvfAddPolyPrism(ms.carvedGranite, 0, 0, 0.135, shaftTopY, 0.355, 0.335, rot, 8, true, true)
	// Carved vertical corner pilasters on all 8 octagonal vertices.
	for i := 0; i < 8; i++ {
		ang := rot + float64(i)/8.0*2*math.Pi
		px := 0.345 * math.Cos(ang)
		pz := 0.345 * math.Sin(ang)
		jitter := rng.rangeFloat(0.97, 1.03)
		manvfAddBox(ms.carvedGranite, px, 0.325, pz, 0.048*jitter, 0.38, 0.048*jitter)
	}
	// Upper bronze molding + overhanging beveled granite capital slab.
	manvfAddPolyPrism(ms.gildedBronze, 0, 0, shaftTopY, shaftTopY+0.028, 0.365, 0.385, rot, 8, true, true)
	plinthTopY := 0.64
	manvfAddPolyPrism(ms.carvedGranite, 0, 0, shaftTopY+0.028, plinthTopY, 0.395, 0.425, rot, 8, true, true)

	// 2. Cardinal gilded bronze runic plaques on the 4 main plinth faces.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		faceR := 0.328
		center := manvfV3(faceR*ca, 0.33, faceR*sa)
		uz := manvfV3(ca, 0, sa)
		uy := manvfV3(0, 1, 0)
		ux := uy.cross(uz).norm()
		// Bronze frame plaque.
		manvfAddOrientedBox(ms.gildedBronze, center, ux, uy, uz, 0.16, 0.22, 0.022)
		// Recessed granite inner tablet.
		manvfAddOrientedBox(ms.carvedGranite, center.add(uz.mul(0.008)), ux, uy, uz, 0.125, 0.18, 0.014)
		// Runic chevron & vertical bar.
		runeMat := ms.gildedBronze
		if opts.Lit {
			runeMat = ms.emberGlow
		}
		manvfAddOrientedBox(runeMat, center.add(uz.mul(0.015)), ux, uy, uz, 0.018, 0.13, 0.012)
		manvfAddOrientedBox(runeMat, center.add(uz.mul(0.015)).add(uy.mul(0.02)), ux.add(uy).norm(), uy.sub(ux).norm(), uz, 0.068, 0.016, 0.012)
		manvfAddOrientedBox(runeMat, center.add(uz.mul(0.015)).add(uy.mul(0.02)), ux.sub(uy).norm(), uy.add(ux).norm(), uz, 0.068, 0.016, 0.012)
	}

	// 3. Massive double-horned Dwarven anvil seated on the granite capital.
	faceY := manvfAddDwarvenAnvil(ms, 0, plinthTopY, 0, 1.12, opts.Lit)

	// 4. Optional blacksmith tools & glowing hot forged blade blank.
	if opts.Tools {
		manvfAddTools(ms, 0, faceY, 0, 1.05, opts.Lit)
	}
}

// --- Style 3: Camp (compact military field anvil bolted to braced wooden trestle + horseshoe + coal bucket) ---

func manvfBuildCamp(ms *manvfMeshSet, opts manvfOptions, rng *manvfRNG) {
	trestleCX, trestleCZ := -0.08, 0.0
	trestleTopY := 0.52
	beamW := 0.56
	beamD := 0.24
	beamH := 0.11

	// 1. Heavy horizontal top timber beam supporting the field anvil.
	manvfAddBox(ms.oakTimber, trestleCX, trestleTopY-beamH*0.5, trestleCZ, beamW, beamH, beamD)
	// Iron end-cap reinforcement bands on the timber beam.
	for _, sx := range []float64{-1, 1} {
		manvfAddBox(ms.wroughtIron, trestleCX+sx*(beamW*0.5-0.02), trestleTopY-beamH*0.5, trestleCZ, 0.032, beamH+0.008, beamD+0.008)
	}

	// 2. Four splayed wooden trestle legs grounded at y=0.
	legTopY := trestleTopY - beamH + 0.02
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			topPt := manvfV3(trestleCX+sx*0.18, legTopY, trestleCZ+sz*0.075)
			botPt := manvfV3(trestleCX+sx*0.29, 0.0, trestleCZ+sz*0.23)
			manvfAddBeam(ms.oakTimber, botPt, topPt, 0.064, 0.064)
			// Iron foot shoe at y=0.
			manvfAddBox(ms.wroughtIron, botPt.x, 0.022, botPt.z, 0.074, 0.044, 0.074)
		}
		// End A-frame crossbar connecting front/back legs.
		manvfAddBeam(
			ms.oakTimber,
			manvfV3(trestleCX+sx*0.255, 0.16, trestleCZ-0.185),
			manvfV3(trestleCX+sx*0.255, 0.16, trestleCZ+0.185),
			0.048, 0.052,
		)
	}

	// Lower longitudinal stretcher shelf connecting left and right leg pairs.
	manvfAddBox(ms.oakTimber, trestleCX, 0.16, trestleCZ, 0.54, 0.036, 0.22)
	// Diagonal knee braces for field rigidity.
	for _, sx := range []float64{-1, 1} {
		manvfAddBeam(
			ms.oakTimber,
			manvfV3(trestleCX+sx*0.23, 0.17, trestleCZ),
			manvfV3(trestleCX+sx*0.06, legTopY-0.01, trestleCZ),
			0.042, 0.046,
		)
		// Wrought-iron gusset bracket bolts.
		manvfAddBox(ms.wroughtIron, trestleCX+sx*0.18, legTopY-0.02, trestleCZ+0.095, 0.065, 0.055, 0.012)
		manvfAddBox(ms.wroughtIron, trestleCX+sx*0.18, legTopY-0.02, trestleCZ-0.095, 0.065, 0.055, 0.012)
	}

	// 3. Forged iron horseshoe resting on the lower trestle shelf.
	shoeCX, shoeY, shoeCZ := trestleCX+0.14, 0.186, trestleCZ+0.03
	shoeSegs := 10
	shoeR := 0.055
	for i := 0; i < shoeSegs; i++ {
		a0 := -0.25*math.Pi + float64(i)/float64(shoeSegs)*1.5*math.Pi
		a1 := -0.25*math.Pi + float64(i+1)/float64(shoeSegs)*1.5*math.Pi
		p0 := manvfV3(shoeCX+shoeR*math.Cos(a0), shoeY, shoeCZ+shoeR*math.Sin(a0))
		p1 := manvfV3(shoeCX+shoeR*math.Cos(a1), shoeY, shoeCZ+shoeR*math.Sin(a1))
		manvfAddBeam(ms.wroughtIron, p0, p1, 0.016, 0.012)
	}

	// 4. Compact field anvil bolted to top of the trestle beam.
	faceY := manvfAddLondonAnvil(ms, trestleCX, trestleTopY, trestleCZ, 0.84)

	// 5. Optional hammer, tongs & glowing hot billet.
	if opts.Tools {
		manvfAddTools(ms, trestleCX, faceY, trestleCZ, 0.84, opts.Lit)
	}

	// 6. Riveted iron coal bucket sitting on the ground beside the trestle (+X, +Z).
	cbCX, cbCZ := 0.34, 0.12
	cbH := 0.28
	cbR0, cbR1 := 0.125, 0.155
	manvfAddTube(ms.wroughtIron, manvfV3(cbCX, 0.0, cbCZ), manvfV3(cbCX, cbH, cbCZ), cbR0, cbR1, 16, true)
	manvfAddRingBand(ms.forgedSteel, cbCX, cbCZ, cbH-0.024, cbH+0.006, cbR1-0.012, cbR1+0.010, 16)
	manvfAddRingBand(ms.forgedSteel, cbCX, cbCZ, 0.05, 0.075, cbR0-0.002, cbR0+0.012, 16)

	// Heap of seed-varied coal chunks (with glowing top embers when -lit=true).
	for i := 0; i < 14; i++ {
		ang := rng.rangeFloat(0, 2*math.Pi)
		dist := rng.rangeFloat(0.0, cbR1*0.68)
		cx := cbCX + dist*math.Cos(ang)
		cz := cbCZ + dist*math.Sin(ang)
		cy := cbH + rng.rangeFloat(-0.015, 0.045)*(1.0-dist/(cbR1+0.02))
		rx := rng.rangeFloat(0.024, 0.044)
		ry := rng.rangeFloat(0.018, 0.034)
		rz := rng.rangeFloat(0.024, 0.042)
		target := ms.forgeCoal
		if opts.Lit && i < 4 {
			target = ms.emberGlow
		}
		manvfAddFacetedRock(target, manvfV3(cx, cy, cz), rx, ry, rz, rng)
	}
}

// --- Scene assembly & GLB export ---

func manvfBuildScene(opts manvfOptions) (*scenemodel.Built, manvfReport, error) {
	if opts.Style == "" {
		opts.Style = manvfDefaultStyle
	}
	defW, defD, defH := manvfDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD <= 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	rng := manvfNewRNG(opts.Seed)
	ms := manvfNewMeshSet()

	switch opts.Style {
	case "blacksmith":
		manvfBuildBlacksmith(ms, opts, rng)
	case "dwarven":
		manvfBuildDwarven(ms, opts, rng)
	case "camp":
		manvfBuildCamp(ms, opts, rng)
	default:
		return nil, manvfReport{}, fmt.Errorf("gen mesh anvilforge: unsupported style %q", opts.Style)
	}

	// Ground on y=0, center on X/Z, and scale cleanly to requested dimensions.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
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
	shiftX := -0.5 * (rawMin[0] + rawMax[0])
	shiftY := -rawMin[1]
	shiftZ := -0.5 * (rawMin[2] + rawMax[2])
	sx := targetW / rawW
	sy := targetH / rawH
	sz := targetD / rawD

	for _, sm := range ms.all() {
		if len(sm.positions) > 0 {
			sm.transformBounds(shiftX, shiftY, shiftZ, sx, sy, sz)
		}
	}

	mats := manvfBuildMaterials(opts)
	entries := []struct {
		sm  *manvfSubmesh
		key string
	}{
		{ms.forgedSteel, "forged_steel"},
		{ms.polishedSteel, "polished_steel"},
		{ms.wroughtIron, "wrought_iron"},
		{ms.oakTimber, "oak_timber"},
		{ms.hickoryWood, "hickory_wood"},
		{ms.carvedGranite, "carved_granite"},
		{ms.gildedBronze, "gilded_bronze"},
		{ms.quenchWater, "quench_water"},
		{ms.forgeCoal, "forge_coal"},
		{ms.hotBillet, "hot_billet"},
		{ms.emberGlow, "ember_glow"},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := mats[e.key]
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   e.sm.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("anvil_forge")
	if err := root.AddChild(node); err != nil {
		return nil, manvfReport{}, fmt.Errorf("gen mesh anvilforge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"anvil_forge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "anvil_forge",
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

	rep := manvfReport{
		Style:     opts.Style,
		Width:     manvfRound6(bMax[0] - bMin[0]),
		Depth:     manvfRound6(bMax[2] - bMin[2]),
		Height:    manvfRound6(bMax[1] - bMin[1]),
		Tools:     opts.Tools,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: manvfCleanVec3(bMin),
		BoundsMax: manvfCleanVec3(bMax),
	}
	return built, rep, nil
}

func manvfRound6(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func manvfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = manvfRound6(v[i])
	}
	return v
}

func manvfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshanvilforge-*.tmp")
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

func manvfWriteGLB(outPath string, opts manvfOptions) (manvfReport, error) {
	built, rep, err := manvfBuildScene(opts)
	if err != nil {
		return manvfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return manvfReport{}, fmt.Errorf("gen mesh anvilforge: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return manvfReport{}, fmt.Errorf("gen mesh anvilforge: mkdir: %w", err)
	}
	if err := manvfWriteFileAtomic(outPath, glbBytes); err != nil {
		return manvfReport{}, fmt.Errorf("gen mesh anvilforge: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
