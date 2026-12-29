package meshy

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

const (
	mychbStyleSuperyacht = "superyacht"
	mychbStyleExpress    = "express"
	mychbStyleExplorer   = "explorer"

	mychbDefaultStyle  = mychbStyleSuperyacht
	mychbDefaultWidth  = 7.6
	mychbDefaultDepth  = 28.0
	mychbDefaultHeight = 10.5
	mychbDefaultLit    = true
	mychbDefaultSeed   = int64(1)

	mychbMinWidth  = 3.0
	mychbMaxWidth  = 24.0
	mychbMinDepth  = 10.0
	mychbMaxDepth  = 110.0
	mychbMinHeight = 3.5
	mychbMaxHeight = 32.0
)

// mychbCommand builds the helipad-superyacht, express and explorer styles of kiln gen mesh yacht, the models kiln gen mesh yachtboat made before it was merged into yacht.
var mychbCommand = &clikit.Command{
	Name:   "meshyacht",
	Define: mychbDefine,
}

type mychbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mychbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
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

type mychbResult struct {
	clikit.Result
	mychbReport
}

func mychbStyles() []string {
	return []string{mychbStyleSuperyacht, mychbStyleExpress, mychbStyleExplorer}
}

func mychbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mychbDefaultStyle,
		fmt.Sprintf("motor yacht `style`: %s", strings.Join(mychbStyles(), ", ")))
	fs.Float64Var(&width, "width", mychbDefaultWidth,
		fmt.Sprintf("hull beam width along X in `meters` (%.1f..%.1f)", mychbMinWidth, mychbMaxWidth))
	fs.Float64Var(&depth, "depth", mychbDefaultDepth,
		fmt.Sprintf("overall yacht length along Z in `meters` (%.1f..%.1f)", mychbMinDepth, mychbMaxDepth))
	fs.Float64Var(&height, "height", mychbDefaultHeight,
		fmt.Sprintf("overall yacht height from keel to masthead in `meters` (%.1f..%.1f)", mychbMinHeight, mychbMaxHeight))
	fs.BoolVar(&lit, "lit", mychbDefaultLit, "enable warm interior saloon windows, underwater/deck strip LEDs, and mast navigation lights")
	fs.Int64Var(&seed, "seed", mychbDefaultSeed, "deterministic PRNG `seed` for deck, lounge, and fitting variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh yacht takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh yacht needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case mychbStyleSuperyacht, mychbStyleExpress, mychbStyleExplorer:
		default:
			return clikit.Usagef("-style must be superyacht, express, or explorer, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mychbMinWidth || width > mychbMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mychbMinWidth, mychbMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mychbMinDepth || depth > mychbMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mychbMinDepth, mychbMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mychbMinHeight || height > mychbMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mychbMinHeight, mychbMaxHeight, height)
		}

		opts := mychbOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mychbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mychbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshyacht"},
			mychbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Deterministic PRNG ---

type mychbRNG struct {
	state uint64
}

func mychbNewRNG(seed int64) *mychbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mychbRNG{state: s}
}

func (r *mychbRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mychbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mychbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// --- Vector helpers ---

type mychbVec3 struct {
	x, y, z float64
}

func mychbV3(x, y, z float64) mychbVec3 { return mychbVec3{x, y, z} }

func (v mychbVec3) add(o mychbVec3) mychbVec3 { return mychbVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mychbVec3) sub(o mychbVec3) mychbVec3 { return mychbVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mychbVec3) mul(s float64) mychbVec3   { return mychbVec3{v.x * s, v.y * s, v.z * s} }
func (v mychbVec3) dot(o mychbVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mychbVec3) cross(o mychbVec3) mychbVec3 {
	return mychbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mychbVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mychbVec3) norm() mychbVec3 {
	l := v.len()
	if l < 1e-12 {
		return mychbVec3{0, 1, 0}
	}
	return mychbVec3{v.x / l, v.y / l, v.z / l}
}
func (v mychbVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mychbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mychbClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// --- Submesh accumulator ---

type mychbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mychbSubmesh) addVertex(p, n mychbVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, p.to32())
	sm.normals = append(sm.normals, n.norm().to32())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mychbSubmesh) addFlatTri(p0, p1, p2 mychbVec3, u0, v0, u1, v1, u2, v2 float64) {
	cr := p1.sub(p0).cross(p2.sub(p0))
	if cr.len() < 1e-11 {
		return
	}
	n := cr.norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v1)
	i2 := sm.addVertex(p2, n, u2, v2)
	sm.indices = append(sm.indices, i0, i1, i2)
}

func (sm *mychbSubmesh) addFlatQuad(p0, p1, p2, p3 mychbVec3, u0, v0, u1, v1 float64) {
	cr := p1.sub(p0).cross(p2.sub(p0))
	if cr.len() < 1e-11 {
		cr = p2.sub(p0).cross(p3.sub(p0))
		if cr.len() < 1e-11 {
			return
		}
	}
	n := cr.norm()
	i0 := sm.addVertex(p0, n, u0, v0)
	i1 := sm.addVertex(p1, n, u1, v0)
	i2 := sm.addVertex(p2, n, u1, v1)
	i3 := sm.addVertex(p3, n, u0, v1)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func (sm *mychbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	// +Y top
	sm.addFlatQuad(mychbV3(x0, y1, z1), mychbV3(x1, y1, z1), mychbV3(x1, y1, z0), mychbV3(x0, y1, z0), 0, 0, sx, sz)
	// -Y bottom
	sm.addFlatQuad(mychbV3(x0, y0, z0), mychbV3(x1, y0, z0), mychbV3(x1, y0, z1), mychbV3(x0, y0, z1), 0, 0, sx, sz)
	// +Z front
	sm.addFlatQuad(mychbV3(x0, y0, z1), mychbV3(x1, y0, z1), mychbV3(x1, y1, z1), mychbV3(x0, y1, z1), 0, 0, sx, sy)
	// -Z back
	sm.addFlatQuad(mychbV3(x1, y0, z0), mychbV3(x0, y0, z0), mychbV3(x0, y1, z0), mychbV3(x1, y1, z0), 0, 0, sx, sy)
	// +X right
	sm.addFlatQuad(mychbV3(x1, y0, z1), mychbV3(x1, y0, z0), mychbV3(x1, y1, z0), mychbV3(x1, y1, z1), 0, 0, sz, sy)
	// -X left
	sm.addFlatQuad(mychbV3(x0, y0, z0), mychbV3(x0, y0, z1), mychbV3(x0, y1, z1), mychbV3(x0, y1, z0), 0, 0, sz, sy)
}

// addTaperedBox creates a sculpted cabin/superstructure volume with distinct bottom and top footprints.
func (sm *mychbSubmesh) addTaperedBox(
	y0, y1 float64,
	bx0, bx1, bz0, bz1 float64,
	tx0, tx1, tz0, tz1 float64,
) {
	b00 := mychbV3(bx0, y0, bz0)
	b10 := mychbV3(bx1, y0, bz0)
	b11 := mychbV3(bx1, y0, bz1)
	b01 := mychbV3(bx0, y0, bz1)

	t00 := mychbV3(tx0, y1, tz0)
	t10 := mychbV3(tx1, y1, tz0)
	t11 := mychbV3(tx1, y1, tz1)
	t01 := mychbV3(tx0, y1, tz1)

	// Top (+Y)
	sm.addFlatQuad(t01, t11, t10, t00, 0, 0, tx1-tx0, tz1-tz0)
	// Bottom (-Y)
	sm.addFlatQuad(b00, b10, b11, b01, 0, 0, bx1-bx0, bz1-bz0)
	// Front (+Z)
	sm.addFlatQuad(b01, b11, t11, t01, 0, 0, bx1-bx0, y1-y0)
	// Back (-Z)
	sm.addFlatQuad(b10, b00, t00, t10, 0, 0, bx1-bx0, y1-y0)
	// Starboard (+X)
	sm.addFlatQuad(b11, b10, t10, t11, 0, 0, bz1-bz0, y1-y0)
	// Port (-X)
	sm.addFlatQuad(b00, b01, t01, t00, 0, 0, bz1-bz0, y1-y0)
}

func (sm *mychbSubmesh) addCylinder(p0, p1 mychbVec3, r0, r1 float64, segs int, capEnds bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-9 || segs < 3 {
		return
	}
	dir := axis.norm()
	up := mychbV3(0, 1, 0)
	if math.Abs(dir.dot(up)) > 0.95 {
		up = mychbV3(1, 0, 0)
	}
	right := dir.cross(up).norm()
	fwd := right.cross(dir).norm()

	ring0 := make([]mychbVec3, segs)
	ring1 := make([]mychbVec3, segs)
	normals := make([]mychbVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := right.mul(ca).add(fwd.mul(sa))
		ring0[i] = p0.add(rad.mul(r0))
		ring1[i] = p1.add(rad.mul(r1))
		normals[i] = rad.norm()
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		v0 := sm.addVertex(ring0[i], normals[i], u0, 0)
		v1 := sm.addVertex(ring0[ni], normals[ni], u1, 0)
		v2 := sm.addVertex(ring1[ni], normals[ni], u1, length)
		v3 := sm.addVertex(ring1[i], normals[i], u0, length)
		sm.indices = append(sm.indices, v0, v1, v2, v0, v2, v3)
	}

	if capEnds {
		if r0 > 1e-6 {
			c0 := sm.addVertex(p0, dir.mul(-1), 0.5, 0.5)
			for i := 0; i < segs; i++ {
				ni := (i + 1) % segs
				a := sm.addVertex(ring0[ni], dir.mul(-1), 0, 0)
				b := sm.addVertex(ring0[i], dir.mul(-1), 1, 0)
				sm.indices = append(sm.indices, c0, a, b)
			}
		}
		if r1 > 1e-6 {
			c1 := sm.addVertex(p1, dir, 0.5, 0.5)
			for i := 0; i < segs; i++ {
				ni := (i + 1) % segs
				a := sm.addVertex(ring1[i], dir, 0, 0)
				b := sm.addVertex(ring1[ni], dir, 1, 0)
				sm.indices = append(sm.indices, c1, b, a)
			}
		}
	}
}

func (sm *mychbSubmesh) addEllipsoid(center mychbVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(r)/float64(rings)
		phi1 := -math.Pi*0.5 + math.Pi*float64(r+1)/float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			p00 := center.add(mychbV3(rx*cp0*ct0, ry*sp0, rz*cp0*st0))
			p10 := center.add(mychbV3(rx*cp0*ct1, ry*sp0, rz*cp0*st1))
			p11 := center.add(mychbV3(rx*cp1*ct1, ry*sp1, rz*cp1*st1))
			p01 := center.add(mychbV3(rx*cp1*ct0, ry*sp1, rz*cp1*st0))

			n00 := mychbV3(cp0*ct0/rx, sp0/ry, cp0*st0/rz).norm()
			n10 := mychbV3(cp0*ct1/rx, sp0/ry, cp0*st1/rz).norm()
			n11 := mychbV3(cp1*ct1/rx, sp1/ry, cp1*st1/rz).norm()
			n01 := mychbV3(cp1*ct0/rx, sp1/ry, cp1*st0/rz).norm()

			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			v0 := float64(r) / float64(rings)
			v1 := float64(r+1) / float64(rings)

			if r > 0 {
				i0 := sm.addVertex(p00, n00, u0, v0)
				i1 := sm.addVertex(p10, n10, u1, v0)
				i2 := sm.addVertex(p11, n11, u1, v1)
				sm.indices = append(sm.indices, i0, i2, i1)
			}
			if r < rings-1 {
				i0 := sm.addVertex(p00, n00, u0, v0)
				i2 := sm.addVertex(p11, n11, u1, v1)
				i3 := sm.addVertex(p01, n01, u0, v1)
				sm.indices = append(sm.indices, i0, i3, i2)
			}
		}
	}
}

func (sm *mychbSubmesh) addTubePath(pts []mychbVec3, radius float64, segs int) {
	for i := 0; i+1 < len(pts); i++ {
		sm.addCylinder(pts[i], pts[i+1], radius, radius, segs, i == 0 || i+2 == len(pts))
	}
}

// --- Material buckets ---

type mychbMeshSet struct {
	hullPaint      *mychbSubmesh
	bootStripe     *mychbSubmesh
	teakDeck       *mychbSubmesh
	superstructure *mychbSubmesh
	saloonGlass    *mychbSubmesh
	stainless      *mychbSubmesh
	cushions       *mychbSubmesh
	accentTrim     *mychbSubmesh
	poolWater      *mychbSubmesh
	ledStrip       *mychbSubmesh
	navLights      *mychbSubmesh
}

func mychbNewMeshSet() *mychbMeshSet {
	return &mychbMeshSet{
		hullPaint:      &mychbSubmesh{},
		bootStripe:     &mychbSubmesh{},
		teakDeck:       &mychbSubmesh{},
		superstructure: &mychbSubmesh{},
		saloonGlass:    &mychbSubmesh{},
		stainless:      &mychbSubmesh{},
		cushions:       &mychbSubmesh{},
		accentTrim:     &mychbSubmesh{},
		poolWater:      &mychbSubmesh{},
		ledStrip:       &mychbSubmesh{},
		navLights:      &mychbSubmesh{},
	}
}

func (ms *mychbMeshSet) all() []*mychbSubmesh {
	return []*mychbSubmesh{
		ms.hullPaint,
		ms.bootStripe,
		ms.teakDeck,
		ms.superstructure,
		ms.saloonGlass,
		ms.stainless,
		ms.cushions,
		ms.accentTrim,
		ms.poolWater,
		ms.ledStrip,
		ms.navLights,
	}
}

// --- Hull geometry profile helpers ---

type mychbDims struct {
	w          float64 // beam width (X)
	l          float64 // total length (Z)
	h          float64 // target total height (Y)
	hullH      float64 // main deck height above keel at midship
	waterlineY float64 // dark waterline boot stripe height
	sternZ     float64 // transom Z (excluding swim platform)
	bowZ       float64 // bow tip Z
	swimLen    float64 // stern swim platform depth
	style      string
}

func mychbComputeDims(opts mychbOptions) mychbDims {
	l := opts.Depth
	w := opts.Width
	h := opts.Height

	swimFrac := 0.085
	hullFrac := 0.30
	switch opts.Style {
	case mychbStyleExpress:
		swimFrac = 0.095
		hullFrac = 0.32
	case mychbStyleExplorer:
		swimFrac = 0.075
		hullFrac = 0.34
	}

	swimLen := l * swimFrac
	sternZ := -l*0.5 + swimLen
	bowZ := l * 0.5
	hullH := h * hullFrac
	waterlineY := hullH * 0.38

	return mychbDims{
		w:          w,
		l:          l,
		h:          h,
		hullH:      hullH,
		waterlineY: waterlineY,
		sternZ:     sternZ,
		bowZ:       bowZ,
		swimLen:    swimLen,
		style:      opts.Style,
	}
}

// mychbHalfBeam returns the deck half-beam at normalized station t in [0, 1] (0 = transom, 1 = bow tip).
func mychbHalfBeam(d mychbDims, t float64) float64 {
	t = mychbClamp(t, 0, 1)
	hw := d.w * 0.5
	switch d.style {
	case mychbStyleExpress:
		// Sleek needle-like entry with tapered stern.
		if t < 0.38 {
			u := t / 0.38
			return hw * (0.80 + 0.20*math.Sin(u*math.Pi*0.5))
		}
		u := mychbClamp((t-0.38)/0.62, 0, 1)
		return hw * math.Pow(math.Max(0, math.Cos(u*math.Pi*0.5)), 0.72)
	case mychbStyleExplorer:
		// Full-bodied expedition hull with bluff flared bow.
		if t < 0.45 {
			u := t / 0.45
			return hw * (0.86 + 0.14*math.Sin(u*math.Pi*0.5))
		}
		u := mychbClamp((t-0.45)/0.55, 0, 1)
		return hw * math.Pow(math.Max(0, math.Cos(u*math.Pi*0.5)), 0.58)
	default:
		// Classic superyacht fuller midbody with graceful flared bow.
		if t < 0.42 {
			u := t / 0.42
			return hw * (0.84 + 0.16*math.Sin(u*math.Pi*0.5))
		}
		u := mychbClamp((t-0.42)/0.58, 0, 1)
		return hw * math.Pow(math.Max(0, math.Cos(u*math.Pi*0.5)), 0.66)
	}
}

// mychbSheerY returns the deck sheer height at normalized station t in [0, 1].
func mychbSheerY(d mychbDims, t float64) float64 {
	t = mychbClamp(t, 0, 1)
	bowRise := d.hullH * 0.18
	switch d.style {
	case mychbStyleExpress:
		bowRise = d.hullH * 0.14
	case mychbStyleExplorer:
		bowRise = d.hullH * 0.26
	}
	// Slight graceful dip aft, rising smoothly toward the flared bow.
	return d.hullH + bowRise*math.Pow(t, 1.85) - d.hullH*0.04*(1.0-t)
}

// mychbKeelY returns the keel profile Y at normalized station t in [0, 1].
func mychbKeelY(d mychbDims, t float64) float64 {
	t = mychbClamp(t, 0, 1)
	// Flat running keel through midship, sweeping up gently at the bow stem.
	if t < 0.72 {
		return 0.0
	}
	u := (t - 0.72) / 0.28
	return d.hullH * 0.42 * math.Pow(u, 2.2)
}

// mychbStationZ converts normalized station t in [0, 1] to world Z.
func mychbStationZ(d mychbDims, t float64) float64 {
	return mychbLerp(d.sternZ, d.bowZ, t)
}

// mychbHullPoint returns a point on the starboard (+X) hull cross-section at station t and vertical fraction v in [0, 1].
// v=0 is keel, v=0.38 is chine/waterline, v=1.0 is flared deck sheer.
func mychbHullPoint(d mychbDims, t, v float64, side float64) mychbVec3 {
	z := mychbStationZ(d, t)
	keelY := mychbKeelY(d, t)
	sheerY := mychbSheerY(d, t)
	y := mychbLerp(keelY, sheerY, v)

	deckHW := mychbHalfBeam(d, t)
	// Chine width narrows faster toward the bow, creating authentic bow flare.
	flareFactor := 0.76 - 0.34*math.Pow(t, 1.35)
	if d.style == mychbStyleExplorer {
		flareFactor = 0.72 - 0.38*math.Pow(t, 1.25)
	}
	chineHW := deckHW * mychbClamp(flareFactor, 0.22, 0.85)

	var xMag float64
	if v < 0.38 {
		// Deadrise V-hull from keel to chine.
		u := v / 0.38
		xMag = chineHW * math.Pow(u, 0.82)
	} else {
		// Flared topsides from chine to sheer.
		u := (v - 0.38) / 0.62
		xMag = mychbLerp(chineHW, deckHW, math.Pow(u, 0.88))
	}

	// Forward rake at the bow stem as v increases.
	bowRake := 0.0
	if t > 0.75 {
		u := (t - 0.75) / 0.25
		bowRake = d.l * 0.045 * u * u * v
		if d.style == mychbStyleExpress {
			bowRake *= 1.35
		}
	}

	return mychbV3(side*xMag, y, z+bowRake)
}

// --- Builders ---

func mychbBuildHull(ms *mychbMeshSet, d mychbDims, rng *mychbRNG) {
	const (
		nZ = 26
		nV = 10
	)
	// Vertical stations: 0..3 = lower hull & boot stripe, 4..10 = topsides hull paint.
	vVals := []float64{0.0, 0.14, 0.28, 0.38, 0.48, 0.58, 0.70, 0.82, 0.92, 1.0}

	for iz := 0; iz < nZ; iz++ {
		t0 := float64(iz) / float64(nZ)
		t1 := float64(iz+1) / float64(nZ)
		for iv := 0; iv < nV-1; iv++ {
			v0 := vVals[iv]
			v1 := vVals[iv+1]

			sm := ms.hullPaint
			if iv < 4 {
				// Lower anti-fouling hull and dark waterline boot stripe band.
				sm = ms.bootStripe
			}

			// Starboard (+1)
			p00 := mychbHullPoint(d, t0, v0, 1)
			p10 := mychbHullPoint(d, t1, v0, 1)
			p11 := mychbHullPoint(d, t1, v1, 1)
			p01 := mychbHullPoint(d, t0, v1, 1)
			sm.addFlatQuad(p00, p01, p11, p10, t0*4, v0, t1*4, v1)

			// Port (-1), reversed winding for outward normal
			q00 := mychbHullPoint(d, t0, v0, -1)
			q10 := mychbHullPoint(d, t1, v0, -1)
			q11 := mychbHullPoint(d, t1, v1, -1)
			q01 := mychbHullPoint(d, t0, v1, -1)
			sm.addFlatQuad(q00, q10, q11, q01, t0*4, v0, t1*4, v1)
		}
	}

	// Transom stern wall (t = 0).
	for iv := 0; iv < nV-1; iv++ {
		v0 := vVals[iv]
		v1 := vVals[iv+1]
		sm := ms.hullPaint
		if iv < 4 {
			sm = ms.bootStripe
		}
		pL0 := mychbHullPoint(d, 0, v0, -1)
		pR0 := mychbHullPoint(d, 0, v0, 1)
		pR1 := mychbHullPoint(d, 0, v1, 1)
		pL1 := mychbHullPoint(d, 0, v1, -1)
		sm.addFlatQuad(pL0, pL1, pR1, pR0, 0, v0, 2, v1)
	}

	// Dark rubrail molding running along the sheer line on both sides.
	rubR := mychbClamp(d.w*0.011, 0.045, 0.14)
	for _, side := range []float64{-1, 1} {
		pts := make([]mychbVec3, 0, nZ+1)
		for iz := 0; iz <= nZ; iz++ {
			t := float64(iz) / float64(nZ)
			p := mychbHullPoint(d, t, 0.98, side)
			p.x += side * rubR * 0.4
			pts = append(pts, p)
		}
		ms.accentTrim.addTubePath(pts, rubR, 6)
	}

	// Recessed panoramic hull porthole windows on port & starboard topsides.
	nPorts := 5
	if d.style == mychbStyleExpress {
		nPorts = 4
	} else if d.style == mychbStyleExplorer {
		nPorts = 6
	}
	for i := 0; i < nPorts; i++ {
		t0 := 0.22 + float64(i)*0.115
		t1 := t0 + 0.075
		if t1 > 0.84 {
			break
		}
		vLo := 0.62
		vHi := 0.80
		for _, side := range []float64{-1, 1} {
			p00 := mychbHullPoint(d, t0, vLo, side)
			p10 := mychbHullPoint(d, t1, vLo, side)
			p11 := mychbHullPoint(d, t1, vHi, side)
			p01 := mychbHullPoint(d, t0, vHi, side)
			// Slight outward proud frame offset so glass never z-fights the hull.
			off := mychbV3(side*0.03, 0, 0)
			fOff := mychbV3(side*0.018, 0, 0)
			if side > 0 {
				ms.accentTrim.addFlatQuad(p00.add(fOff), p01.add(fOff), p11.add(fOff), p10.add(fOff), 0, 0, 1, 1)
				ms.saloonGlass.addFlatQuad(
					mychbHullPoint(d, t0+0.006, vLo+0.02, side).add(off),
					mychbHullPoint(d, t0+0.006, vHi-0.02, side).add(off),
					mychbHullPoint(d, t1-0.006, vHi-0.02, side).add(off),
					mychbHullPoint(d, t1-0.006, vLo+0.02, side).add(off),
					0, 0, 1, 1,
				)
			} else {
				ms.accentTrim.addFlatQuad(p00.add(fOff), p10.add(fOff), p11.add(fOff), p01.add(fOff), 0, 0, 1, 1)
				ms.saloonGlass.addFlatQuad(
					mychbHullPoint(d, t0+0.006, vLo+0.02, side).add(off),
					mychbHullPoint(d, t1-0.006, vLo+0.02, side).add(off),
					mychbHullPoint(d, t1-0.006, vHi-0.02, side).add(off),
					mychbHullPoint(d, t0+0.006, vHi-0.02, side).add(off),
					0, 0, 1, 1,
				)
			}
		}
	}

	// Twin running gear: propeller shafts, bronze/stainless struts, twin rudders, and keel skeg.
	shaftSpread := d.w * 0.18
	for _, side := range []float64{-1, 1} {
		sx := side * shaftSpread
		pFwd := mychbV3(sx, d.hullH*0.18, d.sternZ+d.l*0.24)
		pAft := mychbV3(sx, d.hullH*0.09, d.sternZ+d.l*0.04)
		ms.stainless.addCylinder(pFwd, pAft, d.w*0.012, d.w*0.012, 8, true)
		// Propeller hub & 4 blades.
		hubR := d.w * 0.028
		ms.stainless.addEllipsoid(pAft, hubR, hubR, hubR*1.4, 6, 8)
		bladeLen := d.w * 0.075
		for b := 0; b < 4; b++ {
			ang := float64(b)*math.Pi*0.5 + rng.rangeFloat(-0.08, 0.08)
			bx := pAft.x + math.Cos(ang)*bladeLen*0.55
			by := pAft.y + math.Sin(ang)*bladeLen*0.55
			ms.stainless.addBox(bx, by, pAft.z, bladeLen*0.42, bladeLen*0.42, hubR*0.45)
		}
		// Rudder blade behind propeller.
		ms.bootStripe.addBox(sx, d.hullH*0.12, d.sternZ+d.l*0.015, d.w*0.016, d.hullH*0.18, d.l*0.032)
	}

	// Subtle anchor pocket plates near the flared bow.
	for _, side := range []float64{-1, 1} {
		ap := mychbHullPoint(d, 0.90, 0.72, side)
		ms.stainless.addBox(ap.x+side*0.02, ap.y, ap.z, 0.06, d.hullH*0.16, d.l*0.028)
	}
}

func mychbBuildDeckAndBulwarks(ms *mychbMeshSet, d mychbDims, rng *mychbRNG) {
	const nZ = 24

	// Teak-planked main deck following hull sheer from stern to bow.
	for iz := 0; iz < nZ; iz++ {
		t0 := float64(iz) / float64(nZ)
		t1 := float64(iz+1) / float64(nZ)
		pL0 := mychbHullPoint(d, t0, 1.0, -1)
		pR0 := mychbHullPoint(d, t0, 1.0, 1)
		pR1 := mychbHullPoint(d, t1, 1.0, 1)
		pL1 := mychbHullPoint(d, t1, 1.0, -1)
		// Inset slightly so bulwarks sit cleanly on the perimeter.
		pL0.x *= 0.97
		pR0.x *= 0.97
		pR1.x *= 0.97
		pL1.x *= 0.97
		ms.teakDeck.addFlatQuad(pL0, pL1, pR1, pR0, 0, t0*10, 4, t1*10)
	}

	// Subtle raised teak king-plank and accent trim strips on the foredeck & aft deck.
	plankW := mychbClamp(d.w*0.045, 0.16, 0.45)
	for iz := 0; iz < 8; iz++ {
		t0 := 0.72 + float64(iz)*0.03
		t1 := t0 + 0.026
		if t1 > 0.95 {
			break
		}
		y0 := mychbSheerY(d, (t0+t1)*0.5) + 0.015 + rng.rangeFloat(0, 0.004)
		z0 := mychbStationZ(d, t0)
		z1 := mychbStationZ(d, t1)
		ms.teakDeck.addBox(0, y0, (z0+z1)*0.5, plankW, 0.025, math.Abs(z1-z0))
	}

	// White gunwale bulwark walls around the deck perimeter.
	bulwarkH := d.hullH * 0.24
	if d.style == mychbStyleExpress {
		bulwarkH = d.hullH * 0.17
	} else if d.style == mychbStyleExplorer {
		bulwarkH = d.hullH * 0.30
	}
	bulwarkThick := mychbClamp(d.w*0.028, 0.11, 0.26)
	for iz := 0; iz < nZ; iz++ {
		t0 := float64(iz) / float64(nZ)
		t1 := float64(iz+1) / float64(nZ)
		// Taper bulwark down at the aft entry opening for the twin stern stairs.
		h0 := bulwarkH
		h1 := bulwarkH
		if t0 < 0.08 {
			h0 *= 0.45
		}
		if t1 < 0.08 {
			h1 *= 0.45
		}
		for _, side := range []float64{-1, 1} {
			o0 := mychbHullPoint(d, t0, 1.0, side)
			o1 := mychbHullPoint(d, t1, 1.0, side)
			i0 := mychbV3(o0.x-side*bulwarkThick, o0.y, o0.z)
			i1 := mychbV3(o1.x-side*bulwarkThick, o1.y, o1.z)

			ot0 := mychbV3(o0.x, o0.y+h0, o0.z)
			ot1 := mychbV3(o1.x, o1.y+h1, o1.z)
			it0 := mychbV3(i0.x, i0.y+h0, i0.z)
			it1 := mychbV3(i1.x, i1.y+h1, i1.z)

			if side > 0 {
				ms.superstructure.addFlatQuad(o0, ot0, ot1, o1, 0, 0, 1, 1)
				ms.superstructure.addFlatQuad(i1, it1, it0, i0, 0, 0, 1, 1)
				ms.superstructure.addFlatQuad(ot0, it0, it1, ot1, 1, 0, 0, 1)
			} else {
				ms.superstructure.addFlatQuad(o1, ot1, ot0, o0, 0, 0, 1, 1)
				ms.superstructure.addFlatQuad(i0, it0, it1, i1, 0, 0, 1, 1)
				ms.superstructure.addFlatQuad(it0, ot0, ot1, it1, 1, 0, 0, 1)
			}
		}
	}

	// Deck courtesy LED strips along the inner side-deck walkway coves.
	for _, side := range []float64{-1, 1} {
		for iz := 3; iz < 18; iz += 2 {
			t0 := float64(iz) / float64(nZ)
			t1 := float64(iz+1) / float64(nZ)
			p0 := mychbHullPoint(d, t0, 1.0, side)
			p1 := mychbHullPoint(d, t1, 1.0, side)
			lx := (p0.x+p1.x)*0.5 - side*(bulwarkThick+0.04)
			ly := (p0.y+p1.y)*0.5 + 0.06
			lz := (p0.z + p1.z) * 0.5
			ms.ledStrip.addBox(lx, ly, lz, 0.05, 0.04, math.Abs(p1.z-p0.z)*0.85)
		}
	}

	// Foredeck stainless anchor windlass, chain roller, and mooring cleats.
	windlassZ := mychbStationZ(d, 0.90)
	windlassY := mychbSheerY(d, 0.90)
	ms.accentTrim.addBox(0, windlassY+0.12, windlassZ, d.w*0.14, 0.24, d.l*0.032)
	ms.stainless.addCylinder(
		mychbV3(-d.w*0.04, windlassY+0.24, windlassZ),
		mychbV3(-d.w*0.04, windlassY+0.44, windlassZ),
		0.11, 0.09, 10, true,
	)
	ms.stainless.addCylinder(
		mychbV3(d.w*0.04, windlassY+0.24, windlassZ),
		mychbV3(d.w*0.04, windlassY+0.44, windlassZ),
		0.11, 0.09, 10, true,
	)
	// Mooring cleats on bow & stern gunwales.
	for _, tCleat := range []float64{0.06, 0.45, 0.86} {
		for _, side := range []float64{-1, 1} {
			p := mychbHullPoint(d, tCleat, 1.0, side)
			cy := p.y + bulwarkH + 0.05
			cx := p.x - side*bulwarkThick*0.5
			ms.stainless.addBox(cx, cy, p.z, 0.08, 0.07, 0.34)
		}
	}
}

func mychbBuildSwimPlatformAndStairs(ms *mychbMeshSet, d mychbDims) {
	platY := d.waterlineY + d.hullH*0.12
	platThick := d.hullH * 0.14
	platW := mychbHalfBeam(d, 0) * 1.88
	platZ0 := -d.l * 0.5
	platZ1 := d.sternZ + 0.12

	// Main swim platform hull fascia + teak decking top + perimeter rubrail.
	ms.hullPaint.addBox(0, platY-platThick*0.5, (platZ0+platZ1)*0.5, platW, platThick, platZ1-platZ0)
	ms.teakDeck.addBox(0, platY+0.025, (platZ0+platZ1)*0.5, platW*0.95, 0.05, (platZ1-platZ0)*0.92)
	ms.accentTrim.addBox(0, platY-platThick*0.35, platZ0-0.03, platW+0.08, platThick*0.45, 0.08)

	// Underwater transom LED strip bar under the swim platform.
	ms.ledStrip.addBox(0, platY-platThick-0.06, platZ0+0.12, platW*0.76, 0.07, 0.08)

	// Twin curved port & starboard stairs climbing from the swim platform to the aft main deck.
	deckY := mychbSheerY(d, 0.02)
	steps := 6
	stairW := mychbClamp(d.w*0.13, 0.55, 1.35)
	for _, side := range []float64{-1, 1} {
		outerX := mychbHalfBeam(d, 0.02) * 0.88
		handrailPts := make([]mychbVec3, 0, steps+2)
		for s := 0; s < steps; s++ {
			frac := float64(s+1) / float64(steps)
			sy := mychbLerp(platY, deckY, frac)
			// Gently curved sweep inward as stairs rise toward the aft deck.
			curveIn := math.Sin(frac*math.Pi*0.5) * d.w * 0.06
			cx := side * (outerX - stairW*0.5 - curveIn)
			sz := mychbLerp(platZ0+d.swimLen*0.38, d.sternZ+d.l*0.045, frac)
			stepDepth := (d.swimLen*0.62 + d.l*0.045) / float64(steps) * 1.15
			stepH := (deckY - platY) / float64(steps)

			// White riser block + teak step tread.
			ms.superstructure.addBox(cx, sy-stepH*0.5, sz, stairW, stepH, stepDepth)
			ms.teakDeck.addBox(cx, sy+0.02, sz, stairW*0.94, 0.04, stepDepth*0.92)

			// Inner cheek wall + handrail path point.
			innerRailX := cx - side*(stairW*0.48)
			handrailPts = append(handrailPts, mychbV3(innerRailX, sy+0.78, sz))
			if s%2 == 0 || s == steps-1 {
				ms.stainless.addCylinder(
					mychbV3(innerRailX, sy, sz),
					mychbV3(innerRailX, sy+0.78, sz),
					0.022, 0.022, 6, true,
				)
			}
		}
		ms.stainless.addTubePath(handrailPts, 0.026, 6)
	}

	// Transom tender garage door panel between the twin stairs.
	garageW := platW * 0.44
	garageH := (deckY - platY) * 0.82
	ms.superstructure.addBox(0, platY+garageH*0.5, d.sternZ-0.04, garageW, garageH, 0.14)
	ms.accentTrim.addBox(0, platY+garageH*0.5, d.sternZ-0.12, garageW*0.92, 0.04, 0.04)
}

func mychbBuildBowRails(ms *mychbMeshSet, d mychbDims) {
	railH := mychbClamp(d.hullH*0.28, 0.72, 1.15)
	bulwarkH := d.hullH * 0.24
	if d.style == mychbStyleExpress {
		bulwarkH = d.hullH * 0.17
	} else if d.style == mychbStyleExplorer {
		bulwarkH = d.hullH * 0.30
	}
	railR := mychbClamp(d.w*0.0042, 0.022, 0.045)
	const segs = 14
	startT := 0.34
	if d.style == mychbStyleExpress {
		startT = 0.44
	}

	bowTip := mychbHullPoint(d, 0.99, 1.0, 0)
	bowTop := mychbV3(0, bowTip.y+bulwarkH+railH*1.08, bowTip.z)
	bowMid := mychbV3(0, bowTip.y+bulwarkH+railH*0.55, bowTip.z)

	for _, side := range []float64{-1, 1} {
		topPts := make([]mychbVec3, 0, segs+2)
		midPts := make([]mychbVec3, 0, segs+2)
		for i := 0; i <= segs; i++ {
			t := mychbLerp(startT, 0.97, float64(i)/float64(segs))
			p := mychbHullPoint(d, t, 1.0, side)
			base := mychbV3(p.x*0.96, p.y+bulwarkH, p.z)
			top := mychbV3(p.x*0.96, p.y+bulwarkH+railH, p.z)
			mid := mychbV3(p.x*0.96, p.y+bulwarkH+railH*0.52, p.z)
			topPts = append(topPts, top)
			midPts = append(midPts, mid)
			if i%2 == 0 || i == segs {
				ms.stainless.addCylinder(base, top, railR*0.82, railR*0.82, 6, true)
			}
		}
		topPts = append(topPts, bowTop)
		midPts = append(midPts, bowMid)
		ms.stainless.addTubePath(topPts, railR, 6)
		ms.stainless.addTubePath(midPts, railR*0.70, 6)
	}
	// Bow pulpit stanchion.
	ms.stainless.addCylinder(
		mychbV3(0, bowTip.y+bulwarkH, bowTip.z),
		bowTop,
		railR*0.9, railR*0.9, 6, true,
	)
}

type mychbSuperInfo struct {
	flyY     float64
	flyZ0    float64
	flyZ1    float64
	flyHW    float64
	archZ    float64
	archTopY float64
	mainZ0   float64
	mainZ1   float64
	mainTopY float64
	bridgeY  float64
	bridgeZ1 float64
	bridgeHW float64
}

func mychbBuildSuperstructure(ms *mychbMeshSet, d mychbDims) mychbSuperInfo {
	deckY := mychbSheerY(d, 0.40)
	hw := d.w * 0.5

	var info mychbSuperInfo

	switch d.style {
	case mychbStyleExpress:
		// Sleek 1.5-deck sport express cruiser: low-slung raked coupe saloon + sport flybridge.
		mainH := d.h * 0.23
		mainTop := deckY + mainH
		z0 := mychbStationZ(d, 0.24)
		z1 := mychbStationZ(d, 0.70)
		bw := hw * 0.80
		tw := hw * 0.68

		ms.superstructure.addTaperedBox(deckY, mainTop, -bw, bw, z0, z1, -tw, tw, z0+d.l*0.03, z1-d.l*0.08)
		// Panoramic raked side saloon windows & forward swept windshield.
		mychbAddCabinGlazing(ms, deckY+mainH*0.18, mainTop-mainH*0.12, bw+0.02, tw+0.02, z0+d.l*0.03, z1-d.l*0.04, z0+d.l*0.05, z1-d.l*0.09, 4)
		// Aft sliding saloon glass doors.
		ms.saloonGlass.addBox(0, deckY+mainH*0.48, z0-0.03, bw*1.18, mainH*0.74, 0.08)
		ms.accentTrim.addBox(0, deckY+mainH*0.48, z0-0.06, 0.09, mainH*0.76, 0.08)

		// Sportbridge / upper helm deck.
		flyZ0 := z0 + d.l*0.04
		flyZ1 := z1 - d.l*0.10
		flyHW := tw * 0.96
		ms.teakDeck.addBox(0, mainTop+0.03, (flyZ0+flyZ1)*0.5, flyHW*1.86, 0.06, flyZ1-flyZ0)
		// Sleek wrap-around sport windscreen on flybridge.
		ms.saloonGlass.addTaperedBox(mainTop+0.06, mainTop+d.h*0.08, -flyHW*0.85, flyHW*0.85, flyZ1-d.l*0.07, flyZ1, -flyHW*0.78, flyHW*0.78, flyZ1-d.l*0.11, flyZ1-d.l*0.04)

		info = mychbSuperInfo{
			flyY:     mainTop + 0.06,
			flyZ0:    flyZ0,
			flyZ1:    flyZ1,
			flyHW:    flyHW,
			archZ:    flyZ0 + (flyZ1-flyZ0)*0.34,
			archTopY: mainTop + d.h*0.26,
			mainZ0:   z0,
			mainZ1:   z1,
			mainTopY: mainTop,
		}

	case mychbStyleExplorer:
		// Rugged ocean expedition yacht: tall forward pilothouse + aft work deck for crane & RIB tender.
		mainH := d.h * 0.21
		mainTop := deckY + mainH
		z0 := mychbStationZ(d, 0.34)
		z1 := mychbStationZ(d, 0.78)
		bw := hw * 0.82
		tw := hw * 0.78

		// Main expedition deckhouse.
		ms.superstructure.addTaperedBox(deckY, mainTop, -bw, bw, z0, z1, -tw, tw, z0+d.l*0.015, z1-d.l*0.025)
		mychbAddCabinGlazing(ms, deckY+mainH*0.24, mainTop-mainH*0.16, bw+0.02, tw+0.02, z0+d.l*0.03, z1-d.l*0.04, z0+d.l*0.03, z1-d.l*0.05, 5)
		ms.saloonGlass.addBox(0, deckY+mainH*0.48, z0-0.03, bw*0.85, mainH*0.72, 0.08)

		// Elevated forward pilothouse with distinctive reverse-raked explorer windshield (top overhangs forward).
		pilotH := d.h * 0.19
		pilotTop := mainTop + pilotH
		pz0 := z0 + d.l*0.06
		pz1 := z1 - d.l*0.02
		pw := tw * 0.88
		// Reverse-raked front: top Z extends slightly further forward than base Z for glare reduction.
		ms.superstructure.addTaperedBox(mainTop, pilotTop, -pw, pw, pz0, pz1-d.l*0.025, -pw*0.95, pw*0.95, pz0+d.l*0.02, pz1+d.l*0.015)
		mychbAddCabinGlazing(ms, mainTop+pilotH*0.24, pilotTop-pilotH*0.14, pw+0.02, pw*0.95+0.02, pz0+d.l*0.04, pz1-d.l*0.03, pz0+d.l*0.05, pz1+d.l*0.005, 4)

		// Upper observation/flybridge deck atop pilothouse.
		flyZ0 := pz0 + d.l*0.02
		flyZ1 := pz1 - d.l*0.02
		flyHW := pw * 0.90
		ms.teakDeck.addBox(0, pilotTop+0.03, (flyZ0+flyZ1)*0.5, flyHW*1.82, 0.06, flyZ1-flyZ0)
		// Rugged waist-high perimeter coaming around observation deck.
		coamH := d.h * 0.055
		ms.superstructure.addBox(-flyHW*0.92, pilotTop+coamH*0.5, (flyZ0+flyZ1)*0.5, 0.14, coamH, flyZ1-flyZ0)
		ms.superstructure.addBox(flyHW*0.92, pilotTop+coamH*0.5, (flyZ0+flyZ1)*0.5, 0.14, coamH, flyZ1-flyZ0)
		ms.superstructure.addBox(0, pilotTop+coamH*0.5, flyZ1, flyHW*1.86, coamH, 0.16)

		info = mychbSuperInfo{
			flyY:     pilotTop + 0.06,
			flyZ0:    flyZ0,
			flyZ1:    flyZ1,
			flyHW:    flyHW,
			archZ:    flyZ0 + (flyZ1-flyZ0)*0.45,
			archTopY: pilotTop + d.h*0.19,
			mainZ0:   z0,
			mainZ1:   z1,
			mainTopY: mainTop,
			bridgeY:  mainTop,
			bridgeZ1: pz1,
			bridgeHW: pw,
		}

	default:
		// 3-deck luxury superyacht: main saloon deck, upper bridge deck + wing bridges, top sun/flybridge deck.
		mainH := d.h * 0.19
		mainTop := deckY + mainH
		z0 := mychbStationZ(d, 0.22)
		z1 := mychbStationZ(d, 0.72)
		bw := hw * 0.84
		tw := hw * 0.78

		// Tier 1: Main saloon deckhouse.
		ms.superstructure.addTaperedBox(deckY, mainTop, -bw, bw, z0, z1, -tw, tw, z0+d.l*0.02, z1-d.l*0.04)
		mychbAddCabinGlazing(ms, deckY+mainH*0.18, mainTop-mainH*0.14, bw+0.02, tw+0.02, z0+d.l*0.03, z1-d.l*0.03, z0+d.l*0.04, z1-d.l*0.06, 6)
		// Aft curved/wide saloon glass doors.
		ms.saloonGlass.addBox(0, deckY+mainH*0.48, z0-0.03, bw*1.25, mainH*0.76, 0.08)
		ms.accentTrim.addBox(0, deckY+mainH*0.48, z0-0.06, 0.10, mainH*0.78, 0.08)

		// Tier 2: Upper bridge & owner's deck with overhanging aft deck overhang.
		upperH := d.h * 0.17
		upperTop := mainTop + upperH
		uz0 := z0 + d.l*0.04
		uz1 := z1 - d.l*0.05
		ubw := tw * 0.92
		utw := tw * 0.82
		// Extended upper aft deck slab.
		ms.superstructure.addBox(0, mainTop+0.10, (z0-d.l*0.04+uz1)*0.5, tw*1.96, 0.20, uz1-(z0-d.l*0.04))
		ms.teakDeck.addBox(0, mainTop+0.21, (z0-d.l*0.03+uz0)*0.5, tw*1.82, 0.04, uz0-(z0-d.l*0.03))
		// Upper deckhouse volume.
		ms.superstructure.addTaperedBox(mainTop+0.20, upperTop, -ubw, ubw, uz0, uz1, -utw, utw, uz0+d.l*0.02, uz1-d.l*0.05)
		mychbAddCabinGlazing(ms, mainTop+0.20+upperH*0.18, upperTop-upperH*0.14, ubw+0.02, utw+0.02, uz0+d.l*0.03, uz1-d.l*0.02, uz0+d.l*0.04, uz1-d.l*0.06, 5)
		ms.saloonGlass.addBox(0, mainTop+0.20+upperH*0.46, uz0-0.03, ubw*1.12, upperH*0.70, 0.08)

		// Tier 3: Top sun / flybridge deck with coaming & wrap-around glass windbreak.
		flyZ0 := uz0 + d.l*0.03
		flyZ1 := uz1 - d.l*0.06
		flyHW := utw * 0.94
		ms.superstructure.addBox(0, upperTop+0.08, (flyZ0+flyZ1)*0.5, flyHW*2.04, 0.16, flyZ1-flyZ0)
		ms.teakDeck.addBox(0, upperTop+0.17, (flyZ0+flyZ1)*0.5, flyHW*1.90, 0.04, (flyZ1-flyZ0)*0.94)
		// Perimeter stainless + tinted glass balcony rail around flybridge.
		coamH := d.h * 0.055
		ms.saloonGlass.addBox(-flyHW*0.95, upperTop+0.18+coamH*0.5, (flyZ0+flyZ1)*0.5, 0.05, coamH, (flyZ1-flyZ0)*0.92)
		ms.saloonGlass.addBox(flyHW*0.95, upperTop+0.18+coamH*0.5, (flyZ0+flyZ1)*0.5, 0.05, coamH, (flyZ1-flyZ0)*0.92)
		ms.saloonGlass.addBox(0, upperTop+0.18+coamH*0.5, flyZ1, flyHW*1.88, coamH, 0.06)
		ms.stainless.addBox(-flyHW*0.95, upperTop+0.18+coamH+0.03, (flyZ0+flyZ1)*0.5, 0.07, 0.05, (flyZ1-flyZ0)*0.94)
		ms.stainless.addBox(flyHW*0.95, upperTop+0.18+coamH+0.03, (flyZ0+flyZ1)*0.5, 0.07, 0.05, (flyZ1-flyZ0)*0.94)
		ms.stainless.addBox(0, upperTop+0.18+coamH+0.03, flyZ1, flyHW*1.92, 0.05, 0.07)

		info = mychbSuperInfo{
			flyY:     upperTop + 0.19,
			flyZ0:    flyZ0,
			flyZ1:    flyZ1,
			flyHW:    flyHW,
			archZ:    flyZ0 + (flyZ1-flyZ0)*0.44,
			archTopY: upperTop + 0.19 + d.h*0.18,
			mainZ0:   z0,
			mainZ1:   z1,
			mainTopY: mainTop,
			bridgeY:  mainTop + 0.20,
			bridgeZ1: uz1,
			bridgeHW: ubw,
		}
	}

	return info
}

// mychbAddCabinGlazing places panoramic side windows, mullions, and forward raked windshield on a cabin tier.
func mychbAddCabinGlazing(
	ms *mychbMeshSet,
	y0, y1 float64,
	bw, tw float64,
	bz0, bz1, tz0, tz1 float64,
	mullions int,
) {
	// Starboard & port panoramic window ribbons.
	for _, side := range []float64{-1, 1} {
		p00 := mychbV3(side*bw, y0, bz0)
		p10 := mychbV3(side*bw, y0, bz1)
		p11 := mychbV3(side*tw, y1, tz1)
		p01 := mychbV3(side*tw, y1, tz0)
		if side > 0 {
			ms.saloonGlass.addFlatQuad(p00, p01, p11, p10, 0, 0, 4, 1)
		} else {
			ms.saloonGlass.addFlatQuad(p00, p10, p11, p01, 0, 0, 4, 1)
		}

		// Vertical dark mullions dividing the panoramic glazing.
		for m := 1; m < mullions; m++ {
			frac := float64(m) / float64(mullions)
			bPt := mychbV3(side*(bw+0.015), y0, mychbLerp(bz0, bz1, frac))
			tPt := mychbV3(side*(tw+0.015), y1, mychbLerp(tz0, tz1, frac))
			ms.accentTrim.addCylinder(bPt, tPt, 0.032, 0.032, 6, true)
		}
	}

	// Forward raked wrap-around bridge/saloon windshield.
	fL0 := mychbV3(-bw*0.92, y0, bz1+0.02)
	fR0 := mychbV3(bw*0.92, y0, bz1+0.02)
	fR1 := mychbV3(tw*0.90, y1, tz1+0.02)
	fL1 := mychbV3(-tw*0.90, y1, tz1+0.02)
	ms.saloonGlass.addFlatQuad(fL0, fR0, fR1, fL1, 0, 0, 2, 1)
	// Center windshield mullion.
	ms.accentTrim.addCylinder(
		mychbV3(0, y0, bz1+0.03),
		mychbV3(0, y1, tz1+0.03),
		0.035, 0.035, 6, true,
	)
}

func mychbBuildRadarArchAndMast(ms *mychbMeshSet, d mychbDims, info mychbSuperInfo) {
	baseY := info.flyY
	topY := info.archTopY
	spanHW := info.flyHW * 0.92
	topHW := spanHW * 0.72
	archZ := info.archZ

	sweepZ := -d.l * 0.035
	if d.style == mychbStyleExpress {
		// Dramatic aft-swept aerodynamic sport arch.
		sweepZ = -d.l * 0.075
	} else if d.style == mychbStyleExplorer {
		// Forward-leaning heavy-duty expedition mast arch.
		sweepZ = d.l * 0.02
	}

	// Twin sculpted arch legs (port & starboard).
	legThickX := mychbClamp(d.w*0.042, 0.16, 0.42)
	legDepthZ := mychbClamp(d.l*0.032, 0.36, 1.10)
	for _, side := range []float64{-1, 1} {
		bx0 := side*spanHW - legThickX*0.5
		bx1 := side*spanHW + legThickX*0.5
		tx0 := side*topHW - legThickX*0.45
		tx1 := side*topHW + legThickX*0.45
		ms.superstructure.addTaperedBox(
			baseY, topY,
			bx0, bx1, archZ-legDepthZ*0.5, archZ+legDepthZ*0.5,
			tx0, tx1, archZ+sweepZ-legDepthZ*0.42, archZ+sweepZ+legDepthZ*0.42,
		)
	}

	// Cross-arch bridge wing connecting both legs.
	wingH := mychbClamp((topY-baseY)*0.16, 0.18, 0.45)
	wingZ := archZ + sweepZ
	ms.superstructure.addTaperedBox(
		topY-wingH, topY,
		-topHW-legThickX*0.5, topHW+legThickX*0.5, wingZ-legDepthZ*0.48, wingZ+legDepthZ*0.48,
		-topHW*0.94, topHW*0.94, wingZ-legDepthZ*0.36, wingZ+legDepthZ*0.36,
	)

	// Dual white satcom radomes mounted symmetrically on the radar arch.
	domeR := mychbClamp(d.w*0.068, 0.26, 0.68)
	domeSpread := topHW * 0.56
	for _, side := range []float64{-1, 1} {
		dx := side * domeSpread
		ms.stainless.addCylinder(
			mychbV3(dx, topY, wingZ),
			mychbV3(dx, topY+domeR*0.38, wingZ),
			domeR*0.42, domeR*0.52, 10, true,
		)
		ms.superstructure.addEllipsoid(
			mychbV3(dx, topY+domeR*1.05, wingZ),
			domeR, domeR*0.88, domeR,
			8, 12,
		)
	}

	// Central radar scanner pedestal + rotating open-array radar bar.
	radarBaseY := topY + domeR*0.45
	ms.superstructure.addBox(0, topY+domeR*0.22, wingZ+legDepthZ*0.18, domeR*0.85, domeR*0.44, domeR*0.65)
	ms.superstructure.addBox(0, radarBaseY+0.12, wingZ+legDepthZ*0.18, d.w*0.22, 0.12, 0.14)

	// Central signal mast reaching up to target height d.h, with spreaders & navigation lights.
	mastTopY := d.h
	if mastTopY < topY+0.6 {
		mastTopY = topY + 0.6
	}
	mastR := mychbClamp(d.w*0.012, 0.04, 0.11)
	ms.stainless.addCylinder(
		mychbV3(0, topY, wingZ-legDepthZ*0.15),
		mychbV3(0, mastTopY-0.12, wingZ-legDepthZ*0.15),
		mastR, mastR*0.55, 8, true,
	)
	// Mast cross-spreader bar.
	spreaderY := mychbLerp(topY, mastTopY, 0.62)
	spreaderW := topHW * 0.65
	ms.stainless.addCylinder(
		mychbV3(-spreaderW, spreaderY, wingZ-legDepthZ*0.15),
		mychbV3(spreaderW, spreaderY, wingZ-legDepthZ*0.15),
		mastR*0.45, mastR*0.45, 6, true,
	)

	// Masthead all-round white nav light + port/starboard spreader nav lamps.
	lightR := mychbClamp(d.w*0.016, 0.06, 0.14)
	ms.navLights.addEllipsoid(mychbV3(0, mastTopY-lightR*0.8, wingZ-legDepthZ*0.15), lightR, lightR, lightR, 6, 8)
	ms.navLights.addEllipsoid(mychbV3(-spreaderW, spreaderY+lightR*0.6, wingZ-legDepthZ*0.15), lightR*0.75, lightR*0.75, lightR*0.75, 6, 8)
	ms.navLights.addEllipsoid(mychbV3(spreaderW, spreaderY+lightR*0.6, wingZ-legDepthZ*0.15), lightR*0.75, lightR*0.75, lightR*0.75, 6, 8)
}

func mychbBuildFlybridgeHelmAndLounge(ms *mychbMeshSet, d mychbDims, info mychbSuperInfo, rng *mychbRNG) {
	y := info.flyY
	flyLen := info.flyZ1 - info.flyZ0
	if flyLen < 1.2 {
		return
	}

	// Forward flybridge helm console.
	helmZ := info.flyZ1 - flyLen*0.18
	helmW := info.flyHW * 0.92
	helmH := mychbClamp(d.h*0.075, 0.65, 1.05)
	ms.superstructure.addBox(0, y+helmH*0.5, helmZ, helmW, helmH, flyLen*0.14)
	ms.accentTrim.addBox(0, y+helmH+0.06, helmZ+0.05, helmW*0.90, 0.14, flyLen*0.12)
	// Stainless helm wheel & twin throttle levers.
	wheelZ := helmZ - flyLen*0.09
	ms.stainless.addCylinder(
		mychbV3(helmW*0.16, y+helmH*0.82, wheelZ+0.06),
		mychbV3(helmW*0.16, y+helmH*0.86, wheelZ-0.08),
		0.18, 0.18, 12, true,
	)
	ms.stainless.addCylinder(
		mychbV3(-helmW*0.06, y+helmH+0.08, helmZ),
		mychbV3(-helmW*0.06, y+helmH+0.26, helmZ-0.05),
		0.02, 0.025, 6, true,
	)

	// Twin captain helm chairs behind the console.
	chairZ := helmZ - flyLen*0.14
	for _, side := range []float64{-1, 1} {
		cx := side * helmW * 0.24
		ms.stainless.addCylinder(mychbV3(cx, y, chairZ), mychbV3(cx, y+0.44, chairZ), 0.045, 0.045, 8, true)
		ms.cushions.addBox(cx, y+0.50, chairZ, 0.54, 0.12, 0.50)
		ms.cushions.addBox(cx, y+0.82, chairZ-0.21, 0.52, 0.58, 0.11)
	}

	// Aft flybridge lounge sunbeds & teak coffee table.
	sunZ := info.flyZ0 + flyLen*0.24
	sunW := info.flyHW * 0.62
	sunLen := flyLen * 0.34
	for _, side := range []float64{-1, 1} {
		sx := side * (info.flyHW * 0.44)
		jitter := rng.rangeFloat(-0.02, 0.02)
		// Sunbed base frame.
		ms.superstructure.addBox(sx, y+0.18, sunZ+jitter, sunW, 0.36, sunLen)
		// Plush sunbed mattress.
		ms.cushions.addBox(sx, y+0.42, sunZ+jitter, sunW*0.96, 0.14, sunLen*0.96)
		// Angled bolster headrest pillow.
		ms.cushions.addBox(sx, y+0.54, sunZ+sunLen*0.36+jitter, sunW*0.88, 0.16, sunLen*0.22)
	}
	// Center teak table between the sunbeds/lounge.
	tableZ := info.flyZ0 + flyLen*0.50
	ms.stainless.addCylinder(mychbV3(0, y, tableZ), mychbV3(0, y+0.52, tableZ), 0.055, 0.055, 8, true)
	ms.teakDeck.addBox(0, y+0.55, tableZ, info.flyHW*0.56, 0.06, flyLen*0.18)
}

// --- Style-specific signature features ---

func mychbBuildSuperyachtFeatures(ms *mychbMeshSet, d mychbDims, info mychbSuperInfo) {
	// 1. Bow helipad circle on foredeck.
	heliZ := mychbStationZ(d, 0.82)
	heliY := mychbSheerY(d, 0.82) + 0.14
	heliR := mychbClamp(mychbHalfBeam(d, 0.82)*0.82, 1.35, 4.4)
	// Raised circular helipad deck pedestal + non-skid dark landing surface.
	ms.superstructure.addCylinder(mychbV3(0, heliY-0.18, heliZ), mychbV3(0, heliY, heliZ), heliR*1.04, heliR*1.04, 24, true)
	ms.accentTrim.addCylinder(mychbV3(0, heliY, heliZ), mychbV3(0, heliY+0.04, heliZ), heliR*0.95, heliR*0.95, 24, true)
	// Crisp white "H" helipad marking & perimeter aiming ring segments.
	barW := heliR * 0.12
	barLen := heliR * 0.78
	ms.superstructure.addBox(-heliR*0.26, heliY+0.055, heliZ, barW, 0.025, barLen)
	ms.superstructure.addBox(heliR*0.26, heliY+0.055, heliZ, barW, 0.025, barLen)
	ms.superstructure.addBox(0, heliY+0.055, heliZ, heliR*0.54, 0.025, barW)
	// Perimeter helipad LED markers around the circle.
	for i := 0; i < 12; i++ {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		lx := math.Cos(ang) * heliR * 0.99
		lz := heliZ + math.Sin(ang)*heliR*0.99
		ms.ledStrip.addBox(lx, heliY+0.06, lz, 0.12, 0.06, 0.12)
	}

	// 2. Aft infinity deck pool on main aft deck.
	poolZ := mychbLerp(d.sternZ+d.l*0.055, info.mainZ0-d.l*0.025, 0.5)
	poolLen := math.Max(1.4, (info.mainZ0-d.sternZ)*0.56)
	poolW := mychbHalfBeam(d, 0.10) * 1.05
	poolY := mychbSheerY(d, 0.10)
	poolH := d.hullH * 0.24
	// Pool coaming walls + glass infinity aft spillover edge.
	wallT := 0.16
	ms.superstructure.addBox(-poolW*0.5, poolY+poolH*0.5, poolZ, wallT, poolH, poolLen)
	ms.superstructure.addBox(poolW*0.5, poolY+poolH*0.5, poolZ, wallT, poolH, poolLen)
	ms.superstructure.addBox(0, poolY+poolH*0.5, poolZ+poolLen*0.5, poolW+wallT, poolH, wallT)
	ms.saloonGlass.addBox(0, poolY+poolH*0.5, poolZ-poolLen*0.5, poolW-wallT*0.5, poolH*0.92, 0.07)
	// Luminous turquoise infinity pool water volume.
	ms.poolWater.addBox(0, poolY+poolH*0.46, poolZ, poolW-wallT, poolH*0.84, poolLen-wallT)
	// Poolside teak loungers flanking port & starboard of the pool.
	for _, side := range []float64{-1, 1} {
		lx := side * (poolW*0.5 + 0.52)
		if math.Abs(lx) < mychbHalfBeam(d, 0.10)*0.86 {
			ms.cushions.addBox(lx, poolY+0.24, poolZ, 0.62, 0.16, poolLen*0.72)
		}
	}

	// 3. Twin cantilevered wing bridges on the upper bridge deck.
	wingY := info.bridgeY
	wingZ := info.bridgeZ1 - d.l*0.06
	wingOut := d.w*0.5 + d.w*0.11
	wingLen := d.l * 0.065
	wingH := d.h * 0.075
	for _, side := range []float64{-1, 1} {
		innerX := side * info.bridgeHW * 0.92
		outerX := side * wingOut
		cx := (innerX + outerX) * 0.5
		sx := math.Abs(outerX - innerX)
		// Cantilevered white bridge wing deck + support strut.
		ms.superstructure.addBox(cx, wingY+0.12, wingZ, sx, 0.24, wingLen)
		ms.teakDeck.addBox(cx, wingY+0.25, wingZ, sx*0.92, 0.04, wingLen*0.88)
		ms.superstructure.addBox(outerX-side*0.08, wingY+0.24+wingH*0.5, wingZ, 0.16, wingH, wingLen)
		ms.saloonGlass.addBox(cx, wingY+0.24+wingH*0.5, wingZ+wingLen*0.5, sx, wingH*0.85, 0.06)
		// Docking control pod on wing tip.
		ms.accentTrim.addBox(outerX-side*0.28, wingY+0.24+wingH*0.65, wingZ, 0.34, wingH*0.5, 0.42)
		// Port/starboard navigation side lights on wing bridge tips.
		ms.navLights.addBox(outerX+side*0.04, wingY+0.24+wingH*0.7, wingZ+wingLen*0.2, 0.08, 0.12, 0.16)
	}
}

func mychbBuildExpressFeatures(ms *mychbMeshSet, d mychbDims, info mychbSuperInfo) {
	// 1. Aft plush sunpad over the cockpit engine hatch.
	padY := mychbSheerY(d, 0.12)
	padZ := mychbLerp(d.sternZ+d.l*0.05, info.mainZ0-d.l*0.02, 0.5)
	padLen := math.Max(1.3, (info.mainZ0-d.sternZ)*0.56)
	padW := mychbHalfBeam(d, 0.12) * 1.18

	ms.superstructure.addBox(0, padY+0.24, padZ, padW, 0.48, padLen)
	// Multi-bolster contoured sport sunpad cushions.
	bolsters := 3
	bw := (padW * 0.94) / float64(bolsters)
	for i := 0; i < bolsters; i++ {
		bx := -padW*0.47 + bw*(float64(i)+0.5)
		ms.cushions.addBox(bx, padY+0.55, padZ, bw*0.93, 0.15, padLen*0.94)
		// Raised angled headrest pillow at forward end of sunpad.
		ms.cushions.addBox(bx, padY+0.68, padZ+padLen*0.34, bw*0.86, 0.16, padLen*0.22)
	}
	// Stainless grab rails flanking the sunpad.
	for _, side := range []float64{-1, 1} {
		rx := side * (padW*0.5 + 0.08)
		ms.stainless.addCylinder(
			mychbV3(rx, padY+0.58, padZ-padLen*0.42),
			mychbV3(rx, padY+0.58, padZ+padLen*0.42),
			0.024, 0.024, 6, true,
		)
	}

	// 2. Foredeck recessed sport sunpad lounge.
	foreZ := mychbStationZ(d, 0.80)
	foreY := mychbSheerY(d, 0.80)
	foreW := mychbHalfBeam(d, 0.80) * 1.05
	ms.cushions.addBox(0, foreY+0.12, foreZ, foreW, 0.16, d.l*0.11)

	// 3. Prominent dual sport stainless exhausts recessed into the transom above the swim platform.
	exY := d.waterlineY + d.hullH*0.24
	exSpread := mychbHalfBeam(d, 0) * 0.56
	exR := mychbClamp(d.w*0.036, 0.14, 0.34)
	for _, side := range []float64{-1, 1} {
		ex := side * exSpread
		// Outer polished stainless exhaust sleeve.
		ms.stainless.addCylinder(
			mychbV3(ex, exY, d.sternZ+0.12),
			mychbV3(ex, exY, d.sternZ-0.22),
			exR, exR*0.95, 14, true,
		)
		// Dark recessed exhaust bore.
		ms.accentTrim.addCylinder(
			mychbV3(ex, exY, d.sternZ-0.16),
			mychbV3(ex, exY, d.sternZ-0.24),
			exR*0.74, exR*0.74, 12, true,
		)
	}
}

func mychbBuildExplorerFeatures(ms *mychbMeshSet, d mychbDims, info mychbSuperInfo) {
	deckY := mychbSheerY(d, 0.16)
	workZ0 := d.sternZ + d.l*0.05
	workZ1 := info.mainZ0 - d.l*0.02
	workMidZ := (workZ0 + workZ1) * 0.5
	workLen := math.Max(2.0, workZ1-workZ0)

	// 1. Stowed RIB (Rigid Inflatable Boat) tender on deck chocks (port/center of aft work deck).
	ribX := -mychbHalfBeam(d, 0.16) * 0.14
	ribZ := workMidZ
	ribLen := math.Min(workLen*0.78, d.l*0.21)
	ribW := math.Min(d.w*0.34, ribLen*0.44)
	ribBaseY := deckY + 0.18

	// Twin steel deck cradle chocks supporting the RIB.
	for _, dz := range []float64{-ribLen * 0.28, ribLen * 0.28} {
		ms.accentTrim.addBox(ribX, deckY+0.12, ribZ+dz, ribW*0.76, 0.24, 0.14)
	}

	// RIB fiberglass V-hull inner floor + transom.
	ms.superstructure.addTaperedBox(
		ribBaseY, ribBaseY+ribW*0.26,
		ribX-ribW*0.30, ribX+ribW*0.30, ribZ-ribLen*0.44, ribZ+ribLen*0.36,
		ribX-ribW*0.38, ribX+ribW*0.38, ribZ-ribLen*0.44, ribZ+ribLen*0.46,
	)
	// RIB dark inflatable hypalon pontoon tubes along port, starboard, and curved bow collar.
	tubeR := ribW * 0.18
	tubeY := ribBaseY + ribW*0.24
	for _, side := range []float64{-1, 1} {
		ms.accentTrim.addCylinder(
			mychbV3(ribX+side*ribW*0.40, tubeY, ribZ-ribLen*0.48),
			mychbV3(ribX+side*ribW*0.38, tubeY, ribZ+ribLen*0.30),
			tubeR, tubeR*0.95, 10, true,
		)
		// Tapered bow cone connecting to nose.
		ms.accentTrim.addCylinder(
			mychbV3(ribX+side*ribW*0.38, tubeY, ribZ+ribLen*0.30),
			mychbV3(ribX, tubeY+tubeR*0.18, ribZ+ribLen*0.50),
			tubeR*0.95, tubeR*0.72, 10, true,
		)
	}
	// RIB center console & aft outboard motor.
	ms.superstructure.addBox(ribX, tubeY+tubeR*0.75, ribZ-ribLen*0.02, ribW*0.32, ribW*0.34, ribLen*0.16)
	ms.saloonGlass.addBox(ribX, tubeY+tubeR*1.45, ribZ+ribLen*0.04, ribW*0.30, ribW*0.20, 0.05)
	ms.accentTrim.addBox(ribX, tubeY+tubeR*0.35, ribZ-ribLen*0.48, ribW*0.22, ribW*0.38, ribLen*0.11)

	// 2. Articulated hydraulic aft tender crane mounted on starboard side of aft work deck.
	craneX := mychbHalfBeam(d, 0.18) * 0.64
	craneZ := workZ1 - workLen*0.22
	pedH := d.h * 0.16
	pedR := mychbClamp(d.w*0.032, 0.14, 0.34)
	// Heavy crane pedestal + slewing turret.
	ms.superstructure.addCylinder(mychbV3(craneX, deckY, craneZ), mychbV3(craneX, deckY+pedH, craneZ), pedR*1.2, pedR, 10, true)
	ms.accentTrim.addBox(craneX, deckY+pedH+0.12, craneZ, pedR*2.4, 0.28, pedR*2.4)

	// Main articulated boom arm angling up and aft over the tender.
	pPivot := mychbV3(craneX, deckY+pedH+0.18, craneZ)
	pKnuckle := mychbV3(craneX-d.w*0.14, deckY+pedH+d.h*0.15, craneZ-workLen*0.26)
	pTip := mychbV3(craneX-d.w*0.30, deckY+pedH+d.h*0.09, craneZ-workLen*0.46)
	ms.accentTrim.addCylinder(pPivot, pKnuckle, pedR*0.62, pedR*0.52, 8, true)
	ms.accentTrim.addCylinder(pKnuckle, pTip, pedR*0.48, pedR*0.36, 8, true)
	// Stainless hydraulic lifting ram cylinder.
	ms.stainless.addCylinder(
		mychbV3(craneX, deckY+pedH*0.55, craneZ-pedR),
		mychbV3(mychbLerp(pPivot.x, pKnuckle.x, 0.55), mychbLerp(pPivot.y, pKnuckle.y, 0.55), mychbLerp(pPivot.z, pKnuckle.z, 0.55)),
		pedR*0.26, pedR*0.24, 8, true,
	)
	// Winch cable & hook at boom tip.
	ms.stainless.addCylinder(pTip, mychbV3(pTip.x, pTip.y-d.h*0.09, pTip.z), 0.025, 0.025, 6, true)
	ms.accentTrim.addEllipsoid(mychbV3(pTip.x, pTip.y-d.h*0.10, pTip.z), 0.09, 0.12, 0.09, 6, 8)
}

// --- Material definitions & scene assembly ---

func mychbHullColor(style string) (math3d.Vec4, float32, float32) {
	switch style {
	case mychbStyleExpress:
		return math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.94, W: 1.0}, 0.16, 0.35
	case mychbStyleExplorer:
		return math3d.Vec4{X: 0.14, Y: 0.21, Z: 0.30, W: 1.0}, 0.32, 0.22
	default:
		return math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.97, W: 1.0}, 0.18, 0.10
	}
}

func mychbCushionColor(style string) math3d.Vec4 {
	switch style {
	case mychbStyleExpress:
		return math3d.Vec4{X: 0.74, Y: 0.48, Z: 0.28, W: 1.0}
	case mychbStyleExplorer:
		return math3d.Vec4{X: 0.48, Y: 0.50, Z: 0.48, W: 1.0}
	default:
		return math3d.Vec4{X: 0.91, Y: 0.88, Z: 0.82, W: 1.0}
	}
}

func mychbBuildScene(opts mychbOptions) (*scenemodel.Built, mychbReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mychbDefaultStyle
	}
	switch style {
	case mychbStyleSuperyacht, mychbStyleExpress, mychbStyleExplorer:
	default:
		return nil, mychbReport{}, fmt.Errorf("gen mesh yacht: unsupported style %q", opts.Style)
	}
	opts.Style = style

	if opts.Width == 0 {
		opts.Width = mychbDefaultWidth
	}
	if opts.Depth == 0 {
		opts.Depth = mychbDefaultDepth
	}
	if opts.Height == 0 {
		opts.Height = mychbDefaultHeight
	}

	rng := mychbNewRNG(opts.Seed)
	d := mychbComputeDims(opts)
	ms := mychbNewMeshSet()

	mychbBuildHull(ms, d, rng)
	mychbBuildDeckAndBulwarks(ms, d, rng)
	mychbBuildSwimPlatformAndStairs(ms, d)
	mychbBuildBowRails(ms, d)
	info := mychbBuildSuperstructure(ms, d)
	mychbBuildRadarArchAndMast(ms, d, info)
	mychbBuildFlybridgeHelmAndLounge(ms, d, info, rng)

	switch d.style {
	case mychbStyleExpress:
		mychbBuildExpressFeatures(ms, d, info)
	case mychbStyleExplorer:
		mychbBuildExplorerFeatures(ms, d, info)
	default:
		mychbBuildSuperyachtFeatures(ms, d, info)
	}

	// Ground the entire yacht precisely at y = 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		for _, sm := range ms.all() {
			for i, p := range sm.positions {
				sm.positions[i] = math3d.Vec3{X: p.X, Y: float32(float64(p.Y) - minY), Z: p.Z}
			}
		}
	}

	hullCol, hullRough, hullMetal := mychbHullColor(opts.Style)
	cushionCol := mychbCushionColor(opts.Style)

	glassBase := math3d.Vec4{X: 0.06, Y: 0.10, Z: 0.15, W: 1.0}
	glassEmit := math3d.Vec3{}
	ledBase := math3d.Vec4{X: 0.18, Y: 0.24, Z: 0.28, W: 1.0}
	ledEmit := math3d.Vec3{}
	navBase := math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.18, W: 1.0}
	navEmit := math3d.Vec3{}
	poolEmit := math3d.Vec3{}
	if opts.Lit {
		glassBase = math3d.Vec4{X: 0.28, Y: 0.23, Z: 0.16, W: 1.0}
		glassEmit = math3d.Vec3{X: 0.85, Y: 0.56, Z: 0.24}
		ledBase = math3d.Vec4{X: 0.24, Y: 0.84, Z: 0.98, W: 1.0}
		ledEmit = math3d.Vec3{X: 0.35, Y: 1.15, Z: 1.45}
		navBase = math3d.Vec4{X: 1.0, Y: 0.92, Z: 0.74, W: 1.0}
		navEmit = math3d.Vec3{X: 1.40, Y: 1.05, Z: 0.55}
		poolEmit = math3d.Vec3{X: 0.06, Y: 0.36, Z: 0.48}
	}

	entries := []struct {
		sm  *mychbSubmesh
		mat scenemodel.Material
	}{
		{
			sm: ms.hullPaint,
			mat: scenemodel.Material{
				Name:      "yacht_hull_paint",
				BaseColor: hullCol,
				Roughness: hullRough,
				Metallic:  hullMetal,
			},
		},
		{
			sm: ms.bootStripe,
			mat: scenemodel.Material{
				Name:      "yacht_boot_stripe",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.11, Z: 0.15, W: 1.0},
				Roughness: 0.30,
				Metallic:  0.18,
			},
		},
		{
			sm: ms.teakDeck,
			mat: scenemodel.Material{
				Name:      "yacht_teak_deck",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.42, Z: 0.24, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.superstructure,
			mat: scenemodel.Material{
				Name:      "yacht_superstructure",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.96, Z: 0.98, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.08,
			},
		},
		{
			sm: ms.saloonGlass,
			mat: scenemodel.Material{
				Name:      "yacht_saloon_glass",
				BaseColor: glassBase,
				Emissive:  glassEmit,
				Roughness: 0.10,
				Metallic:  0.20,
			},
		},
		{
			sm: ms.stainless,
			mat: scenemodel.Material{
				Name:      "yacht_stainless",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.90, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.94,
			},
		},
		{
			sm: ms.cushions,
			mat: scenemodel.Material{
				Name:      "yacht_cushions",
				BaseColor: cushionCol,
				Roughness: 0.72,
				Metallic:  0.02,
			},
		},
		{
			sm: ms.accentTrim,
			mat: scenemodel.Material{
				Name:      "yacht_accent_trim",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
				Roughness: 0.56,
				Metallic:  0.25,
			},
		},
		{
			sm: ms.poolWater,
			mat: scenemodel.Material{
				Name:      "yacht_pool_water",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.62, Z: 0.78, W: 1.0},
				Emissive:  poolEmit,
				Roughness: 0.08,
				Metallic:  0.05,
			},
		},
		{
			sm: ms.ledStrip,
			mat: scenemodel.Material{
				Name:      "yacht_led_strip",
				BaseColor: ledBase,
				Emissive:  ledEmit,
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sm: ms.navLights,
			mat: scenemodel.Material{
				Name:      "yacht_nav_lights",
				BaseColor: navBase,
				Emissive:  navEmit,
				Roughness: 0.12,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("yachtboat")
	if err := root.AddChild(node); err != nil {
		return nil, mychbReport{}, fmt.Errorf("gen mesh yacht: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"yachtboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "yachtboat",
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

	rep := mychbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mychbCleanVec3(bMin),
		BoundsMax: mychbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mychbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mychbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshyacht-*.tmp")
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

func mychbWriteGLB(outPath string, opts mychbOptions) (mychbReport, error) {
	built, rep, err := mychbBuildScene(opts)
	if err != nil {
		return mychbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mychbReport{}, fmt.Errorf("gen mesh yacht: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mychbReport{}, fmt.Errorf("gen mesh yacht: mkdir: %w", err)
	}
	if err := mychbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mychbReport{}, fmt.Errorf("gen mesh yacht: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
