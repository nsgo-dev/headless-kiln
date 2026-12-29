package meshte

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
	mtnntStyleChampionship = "championship"
	mtnntStylePark         = "park"
	mtnntStyleVolleyball   = "volleyball"

	mtnntDefaultStyle = mtnntStyleChampionship
	mtnntDefaultProps = true
	mtnntDefaultSeed  = int64(1)

	mtnntMinWidth  = 2.0
	mtnntMaxWidth  = 20.0
	mtnntMinDepth  = 0.2
	mtnntMaxDepth  = 6.0
	mtnntMinHeight = 0.6
	mtnntMaxHeight = 4.0
)

var MeshtennisnetCommand = &clikit.Command{
	Name:    "meshtennisnet",
	Summary: "Generate procedural championship tennis net, urban park chain-link net, and beach volleyball court net GLBs",
	Define:  mtnntDefine,
}

type mtnntOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Props  bool
	Seed   int64
}

type mtnntReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mtnntResult struct {
	clikit.Result
	mtnntReport
}

func mtnntStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case mtnntStylePark:
		return 12.20, 0.80, 1.07
	case mtnntStyleVolleyball:
		return 9.50, 1.80, 2.43
	default:
		return 12.80, 1.60, 1.07
	}
}

func mtnntValidStyle(style string) bool {
	switch style {
	case mtnntStyleChampionship, mtnntStylePark, mtnntStyleVolleyball:
		return true
	default:
		return false
	}
}

func mtnntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtnntDefaultStyle, "court net `style`: championship, park, or volleyball")
	fs.Float64Var(&width, "width", 0, "net post-to-post span `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "assembly footprint `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "net post `height` in meters (0 uses style default)")
	fs.BoolVar(&props, "props", mtnntDefaultProps, "include court props (umpire high chair, tennis rackets/balls, or beach volleyball)")
	fs.Int64Var(&seed, "seed", mtnntDefaultSeed, "deterministic PRNG `seed` for prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tennisnet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tennisnet needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mtnntValidStyle(style) {
			return clikit.Usagef("-style must be championship, park, or volleyball, got %q", style)
		}

		var widthSet, depthSet, heightSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			}
		})

		defW, defD, defH := mtnntStyleDefaults(style)
		if !widthSet {
			width = defW
		} else if math.IsNaN(width) || math.IsInf(width, 0) || width < mtnntMinWidth || width > mtnntMaxWidth {
			return clikit.Usagef("-width must be finite in [%.2f, %.2f], got %v", mtnntMinWidth, mtnntMaxWidth, width)
		}
		if !depthSet {
			depth = defD
		} else if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mtnntMinDepth || depth > mtnntMaxDepth {
			return clikit.Usagef("-depth must be finite in [%.2f, %.2f], got %v", mtnntMinDepth, mtnntMaxDepth, depth)
		}
		if !heightSet {
			height = defH
		} else if math.IsNaN(height) || math.IsInf(height, 0) || height < mtnntMinHeight || height > mtnntMaxHeight {
			return clikit.Usagef("-height must be finite in [%.2f, %.2f], got %v", mtnntMinHeight, mtnntMaxHeight, height)
		}

		opts := mtnntOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mtnntWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtnntResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtennisnet"},
			mtnntReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, height=%.2f, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mtnntRNG is a deterministic xorshift64* PRNG for repeatable prop variation.
type mtnntRNG struct {
	state uint64
}

func mtnntNewRNG(seed int64) *mtnntRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mtnntRNG{state: s}
}

func (r *mtnntRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mtnntRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mtnntRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mtnntVec3 struct {
	x, y, z float64
}

func (v mtnntVec3) add(o mtnntVec3) mtnntVec3 {
	return mtnntVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mtnntVec3) sub(o mtnntVec3) mtnntVec3 {
	return mtnntVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mtnntVec3) scale(s float64) mtnntVec3 {
	return mtnntVec3{v.x * s, v.y * s, v.z * s}
}

func (v mtnntVec3) cross(o mtnntVec3) mtnntVec3 {
	return mtnntVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mtnntVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mtnntVec3) norm() mtnntVec3 {
	l := v.len()
	if l < 1e-12 {
		return mtnntVec3{0, 1, 0}
	}
	inv := 1.0 / l
	return mtnntVec3{v.x * inv, v.y * inv, v.z * inv}
}

func mtnntRotateXYZ(v mtnntVec3, rx, ry, rz float64) mtnntVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v.y, v.z = v.y*c-v.z*s, v.y*s+v.z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v.x, v.z = v.x*c+v.z*s, -v.x*s+v.z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v.x, v.y = v.x*c-v.y*s, v.x*s+v.y*c
	}
	return v
}

func mtnntCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

func mtnntOrthoBasis(dir mtnntVec3) (mtnntVec3, mtnntVec3) {
	up := mtnntVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		up = mtnntVec3{1, 0, 0}
	}
	u := up.cross(dir).norm()
	v := dir.cross(u).norm()
	return u, v
}

// mtnntSubmesh accumulates indexed triangles with unit normals and UVs.
type mtnntSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtnntSubmesh) addVertex(p, n mtnntVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtnntSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtnntSubmesh) addQuad(a, b, c, d mtnntVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mtnntSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mtnntSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := mtnntVec3{cx, cy, cz}
	xf := func(x, y, z float64) mtnntVec3 {
		return mtnntRotateXYZ(mtnntVec3{x, y, z}, rx, ry, rz).add(center)
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// addCylinderBetween adds a closed frustum/cylinder from p0 to p1 with radii r0 and r1.
func (m *mtnntSubmesh) addCylinderBetween(p0, p1 mtnntVec3, r0, r1 float64, segs int) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	dir := axis.scale(1.0 / length)
	u, v := mtnntOrthoBasis(dir)

	ring0 := make([]mtnntVec3, segs)
	ring1 := make([]mtnntVec3, segs)
	norms := make([]mtnntVec3, segs)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(rad.scale(r0))
		ring1[i] = p1.add(rad.scale(r1))
		norms[i] = rad.add(dir.scale(slope)).norm()
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i00 := m.addVertex(ring0[i], norms[i], u0, 0)
		i10 := m.addVertex(ring0[j], norms[j], u1, 0)
		i11 := m.addVertex(ring1[j], norms[j], u1, 1)
		i01 := m.addVertex(ring1[i], norms[i], u0, 1)
		m.addTri(i00, i10, i11)
		m.addTri(i00, i11, i01)
	}

	if r0 > 1e-6 {
		nBot := dir.scale(-1)
		cBot := m.addVertex(p0, nBot, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring0[j], nBot, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			ib := m.addVertex(ring0[i], nBot, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			m.addTri(cBot, ia, ib)
		}
	}

	if r1 > 1e-6 {
		nTop := dir
		cTop := m.addVertex(p1, nTop, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring1[i], nTop, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			ib := m.addVertex(ring1[j], nTop, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			m.addTri(cTop, ia, ib)
		}
	}
}

// addBeamBetween adds a thin 4-sided rectangular prism between p0 and p1 for net strands and cables.
func (m *mtnntSubmesh) addBeamBetween(p0, p1 mtnntVec3, halfW, halfD float64) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mtnntOrthoBasis(dir)
	du := u.scale(halfW)
	dv := v.scale(halfD)

	c00 := p0.sub(du).sub(dv)
	c10 := p0.add(du).sub(dv)
	c11 := p0.add(du).add(dv)
	c01 := p0.sub(du).add(dv)

	d00 := p1.sub(du).sub(dv)
	d10 := p1.add(du).sub(dv)
	d11 := p1.add(du).add(dv)
	d01 := p1.sub(du).add(dv)

	m.addQuad(c00, c10, d10, d00, 0, 0, 1, 1)
	m.addQuad(c10, c11, d11, d10, 0, 0, 1, 1)
	m.addQuad(c11, c01, d01, d11, 0, 0, 1, 1)
	m.addQuad(c01, c00, d00, d01, 0, 0, 1, 1)
}

// addSphere adds a UV sphere centered at c with radius r.
func (m *mtnntSubmesh) addSphere(c mtnntVec3, r float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		phi := v * math.Pi
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		row := make([]uint32, segs+1)
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			theta := u * 2.0 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			n := mtnntVec3{nx, ny, nz}
			p := c.add(n.scale(r))
			row[ix] = m.addVertex(p, n, u, v)
		}
		grid[iy] = row
	}
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := grid[iy][ix]
			b := grid[iy+1][ix]
			cc := grid[iy+1][ix+1]
			d := grid[iy][ix+1]
			if iy > 0 {
				m.addTri(a, d, b)
			}
			if iy < rings-1 {
				m.addTri(d, cc, b)
			}
		}
	}
}

// addPaneledBall adds a beach volleyball with alternating meridian panel bands across 3 submesh slots.
func mtnntAddPaneledBall(sA, sB, sC *mtnntSubmesh, c mtnntVec3, r float64, rotY float64) {
	rings := 10
	segs := 18
	slots := [3]*mtnntSubmesh{sA, sB, sC}
	for iy := 0; iy < rings; iy++ {
		v0 := float64(iy) / float64(rings)
		v1 := float64(iy+1) / float64(rings)
		phi0, phi1 := v0*math.Pi, v1*math.Pi
		for ix := 0; ix < segs; ix++ {
			u0 := float64(ix) / float64(segs)
			u1 := float64(ix+1) / float64(segs)
			th0, th1 := u0*2*math.Pi+rotY, u1*2*math.Pi+rotY

			pt := func(phi, th float64) (mtnntVec3, mtnntVec3) {
				n := mtnntVec3{math.Sin(phi) * math.Cos(th), math.Cos(phi), math.Sin(phi) * math.Sin(th)}
				return c.add(n.scale(r)), n
			}
			p00, n00 := pt(phi0, th0)
			p10, n10 := pt(phi1, th0)
			p11, n11 := pt(phi1, th1)
			p01, n01 := pt(phi0, th1)

			band := (ix / 3) % 3
			sub := slots[band]
			i00 := sub.addVertex(p00, n00, u0, v0)
			i10 := sub.addVertex(p10, n10, u0, v1)
			i11 := sub.addVertex(p11, n11, u1, v1)
			i01 := sub.addVertex(p01, n01, u1, v0)
			if iy > 0 {
				sub.addTri(i00, i01, i10)
			}
			if iy < rings-1 {
				sub.addTri(i01, i11, i10)
			}
		}
	}
}

type mtnntSlotID int

const (
	mtnntSlotPostPrimary mtnntSlotID = iota
	mtnntSlotHardwareMetal
	mtnntSlotHeadbandTape
	mtnntSlotNetMesh
	mtnntSlotBaseSocket
	mtnntSlotAccent
	mtnntSlotPropBall
	mtnntSlotPropFrame
	mtnntSlotPropStrings
	mtnntSlotCount
)

type mtnntMatSlot struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	sub       *mtnntSubmesh
}

func mtnntInitSlots(style string) [mtnntSlotCount]mtnntMatSlot {
	var s [mtnntSlotCount]mtnntMatSlot
	for i := range s {
		s[i].sub = &mtnntSubmesh{}
	}

	switch style {
	case mtnntStylePark:
		s[mtnntSlotPostPrimary] = mtnntMatSlot{
			name: "galvanized_steel_post", color: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1},
			roughness: 0.46, metallic: 0.80, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotHardwareMetal] = mtnntMatSlot{
			name: "dark_iron_hardware", color: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.26, W: 1},
			roughness: 0.44, metallic: 0.86, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotHeadbandTape] = mtnntMatSlot{
			name: "weathered_vinyl_tape", color: math3d.Vec4{X: 0.84, Y: 0.85, Z: 0.82, W: 1},
			roughness: 0.66, metallic: 0.06, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotNetMesh] = mtnntMatSlot{
			name: "chainlink_steel_mesh", color: math3d.Vec4{X: 0.52, Y: 0.55, Z: 0.58, W: 1},
			roughness: 0.40, metallic: 0.85, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotBaseSocket] = mtnntMatSlot{
			name: "concrete_footing_pad", color: math3d.Vec4{X: 0.62, Y: 0.61, Z: 0.58, W: 1},
			roughness: 0.88, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotAccent] = mtnntMatSlot{
			name: "rubber_grip_trim", color: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1},
			roughness: 0.78, metallic: 0.04, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropBall] = mtnntMatSlot{
			name: "tennis_ball_felt", color: math3d.Vec4{X: 0.84, Y: 0.92, Z: 0.12, W: 1},
			roughness: 0.88, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropFrame] = mtnntMatSlot{
			name: "racket_graphite_frame", color: math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.30, W: 1},
			roughness: 0.32, metallic: 0.38, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropStrings] = mtnntMatSlot{
			name: "racket_nylon_strings", color: math3d.Vec4{X: 0.88, Y: 0.87, Z: 0.82, W: 1},
			roughness: 0.45, metallic: 0.15, sub: &mtnntSubmesh{},
		}

	case mtnntStyleVolleyball:
		s[mtnntSlotPostPrimary] = mtnntMatSlot{
			name: "neon_yellow_post_pad", color: math3d.Vec4{X: 0.94, Y: 0.86, Z: 0.08, W: 1},
			roughness: 0.54, metallic: 0.04, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotHardwareMetal] = mtnntMatSlot{
			name: "brushed_aluminum_pole", color: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.80, W: 1},
			roughness: 0.30, metallic: 0.88, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotHeadbandTape] = mtnntMatSlot{
			name: "white_vinyl_boundary_tape", color: math3d.Vec4{X: 0.96, Y: 0.97, Z: 0.96, W: 1},
			roughness: 0.58, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotNetMesh] = mtnntMatSlot{
			name: "volleyball_twine_mesh", color: math3d.Vec4{X: 0.08, Y: 0.10, Z: 0.15, W: 1},
			roughness: 0.82, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotBaseSocket] = mtnntMatSlot{
			name: "beach_sand_anchor", color: math3d.Vec4{X: 0.76, Y: 0.69, Z: 0.54, W: 1},
			roughness: 0.90, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotAccent] = mtnntMatSlot{
			name: "antenna_red_stripe", color: math3d.Vec4{X: 0.88, Y: 0.13, Z: 0.11, W: 1},
			roughness: 0.36, metallic: 0.05, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropBall] = mtnntMatSlot{
			name: "volleyball_cobalt_panel", color: math3d.Vec4{X: 0.12, Y: 0.38, Z: 0.84, W: 1},
			roughness: 0.50, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropFrame] = mtnntMatSlot{
			name: "volleyball_sun_panel", color: math3d.Vec4{X: 0.96, Y: 0.82, Z: 0.14, W: 1},
			roughness: 0.52, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropStrings] = mtnntMatSlot{
			name: "guy_wire_rope", color: math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.28, W: 1},
			roughness: 0.56, metallic: 0.55, sub: &mtnntSubmesh{},
		}

	default: // championship
		s[mtnntSlotPostPrimary] = mtnntMatSlot{
			name: "wimbledon_green_steel", color: math3d.Vec4{X: 0.04, Y: 0.20, Z: 0.09, W: 1},
			roughness: 0.36, metallic: 0.68, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotHardwareMetal] = mtnntMatSlot{
			name: "polished_brass_winch", color: math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.22, W: 1},
			roughness: 0.25, metallic: 0.92, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotHeadbandTape] = mtnntMatSlot{
			name: "crisp_white_headband", color: math3d.Vec4{X: 0.95, Y: 0.96, Z: 0.94, W: 1},
			roughness: 0.62, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotNetMesh] = mtnntMatSlot{
			name: "braided_black_net", color: math3d.Vec4{X: 0.06, Y: 0.07, Z: 0.08, W: 1},
			roughness: 0.84, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotBaseSocket] = mtnntMatSlot{
			name: "cast_iron_ground_socket", color: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
			roughness: 0.54, metallic: 0.76, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotAccent] = mtnntMatSlot{
			name: "umpire_teak_wood", color: math3d.Vec4{X: 0.48, Y: 0.29, Z: 0.14, W: 1},
			roughness: 0.46, metallic: 0.04, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropBall] = mtnntMatSlot{
			name: "tennis_ball_felt", color: math3d.Vec4{X: 0.85, Y: 0.93, Z: 0.11, W: 1},
			roughness: 0.88, metallic: 0.02, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropFrame] = mtnntMatSlot{
			name: "racket_graphite_frame", color: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.22, W: 1},
			roughness: 0.30, metallic: 0.40, sub: &mtnntSubmesh{},
		}
		s[mtnntSlotPropStrings] = mtnntMatSlot{
			name: "racket_nylon_strings", color: math3d.Vec4{X: 0.88, Y: 0.87, Z: 0.82, W: 1},
			roughness: 0.44, metallic: 0.15, sub: &mtnntSubmesh{},
		}
	}

	return s
}

// mtnntTennisCurveY evaluates the smooth parabolic sag of a tennis net headband from post to post.
func mtnntTennisCurveY(t, edgeY, centerY float64) float64 {
	u := 2.0*t - 1.0 // -1 at left post, 0 at center, +1 at right post
	return centerY + (edgeY-centerY)*u*u
}

// mtnntBuildWinchCrank builds the tension winch box, spool drum, and crank handle on the +X post.
func mtnntBuildWinchCrank(slots *[mtnntSlotCount]mtnntMatSlot, postX, winchY, postR float64, style string) {
	hw := slots[mtnntSlotHardwareMetal].sub
	acc := slots[mtnntSlotAccent].sub
	if style == mtnntStyleVolleyball {
		acc = slots[mtnntSlotPropStrings].sub
	}

	// Housing bracket mounted on the outer (+X) side of the right post.
	bx := postX + postR + 0.032
	hw.addBox(bx, winchY, 0, 0.068, 0.115, 0.068)
	// Ratchet gear disk on front face (+Z).
	hw.addCylinderBetween(
		mtnntVec3{bx, winchY, 0.034},
		mtnntVec3{bx, winchY, 0.048},
		0.032, 0.032, 14,
	)
	// Cable spool drum inside/beside housing.
	hw.addCylinderBetween(
		mtnntVec3{bx + 0.01, winchY, -0.028},
		mtnntVec3{bx + 0.01, winchY, 0.028},
		0.022, 0.022, 12,
	)
	// Crank spindle extending outward along +X.
	spindleEnd := mtnntVec3{bx + 0.075, winchY, 0}
	hw.addCylinderBetween(mtnntVec3{bx + 0.03, winchY, 0}, spindleEnd, 0.009, 0.009, 10)
	// Crank arm angled upward-forward.
	armTip := mtnntVec3{spindleEnd.x + 0.005, spindleEnd.y + 0.11, 0.045}
	hw.addCylinderBetween(spindleEnd, armTip, 0.008, 0.007, 10)
	// Handle grip extending outward along +X.
	handleEnd := mtnntVec3{armTip.x + 0.095, armTip.y, armTip.z}
	acc.addCylinderBetween(armTip, handleEnd, 0.014, 0.013, 12)
	// End cap on handle.
	hw.addCylinderBetween(handleEnd, mtnntVec3{handleEnd.x + 0.008, handleEnd.y, handleEnd.z}, 0.015, 0.012, 10)
}

// mtnntBuildHeadbandTape builds a segmented 3D vinyl headband following a top-edge curve function.
func mtnntBuildHeadbandTape(tapeSub *mtnntSubmesh, x0, x1 float64, segs int, bandH, thickness float64, yFunc func(t float64) float64) {
	if segs < 8 {
		segs = 8
	}
	hz := thickness * 0.5
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		xa := x0 + (x1-x0)*t0
		xb := x0 + (x1-x0)*t1
		ya := yFunc(t0)
		yb := yFunc(t1)

		// Front (+Z), Back (-Z), Top (+Y), Bottom (-Y) quads.
		f00 := mtnntVec3{xa, ya - bandH, hz}
		f10 := mtnntVec3{xb, yb - bandH, hz}
		f11 := mtnntVec3{xb, yb, hz}
		f01 := mtnntVec3{xa, ya, hz}

		b00 := mtnntVec3{xa, ya - bandH, -hz}
		b10 := mtnntVec3{xb, yb - bandH, -hz}
		b11 := mtnntVec3{xb, yb, -hz}
		b01 := mtnntVec3{xa, ya, -hz}

		tapeSub.addQuad(f00, f10, f11, f01, t0, 0, t1, 1) // +Z
		tapeSub.addQuad(b10, b00, b01, b11, t0, 0, t1, 1) // -Z
		tapeSub.addQuad(f01, f11, b11, b01, t0, 0, t1, 1) // +Y
		tapeSub.addQuad(b00, b10, f10, f00, t0, 0, t1, 1) // -Y
	}
	// End caps at x0 and x1.
	y0, y1 := yFunc(0), yFunc(1)
	tapeSub.addQuad(
		mtnntVec3{x0, y0 - bandH, -hz}, mtnntVec3{x0, y0 - bandH, hz},
		mtnntVec3{x0, y0, hz}, mtnntVec3{x0, y0, -hz}, 0, 0, 1, 1,
	)
	tapeSub.addQuad(
		mtnntVec3{x1, y1 - bandH, hz}, mtnntVec3{x1, y1 - bandH, -hz},
		mtnntVec3{x1, y1, -hz}, mtnntVec3{x1, y1, hz}, 0, 0, 1, 1,
	)
}

// mtnntBuildCenterStrap builds the center anchor strap, buckle, and ground hook plate at x=0.
func mtnntBuildCenterStrap(slots *[mtnntSlotCount]mtnntMatSlot, centerTopY float64) {
	tape := slots[mtnntSlotHeadbandTape].sub
	hw := slots[mtnntSlotHardwareMetal].sub
	base := slots[mtnntSlotBaseSocket].sub

	// Ground anchor flush plate and U-hook at y=0.
	base.addCylinderBetween(mtnntVec3{0, 0, 0}, mtnntVec3{0, 0.012, 0}, 0.065, 0.060, 14)
	hw.addCylinderBetween(mtnntVec3{-0.022, 0.010, 0}, mtnntVec3{-0.022, 0.042, 0}, 0.006, 0.006, 8)
	hw.addCylinderBetween(mtnntVec3{0.022, 0.010, 0}, mtnntVec3{0.022, 0.042, 0}, 0.006, 0.006, 8)
	hw.addCylinderBetween(mtnntVec3{-0.022, 0.042, 0}, mtnntVec3{0.022, 0.042, 0}, 0.006, 0.006, 8)

	// Center vertical white strap wrapping front and back of the net.
	strapW := 0.052
	strapZ := 0.016
	tape.addBox(0, (centerTopY+0.042)*0.5, strapZ, strapW, centerTopY-0.042, 0.005)
	tape.addBox(0, (centerTopY+0.042)*0.5, -strapZ, strapW, centerTopY-0.042, 0.005)
	// Top fold over the headband.
	tape.addBox(0, centerTopY+0.004, 0, strapW+0.004, 0.010, strapZ*2+0.008)

	// Metal tension adjuster buckle halfway down the strap.
	buckleY := centerTopY * 0.45
	hw.addBox(0, buckleY, strapZ+0.004, strapW+0.014, 0.036, 0.010)
	hw.addBox(0, buckleY, -(strapZ + 0.004), strapW+0.014, 0.036, 0.010)
}

// mtnntBuildTennisRacket builds a realistic tennis racket leaning at (baseX, 0, baseZ).
func mtnntBuildTennisRacket(slots *[mtnntSlotCount]mtnntMatSlot, baseX, baseZ, yaw, leanAngle float64) {
	frame := slots[mtnntSlotPropFrame].sub
	strs := slots[mtnntSlotPropStrings].sub
	grip := slots[mtnntSlotAccent].sub
	if grip == nil {
		grip = slots[mtnntSlotPostPrimary].sub
	}

	// Transform local racket coordinates (handle butt at y=0, oval head centered at y=0.52)
	// tilted by leanAngle around Z and rotated by yaw around Y.
	toWorld := func(lx, ly, lz float64) mtnntVec3 {
		v := mtnntRotateXYZ(mtnntVec3{lx, ly, lz}, 0, 0, leanAngle)
		v = mtnntRotateXYZ(v, 0, yaw, 0)
		return mtnntVec3{baseX + v.x, v.y, baseZ + v.z}
	}

	// Butt cap and handle grip (y: 0.012 -> 0.21).
	pButt0 := toWorld(0, 0.012, 0)
	pButt1 := toWorld(0, 0.028, 0)
	pGripTop := toWorld(0, 0.21, 0)
	frame.addCylinderBetween(pButt0, pButt1, 0.019, 0.017, 8)
	grip.addCylinderBetween(pButt1, pGripTop, 0.015, 0.015, 8)

	// Y-throat arms splitting from handle top (y=0.21) to oval head bottom (y=0.36).
	headCX, headCY := 0.0, 0.52
	headRX, headRY := 0.125, 0.165
	pThroatL := toWorld(-0.072, headCY-headRY*0.82, 0)
	pThroatR := toWorld(0.072, headCY-headRY*0.82, 0)
	frame.addCylinderBetween(pGripTop, pThroatL, 0.009, 0.008, 8)
	frame.addCylinderBetween(pGripTop, pThroatR, 0.009, 0.008, 8)
	// Throat bridge crossbar.
	frame.addCylinderBetween(toWorld(-0.056, headCY-headRY*0.88, 0), toWorld(0.056, headCY-headRY*0.88, 0), 0.007, 0.007, 8)

	// Oval head hoop (24 segments).
	hoopSegs := 24
	for i := 0; i < hoopSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(hoopSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(hoopSegs)
		p0 := toWorld(headCX+headRX*math.Cos(a0), headCY+headRY*math.Sin(a0), 0)
		p1 := toWorld(headCX+headRX*math.Cos(a1), headCY+headRY*math.Sin(a1), 0)
		frame.addCylinderBetween(p0, p1, 0.009, 0.009, 8)
	}

	// Vertical main strings (7 strands).
	for i := -3; i <= 3; i++ {
		sx := float64(i) * (headRX * 0.27)
		ratio := sx / headRX
		if math.Abs(ratio) >= 0.96 {
			continue
		}
		dy := headRY * math.Sqrt(1.0-ratio*ratio) * 0.96
		strs.addBeamBetween(toWorld(sx, headCY-dy, 0), toWorld(sx, headCY+dy, 0), 0.0016, 0.0016)
	}
	// Horizontal cross strings (9 strands).
	for i := -4; i <= 4; i++ {
		sy := float64(i) * (headRY * 0.21)
		ratio := sy / headRY
		if math.Abs(ratio) >= 0.96 {
			continue
		}
		dx := headRX * math.Sqrt(1.0-ratio*ratio) * 0.96
		strs.addBeamBetween(toWorld(-dx, headCY+sy, 0), toWorld(dx, headCY+sy, 0), 0.0016, 0.0016)
	}
}

// mtnntBuildUmpireChair builds an elevated Wimbledon umpire high chair with ladder, slatted wooden seat,
// armrests, writing shelf, and tubular steel frame grounded at y=0.
func mtnntBuildUmpireChair(slots *[mtnntSlotCount]mtnntMatSlot, cx, cz float64, scale float64) {
	steel := slots[mtnntSlotPostPrimary].sub
	wood := slots[mtnntSlotAccent].sub
	hw := slots[mtnntSlotHardwareMetal].sub
	foot := slots[mtnntSlotBaseSocket].sub

	seatY := 1.72 * scale
	baseHalfX := 0.44 * scale
	baseHalfZ := 0.42 * scale
	topHalfX := 0.28 * scale
	topHalfZ := 0.28 * scale
	legR := 0.020 * scale

	// Four splayed steel legs from y=0.015 up to seat frame at y=seatY.
	// Chair faces +X (toward the net and court).
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	var botPts, topPts [4]mtnntVec3
	for i, c := range corners {
		botPts[i] = mtnntVec3{cx + c[0]*baseHalfX, 0.015, cz + c[1]*baseHalfZ}
		topPts[i] = mtnntVec3{cx + c[0]*topHalfX, seatY, cz + c[1]*topHalfZ}
		steel.addCylinderBetween(botPts[i], topPts[i], legR, legR*0.92, 10)
		// Rubber foot pads grounded exactly at y=0.
		foot.addCylinderBetween(
			mtnntVec3{botPts[i].x, 0, botPts[i].z},
			mtnntVec3{botPts[i].x, 0.024, botPts[i].z},
			legR*1.45, legR*1.30, 10,
		)
	}

	// Horizontal structural cross-braces on left/right/back sides at 35% and 70% height.
	lerpPt := func(a, b mtnntVec3, t float64) mtnntVec3 {
		return a.add(b.sub(a).scale(t))
	}
	for _, hFrac := range []float64{0.34, 0.68} {
		pBL := lerpPt(botPts[0], topPts[0], hFrac)
		pFL := lerpPt(botPts[1], topPts[1], hFrac)
		pFR := lerpPt(botPts[2], topPts[2], hFrac)
		pBR := lerpPt(botPts[3], topPts[3], hFrac)
		steel.addCylinderBetween(pBL, pBR, legR*0.72, legR*0.72, 8) // back brace
		steel.addCylinderBetween(pBL, pFL, legR*0.72, legR*0.72, 8) // -Z side brace
		steel.addCylinderBetween(pBR, pFR, legR*0.72, legR*0.72, 8) // +Z side brace
		steel.addCylinderBetween(pFL, pFR, legR*0.72, legR*0.72, 8) // front brace
	}

	// Climbing ladder rungs along the front (+X) legs (4 flat wooden/steel steps).
	for i := 1; i <= 4; i++ {
		t := float64(i) * 0.20
		pL := lerpPt(botPts[1], topPts[1], t)
		pR := lerpPt(botPts[2], topPts[2], t)
		mid := pL.add(pR).scale(0.5)
		spanZ := math.Abs(pR.z - pL.z)
		wood.addBox(mid.x+0.012*scale, mid.y, mid.z, 0.068*scale, 0.022*scale, spanZ+0.02*scale)
		hw.addCylinderBetween(pL, pR, legR*0.55, legR*0.55, 8)
	}

	// Footrest step below the front of the seat.
	fL := lerpPt(botPts[1], topPts[1], 0.80)
	fR := lerpPt(botPts[2], topPts[2], 0.80)
	fMid := fL.add(fR).scale(0.5)
	wood.addBox(fMid.x+0.06*scale, fMid.y, fMid.z, 0.14*scale, 0.026*scale, math.Abs(fR.z-fL.z)+0.04*scale)

	// Seat support frame & slatted teak wood seat cushion.
	steel.addBox(cx, seatY-0.02*scale, cz, topHalfX*2.05, 0.036*scale, topHalfZ*2.05)
	for s := 0; s < 5; s++ {
		frac := -0.42 + float64(s)*0.21
		wood.addBox(cx+frac*topHalfX*1.85, seatY+0.018*scale, cz, 0.088*scale, 0.024*scale, topHalfZ*2.10)
	}

	// Backrest upright posts & curved/slatted backrest on -X side.
	backH := 0.56 * scale
	backX := cx - topHalfX
	for _, sgn := range []float64{-1, 1} {
		pz := cz + sgn*topHalfZ
		steel.addCylinderBetween(
			mtnntVec3{backX, seatY, pz},
			mtnntVec3{backX - 0.05*scale, seatY + backH, pz},
			legR*0.85, legR*0.80, 10,
		)
	}
	for s := 0; s < 3; s++ {
		t := 0.34 + float64(s)*0.28
		bx := backX - 0.05*scale*t
		by := seatY + backH*t
		wood.addRotBox(bx, by, cz, 0.024*scale, 0.095*scale, topHalfZ*2.04, 0, 0, 0.09)
	}

	// Armrests on -Z and +Z sides with vertical front supports.
	armY := seatY + 0.25*scale
	for _, sgn := range []float64{-1, 1} {
		pz := cz + sgn*topHalfZ
		steel.addCylinderBetween(
			mtnntVec3{cx + topHalfX*0.85, seatY, pz},
			mtnntVec3{cx + topHalfX*0.85, armY, pz},
			legR*0.70, legR*0.70, 8,
		)
		wood.addBox(cx, armY+0.014*scale, pz, topHalfX*2.05, 0.026*scale, 0.058*scale)
	}

	// Side clipboard / umpire scoring desk attached to the +Z armrest.
	wood.addBox(cx+topHalfX*0.55, armY+0.032*scale, cz+topHalfZ+0.11*scale, 0.26*scale, 0.020*scale, 0.20*scale)
	hw.addBox(cx+topHalfX*0.55, armY+0.008*scale, cz+topHalfZ+0.05*scale, 0.08*scale, 0.024*scale, 0.14*scale)
}

func mtnntBuildChampionship(slots *[mtnntSlotCount]mtnntMatSlot, opts mtnntOptions, rng *mtnntRNG) {
	halfW := opts.Width * 0.5
	postH := opts.Height
	postR := 0.044
	edgeY := postH - 0.035
	centerY := postH * (0.914 / 1.07)
	bandH := 0.062

	steel := slots[mtnntSlotPostPrimary].sub
	brass := slots[mtnntSlotHardwareMetal].sub
	tape := slots[mtnntSlotHeadbandTape].sub
	net := slots[mtnntSlotNetMesh].sub
	socket := slots[mtnntSlotBaseSocket].sub
	ball := slots[mtnntSlotPropBall].sub

	// Twin dark-green tubular steel posts with cast-iron ground sockets & brass finials.
	for _, sgn := range []float64{-1, 1} {
		px := sgn * halfW
		// Flanged ground sleeve at y=0.
		socket.addCylinderBetween(mtnntVec3{px, 0, 0}, mtnntVec3{px, 0.022, 0}, postR*2.0, postR*1.9, 16)
		socket.addCylinderBetween(mtnntVec3{px, 0.022, 0}, mtnntVec3{px, 0.075, 0}, postR*1.35, postR*1.25, 16)
		// Main green tubular steel post.
		steel.addCylinderBetween(mtnntVec3{px, 0.070, 0}, mtnntVec3{px, postH, 0}, postR, postR, 18)
		// Brass top collar & domed cap finial.
		brass.addCylinderBetween(mtnntVec3{px, postH - 0.015, 0}, mtnntVec3{px, postH + 0.018, 0}, postR*1.08, postR*1.08, 16)
		brass.addCylinderBetween(mtnntVec3{px, postH + 0.018, 0}, mtnntVec3{px, postH + 0.042, 0}, postR*1.06, postR*0.42, 16)

		// Brass net-lacing rod & eyelet hooks on inner face.
		innerX := px - sgn*(postR+0.012)
		brass.addCylinderBetween(mtnntVec3{innerX, 0.06, 0}, mtnntVec3{innerX, edgeY - 0.04, 0}, 0.005, 0.005, 8)
		for k := 0; k < 5; k++ {
			hy := 0.12 + float64(k)*(edgeY-0.22)/4.0
			brass.addCylinderBetween(mtnntVec3{px - sgn*postR, hy, 0}, mtnntVec3{innerX, hy, 0}, 0.005, 0.005, 8)
		}
	}

	// Top tension pulley wheel on -X post and brass crank winch on +X post.
	brass.addCylinderBetween(
		mtnntVec3{-halfW, postH - 0.032, -0.026},
		mtnntVec3{-halfW, postH - 0.032, 0.026},
		0.028, 0.028, 14,
	)
	mtnntBuildWinchCrank(slots, halfW, postH*0.74, postR, mtnntStyleChampionship)

	// Crisp white vinyl headband curving subtly downward at center.
	netX0 := -halfW + postR + 0.012
	netX1 := halfW - postR - 0.012
	curveY := func(t float64) float64 {
		return mtnntTennisCurveY(t, edgeY, centerY)
	}
	mtnntBuildHeadbandTape(tape, netX0, netX1, 24, bandH, 0.018, curveY)

	// Top steel tension wire from headband ends to posts.
	brass.addBeamBetween(mtnntVec3{-halfW, edgeY - 0.01, 0}, mtnntVec3{netX0, edgeY - 0.01, 0}, 0.004, 0.004)
	brass.addBeamBetween(mtnntVec3{netX1, edgeY - 0.01, 0}, mtnntVec3{halfW, edgeY - 0.01, 0}, 0.004, 0.004)

	// Open-grid braided twine net mesh.
	botY := 0.025
	nCols := int(math.Round(opts.Width * 3.2))
	if nCols < 16 {
		nCols = 16
	}
	if nCols > 48 {
		nCols = 48
	}
	nRows := 9
	strandR := 0.0032

	// Vertical twine strands following the headband curve.
	for i := 0; i <= nCols; i++ {
		t := float64(i) / float64(nCols)
		x := netX0 + (netX1-netX0)*t
		topY := curveY(t) - bandH + 0.004
		net.addBeamBetween(mtnntVec3{x, botY, 0}, mtnntVec3{x, topY, 0}, strandR, strandR)
	}
	// Horizontal twine rows following proportional sag.
	hSegs := 16
	for r := 0; r <= nRows; r++ {
		frac := float64(r) / float64(nRows)
		rad := strandR
		if r == 0 {
			rad = 0.0055 // reinforced bottom binding cord
		}
		for s := 0; s < hSegs; s++ {
			t0 := float64(s) / float64(hSegs)
			t1 := float64(s+1) / float64(hSegs)
			x0 := netX0 + (netX1-netX0)*t0
			x1 := netX0 + (netX1-netX0)*t1
			y0 := botY + frac*(curveY(t0)-bandH-botY)
			y1 := botY + frac*(curveY(t1)-bandH-botY)
			net.addBeamBetween(mtnntVec3{x0, y0, 0}, mtnntVec3{x1, y1, 0}, rad, rad)
		}
	}

	// Center anchor strap & ground hook.
	mtnntBuildCenterStrap(slots, centerY)

	// Optional championship props: elevated umpire high chair + resting tennis racket + tennis balls.
	if opts.Props {
		chairScale := math.Max(0.75, math.Min(1.20, opts.Depth/1.60))
		chairX := -(halfW + 0.68*chairScale)
		chairZ := rng.rangeF(-0.08, 0.08)
		mtnntBuildUmpireChair(slots, chairX, chairZ, chairScale)

		// Tennis racket leaning against the +X net post.
		racketX := halfW - 0.16 + rng.rangeF(-0.03, 0.03)
		racketZ := 0.24 + rng.rangeF(-0.03, 0.03)
		mtnntBuildTennisRacket(slots, racketX, racketZ, rng.rangeF(-0.35, -0.15), -0.26)

		// 3 optic-yellow tennis balls resting on y=0 near the +X post and umpire chair.
		ballR := 0.0335
		ballOffsets := [3][2]float64{
			{halfW + 0.22 + rng.rangeF(-0.05, 0.05), 0.18 + rng.rangeF(-0.05, 0.05)},
			{halfW + 0.34 + rng.rangeF(-0.05, 0.05), -0.14 + rng.rangeF(-0.05, 0.05)},
			{chairX + 0.42 + rng.rangeF(-0.05, 0.05), 0.32 + rng.rangeF(-0.05, 0.05)},
		}
		for _, bo := range ballOffsets {
			ball.addSphere(mtnntVec3{bo[0], ballR, bo[1]}, ballR, 8, 12)
		}
	}
}

func mtnntBuildPark(slots *[mtnntSlotCount]mtnntMatSlot, opts mtnntOptions, rng *mtnntRNG) {
	halfW := opts.Width * 0.5
	postH := opts.Height
	postW := 0.088 // heavy square galvanized steel posts
	edgeY := postH - 0.032
	centerY := postH * (0.935 / 1.07) // stiffer chain-link net sags less than cloth twine
	bandH := 0.052

	steel := slots[mtnntSlotPostPrimary].sub
	iron := slots[mtnntSlotHardwareMetal].sub
	tape := slots[mtnntSlotHeadbandTape].sub
	mesh := slots[mtnntSlotNetMesh].sub
	concrete := slots[mtnntSlotBaseSocket].sub
	ball := slots[mtnntSlotPropBall].sub

	padW := math.Min(0.46, math.Max(0.28, opts.Depth*0.52))
	padH := 0.095

	// Twin galvanized square steel posts anchored in concrete footing pads.
	for _, sgn := range []float64{-1, 1} {
		px := sgn * halfW
		// Concrete footing pad with beveled top cap.
		concrete.addBox(px, padH*0.5, 0, padW, padH, padW)
		concrete.addBox(px, padH+0.012, 0, padW*0.86, 0.024, padW*0.86)
		// Steel anchor base flange + 4 corner bolts.
		iron.addBox(px, padH+0.032, 0, postW*1.95, 0.016, postW*1.95)
		for _, bx := range []float64{-1, 1} {
			for _, bz := range []float64{-1, 1} {
				iron.addCylinderBetween(
					mtnntVec3{px + bx*postW*0.72, padH + 0.040, bz * postW * 0.72},
					mtnntVec3{px + bx*postW*0.72, padH + 0.056, bz * postW * 0.72},
					0.008, 0.008, 6,
				)
			}
		}
		// Square galvanized steel post.
		steel.addBox(px, (postH+padH+0.036)*0.5, 0, postW, postH-(padH+0.036), postW)
		// Pyramidal welded iron top cap.
		iron.addBox(px, postH+0.012, 0, postW*1.12, 0.024, postW*1.12)
		iron.addBox(px, postH+0.028, 0, postW*0.80, 0.014, postW*0.80)

		// Vertical steel tension bar & U-clamps securing the chain-link mesh to the post.
		barX := px - sgn*(postW*0.5+0.018)
		iron.addCylinderBetween(mtnntVec3{barX, 0.05, 0}, mtnntVec3{barX, edgeY - bandH, 0}, 0.008, 0.008, 8)
		for k := 0; k < 4; k++ {
			cy := 0.14 + float64(k)*(edgeY-bandH-0.22)/3.0
			iron.addBox(px-sgn*(postW*0.5+0.008), cy, 0, 0.030, 0.022, postW*1.08)
		}
	}

	// Heavy iron crank winch on +X post.
	mtnntBuildWinchCrank(slots, halfW, postH*0.72, postW*0.5, mtnntStylePark)

	// Weathered off-white vinyl/steel top headband along subtle sag curve.
	netX0 := -halfW + postW*0.5 + 0.018
	netX1 := halfW - postW*0.5 - 0.018
	curveY := func(t float64) float64 {
		return mtnntTennisCurveY(t, edgeY, centerY)
	}
	mtnntBuildHeadbandTape(tape, netX0, netX1, 20, bandH, 0.022, curveY)

	// Rigid bottom steel tension rail just above ground.
	botY := 0.045
	steel.addCylinderBetween(mtnntVec3{netX0, botY, 0}, mtnntVec3{netX1, botY, 0}, 0.012, 0.012, 10)

	// Vandal-proof galvanized steel chain-link diamond wire mesh (+45° and -45° diagonals).
	spanX := netX1 - netX0
	diagSpacing := 0.24
	wireR := 0.0040
	maxH := edgeY - bandH - botY
	nSteps := int(math.Ceil((spanX + maxH) / diagSpacing))
	for i := -int(math.Ceil(maxH / diagSpacing)); i <= nSteps; i++ {
		startX := netX0 + float64(i)*diagSpacing

		// +45 deg diagonal: (x, y) = (startX + s, botY + s)
		sMin := math.Max(0, netX0-startX)
		sMax := math.Min(spanX+netX0-startX, maxH)
		if sMax > sMin+0.03 {
			x0, y0 := startX+sMin, botY+sMin
			x1 := startX + sMax
			t1 := math.Max(0, math.Min(1, (x1-netX0)/spanX))
			topCap := curveY(t1) - bandH
			y1 := botY + sMax
			if y1 > topCap {
				trim := y1 - topCap
				y1 -= trim
				x1 -= trim
			}
			if x1 > x0+0.02 && y1 > y0+0.02 {
				mesh.addBeamBetween(mtnntVec3{x0, y0, 0.002}, mtnntVec3{x1, y1, 0.002}, wireR, wireR)
			}
		}

		// -45 deg diagonal: (x, y) = (startX - s, botY + s)
		sMin2 := math.Max(0, startX-netX1)
		sMax2 := math.Min(startX-netX0, maxH)
		if sMax2 > sMin2+0.03 {
			x0, y0 := startX-sMin2, botY+sMin2
			x1 := startX - sMax2
			t1 := math.Max(0, math.Min(1, (x1-netX0)/spanX))
			topCap := curveY(t1) - bandH
			y1 := botY + sMax2
			if y1 > topCap {
				trim := y1 - topCap
				y1 -= trim
				x1 += trim
			}
			if x0 > x1+0.02 && y1 > y0+0.02 {
				mesh.addBeamBetween(mtnntVec3{x0, y0, -0.002}, mtnntVec3{x1, y1, -0.002}, wireR, wireR)
			}
		}
	}

	// Center strap & iron ground anchor.
	mtnntBuildCenterStrap(slots, centerY)

	// Optional park props: resting tennis racket & tennis balls by the concrete pad.
	if opts.Props {
		racketX := halfW - 0.18 + rng.rangeF(-0.04, 0.04)
		racketZ := padW*0.5 + 0.06 + rng.rangeF(-0.02, 0.03)
		mtnntBuildTennisRacket(slots, racketX, racketZ, rng.rangeF(-0.30, -0.10), -0.24)

		ballR := 0.0335
		ball.addSphere(mtnntVec3{halfW + padW*0.5 + 0.14 + rng.rangeF(-0.04, 0.04), ballR, 0.12 + rng.rangeF(-0.04, 0.04)}, ballR, 8, 12)
		ball.addSphere(mtnntVec3{-halfW - padW*0.5 - 0.16 + rng.rangeF(-0.04, 0.04), ballR, -0.14 + rng.rangeF(-0.04, 0.04)}, ballR, 8, 12)
	}
}

func mtnntBuildVolleyball(slots *[mtnntSlotCount]mtnntMatSlot, opts mtnntOptions, rng *mtnntRNG) {
	halfW := opts.Width * 0.5
	postH := opts.Height
	poleR := 0.042
	padR := 0.072 // thick padded neon-yellow foam safety sleeve
	netBandH := math.Min(1.02, postH*0.42)
	topEdgeY := postH - 0.05
	botEdgeY := topEdgeY - netBandH
	sag := math.Min(0.055, netBandH*0.045)
	tapeH := 0.065

	pad := slots[mtnntSlotPostPrimary].sub
	alum := slots[mtnntSlotHardwareMetal].sub
	tape := slots[mtnntSlotHeadbandTape].sub
	net := slots[mtnntSlotNetMesh].sub
	sandBase := slots[mtnntSlotBaseSocket].sub
	redAccent := slots[mtnntSlotAccent].sub
	ballBlue := slots[mtnntSlotPropBall].sub
	ballSun := slots[mtnntSlotPropFrame].sub
	wire := slots[mtnntSlotPropStrings].sub

	// Twin tall aluminum poles with neon-yellow padded safety sleeves, sand anchors & guy-wires.
	guySpreadZ := math.Max(0.45, opts.Depth*0.48)
	guySpreadX := 0.85

	for _, sgn := range []float64{-1, 1} {
		px := sgn * halfW
		// Beach sand anchor base plate & collar at y=0.
		sandBase.addCylinderBetween(mtnntVec3{px, 0, 0}, mtnntVec3{px, 0.035, 0}, 0.19, 0.16, 16)
		alum.addCylinderBetween(mtnntVec3{px, 0.030, 0}, mtnntVec3{px, postH + 0.06, 0}, poleR, poleR, 16)
		// Rounded aluminum top cap.
		alum.addCylinderBetween(mtnntVec3{px, postH + 0.06, 0}, mtnntVec3{px, postH + 0.09, 0}, poleR*1.05, poleR*0.5, 14)

		// Thick neon-yellow foam safety pad wrapping lower 80% of the pole.
		padBot := 0.08
		padTop := postH * 0.80
		pad.addCylinderBetween(mtnntVec3{px, padBot, 0}, mtnntVec3{px, padTop, 0}, padR, padR, 16)
		// Velcro strap bands around the foam pad.
		for _, frac := range []float64{0.18, 0.50, 0.82} {
			sy := padBot + frac*(padTop-padBot)
			wire.addCylinderBetween(mtnntVec3{px, sy - 0.018, 0}, mtnntVec3{px, sy + 0.018, 0}, padR+0.004, padR+0.004, 16)
		}

		// Guy-wires anchoring near top of pole to two V-spread sand stakes at y=0.
		guyTop := mtnntVec3{px, postH * 0.93, 0}
		alum.addCylinderBetween(mtnntVec3{px, postH*0.93 - 0.02, 0}, mtnntVec3{px, postH*0.93 + 0.02, 0}, poleR*1.28, poleR*1.28, 12)
		for _, zsgn := range []float64{-1, 1} {
			stakeBase := mtnntVec3{px + sgn*guySpreadX, 0, zsgn * guySpreadZ}
			stakeTop := mtnntVec3{px + sgn*(guySpreadX+0.05), 0.14, zsgn * (guySpreadZ + 0.03)}
			// Angled sand stake grounded at y=0.
			alum.addCylinderBetween(stakeBase, stakeTop, 0.014, 0.012, 8)
			sandBase.addCylinderBetween(
				mtnntVec3{stakeBase.x, 0, stakeBase.z},
				mtnntVec3{stakeBase.x, 0.016, stakeBase.z},
				0.055, 0.045, 10,
			)
			// Tensioned guy-wire rope from pole top to stake.
			wire.addBeamBetween(guyTop, stakeTop, 0.0045, 0.0045)
			// Mid-line tensioner slide buckle.
			mid := guyTop.add(stakeTop.sub(guyTop).scale(0.68))
			alum.addBox(mid.x, mid.y, mid.z, 0.022, 0.042, 0.018)
		}
	}

	// Aluminum winch crank on +X post just above the foam pad.
	mtnntBuildWinchCrank(slots, halfW, postH*0.84, poleR, mtnntStyleVolleyball)

	// Top & bottom white vinyl boundary tapes with gentle tension sag.
	netX0 := -halfW + padR + 0.12
	netX1 := halfW - padR - 0.12
	topCurve := func(t float64) float64 {
		return mtnntTennisCurveY(t, topEdgeY, topEdgeY-sag)
	}
	botCurve := func(t float64) float64 {
		return mtnntTennisCurveY(t, botEdgeY, botEdgeY-sag*0.5)
	}
	mtnntBuildHeadbandTape(tape, netX0, netX1, 20, tapeH, 0.018, topCurve)
	mtnntBuildHeadbandTape(tape, netX0, netX1, 20, tapeH*0.82, 0.016, func(t float64) float64 {
		return botCurve(t) + tapeH*0.82
	})

	// Tension tie-down ropes connecting net corners to the poles.
	for _, sgn := range []float64{-1, 1} {
		poleX := sgn * halfW
		edgeX := netX1
		if sgn < 0 {
			edgeX = netX0
		}
		wire.addBeamBetween(mtnntVec3{poleX, topEdgeY - 0.02, 0}, mtnntVec3{edgeX, topEdgeY - 0.02, 0}, 0.005, 0.005)
		wire.addBeamBetween(mtnntVec3{poleX, botEdgeY + 0.02, 0}, mtnntVec3{edgeX, botEdgeY + 0.02, 0}, 0.005, 0.005)
		wire.addBeamBetween(mtnntVec3{poleX, (topEdgeY + botEdgeY) * 0.5, 0}, mtnntVec3{edgeX, (topEdgeY + botEdgeY) * 0.5, 0}, 0.004, 0.004)
	}

	// Open-grid dark twine volleyball net mesh.
	nCols := int(math.Round(opts.Width * 3.0))
	if nCols < 14 {
		nCols = 14
	}
	if nCols > 40 {
		nCols = 40
	}
	nRows := 8
	strandR := 0.0032
	for i := 0; i <= nCols; i++ {
		t := float64(i) / float64(nCols)
		x := netX0 + (netX1-netX0)*t
		yBot := botCurve(t) + tapeH*0.80
		yTop := topCurve(t) - tapeH + 0.004
		net.addBeamBetween(mtnntVec3{x, yBot, 0}, mtnntVec3{x, yTop, 0}, strandR, strandR)
	}
	hSegs := 14
	for r := 1; r < nRows; r++ {
		frac := float64(r) / float64(nRows)
		for s := 0; s < hSegs; s++ {
			t0 := float64(s) / float64(hSegs)
			t1 := float64(s+1) / float64(hSegs)
			x0 := netX0 + (netX1-netX0)*t0
			x1 := netX0 + (netX1-netX0)*t1
			y0 := (botCurve(t0) + tapeH*0.80) + frac*((topCurve(t0)-tapeH)-(botCurve(t0)+tapeH*0.80))
			y1 := (botCurve(t1) + tapeH*0.80) + frac*((topCurve(t1)-tapeH)-(botCurve(t1)+tapeH*0.80))
			net.addBeamBetween(mtnntVec3{x0, y0, 0}, mtnntVec3{x1, y1, 0}, strandR, strandR)
		}
	}

	// Vertical white sideline boundary bands and red-and-white striped fiberglass antenna rods.
	sidelineX := (netX1 - netX0) * 0.44
	antExtend := 0.80 // extends 80cm above top of net
	antR := 0.0095
	for _, sgn := range []float64{-1, 1} {
		ax := sgn * sidelineX
		t := (ax - netX0) / (netX1 - netX0)
		yBot := botCurve(t)
		yTop := topCurve(t)
		// White sideline vinyl pocket sleeve.
		tape.addBox(ax, (yBot+yTop)*0.5, 0, 0.052, yTop-yBot, 0.022)

		// Fiberglass boundary antenna rod with 10 alternating red and white stripes.
		antStart := yBot + 0.02
		antEnd := yTop + antExtend
		nStripes := 10
		stripeH := (antEnd - antStart) / float64(nStripes)
		for k := 0; k < nStripes; k++ {
			sy0 := antStart + float64(k)*stripeH
			sy1 := sy0 + stripeH
			segSub := redAccent
			if k%2 == 1 {
				segSub = tape
			}
			segSub.addCylinderBetween(mtnntVec3{ax, sy0, 0.016}, mtnntVec3{ax, sy1, 0.016}, antR, antR, 10)
		}
		// Antenna clamp collars at top and bottom of net.
		alum.addBox(ax, yTop-0.02, 0.012, 0.032, 0.030, 0.028)
		alum.addBox(ax, yBot+0.04, 0.012, 0.032, 0.030, 0.028)
	}

	// Optional beach volleyball props: paneled volleyball on sand + spare ball near opposite post.
	if opts.Props {
		vballR := 0.105
		bx1 := halfW - 0.55 + rng.rangeF(-0.12, 0.12)
		bz1 := 0.36 + rng.rangeF(-0.08, 0.08)
		mtnntAddPaneledBall(tape, ballSun, ballBlue, mtnntVec3{bx1, vballR, bz1}, vballR, rng.rangeF(0, math.Pi))

		bx2 := -halfW + 0.62 + rng.rangeF(-0.12, 0.12)
		bz2 := -0.32 + rng.rangeF(-0.08, 0.08)
		mtnntAddPaneledBall(tape, ballBlue, ballSun, mtnntVec3{bx2, vballR, bz2}, vballR, rng.rangeF(0, math.Pi))
	}
}

func mtnntBuild(opts mtnntOptions) (*scenemodel.Built, mtnntReport, error) {
	if opts.Style == "" {
		opts.Style = mtnntDefaultStyle
	}
	if !mtnntValidStyle(opts.Style) {
		return nil, mtnntReport{}, fmt.Errorf("gen mesh tennisnet: invalid style %q", opts.Style)
	}
	defW, defD, defH := mtnntStyleDefaults(opts.Style)
	if opts.Width <= 0 {
		opts.Width = defW
	}
	if opts.Depth <= 0 {
		opts.Depth = defD
	}
	if opts.Height <= 0 {
		opts.Height = defH
	}

	slots := mtnntInitSlots(opts.Style)
	rng := mtnntNewRNG(opts.Seed)

	switch opts.Style {
	case mtnntStylePark:
		mtnntBuildPark(&slots, opts, rng)
	case mtnntStyleVolleyball:
		mtnntBuildVolleyball(&slots, opts, rng)
	default:
		mtnntBuildChampionship(&slots, opts, rng)
	}

	// Enforce exact grounding on y = 0.
	minY := math.Inf(1)
	for i := range slots {
		for _, p := range slots[i].sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for i := range slots {
			for j := range slots[i].sub.positions {
				slots[i].sub.positions[j].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, int(mtnntSlotCount))
	matNames := make([]string, 0, int(mtnntSlotCount))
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
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "tennisnet_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mtnntReport{}, fmt.Errorf("gen mesh tennisnet: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mtnntReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtnntCleanVec3(bMin),
		BoundsMax: mtnntCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtnntWriteGLB(outPath string, opts mtnntOptions) (mtnntReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtnntReport{}, errors.New("gen mesh tennisnet: output path is required")
	}
	built, rep, err := mtnntBuild(opts)
	if err != nil {
		return mtnntReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtnntReport{}, fmt.Errorf("gen mesh tennisnet: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtnntReport{}, fmt.Errorf("gen mesh tennisnet: mkdir: %w", err)
	}
	if err := mtnntWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtnntReport{}, fmt.Errorf("gen mesh tennisnet: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mtnntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-tennisnet-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
