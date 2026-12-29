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
	mcrgsDefaultStyle  = "container"
	mcrgsDefaultWidth  = 22.0
	mcrgsDefaultDepth  = 96.0
	mcrgsDefaultHeight = 28.0
	mcrgsDefaultLoad   = 0.8
	mcrgsDefaultLit    = false
	mcrgsDefaultSeed   = int64(1)
)

var MeshcargoshipCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshcargoship",
	Summary: "Generate procedural commercial freighter vessel GLBs: stacked container ship, bulk grain/ore carrier, crude oil tanker, panamax and feeder containership, and handysize bulk carrier",
	Define:  mcrgsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"panamax", "panamax"}, {"feeder", "feeder"}, {"handysize-bulk", "bulk"}},
	Command: mcntsCommand,
})

type mcrgsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Load   float64
	Lit    bool
	Seed   int64
}

type mcrgsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Load      float64    `json:"load"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrgsResult struct {
	clikit.Result
	mcrgsReport
}

func mcrgsDefaultOptions() mcrgsOptions {
	return mcrgsOptions{
		Style:  mcrgsDefaultStyle,
		Width:  mcrgsDefaultWidth,
		Depth:  mcrgsDefaultDepth,
		Height: mcrgsDefaultHeight,
		Load:   mcrgsDefaultLoad,
		Lit:    mcrgsDefaultLit,
		Seed:   mcrgsDefaultSeed,
	}
}

func mcrgsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mcrgsDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		load    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", defaults.Style, "cargo freighter `style`: container, bulk, or tanker")
	fs.Float64Var(&width, "width", defaults.Width, "hull beam width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall hull length along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vessel height from keel to mast top in `metres` (> 0)")
	fs.Float64Var(&load, "load", defaults.Load, "cargo fill `density` in [0, 1] for container stacks or deck load")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate bridge windows, deck floodlights, and mast navigation beacons")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for cargo arrangement and color variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cargoship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cargoship needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mcrgsValidStyle(style) {
			return clikit.Usagef("-style must be container, bulk, or tanker, got %q", style)
		}

		if !mcrgsIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mcrgsIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mcrgsIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !mcrgsIsFinite(load) || load < 0 || load > 1 {
			return clikit.Usagef("-load must be finite and in [0, 1], got %v", load)
		}

		opts := mcrgsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Load:   load,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mcrgsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrgsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcargoship"},
			mcrgsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, load=%.2f, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Load, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrgsValidStyle(s string) bool {
	switch s {
	case "container", "bulk", "tanker":
		return true
	default:
		return false
	}
}

func mcrgsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrgsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcrgsSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := mcrgsClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func mcrgsSRGBToLinear(c float64) float64 {
	c = mcrgsClamp(c, 0, 1)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mcrgsSRGB3(r, g, b float64) [3]float64 {
	return [3]float64{mcrgsSRGBToLinear(r), mcrgsSRGBToLinear(g), mcrgsSRGBToLinear(b)}
}

func mcrgsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

type mcrgsVec3 struct {
	x, y, z float64
}

func mcrgsV3(x, y, z float64) mcrgsVec3 {
	return mcrgsVec3{x: x, y: y, z: z}
}

func (v mcrgsVec3) add(o mcrgsVec3) mcrgsVec3 {
	return mcrgsVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mcrgsVec3) sub(o mcrgsVec3) mcrgsVec3 {
	return mcrgsVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mcrgsVec3) mul(s float64) mcrgsVec3 {
	return mcrgsVec3{v.x * s, v.y * s, v.z * s}
}

func (v mcrgsVec3) dot(o mcrgsVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mcrgsVec3) cross(o mcrgsVec3) mcrgsVec3 {
	return mcrgsVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mcrgsVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mcrgsVec3) norm() mcrgsVec3 {
	l := v.len()
	if l < 1e-12 {
		return mcrgsVec3{0, 1, 0}
	}
	return mcrgsVec3{v.x / l, v.y / l, v.z / l}
}

func mcrgsBasis(axis mcrgsVec3) (mcrgsVec3, mcrgsVec3, mcrgsVec3) {
	w := axis.norm()
	ref := mcrgsV3(0, 1, 0)
	if math.Abs(w.dot(ref)) > 0.92 {
		ref = mcrgsV3(1, 0, 0)
	}
	u := ref.cross(w).norm()
	v := w.cross(u).norm()
	return u, v, w
}

type mcrgsRNG struct {
	state uint64
}

func mcrgsNewRNG(seed int64) *mcrgsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mcrgsRNG{state: s}
}

func (r *mcrgsRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrgsRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mcrgsRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mcrgsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrgsSubmesh) addVert(p, n mcrgsVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrgsSubmesh) addTri(a, b, c mcrgsVec3) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		return
	}
	nn := n.norm()
	i0 := m.addVert(a, nn, 0, 0)
	i1 := m.addVert(b, nn, 1, 0)
	i2 := m.addVert(c, nn, 0.5, 1)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mcrgsSubmesh) addQuad(a, b, c, d mcrgsVec3) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
		if n.len() < 1e-12 {
			return
		}
	}
	nn := n.norm()
	i0 := m.addVert(a, nn, 0, 0)
	i1 := m.addVert(b, nn, 1, 0)
	i2 := m.addVert(c, nn, 1, 1)
	i3 := m.addVert(d, nn, 0, 1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mcrgsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	m.addQuad(mcrgsV3(x1, y0, z1), mcrgsV3(x1, y0, z0), mcrgsV3(x1, y1, z0), mcrgsV3(x1, y1, z1))
	// -X
	m.addQuad(mcrgsV3(x0, y0, z0), mcrgsV3(x0, y0, z1), mcrgsV3(x0, y1, z1), mcrgsV3(x0, y1, z0))
	// +Y
	m.addQuad(mcrgsV3(x0, y1, z1), mcrgsV3(x1, y1, z1), mcrgsV3(x1, y1, z0), mcrgsV3(x0, y1, z0))
	// -Y
	m.addQuad(mcrgsV3(x0, y0, z0), mcrgsV3(x1, y0, z0), mcrgsV3(x1, y0, z1), mcrgsV3(x0, y0, z1))
	// +Z
	m.addQuad(mcrgsV3(x0, y0, z1), mcrgsV3(x1, y0, z1), mcrgsV3(x1, y1, z1), mcrgsV3(x0, y1, z1))
	// -Z
	m.addQuad(mcrgsV3(x1, y0, z0), mcrgsV3(x0, y0, z0), mcrgsV3(x0, y1, z0), mcrgsV3(x1, y1, z0))
}

func (m *mcrgsSubmesh) addBeam(p0, p1 mcrgsVec3, w, h float64) {
	axis := p1.sub(p0)
	if axis.len() < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	u, v, _ := mcrgsBasis(axis)
	hu := u.mul(w * 0.5)
	hv := v.mul(h * 0.5)

	a0 := p0.sub(hu).sub(hv)
	a1 := p0.add(hu).sub(hv)
	a2 := p0.add(hu).add(hv)
	a3 := p0.sub(hu).add(hv)

	b0 := p1.sub(hu).sub(hv)
	b1 := p1.add(hu).sub(hv)
	b2 := p1.add(hu).add(hv)
	b3 := p1.sub(hu).add(hv)

	m.addQuad(a0, a1, b1, b0)
	m.addQuad(a1, a2, b2, b1)
	m.addQuad(a2, a3, b3, b2)
	m.addQuad(a3, a0, b0, b3)
	m.addQuad(a3, a2, a1, a0)
	m.addQuad(b0, b1, b2, b3)
}

func (m *mcrgsSubmesh) addCylinder(p0, p1 mcrgsVec3, r0, r1 float64, segs int) {
	axis := p1.sub(p0)
	if axis.len() < 1e-6 || segs < 3 {
		return
	}
	if r0 < 1e-5 && r1 < 1e-5 {
		return
	}
	u, v, w := mcrgsBasis(axis)
	ring0 := make([]mcrgsVec3, segs)
	ring1 := make([]mcrgsVec3, segs)
	radDir := make([]mcrgsVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := u.mul(ca).add(v.mul(sa))
		radDir[i] = dir
		ring0[i] = p0.add(dir.mul(r0))
		ring1[i] = p1.add(dir.mul(r1))
	}
	for i := 0; i < segs; i++ {
		in := (i + 1) % segs
		// Outward winding around +w axis.
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := m.addVert(ring0[i], radDir[i], u0, 0)
		i1 := m.addVert(ring0[in], radDir[in], u1, 0)
		i2 := m.addVert(ring1[in], radDir[in], u1, 1)
		i3 := m.addVert(ring1[i], radDir[i], u0, 1)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}
	if r0 > 1e-5 {
		negW := w.mul(-1)
		c0 := m.addVert(p0, negW, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			ia := m.addVert(ring0[in], negW, 0, 0)
			ib := m.addVert(ring0[i], negW, 1, 0)
			m.indices = append(m.indices, c0, ia, ib)
		}
	}
	if r1 > 1e-5 {
		c1 := m.addVert(p1, w, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			in := (i + 1) % segs
			ia := m.addVert(ring1[i], w, 0, 0)
			ib := m.addVert(ring1[in], w, 1, 0)
			m.indices = append(m.indices, c1, ia, ib)
		}
	}
}

func (m *mcrgsSubmesh) addEllipsoid(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || stacks < 3 || slices < 4 {
		return
	}
	for s := 0; s < stacks; s++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(s)/float64(stacks)
		phi1 := -math.Pi*0.5 + math.Pi*float64(s+1)/float64(stacks)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		v0 := float64(s) / float64(stacks)
		v1 := float64(s+1) / float64(stacks)

		for k := 0; k < slices; k++ {
			th0 := 2.0 * math.Pi * float64(k) / float64(slices)
			th1 := 2.0 * math.Pi * float64(k+1) / float64(slices)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)
			u0 := float64(k) / float64(slices)
			u1 := float64(k+1) / float64(slices)

			pt := func(cp, sp, ct, st float64) (mcrgsVec3, mcrgsVec3) {
				p := mcrgsV3(cx+rx*cp*ct, cy+ry*sp, cz+rz*cp*st)
				n := mcrgsV3((cp*ct)/rx, sp/ry, (cp*st)/rz).norm()
				return p, n
			}

			p00, n00 := pt(cp0, sp0, ct0, st0)
			p10, n10 := pt(cp0, sp0, ct1, st1)
			p11, n11 := pt(cp1, sp1, ct1, st1)
			p01, n01 := pt(cp1, sp1, ct0, st0)

			if s > 0 {
				ia := m.addVert(p00, n00, u0, v0)
				ib := m.addVert(p11, n11, u1, v1)
				ic := m.addVert(p10, n10, u1, v0)
				m.indices = append(m.indices, ia, ib, ic)
			}
			if s < stacks-1 {
				ia := m.addVert(p00, n00, u0, v0)
				ib := m.addVert(p01, n01, u0, v1)
				ic := m.addVert(p11, n11, u1, v1)
				m.indices = append(m.indices, ia, ib, ic)
			}
		}
	}
}

type mcrgsBuilders struct {
	antifouling    *mcrgsSubmesh
	hullSteel      *mcrgsSubmesh
	deck           *mcrgsSubmesh
	superstructure *mcrgsSubmesh
	funnel         *mcrgsSubmesh
	darkMetal      *mcrgsSubmesh
	safetyYellow   *mcrgsSubmesh
	glass          *mcrgsSubmesh
	navRed         *mcrgsSubmesh
	navGreen       *mcrgsSubmesh
	floodlight     *mcrgsSubmesh
	cargoRed       *mcrgsSubmesh
	cargoBlue      *mcrgsSubmesh
	cargoGreen     *mcrgsSubmesh
	cargoOchre     *mcrgsSubmesh
	hatch          *mcrgsSubmesh
	ore            *mcrgsSubmesh
}

func mcrgsNewBuilders() *mcrgsBuilders {
	return &mcrgsBuilders{
		antifouling:    &mcrgsSubmesh{},
		hullSteel:      &mcrgsSubmesh{},
		deck:           &mcrgsSubmesh{},
		superstructure: &mcrgsSubmesh{},
		funnel:         &mcrgsSubmesh{},
		darkMetal:      &mcrgsSubmesh{},
		safetyYellow:   &mcrgsSubmesh{},
		glass:          &mcrgsSubmesh{},
		navRed:         &mcrgsSubmesh{},
		navGreen:       &mcrgsSubmesh{},
		floodlight:     &mcrgsSubmesh{},
		cargoRed:       &mcrgsSubmesh{},
		cargoBlue:      &mcrgsSubmesh{},
		cargoGreen:     &mcrgsSubmesh{},
		cargoOchre:     &mcrgsSubmesh{},
		hatch:          &mcrgsSubmesh{},
		ore:            &mcrgsSubmesh{},
	}
}

func (b *mcrgsBuilders) all() []*mcrgsSubmesh {
	return []*mcrgsSubmesh{
		b.antifouling,
		b.hullSteel,
		b.deck,
		b.superstructure,
		b.funnel,
		b.darkMetal,
		b.safetyYellow,
		b.glass,
		b.navRed,
		b.navGreen,
		b.floodlight,
		b.cargoRed,
		b.cargoBlue,
		b.cargoGreen,
		b.cargoOchre,
		b.hatch,
		b.ore,
	}
}

// mcrgsHalfBeam returns the hull half-beam at normalized longitudinal position t in [0, 1] (0=stern, 1=bow)
// and normalized vertical height u in [0, 1] (0=keel, 1=main deck).
func mcrgsHalfBeam(W, t, u float64) float64 {
	halfW := W * 0.5
	// Longitudinal planform factor.
	var lon float64
	switch {
	case t < 0.14:
		// Stern transom narrowing from midbody toward transom.
		s := mcrgsSmoothstep(0.0, 0.14, t)
		lon = 0.64 + 0.36*s
	case t <= 0.76:
		// Parallel midbody.
		lon = 1.0
	default:
		// Bow taper narrowing smoothly to stem.
		s := (t - 0.76) / 0.24
		lon = math.Pow(math.Max(0, 1.0-s*s), 0.72)
	}

	// Vertical section shaping: rounded bilge near keel, fuller stern/bow flare near deck.
	var sec float64
	if u < 0.22 {
		su := u / 0.22
		sec = 0.68 + 0.32*math.Sin(su*math.Pi*0.5)
	} else {
		sec = 1.0
	}

	// Stern skeg taper below waterline so rudder & propeller sit in a realistic stern recess.
	if t < 0.12 && u < 0.52 {
		sternT := 1.0 - mcrgsSmoothstep(0.0, 0.12, t)
		lowT := 1.0 - mcrgsSmoothstep(0.0, 0.52, u)
		sec *= 1.0 - 0.68*sternT*lowT
	}

	// Bow flare at upper freeboard.
	if t > 0.78 && u > 0.45 {
		bowT := mcrgsSmoothstep(0.78, 1.0, t)
		upT := mcrgsSmoothstep(0.45, 1.0, u)
		lon = math.Min(1.0, lon+0.12*bowT*upT*(1.0-0.75*bowT))
	}

	return halfW * lon * sec
}

// mcrgsDeckY returns the main deck height at longitudinal t in [0, 1], with subtle sheer rise at bow.
func mcrgsDeckY(hullH, t float64) float64 {
	sheer := 0.0
	if t > 0.78 {
		s := (t - 0.78) / 0.22
		sheer = hullH * 0.08 * s * s
	}
	return hullH + sheer
}

// mcrgsBuildHull constructs the lofted ocean-going freighter hull with anti-fouling lower hull,
// dark steel freeboard, bulbous bow, bilge keels, rudder, propeller, raised forecastle,
// anchor hawsepipes, breakwater, and weather deck.
func mcrgsBuildHull(b *mcrgsBuilders, opts mcrgsOptions, hullH, waterlineY float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	const lonSegs = 28
	const vLower = 4
	const vUpper = 4

	zAt := func(t float64) float64 {
		return -D*0.5 + t*D
	}

	// Precompute hull stations for both lower (anti-fouling) and upper (freeboard) bands.
	type mcrgsStation struct {
		t     float64
		z     float64
		deckY float64
		lower [vLower + 1]mcrgsVec3 // starboard side (+X)
		upper [vUpper + 1]mcrgsVec3
	}
	stations := make([]mcrgsStation, lonSegs+1)
	for i := 0; i <= lonSegs; i++ {
		t := float64(i) / float64(lonSegs)
		z := zAt(t)
		dy := mcrgsDeckY(hullH, t)
		st := mcrgsStation{t: t, z: z, deckY: dy}
		for j := 0; j <= vLower; j++ {
			fj := float64(j) / float64(vLower)
			y := waterlineY * fj
			u := y / dy
			x := mcrgsHalfBeam(W, t, u)
			st.lower[j] = mcrgsV3(x, y, z)
		}
		for j := 0; j <= vUpper; j++ {
			fj := float64(j) / float64(vUpper)
			y := waterlineY + (dy-waterlineY)*fj
			u := y / dy
			x := mcrgsHalfBeam(W, t, u)
			st.upper[j] = mcrgsV3(x, y, z)
		}
		stations[i] = st
	}

	mirrorX := func(p mcrgsVec3) mcrgsVec3 {
		return mcrgsV3(-p.x, p.y, p.z)
	}

	// Loft hull sides (starboard + port), bottom plate, and main weather deck.
	for i := 0; i < lonSegs; i++ {
		s0 := stations[i]
		s1 := stations[i+1]

		// Keel / flat bottom plate (downward normal -Y).
		p0R := s0.lower[0]
		p1R := s1.lower[0]
		p0L := mirrorX(p0R)
		p1L := mirrorX(p1R)
		b.antifouling.addQuad(p0L, p0R, p1R, p1L)

		// Lower anti-fouling hull sides.
		for j := 0; j < vLower; j++ {
			a := s0.lower[j]
			bb := s1.lower[j]
			c := s1.lower[j+1]
			d := s0.lower[j+1]
			// Starboard (+X outward): (s1 - s0) x (up) = +Z x +Y = -X, so reverse order.
			b.antifouling.addQuad(bb, a, d, c)
			// Port (-X outward).
			b.antifouling.addQuad(mirrorX(a), mirrorX(bb), mirrorX(c), mirrorX(d))
		}

		// Upper dark steel freeboard sides.
		for j := 0; j < vUpper; j++ {
			a := s0.upper[j]
			bb := s1.upper[j]
			c := s1.upper[j+1]
			d := s0.upper[j+1]
			b.hullSteel.addQuad(bb, a, d, c)
			b.hullSteel.addQuad(mirrorX(a), mirrorX(bb), mirrorX(c), mirrorX(d))
		}

		// Main weather deck surface (+Y normal).
		d0R := s0.upper[vUpper]
		d1R := s1.upper[vUpper]
		d0L := mirrorX(d0R)
		d1L := mirrorX(d1R)
		b.deck.addQuad(d0L, d1L, d1R, d0R)
	}

	// Cap stern transom (-Z outward).
	st0 := stations[0]
	for j := 0; j < vLower; j++ {
		a := st0.lower[j]
		c := st0.lower[j+1]
		b.antifouling.addQuad(a, mirrorX(a), mirrorX(c), c)
	}
	for j := 0; j < vUpper; j++ {
		a := st0.upper[j]
		c := st0.upper[j+1]
		b.hullSteel.addQuad(a, mirrorX(a), mirrorX(c), c)
	}

	// Bulbous bow protruding at the lower bow stem.
	bulbLen := D * 0.048
	bulbRadX := W * 0.085
	bulbRadY := waterlineY * 0.36
	bulbY := math.Max(bulbRadY+0.05, waterlineY*0.44)
	bulbZ := D*0.5 - bulbLen*0.18
	b.antifouling.addEllipsoid(0, bulbY, bulbZ, bulbRadX, bulbRadY, bulbLen, 8, 12)

	// Bilge keels along midbody bottom edges.
	keelLen := D * 0.44
	for _, side := range []float64{-1, 1} {
		kx := side * W * 0.43
		b.antifouling.addBox(kx, waterlineY*0.18, -D*0.02, W*0.025, waterlineY*0.12, keelLen)
	}

	// Stern rudder blade & propeller tucked under stern overhang (strictly y >= 0.05).
	rudderH := waterlineY * 0.68
	rudderY := rudderH*0.5 + 0.08
	rudderZ := -D*0.5 + D*0.032
	b.antifouling.addBox(0, rudderY, rudderZ, W*0.032, rudderH, D*0.036)
	b.darkMetal.addCylinder(
		mcrgsV3(0, rudderY+rudderH*0.48, rudderZ),
		mcrgsV3(0, waterlineY*1.05, rudderZ),
		W*0.018, W*0.018, 8,
	)

	propZ := -D*0.5 + D*0.070
	propY := waterlineY * 0.42
	propR := math.Min(waterlineY*0.34, W*0.14)
	b.darkMetal.addCylinder(
		mcrgsV3(0, propY, propZ-D*0.015),
		mcrgsV3(0, propY, propZ+D*0.035),
		propR*0.24, propR*0.22, 10,
	)
	for k := 0; k < 4; k++ {
		ang := float64(k) * math.Pi * 0.5
		dx := math.Cos(ang)
		dy := math.Sin(ang)
		p0 := mcrgsV3(dx*propR*0.20, propY+dy*propR*0.20, propZ)
		p1 := mcrgsV3(dx*propR, propY+dy*propR, propZ+D*0.004)
		b.darkMetal.addBeam(p0, p1, propR*0.28, propR*0.07)
	}

	// Side gunwale bulwark / rub rail along main deck from stern to forecastle.
	railH := math.Max(0.45, H*0.032)
	railThick := math.Max(0.24, W*0.016)
	for i := 0; i < lonSegs-4; i++ {
		s0 := stations[i]
		s1 := stations[i+1]
		for _, side := range []float64{-1, 1} {
			p0 := mcrgsV3(side*(s0.upper[vUpper].x-railThick*0.5), s0.deckY+railH*0.5, s0.z)
			p1 := mcrgsV3(side*(s1.upper[vUpper].x-railThick*0.5), s1.deckY+railH*0.5, s1.z)
			b.hullSteel.addBeam(p0, p1, railThick, railH)
		}
	}

	// Raised forecastle deck at the bow (t = 0.84..1.0).
	fcStart := lonSegs - 5
	fcRaise := H * 0.085
	for i := fcStart; i < lonSegs; i++ {
		s0 := stations[i]
		s1 := stations[i+1]
		y0Top := s0.deckY + fcRaise
		y1Top := s1.deckY + fcRaise
		x0 := s0.upper[vUpper].x * 0.99
		x1 := s1.upper[vUpper].x * 0.99

		// Starboard and port forecastle hull walls.
		b.hullSteel.addQuad(
			mcrgsV3(x1, s1.deckY, s1.z), mcrgsV3(x0, s0.deckY, s0.z),
			mcrgsV3(x0, y0Top, s0.z), mcrgsV3(x1, y1Top, s1.z),
		)
		b.hullSteel.addQuad(
			mcrgsV3(-x0, s0.deckY, s0.z), mcrgsV3(-x1, s1.deckY, s1.z),
			mcrgsV3(-x1, y1Top, s1.z), mcrgsV3(-x0, y0Top, s0.z),
		)
		// Forecastle deck plate.
		b.deck.addQuad(
			mcrgsV3(-x0, y0Top, s0.z), mcrgsV3(-x1, y1Top, s1.z),
			mcrgsV3(x1, y1Top, s1.z), mcrgsV3(x0, y0Top, s0.z),
		)
		// Forecastle perimeter bulwark rail.
		for _, side := range []float64{-1, 1} {
			b.hullSteel.addBeam(
				mcrgsV3(side*(x0-railThick*0.4), y0Top+railH*0.45, s0.z),
				mcrgsV3(side*(x1-railThick*0.4), y1Top+railH*0.45, s1.z),
				railThick, railH*0.9,
			)
		}
	}
	// Close aft face of raised forecastle step.
	fcSt := stations[fcStart]
	fcX := fcSt.upper[vUpper].x * 0.99
	b.hullSteel.addQuad(
		mcrgsV3(fcX, fcSt.deckY, fcSt.z), mcrgsV3(-fcX, fcSt.deckY, fcSt.z),
		mcrgsV3(-fcX, fcSt.deckY+fcRaise, fcSt.z), mcrgsV3(fcX, fcSt.deckY+fcRaise, fcSt.z),
	)

	// Angled V-shaped breakwater shield on the forecastle deck.
	bwY := fcSt.deckY + fcRaise + H*0.042
	bwZBase := fcSt.z + D*0.025
	bwZApex := fcSt.z + D*0.068
	bwHalfX := fcX * 0.72
	for _, side := range []float64{-1, 1} {
		b.hullSteel.addBeam(
			mcrgsV3(0, bwY, bwZApex),
			mcrgsV3(side*bwHalfX, bwY, bwZBase),
			W*0.025, H*0.084,
		)
	}

	// Port & starboard anchor hawsepipes and recessed stockless anchors on bow cheeks.
	hawseT := 0.89
	hawseZ := zAt(hawseT)
	hawseY := hullH * 0.82
	hawseX := mcrgsHalfBeam(W, hawseT, 0.82)
	for _, side := range []float64{-1, 1} {
		// Hawsepipe collar ring.
		b.darkMetal.addCylinder(
			mcrgsV3(side*(hawseX-W*0.02), hawseY, hawseZ),
			mcrgsV3(side*(hawseX+W*0.028), hawseY, hawseZ),
			W*0.042, W*0.038, 10,
		)
		// Stockless anchor crown + twin flukes hanging from hawsepipe.
		ax := side * (hawseX + W*0.026)
		b.darkMetal.addBox(ax, hawseY-hullH*0.10, hawseZ, W*0.022, hullH*0.18, D*0.014)
		b.darkMetal.addBox(ax, hawseY-hullH*0.18, hawseZ-D*0.010, W*0.026, hullH*0.10, D*0.008)
		b.darkMetal.addBox(ax, hawseY-hullH*0.18, hawseZ+D*0.010, W*0.026, hullH*0.10, D*0.008)
	}

	// Anchor windlasses & mooring bollards on forecastle deck.
	fcDeckMidY := fcSt.deckY + fcRaise
	windZ := fcSt.z + D*0.085
	for _, side := range []float64{-1, 1} {
		b.darkMetal.addBox(side*W*0.13, fcDeckMidY+H*0.028, windZ, W*0.085, H*0.056, D*0.024)
		b.darkMetal.addCylinder(
			mcrgsV3(side*W*0.07, fcDeckMidY+H*0.032, windZ),
			mcrgsV3(side*W*0.19, fcDeckMidY+H*0.032, windZ),
			H*0.022, H*0.022, 10,
		)
	}
	// Forward jackstaff / mast with bow floodlight beacon.
	jackZ := D*0.5 - D*0.032
	jackBaseY := mcrgsDeckY(hullH, 0.96) + fcRaise
	jackTopY := jackBaseY + H*0.20
	b.superstructure.addCylinder(
		mcrgsV3(0, jackBaseY, jackZ),
		mcrgsV3(0, jackTopY, jackZ),
		W*0.012, W*0.006, 8,
	)
	b.floodlight.addBox(0, jackTopY+H*0.01, jackZ, W*0.025, H*0.022, W*0.025)

	// Stern mooring winches & bollards.
	sternDeckZ := -D*0.5 + D*0.048
	for _, side := range []float64{-1, 1} {
		b.darkMetal.addBox(side*W*0.20, hullH+H*0.024, sternDeckZ, W*0.08, H*0.048, D*0.022)
		b.darkMetal.addCylinder(
			mcrgsV3(side*W*0.30, hullH, sternDeckZ+D*0.018),
			mcrgsV3(side*W*0.30, hullH+H*0.028, sternDeckZ+D*0.018),
			W*0.014, W*0.014, 8,
		)
	}
}

// mcrgsBuildSuperstructure constructs the tall aft accommodation tower, winged navigation bridge,
// radar mast, tall funnel stack, lifeboats on davits, and deck floodlights.
func mcrgsBuildSuperstructure(b *mcrgsBuilders, opts mcrgsOptions, hullH float64) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	// Position superstructure aft; slightly further aft on tanker to leave room for long pipeline deck.
	towerZ := -D * 0.31
	if opts.Style == "tanker" {
		towerZ = -D * 0.34
	} else if opts.Style == "bulk" {
		towerZ = -D * 0.34
	}
	towerLen := D * 0.145
	baseW := W * 0.72
	tiers := 4
	towerH := H * 0.38
	tierH := towerH / float64(tiers)

	curY := hullH
	for t := 0; t < tiers; t++ {
		shrink := 1.0 - float64(t)*0.075
		tw := baseW * shrink
		td := towerLen * (1.0 - float64(t)*0.085)
		tz := towerZ - float64(t)*towerLen*0.025

		// Main accommodation deckhouse tier.
		b.superstructure.addBox(0, curY+tierH*0.5, tz, tw, tierH, td)

		// Exterior walkway overhang & safety handrail around front/sides.
		b.superstructure.addBox(0, curY+tierH*0.06, tz+td*0.03, tw+W*0.04, tierH*0.10, td+D*0.012)
		railY := curY + tierH*0.34
		b.safetyYellow.addBeam(
			mcrgsV3(-tw*0.5-W*0.015, railY, tz+td*0.5+D*0.005),
			mcrgsV3(tw*0.5+W*0.015, railY, tz+td*0.5+D*0.005),
			W*0.007, H*0.007,
		)

		// Recessed cabin window rows on forward, aft, and side walls.
		winH := tierH * 0.32
		winY := curY + tierH*0.58
		winCols := 5
		for c := 0; c < winCols; c++ {
			fc := (float64(c)+0.5)/float64(winCols) - 0.5
			wx := fc * tw * 0.78
			winW := (tw * 0.78 / float64(winCols)) * 0.56
			// Forward facing cabin windows.
			b.glass.addBox(wx, winY, tz+td*0.5+0.04, winW, winH, 0.10)
			// Aft facing cabin windows.
			b.glass.addBox(wx, winY, tz-td*0.5-0.04, winW, winH, 0.10)
		}
		sideWins := 3
		for c := 0; c < sideWins; c++ {
			fc := (float64(c)+0.5)/float64(sideWins) - 0.5
			wz := tz + fc*td*0.72
			winD := (td * 0.72 / float64(sideWins)) * 0.52
			for _, side := range []float64{-1, 1} {
				b.glass.addBox(side*(tw*0.5+0.04), winY, wz, 0.10, winH, winD)
			}
		}

		curY += tierH
	}

	// Cantilevered winged navigation bridge at top of accommodation tower.
	bridgeH := H * 0.095
	bridgeW := W * 0.96
	bridgeD := towerLen * 0.44
	bridgeZ := towerZ + towerLen*0.14
	bridgeCenterY := curY + bridgeH*0.5

	// Central wheelhouse + cantilevered port/starboard bridge wings.
	b.superstructure.addBox(0, bridgeCenterY, bridgeZ, bridgeW, bridgeH, bridgeD)
	// Bridge roof visor overhanging forward.
	b.superstructure.addBox(0, curY+bridgeH+H*0.012, bridgeZ+bridgeD*0.08, bridgeW*1.02, H*0.024, bridgeD*1.18)

	// Angled support struts beneath cantilevered bridge wings.
	wingBaseW := baseW * 0.72
	for _, side := range []float64{-1, 1} {
		b.superstructure.addBeam(
			mcrgsV3(side*wingBaseW*0.48, curY-tierH*0.75, bridgeZ),
			mcrgsV3(side*bridgeW*0.45, curY+H*0.008, bridgeZ),
			W*0.026, H*0.026,
		)
	}

	// Panoramic wrap-around navigation bridge windows.
	b.glass.addBox(0, bridgeCenterY+bridgeH*0.08, bridgeZ+bridgeD*0.5+0.05, bridgeW*0.92, bridgeH*0.44, 0.12)
	for _, side := range []float64{-1, 1} {
		b.glass.addBox(side*(bridgeW*0.5+0.05), bridgeCenterY+bridgeH*0.08, bridgeZ, 0.12, bridgeH*0.44, bridgeD*0.76)
	}

	// Port (red) and Starboard (green) navigation sidelights on bridge wing tips.
	navY := curY + bridgeH + H*0.032
	b.darkMetal.addBox(-bridgeW*0.48, navY-H*0.008, bridgeZ+bridgeD*0.35, W*0.035, H*0.018, D*0.012)
	b.navRed.addBox(-bridgeW*0.48, navY+H*0.008, bridgeZ+bridgeD*0.36, W*0.028, H*0.024, D*0.010)
	b.darkMetal.addBox(bridgeW*0.48, navY-H*0.008, bridgeZ+bridgeD*0.35, W*0.035, H*0.018, D*0.012)
	b.navGreen.addBox(bridgeW*0.48, navY+H*0.008, bridgeZ+bridgeD*0.36, W*0.028, H*0.024, D*0.010)

	// Bridge-front deck floodlights illuminating the cargo deck.
	for _, fx := range []float64{-bridgeW * 0.24, 0, bridgeW * 0.24} {
		b.darkMetal.addBox(fx, curY+bridgeH+H*0.032, bridgeZ+bridgeD*0.55, W*0.034, H*0.020, D*0.012)
		b.floodlight.addBox(fx, curY+bridgeH+H*0.032, bridgeZ+bridgeD*0.565, W*0.026, H*0.015, D*0.006)
	}

	// Radar & communications mast rising from bridge roof to overall height H.
	bridgeRoofY := curY + bridgeH + H*0.024
	mastTopY := H
	mastZ := bridgeZ - bridgeD*0.08
	if mastTopY > bridgeRoofY+H*0.05 {
		b.superstructure.addCylinder(
			mcrgsV3(0, bridgeRoofY, mastZ),
			mcrgsV3(0, mastTopY-H*0.02, mastZ),
			W*0.030, W*0.011, 10,
		)
		// Cross-tree yardarms.
		yard1Y := bridgeRoofY + (mastTopY-bridgeRoofY)*0.45
		yard2Y := bridgeRoofY + (mastTopY-bridgeRoofY)*0.74
		b.superstructure.addBeam(
			mcrgsV3(-W*0.18, yard1Y, mastZ),
			mcrgsV3(W*0.18, yard1Y, mastZ),
			W*0.014, W*0.014,
		)
		b.superstructure.addBeam(
			mcrgsV3(-W*0.11, yard2Y, mastZ),
			mcrgsV3(W*0.11, yard2Y, mastZ),
			W*0.011, W*0.011,
		)
		// Rotating marine radar scanner bars.
		b.darkMetal.addBox(0, yard1Y+H*0.018, mastZ+D*0.008, W*0.16, H*0.012, D*0.007)
		b.darkMetal.addBox(0, yard2Y+H*0.015, mastZ+D*0.006, W*0.10, H*0.010, D*0.006)

		// Twin satcom radome spheres on bridge roof.
		for _, side := range []float64{-1, 1} {
			rx := side * W * 0.14
			b.darkMetal.addCylinder(
				mcrgsV3(rx, bridgeRoofY, mastZ-D*0.01),
				mcrgsV3(rx, bridgeRoofY+H*0.025, mastZ-D*0.01),
				W*0.014, W*0.014, 8,
			)
			b.superstructure.addEllipsoid(rx, bridgeRoofY+H*0.044, mastZ-D*0.01, W*0.032, H*0.024, W*0.032, 6, 10)
		}

		// Masthead white navigation beacon at the top of the mast.
		b.floodlight.addEllipsoid(0, mastTopY-H*0.012, mastZ, W*0.016, H*0.014, W*0.016, 6, 8)
	}

	// Tall funnel stack aft of the accommodation tower.
	funnelZ := towerZ - towerLen*0.44
	funnelBaseY := hullH + tierH*1.5
	funnelTopY := curY + bridgeH*1.35
	funnelH := funnelTopY - funnelBaseY
	funnelW := W * 0.18
	funnelD := D * 0.056
	b.funnel.addBox(0, funnelBaseY+funnelH*0.5, funnelZ, funnelW, funnelH, funnelD)
	// Dark funnel crown cap and twin exhaust uptake pipes.
	b.darkMetal.addBox(0, funnelTopY+H*0.014, funnelZ, funnelW*1.04, H*0.028, funnelD*1.04)
	for _, side := range []float64{-1, 1} {
		b.darkMetal.addCylinder(
			mcrgsV3(side*funnelW*0.24, funnelTopY+H*0.02, funnelZ),
			mcrgsV3(side*funnelW*0.24, funnelTopY+H*0.058, funnelZ-D*0.006),
			funnelW*0.14, funnelW*0.13, 10,
		)
	}

	// Port and starboard enclosed lifeboats mounted on yellow davit cradles.
	lbY := hullH + tierH*1.35
	lbLen := D * 0.064
	lbRadX := W * 0.042
	lbRadY := H * 0.034
	for _, side := range []float64{-1, 1} {
		lx := side * (baseW*0.5 + lbRadX*1.15)
		b.funnel.addEllipsoid(lx, lbY, towerZ-towerLen*0.10, lbRadX, lbRadY, lbLen*0.5, 6, 10)
		// Forward & aft davit arms.
		for _, dz := range []float64{-lbLen * 0.34, lbLen * 0.34} {
			b.safetyYellow.addBeam(
				mcrgsV3(side*(baseW*0.48), lbY-lbRadY*1.2, towerZ-towerLen*0.10+dz),
				mcrgsV3(lx, lbY+lbRadY*0.95, towerZ-towerLen*0.10+dz),
				W*0.012, W*0.012,
			)
		}
	}
}

// mcrgsAddISOContainer adds a corrugated ISO shipping container centered at (cx, cy, cz).
func mcrgsAddISOContainer(dst, frame *mcrgsSubmesh, cx, cy, cz, lx, ly, lz float64) {
	dst.addBox(cx, cy, cz, lx*0.96, ly*0.96, lz*0.98)
	// Vertical corrugation ribs along port and starboard faces.
	ribs := 6
	ribZ := (lz * 0.84) / float64(ribs*2)
	for i := 0; i < ribs; i++ {
		t := (float64(i)+0.5)/float64(ribs) - 0.5
		rz := cz + t*lz*0.84
		for _, side := range []float64{-1, 1} {
			dst.addBox(cx+side*(lx*0.485), cy, rz, lx*0.035, ly*0.82, ribZ)
		}
	}
	// Subtle dark corner casting frame along top & bottom edges.
	frame.addBox(cx, cy+ly*0.48, cz, lx*0.99, ly*0.04, lz*0.99)
	frame.addBox(cx, cy-ly*0.48, cz, lx*0.99, ly*0.04, lz*0.99)
}

// mcrgsBuildContainerDeck builds the container ship cargo zone: hatch coamings, lashing bridges,
// and multi-colored corrugated ISO shipping container stacks modulated by -load.
func mcrgsBuildContainerDeck(b *mcrgsBuilders, opts mcrgsOptions, hullH float64, rng *mcrgsRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	cargoStartZ := -D * 0.19
	cargoEndZ := D * 0.31
	cargoSpan := cargoEndZ - cargoStartZ
	if cargoSpan <= 0 {
		return
	}

	bays := 4
	if D >= 115 {
		bays = 5
	} else if D < 65 {
		bays = 3
	}
	cols := 6
	if W < 16 {
		cols = 4
	} else if W >= 28 {
		cols = 7
	}
	maxTiers := 4
	if H >= 34 {
		maxTiers = 5
	} else if H < 20 {
		maxTiers = 3
	}

	bayPitch := cargoSpan / float64(bays)
	contLen := bayPitch * 0.84
	usableW := W * 0.84
	contW := (usableW / float64(cols)) * 0.91
	contH := math.Min(H*0.082, contW*1.08)
	coamingH := H * 0.038

	palette := []*mcrgsSubmesh{b.cargoRed, b.cargoBlue, b.cargoGreen, b.cargoOchre}

	for bay := 0; bay < bays; bay++ {
		bz := cargoStartZ + (float64(bay)+0.5)*bayPitch
		// Raised hatch coaming and cover plate for each bay.
		b.hullSteel.addBox(0, hullH+coamingH*0.5, bz, usableW*1.02, coamingH, contLen*1.04)
		b.hatch.addBox(0, hullH+coamingH+H*0.008, bz, usableW*0.99, H*0.016, contLen*1.01)

		// Transverse lashing bridge between adjacent bays.
		if bay < bays-1 {
			lbZ := cargoStartZ + float64(bay+1)*bayPitch
			lbH := contH * 2.1
			// Vertical support columns across beam.
			for k := 0; k < 4; k++ {
				fk := float64(k)/3.0 - 0.5
				lx := fk * usableW * 0.96
				b.darkMetal.addBox(lx, hullH+lbH*0.5, lbZ, W*0.016, lbH, bayPitch*0.05)
			}
			// Two walkway catwalk tiers + safety yellow handrail.
			for _, frac := range []float64{0.48, 0.96} {
				wy := hullH + lbH*frac
				b.darkMetal.addBox(0, wy, lbZ, usableW*1.02, H*0.010, bayPitch*0.07)
				b.safetyYellow.addBox(0, wy+H*0.020, lbZ, usableW*1.02, H*0.006, bayPitch*0.018)
			}
		}

		// Populate stacked ISO containers modulated by opts.Load.
		if opts.Load <= 0.001 {
			continue
		}
		// Forward-most bay tapers slightly for bridge sightline.
		bayMaxTiers := maxTiers
		if bay == bays-1 && maxTiers > 2 {
			bayMaxTiers = maxTiers - 1
		}
		deckTopY := hullH + coamingH + H*0.016
		for col := 0; col < cols; col++ {
			fc := (float64(col)+0.5)/float64(cols) - 0.5
			cx := fc * usableW
			// Determine stack height from opts.Load and deterministic PRNG.
			targetF := opts.Load * float64(bayMaxTiers)
			jitter := (rng.float64() - 0.35) * 1.15
			stackH := int(math.Round(targetF + jitter))
			if opts.Load >= 0.99 {
				stackH = bayMaxTiers
			} else if stackH > bayMaxTiers {
				stackH = bayMaxTiers
			}
			if stackH < 0 {
				stackH = 0
			}
			if stackH == 0 && opts.Load >= 0.2 && rng.float64() < opts.Load {
				stackH = 1
			}
			for tier := 0; tier < stackH; tier++ {
				cy := deckTopY + (float64(tier)+0.5)*contH
				dst := palette[rng.intn(len(palette))]
				mcrgsAddISOContainer(dst, b.darkMetal, cx, cy, bz, contW, contH*0.97, contLen)
			}
		}
	}
}

// mcrgsBuildBulkDeck builds the bulk grain/ore carrier cargo zone: 4 wide coaming cargo hatches
// with folding covers, ore/grain cargo mounds modulated by -load, and 3 deck gantry cranes.
func mcrgsBuildBulkDeck(b *mcrgsBuilders, opts mcrgsOptions, hullH float64, rng *mcrgsRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	cargoStartZ := -D * 0.22
	cargoEndZ := D * 0.31
	cargoSpan := cargoEndZ - cargoStartZ
	if cargoSpan <= 0 {
		return
	}

	const hatches = 4
	pitch := cargoSpan / float64(hatches)
	hatchW := W * 0.72
	hatchL := pitch * 0.70
	coamingH := H * 0.085

	for i := 0; i < hatches; i++ {
		hz := cargoStartZ + (float64(i)+0.5)*pitch
		// Heavy sloped hatch coaming perimeter walls.
		wallT := W * 0.032
		b.hullSteel.addBox(-hatchW*0.5+wallT*0.5, hullH+coamingH*0.5, hz, wallT, coamingH, hatchL)
		b.hullSteel.addBox(hatchW*0.5-wallT*0.5, hullH+coamingH*0.5, hz, wallT, coamingH, hatchL)
		b.hullSteel.addBox(0, hullH+coamingH*0.5, hz-hatchL*0.5+wallT*0.5, hatchW, coamingH, wallT)
		b.hullSteel.addBox(0, hullH+coamingH*0.5, hz+hatchL*0.5-wallT*0.5, hatchW, coamingH, wallT)

		// Side coaming stiffening brackets.
		for k := -2; k <= 2; k++ {
			kz := hz + float64(k)*hatchL*0.20
			for _, side := range []float64{-1, 1} {
				b.hullSteel.addBeam(
					mcrgsV3(side*(hatchW*0.5+W*0.035), hullH+H*0.005, kz),
					mcrgsV3(side*(hatchW*0.5), hullH+coamingH*0.85, kz),
					W*0.012, H*0.016,
				)
			}
		}

		// Alternating open/closed hatch covers when loaded to showcase bulk ore/grain mounds.
		openForLoad := opts.Load > 0.05 && (i == 1 || i == 2)
		if openForLoad {
			// Folded hatch cover panels stacked at the aft & forward ends of the coaming.
			foldD := hatchL * 0.14
			foldH := coamingH * 0.72
			b.hatch.addBox(0, hullH+coamingH+foldH*0.5, hz-hatchL*0.42, hatchW*0.96, foldH, foldD)
			b.hatch.addBox(0, hullH+coamingH+foldH*0.5, hz+hatchL*0.42, hatchW*0.96, foldH, foldD)

			// Heaped bulk grain/ore cargo mound rising inside the hold proportional to opts.Load.
			moundH := coamingH * (0.45 + 0.95*opts.Load)
			b.ore.addEllipsoid(0, hullH+coamingH*0.42, hz, hatchW*0.44, moundH, hatchL*0.36, 7, 12)
			// Secondary irregular ore crests seeded by rng.
			for c := 0; c < 3; c++ {
				ox := (rng.float64() - 0.5) * hatchW * 0.34
				oz := (rng.float64() - 0.5) * hatchL * 0.24
				b.ore.addEllipsoid(ox, hullH+coamingH*0.55, hz+oz, hatchW*0.18, moundH*0.72, hatchL*0.16, 5, 8)
			}
		} else {
			// Closed corrugated sliding hatch covers.
			coverY := hullH + coamingH + H*0.015
			b.hatch.addBox(0, coverY, hz, hatchW*1.01, H*0.030, hatchL*1.01)
			for r := -2; r <= 2; r++ {
				rz := hz + float64(r)*hatchL*0.18
				b.darkMetal.addBox(0, coverY+H*0.018, rz, hatchW*0.98, H*0.010, hatchL*0.025)
			}
		}

		// 3 centerline deck gantry/jib cranes positioned between the 4 hatches.
		if i < hatches-1 {
			craneZ := cargoStartZ + float64(i+1)*pitch
			pedH := H * 0.24
			pedR := W * 0.068
			// Cylindrical crane pedestal.
			b.funnel.addCylinder(
				mcrgsV3(0, hullH, craneZ),
				mcrgsV3(0, hullH+pedH, craneZ),
				pedR*1.12, pedR*0.92, 12,
			)
			// Slewing crane machinery house + operator cab.
			houseY := hullH + pedH + H*0.065
			b.funnel.addBox(0, houseY, craneZ, W*0.15, H*0.13, D*0.038)
			b.glass.addBox(W*0.078, houseY+H*0.01, craneZ+D*0.010, W*0.025, H*0.055, D*0.020)

			// Angled jib boom reaching forward over the hatch, plus hoist cables.
			boomDir := 1.0
			if i == 2 {
				boomDir = -1.0
			}
			boomPitch := 0.42 + 0.14*rng.float64()
			boomLen := pitch * 0.88
			pBase := mcrgsV3(0, houseY-H*0.015, craneZ+boomDir*D*0.016)
			pTip := mcrgsV3(
				0,
				pBase.y+math.Sin(boomPitch)*boomLen,
				pBase.z+boomDir*math.Cos(boomPitch)*boomLen,
			)
			b.funnel.addBeam(pBase, pTip, W*0.048, H*0.036)
			// Top luffing gantry A-frame & steel luffing cable.
			pTop := mcrgsV3(0, houseY+H*0.085, craneZ-boomDir*D*0.010)
			b.darkMetal.addBeam(pTop, pTip, W*0.010, W*0.010)
			// Vertical hoist wire + grab hook block.
			hookY := hullH + coamingH + H*0.12
			b.darkMetal.addBeam(pTip, mcrgsV3(0, hookY, pTip.z), W*0.009, W*0.009)
			b.safetyYellow.addBox(0, hookY-H*0.018, pTip.z, W*0.042, H*0.036, W*0.042)
		}
	}
}

// mcrgsBuildTankerDeck builds the crude oil tanker cargo deck: long elevated pipeline manifold
// catwalk, parallel crude oil pipelines, midship pump valves, hose derricks, safety railings,
// load-modulated deck cargo tanks, and a raised stern/aft helideck pad.
func mcrgsBuildTankerDeck(b *mcrgsBuilders, opts mcrgsOptions, hullH float64, rng *mcrgsRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	pipeStartZ := -D * 0.25
	pipeEndZ := D * 0.32
	pipeLen := pipeEndZ - pipeStartZ
	if pipeLen <= 0 {
		return
	}

	// Elevated central pipeline catwalk running the length of the cargo deck.
	catY := hullH + H*0.075
	catW := W * 0.11
	b.darkMetal.addBox(0, catY, (pipeStartZ+pipeEndZ)*0.5, catW, H*0.012, pipeLen)

	// Catwalk support stanchions & yellow safety railings along both sides.
	const stanchions = 10
	railY := catY + H*0.040
	for _, side := range []float64{-1, 1} {
		rx := side * catW * 0.48
		b.safetyYellow.addBeam(
			mcrgsV3(rx, railY, pipeStartZ),
			mcrgsV3(rx, railY, pipeEndZ),
			W*0.006, H*0.006,
		)
		b.safetyYellow.addBeam(
			mcrgsV3(rx, catY+H*0.022, pipeStartZ),
			mcrgsV3(rx, catY+H*0.022, pipeEndZ),
			W*0.005, H*0.005,
		)
	}
	for i := 0; i <= stanchions; i++ {
		sz := pipeStartZ + (float64(i)/float64(stanchions))*pipeLen
		for _, side := range []float64{-1, 1} {
			rx := side * catW * 0.46
			b.darkMetal.addBeam(
				mcrgsV3(rx, hullH, sz),
				mcrgsV3(rx, catY, sz),
				W*0.012, W*0.012,
			)
			b.safetyYellow.addBeam(
				mcrgsV3(rx, catY, sz),
				mcrgsV3(rx, railY, sz),
				W*0.006, W*0.006,
			)
		}
	}

	// Parallel main crude oil pipelines flanking the catwalk.
	pipeR := math.Max(0.22, W*0.019)
	pipeY := hullH + pipeR*1.6
	pipeOffsets := []float64{-W * 0.12, -W * 0.17, W * 0.12, W * 0.17}
	for idx, px := range pipeOffsets {
		dst := b.darkMetal
		if idx%2 == 1 {
			dst = b.hullSteel
		}
		dst.addCylinder(
			mcrgsV3(px, pipeY, pipeStartZ),
			mcrgsV3(px, pipeY, pipeEndZ),
			pipeR, pipeR, 8,
		)
		// Pipe support saddles every few metres.
		for k := 0; k < 8; k++ {
			kz := pipeStartZ + (float64(k)+0.5)/8.0*pipeLen
			b.darkMetal.addBox(px, hullH+pipeR*0.65, kz, pipeR*2.4, pipeR*1.3, pipeR*1.4)
		}
	}

	// Midship cargo manifold station with cross-deck discharge headers and pump valve wheels.
	maniZ := D * 0.03
	maniW := W * 0.84
	for k := -2; k <= 2; k++ {
		mz := maniZ + float64(k)*D*0.018
		b.darkMetal.addCylinder(
			mcrgsV3(-maniW*0.5, pipeY+pipeR*1.5, mz),
			mcrgsV3(maniW*0.5, pipeY+pipeR*1.5, mz),
			pipeR*0.92, pipeR*0.92, 8,
		)
		// Vertical pump valve bodies & red/blue valve handwheels on port and starboard.
		for _, side := range []float64{-1, 1} {
			vx := side * W * 0.29
			b.darkMetal.addCylinder(
				mcrgsV3(vx, pipeY+pipeR*1.5, mz),
				mcrgsV3(vx, pipeY+pipeR*4.2, mz),
				pipeR*0.48, pipeR*0.48, 8,
			)
			b.funnel.addCylinder(
				mcrgsV3(vx, pipeY+pipeR*4.2, mz),
				mcrgsV3(vx, pipeY+pipeR*4.8, mz),
				pipeR*1.25, pipeR*1.25, 10,
			)
		}
	}
	// Midship manifold drip trays & safety yellow guard rails.
	for _, side := range []float64{-1, 1} {
		b.hullSteel.addBox(side*W*0.38, hullH+H*0.018, maniZ, W*0.12, H*0.036, D*0.11)
		b.safetyYellow.addBox(side*W*0.44, hullH+H*0.042, maniZ, W*0.012, H*0.012, D*0.11)
	}

	// Twin hose-handling derrick cranes flanking the midship manifold.
	for _, side := range []float64{-1, 1} {
		dx := side * W * 0.24
		dz := maniZ - D*0.068
		postTop := mcrgsV3(dx, hullH+H*0.24, dz)
		b.funnel.addCylinder(mcrgsV3(dx, hullH, dz), postTop, W*0.030, W*0.022, 10)
		boomTip := mcrgsV3(dx+side*W*0.16, hullH+H*0.30, dz+D*0.070)
		b.funnel.addBeam(mcrgsV3(dx, hullH+H*0.12, dz), boomTip, W*0.026, W*0.024)
		b.darkMetal.addBeam(postTop, boomTip, W*0.008, W*0.008)
	}

	// Load-modulated cylindrical deck chemical/slop cargo tanks along forward/aft manifold zones.
	tankSlots := 6
	activeTanks := int(math.Round(opts.Load * float64(tankSlots)))
	if activeTanks > 0 {
		tankZones := []float64{D * 0.16, D * 0.24, -D * 0.11}
		placed := 0
		for _, tz := range tankZones {
			for _, side := range []float64{-1, 1} {
				if placed >= activeTanks {
					break
				}
				tx := side * W * 0.31
				tRad := W * (0.062 + 0.008*rng.float64())
				tLen := D * 0.062
				tY := hullH + tRad*1.28
				b.superstructure.addCylinder(
					mcrgsV3(tx, tY, tz-tLen*0.5),
					mcrgsV3(tx, tY, tz+tLen*0.5),
					tRad, tRad, 12,
				)
				// Saddle cradles.
				b.darkMetal.addBox(tx, hullH+tRad*0.55, tz-tLen*0.30, tRad*1.8, tRad*1.1, D*0.010)
				b.darkMetal.addBox(tx, hullH+tRad*0.55, tz+tLen*0.30, tRad*1.8, tRad*1.1, D*0.010)
				placed++
			}
		}
	}

	// Raised octagonal stern/aft helideck pad with safety yellow perimeter ring and 'H' marking.
	heliZ := -D * 0.445
	heliR := math.Min(W*0.28, D*0.068)
	heliY := hullH + H*0.095
	b.deck.addCylinder(
		mcrgsV3(0, heliY-H*0.018, heliZ),
		mcrgsV3(0, heliY, heliZ),
		heliR, heliR, 8,
	)
	// Support truss legs beneath helideck.
	for k := 0; k < 4; k++ {
		ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
		lx := math.Cos(ang) * heliR * 0.65
		lz := heliZ + math.Sin(ang)*heliR*0.65
		b.darkMetal.addBeam(mcrgsV3(lx, hullH, lz), mcrgsV3(lx, heliY-H*0.016, lz), W*0.018, W*0.018)
	}
	// Safety yellow perimeter ring segments around helideck.
	for k := 0; k < 8; k++ {
		a0 := 2.0 * math.Pi * float64(k) / 8.0
		a1 := 2.0 * math.Pi * float64(k+1) / 8.0
		p0 := mcrgsV3(math.Cos(a0)*heliR*0.95, heliY+H*0.008, heliZ+math.Sin(a0)*heliR*0.95)
		p1 := mcrgsV3(math.Cos(a1)*heliR*0.95, heliY+H*0.008, heliZ+math.Sin(a1)*heliR*0.95)
		b.safetyYellow.addBeam(p0, p1, W*0.014, H*0.012)
	}
	// Raised 'H' landing marking on helideck center.
	hThick := heliR * 0.14
	hLen := heliR * 0.78
	hSpan := heliR * 0.56
	b.safetyYellow.addBox(-hSpan*0.5, heliY+H*0.006, heliZ, hThick, H*0.008, hLen)
	b.safetyYellow.addBox(hSpan*0.5, heliY+H*0.006, heliZ, hThick, H*0.008, hLen)
	b.safetyYellow.addBox(0, heliY+H*0.006, heliZ, hSpan, H*0.008, hThick)
}

func mcrgsBuild(opts mcrgsOptions) (*scenemodel.Built, mcrgsReport, error) {
	if !mcrgsValidStyle(opts.Style) {
		return nil, mcrgsReport{}, fmt.Errorf("gen mesh cargoship: invalid style %q", opts.Style)
	}
	if !mcrgsIsFinite(opts.Width) || opts.Width <= 0 {
		return nil, mcrgsReport{}, fmt.Errorf("gen mesh cargoship: invalid width %v", opts.Width)
	}
	if !mcrgsIsFinite(opts.Depth) || opts.Depth <= 0 {
		return nil, mcrgsReport{}, fmt.Errorf("gen mesh cargoship: invalid depth %v", opts.Depth)
	}
	if !mcrgsIsFinite(opts.Height) || opts.Height <= 0 {
		return nil, mcrgsReport{}, fmt.Errorf("gen mesh cargoship: invalid height %v", opts.Height)
	}
	if !mcrgsIsFinite(opts.Load) || opts.Load < 0 || opts.Load > 1 {
		return nil, mcrgsReport{}, fmt.Errorf("gen mesh cargoship: invalid load %v", opts.Load)
	}

	b := mcrgsNewBuilders()
	rng := mcrgsNewRNG(opts.Seed)

	hullH := opts.Height * 0.34
	waterlineY := hullH * 0.48

	mcrgsBuildHull(b, opts, hullH, waterlineY)
	mcrgsBuildSuperstructure(b, opts, hullH)

	switch opts.Style {
	case "container":
		mcrgsBuildContainerDeck(b, opts, hullH, rng)
	case "bulk":
		mcrgsBuildBulkDeck(b, opts, hullH, rng)
	case "tanker":
		mcrgsBuildTankerDeck(b, opts, hullH, rng)
	}

	// Ground cleanly so boundsMin.Y == 0.
	allSubs := b.all()
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, s := range allSubs {
			for i := range s.positions {
				s.positions[i].Y += shiftY
			}
		}
	}

	// Style-tuned marine PBR palette.
	hullRGB := mcrgsSRGB3(0.14, 0.17, 0.21)
	deckRGB := mcrgsSRGB3(0.24, 0.30, 0.27)
	funnelRGB := mcrgsSRGB3(0.76, 0.24, 0.12)
	if opts.Style == "bulk" {
		hullRGB = mcrgsSRGB3(0.18, 0.20, 0.23)
		deckRGB = mcrgsSRGB3(0.36, 0.23, 0.20)
		funnelRGB = mcrgsSRGB3(0.82, 0.58, 0.14)
	} else if opts.Style == "tanker" {
		hullRGB = mcrgsSRGB3(0.12, 0.14, 0.17)
		deckRGB = mcrgsSRGB3(0.22, 0.31, 0.26)
		funnelRGB = mcrgsSRGB3(0.14, 0.34, 0.62)
	}

	antiRGB := mcrgsSRGB3(0.52, 0.13, 0.11)
	superRGB := mcrgsSRGB3(0.86, 0.87, 0.89)
	darkRGB := mcrgsSRGB3(0.16, 0.18, 0.20)
	yellowRGB := mcrgsSRGB3(0.90, 0.72, 0.12)
	glassRGB := mcrgsSRGB3(0.14, 0.24, 0.34)
	navRedRGB := mcrgsSRGB3(0.88, 0.14, 0.12)
	navGreenRGB := mcrgsSRGB3(0.12, 0.86, 0.28)
	floodRGB := mcrgsSRGB3(0.96, 0.95, 0.88)

	cargoRedRGB := mcrgsSRGB3(0.68, 0.18, 0.16)
	cargoBlueRGB := mcrgsSRGB3(0.14, 0.34, 0.62)
	cargoGreenRGB := mcrgsSRGB3(0.14, 0.44, 0.28)
	cargoOchreRGB := mcrgsSRGB3(0.82, 0.48, 0.12)
	hatchRGB := mcrgsSRGB3(0.38, 0.26, 0.22)
	oreRGB := mcrgsSRGB3(0.46, 0.35, 0.22)

	var glassEmissive, navRedEmissive, navGreenEmissive, floodEmissive math3d.Vec3
	if opts.Lit {
		warmRGB := mcrgsSRGB3(0.98, 0.78, 0.38)
		glassEmissive = math3d.Vec3{X: float32(warmRGB[0] * 1.9), Y: float32(warmRGB[1] * 1.9), Z: float32(warmRGB[2] * 1.9)}
		navRedEmissive = math3d.Vec3{X: float32(navRedRGB[0] * 3.0), Y: float32(navRedRGB[1] * 3.0), Z: float32(navRedRGB[2] * 3.0)}
		navGreenEmissive = math3d.Vec3{X: float32(navGreenRGB[0] * 3.0), Y: float32(navGreenRGB[1] * 3.0), Z: float32(navGreenRGB[2] * 3.0)}
		floodEmissive = math3d.Vec3{X: float32(floodRGB[0] * 3.2), Y: float32(floodRGB[1] * 3.2), Z: float32(floodRGB[2] * 3.2)}
	}

	makeMat := func(name string, rgb [3]float64, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1},
			Emissive:  emissive,
			Roughness: rough,
			Metallic:  metal,
		}
	}

	type mcrgsSlot struct {
		sub *mcrgsSubmesh
		mat scenemodel.Material
	}
	zeroEm := math3d.Vec3{}
	slots := []mcrgsSlot{
		{b.antifouling, makeMat("cargoship_antifouling", antiRGB, 0.62, 0.15, zeroEm)},
		{b.hullSteel, makeMat("cargoship_hull_steel", hullRGB, 0.48, 0.62, zeroEm)},
		{b.deck, makeMat("cargoship_deck", deckRGB, 0.78, 0.12, zeroEm)},
		{b.superstructure, makeMat("cargoship_superstructure", superRGB, 0.42, 0.18, zeroEm)},
		{b.funnel, makeMat("cargoship_funnel", funnelRGB, 0.40, 0.28, zeroEm)},
		{b.darkMetal, makeMat("cargoship_dark_metal", darkRGB, 0.44, 0.78, zeroEm)},
		{b.safetyYellow, makeMat("cargoship_safety_yellow", yellowRGB, 0.45, 0.20, zeroEm)},
		{b.glass, makeMat("cargoship_glass", glassRGB, 0.12, 0.25, glassEmissive)},
		{b.navRed, makeMat("cargoship_nav_red", navRedRGB, 0.22, 0.10, navRedEmissive)},
		{b.navGreen, makeMat("cargoship_nav_green", navGreenRGB, 0.22, 0.10, navGreenEmissive)},
		{b.floodlight, makeMat("cargoship_floodlight", floodRGB, 0.18, 0.15, floodEmissive)},
		{b.cargoRed, makeMat("cargoship_cargo_red", cargoRedRGB, 0.56, 0.35, zeroEm)},
		{b.cargoBlue, makeMat("cargoship_cargo_blue", cargoBlueRGB, 0.56, 0.35, zeroEm)},
		{b.cargoGreen, makeMat("cargoship_cargo_green", cargoGreenRGB, 0.56, 0.35, zeroEm)},
		{b.cargoOchre, makeMat("cargoship_cargo_ochre", cargoOchreRGB, 0.56, 0.35, zeroEm)},
		{b.hatch, makeMat("cargoship_hatch", hatchRGB, 0.64, 0.42, zeroEm)},
		{b.ore, makeMat("cargoship_ore", oreRGB, 0.92, 0.04, zeroEm)},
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
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cargoship")
	if err := root.AddChild(node); err != nil {
		return nil, mcrgsReport{}, fmt.Errorf("gen mesh cargoship: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cargoship": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cargoship",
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

	rep := mcrgsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Load:      opts.Load,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mcrgsCleanVec3(bMin),
		BoundsMax: mcrgsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrgsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcargoship-*.tmp")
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

func mcrgsWriteGLB(outPath string, opts mcrgsOptions) (mcrgsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrgsReport{}, errors.New("gen mesh cargoship: output path is required")
	}

	built, rep, err := mcrgsBuild(opts)
	if err != nil {
		return mcrgsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrgsReport{}, fmt.Errorf("gen mesh cargoship: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrgsReport{}, fmt.Errorf("gen mesh cargoship: mkdir: %w", err)
	}
	if err := mcrgsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrgsReport{}, fmt.Errorf("gen mesh cargoship: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
