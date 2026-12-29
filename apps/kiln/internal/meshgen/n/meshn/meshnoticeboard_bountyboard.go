package meshn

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
	mbnbDefaultStyle   = "medieval"
	mbnbDefaultNotices = 7
	mbnbDefaultLit     = true
	mbnbDefaultSeed    = int64(1)

	mbnbMinNotices = 0
	mbnbMaxNotices = 16
	mbnbMinDim     = 0.4
	mbnbMaxDim     = 10.0
)

// mbnbCommand builds the medieval, western and cyberpunk styles of kiln gen mesh noticeboard, the models kiln gen mesh bountyboard made before it was merged into noticeboard.
var mbnbCommand = &clikit.Command{
	Name:   "meshnoticeboard",
	Define: mbnbDefine,
}

type mbnbOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Notices int
	Lit     bool
	Seed    int64
}

type mbnbReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Notices   int        `json:"notices"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbnbResult struct {
	clikit.Result
	mbnbReport
}

func mbnbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		notices int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbnbDefaultStyle, "board `style`: medieval, western, or cyberpunk")
	fs.Float64Var(&width, "width", 0, "board `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "board `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "board `height` in meters (0 uses style default)")
	fs.IntVar(&notices, "notices", mbnbDefaultNotices, "number of posted quest `notices`, wanted posters, or holo contracts (0..16)")
	fs.BoolVar(&lit, "lit", mbnbDefaultLit, "illuminate hanging lantern, oil lamp, or neon holographic displays")
	fs.Int64Var(&seed, "seed", mbnbDefaultSeed, "deterministic PRNG `seed` for poster layout and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh noticeboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh noticeboard needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbnbValidStyle(style) {
			return clikit.Usagef("-style must be medieval, western, or cyberpunk, got %q", style)
		}

		if err := mbnbValidateDim("width", width); err != nil {
			return err
		}
		if err := mbnbValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mbnbValidateDim("height", height); err != nil {
			return err
		}
		if notices < mbnbMinNotices || notices > mbnbMaxNotices {
			return clikit.Usagef("-notices must be in [%d, %d], got %d", mbnbMinNotices, mbnbMaxNotices, notices)
		}

		opts := mbnbOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Notices: notices,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mbnbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbnbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshnoticeboard"},
			mbnbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, notices=%d, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Notices, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbnbValidStyle(style string) bool {
	switch style {
	case "medieval", "western", "cyberpunk":
		return true
	default:
		return false
	}
}

func mbnbValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	if v != 0 && (v < mbnbMinDim || v > mbnbMaxDim) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mbnbMinDim, mbnbMaxDim, v)
	}
	return nil
}

func mbnbDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "western":
		return 1.75, 0.62, 2.18
	case "cyberpunk":
		return 1.45, 0.68, 2.28
	default:
		return 1.90, 0.72, 2.35
	}
}

func mbnbResolveOptions(opts mbnbOptions) mbnbOptions {
	if opts.Style == "" {
		opts.Style = mbnbDefaultStyle
	}
	dw, dd, dh := mbnbDefaultDims(opts.Style)
	if opts.Width <= 0 {
		opts.Width = dw
	}
	if opts.Depth <= 0 {
		opts.Depth = dd
	}
	if opts.Height <= 0 {
		opts.Height = dh
	}
	if opts.Notices < mbnbMinNotices {
		opts.Notices = mbnbMinNotices
	}
	if opts.Notices > mbnbMaxNotices {
		opts.Notices = mbnbMaxNotices
	}
	return opts
}

// mbnbRNG is a deterministic splitmix64 PRNG so geometry is identical across platforms.
type mbnbRNG struct {
	state uint64
}

func mbnbNewRNG(seed int64) *mbnbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbnbRNG{state: s}
}

func (r *mbnbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbnbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mbnbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type mbnbVec3 struct {
	x, y, z float64
}

func (v mbnbVec3) add(o mbnbVec3) mbnbVec3 { return mbnbVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mbnbVec3) sub(o mbnbVec3) mbnbVec3 { return mbnbVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mbnbVec3) mul(s float64) mbnbVec3  { return mbnbVec3{v.x * s, v.y * s, v.z * s} }
func (v mbnbVec3) cross(o mbnbVec3) mbnbVec3 {
	return mbnbVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mbnbVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mbnbVec3) norm() mbnbVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mbnbVec3{0, 1, 0}
	}
	return mbnbVec3{v.x / l, v.y / l, v.z / l}
}

type mbnbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbnbSubmesh) addVert(p, n mbnbVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mbnbSubmesh) addQuad(p0, p1, p2, p3 mbnbVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mbnbSubmesh) addTri(p0, p1, p2 mbnbVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v1)
	i2 := s.addVert(p2, n, u2, v2)
	s.indices = append(s.indices, i0, i1, i2)
}

// addBox appends an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func (s *mbnbSubmesh) addBox(c mbnbVec3, sx, sy, sz float64) {
	s.addOrientedBox(c, mbnbVec3{1, 0, 0}, mbnbVec3{0, 1, 0}, mbnbVec3{0, 0, 1}, sx, sy, sz)
}

// addOrientedBox appends an oriented box with orthonormal basis (ux, uy, uz) and full extents (sx, sy, sz).
func (s *mbnbSubmesh) addOrientedBox(c, ux, uy, uz mbnbVec3, sx, sy, sz float64) {
	hx := ux.mul(sx * 0.5)
	hy := uy.mul(sy * 0.5)
	hz := uz.mul(sz * 0.5)

	p000 := c.sub(hx).sub(hy).sub(hz)
	p100 := c.add(hx).sub(hy).sub(hz)
	p110 := c.add(hx).add(hy).sub(hz)
	p010 := c.sub(hx).add(hy).sub(hz)
	p001 := c.sub(hx).sub(hy).add(hz)
	p101 := c.add(hx).sub(hy).add(hz)
	p111 := c.add(hx).add(hy).add(hz)
	p011 := c.sub(hx).add(hy).add(hz)

	// +Z front
	s.addQuad(p001, p101, p111, p011, 0, 0, sx, sy)
	// -Z back
	s.addQuad(p100, p000, p010, p110, 0, 0, sx, sy)
	// +X right
	s.addQuad(p101, p100, p110, p111, 0, 0, sz, sy)
	// -X left
	s.addQuad(p000, p001, p011, p010, 0, 0, sz, sy)
	// +Y top
	s.addQuad(p011, p111, p110, p010, 0, 0, sx, sz)
	// -Y bottom
	s.addQuad(p000, p100, p101, p001, 0, 0, sx, sz)
}

// addBeam creates a rectangular beam connecting points a and b with cross-section (thick, depth).
func (s *mbnbSubmesh) addBeam(a, b mbnbVec3, thick, depth float64) {
	dir := b.sub(a)
	length := dir.len()
	if length <= 1e-6 {
		return
	}
	ux := dir.mul(1.0 / length)
	ref := mbnbVec3{0, 0, 1}
	if math.Abs(ux.z) > 0.92 {
		ref = mbnbVec3{0, 1, 0}
	}
	uy := ref.cross(ux).norm()
	uz := ux.cross(uy).norm()
	mid := a.add(b).mul(0.5)
	s.addOrientedBox(mid, ux, uy, uz, length, thick, depth)
}

// addCylinder appends a tapered cylinder/frustum between a (radius r0) and b (radius r1).
func (s *mbnbSubmesh) addCylinder(a, b mbnbVec3, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 6
	}
	axis := b.sub(a)
	length := axis.len()
	if length <= 1e-6 {
		return
	}
	uAxis := axis.mul(1.0 / length)
	ref := mbnbVec3{1, 0, 0}
	if math.Abs(uAxis.x) > 0.9 {
		ref = mbnbVec3{0, 0, 1}
	}
	t1 := uAxis.cross(ref).norm()
	t2 := uAxis.cross(t1).norm()

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		d0 := t1.mul(math.Cos(a0)).add(t2.mul(math.Sin(a0)))
		d1 := t1.mul(math.Cos(a1)).add(t2.mul(math.Sin(a1)))

		p0 := a.add(d0.mul(r0))
		p1 := a.add(d1.mul(r0))
		p2 := b.add(d1.mul(r1))
		p3 := b.add(d0.mul(r1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outward winding: (p1-p0) x (p2-p0) points outward.
		s.addQuad(p0, p1, p2, p3, u0, 0, u1, length)

		if capA && r0 > 1e-6 {
			s.addTri(a, p1, p0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
		if capB && r1 > 1e-6 {
			s.addTri(b, p3, p2, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
	}
}

// addCurledNotice appends a double-sided subdivided parchment flyer or poster centered at c
// in the XY plane rotated by angleZ, with natural lower-edge curl away from the board (+Z).
func (s *mbnbSubmesh) addCurledNotice(c mbnbVec3, w, h, angleZ, curlZ, thick float64) {
	cosA, sinA := math.Cos(angleZ), math.Sin(angleZ)
	ux := mbnbVec3{cosA, sinA, 0}
	uy := mbnbVec3{-sinA, cosA, 0}
	uz := mbnbVec3{0, 0, 1}

	const nx, ny = 3, 4
	front := make([][]mbnbVec3, ny+1)
	back := make([][]mbnbVec3, ny+1)
	for j := 0; j <= ny; j++ {
		front[j] = make([]mbnbVec3, nx+1)
		back[j] = make([]mbnbVec3, nx+1)
		v := float64(j) / float64(ny) // 0 = bottom, 1 = top (pinned)
		ly := (v - 0.5) * h
		// Bottom edge curls forward (+Z); top edge stays pinned flat to the board.
		curlFactor := (1.0 - v) * (1.0 - v)
		for i := 0; i <= nx; i++ {
			u := float64(i) / float64(nx)
			lx := (u - 0.5) * w
			edgeWave := 0.25 * math.Sin(u*math.Pi)
			cornerLift := 0.45 * math.Abs(u-0.5) * 2.0
			dz := curlZ * curlFactor * (0.65 + edgeWave + cornerLift)
			pt := c.add(ux.mul(lx)).add(uy.mul(ly)).add(uz.mul(dz))
			front[j][i] = pt.add(uz.mul(thick * 0.5))
			back[j][i] = pt.sub(uz.mul(thick * 0.5))
		}
	}

	for j := 0; j < ny; j++ {
		v0 := float64(j) / float64(ny)
		v1 := float64(j+1) / float64(ny)
		for i := 0; i < nx; i++ {
			u0 := float64(i) / float64(nx)
			u1 := float64(i+1) / float64(nx)
			// Front face (+Z)
			s.addQuad(front[j][i], front[j][i+1], front[j+1][i+1], front[j+1][i], u0, v0, u1, v1)
			// Back face (-Z)
			s.addQuad(back[j][i], back[j][i+1], back[j+1][i+1], back[j+1][i], u1, v0, u0, v1)
		}
	}
}

type mbnbBuilder struct {
	woodPrimary   *mbnbSubmesh
	woodSecondary *mbnbSubmesh
	stoneBase     *mbnbSubmesh
	ironDark      *mbnbSubmesh
	steelBright   *mbnbSubmesh
	parchLight    *mbnbSubmesh
	parchAged     *mbnbSubmesh
	waxSeal       *mbnbSubmesh
	emissiveGlow  *mbnbSubmesh
	rng           *mbnbRNG
}

func mbnbNewBuilder(seed int64) *mbnbBuilder {
	return &mbnbBuilder{
		woodPrimary:   &mbnbSubmesh{},
		woodSecondary: &mbnbSubmesh{},
		stoneBase:     &mbnbSubmesh{},
		ironDark:      &mbnbSubmesh{},
		steelBright:   &mbnbSubmesh{},
		parchLight:    &mbnbSubmesh{},
		parchAged:     &mbnbSubmesh{},
		waxSeal:       &mbnbSubmesh{},
		emissiveGlow:  &mbnbSubmesh{},
		rng:           mbnbNewRNG(seed),
	}
}

type mbnbMaterialSpec struct {
	name      string
	color     [3]float32
	emissive  [3]float32
	roughness float32
	metallic  float32
}

type mbnbPalette struct {
	woodPrimary   mbnbMaterialSpec
	woodSecondary mbnbMaterialSpec
	stoneBase     mbnbMaterialSpec
	ironDark      mbnbMaterialSpec
	steelBright   mbnbMaterialSpec
	parchLight    mbnbMaterialSpec
	parchAged     mbnbMaterialSpec
	waxSeal       mbnbMaterialSpec
	emissiveGlow  mbnbMaterialSpec
}

func mbnbResolvePalette(style string, lit bool) mbnbPalette {
	switch style {
	case "western":
		lampEm := [3]float32{0, 0, 0}
		lampCol := [3]float32{0.62, 0.56, 0.44}
		if lit {
			lampCol = [3]float32{1.0, 0.84, 0.48}
			lampEm = [3]float32{2.2, 1.35, 0.42}
		}
		return mbnbPalette{
			woodPrimary: mbnbMaterialSpec{
				name: "bounty_sunbleached_pine", color: [3]float32{0.56, 0.44, 0.30}, roughness: 0.84, metallic: 0.02,
			},
			woodSecondary: mbnbMaterialSpec{
				name: "bounty_weathered_planks", color: [3]float32{0.44, 0.34, 0.23}, roughness: 0.88, metallic: 0.02,
			},
			stoneBase: mbnbMaterialSpec{
				name: "bounty_base_timber", color: [3]float32{0.34, 0.26, 0.18}, roughness: 0.90, metallic: 0.03,
			},
			ironDark: mbnbMaterialSpec{
				name: "bounty_rusted_iron", color: [3]float32{0.22, 0.18, 0.16}, roughness: 0.66, metallic: 0.78,
			},
			steelBright: mbnbMaterialSpec{
				name: "bounty_brass_star", color: [3]float32{0.82, 0.66, 0.28}, roughness: 0.32, metallic: 0.88,
			},
			parchLight: mbnbMaterialSpec{
				name: "bounty_wanted_poster", color: [3]float32{0.88, 0.80, 0.64}, roughness: 0.86, metallic: 0.0,
			},
			parchAged: mbnbMaterialSpec{
				name: "bounty_faded_poster", color: [3]float32{0.76, 0.65, 0.48}, roughness: 0.90, metallic: 0.0,
			},
			waxSeal: mbnbMaterialSpec{
				name: "bounty_crimson_stamp", color: [3]float32{0.64, 0.14, 0.12}, roughness: 0.56, metallic: 0.04,
			},
			emissiveGlow: mbnbMaterialSpec{
				name: "bounty_oil_lamp_glow", color: lampCol, emissive: lampEm, roughness: 0.22, metallic: 0.02,
			},
		}

	case "cyberpunk":
		neonEm := [3]float32{0, 0, 0}
		neonCol := [3]float32{0.18, 0.36, 0.42}
		alertEm := [3]float32{0, 0, 0}
		alertCol := [3]float32{0.52, 0.12, 0.22}
		if lit {
			neonCol = [3]float32{0.16, 0.92, 0.98}
			neonEm = [3]float32{0.30, 1.85, 2.20}
			alertCol = [3]float32{0.96, 0.18, 0.38}
			alertEm = [3]float32{1.90, 0.24, 0.52}
		}
		return mbnbPalette{
			woodPrimary: mbnbMaterialSpec{
				name: "bounty_dark_steel", color: [3]float32{0.14, 0.16, 0.20}, roughness: 0.38, metallic: 0.84,
			},
			woodSecondary: mbnbMaterialSpec{
				name: "bounty_carbon_armor", color: [3]float32{0.09, 0.10, 0.13}, roughness: 0.52, metallic: 0.48,
			},
			stoneBase: mbnbMaterialSpec{
				name: "bounty_polymer_plinth", color: [3]float32{0.07, 0.075, 0.085}, roughness: 0.72, metallic: 0.18,
			},
			ironDark: mbnbMaterialSpec{
				name: "bounty_gunmetal_frame", color: [3]float32{0.24, 0.27, 0.32}, roughness: 0.42, metallic: 0.86,
			},
			steelBright: mbnbMaterialSpec{
				name: "bounty_titanium_trim", color: [3]float32{0.68, 0.73, 0.79}, roughness: 0.24, metallic: 0.92,
			},
			parchLight: mbnbMaterialSpec{
				name: "bounty_holo_glass", color: [3]float32{0.06, 0.11, 0.16}, roughness: 0.16, metallic: 0.12,
			},
			parchAged: mbnbMaterialSpec{
				name: "bounty_contract_tile", color: [3]float32{0.10, 0.20, 0.28}, roughness: 0.24, metallic: 0.18,
			},
			waxSeal: mbnbMaterialSpec{
				name: "bounty_alert_magenta", color: alertCol, emissive: alertEm, roughness: 0.22, metallic: 0.08,
			},
			emissiveGlow: mbnbMaterialSpec{
				name: "bounty_neon_cyan", color: neonCol, emissive: neonEm, roughness: 0.18, metallic: 0.05,
			},
		}

	default: // medieval
		lanternEm := [3]float32{0, 0, 0}
		lanternCol := [3]float32{0.64, 0.58, 0.44}
		if lit {
			lanternCol = [3]float32{1.0, 0.82, 0.42}
			lanternEm = [3]float32{2.4, 1.45, 0.45}
		}
		return mbnbPalette{
			woodPrimary: mbnbMaterialSpec{
				name: "bounty_aged_oak", color: [3]float32{0.34, 0.23, 0.14}, roughness: 0.82, metallic: 0.02,
			},
			woodSecondary: mbnbMaterialSpec{
				name: "bounty_weathered_shingles", color: [3]float32{0.24, 0.18, 0.13}, roughness: 0.88, metallic: 0.02,
			},
			stoneBase: mbnbMaterialSpec{
				name: "bounty_plinth_stone", color: [3]float32{0.45, 0.43, 0.40}, roughness: 0.90, metallic: 0.02,
			},
			ironDark: mbnbMaterialSpec{
				name: "bounty_forged_iron", color: [3]float32{0.17, 0.175, 0.19}, roughness: 0.54, metallic: 0.86,
			},
			steelBright: mbnbMaterialSpec{
				name: "bounty_dagger_steel", color: [3]float32{0.72, 0.74, 0.78}, roughness: 0.26, metallic: 0.92,
			},
			parchLight: mbnbMaterialSpec{
				name: "bounty_parchment_cream", color: [3]float32{0.89, 0.82, 0.67}, roughness: 0.84, metallic: 0.0,
			},
			parchAged: mbnbMaterialSpec{
				name: "bounty_parchment_tan", color: [3]float32{0.74, 0.63, 0.46}, roughness: 0.88, metallic: 0.0,
			},
			waxSeal: mbnbMaterialSpec{
				name: "bounty_crimson_wax", color: [3]float32{0.62, 0.10, 0.10}, roughness: 0.36, metallic: 0.02,
			},
			emissiveGlow: mbnbMaterialSpec{
				name: "bounty_lantern_glow", color: lanternCol, emissive: lanternEm, roughness: 0.20, metallic: 0.02,
			},
		}
	}
}

// ---------------------------------------------------------------------------
// Style 1: Medieval RPG Village Quest Notice Board
// ---------------------------------------------------------------------------

func (b *mbnbBuilder) buildMedieval(opts mbnbOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	postW := math.Max(0.11, W*0.068)
	postSpanX := W*0.5 - postW*0.75
	plinthH := math.Min(0.22, H*0.095)
	eaveY := H * 0.80
	ridgeY := H
	boardBottomY := H * 0.31
	boardTopY := eaveY - postW*0.65
	boardH := boardTopY - boardBottomY
	boardW := postSpanX*2.0 - postW*0.90
	boardZ := 0.0
	boardThick := 0.055

	// 1. Stone foundation plinths + iron anchor straps at y=0
	for _, side := range []float64{-1, 1} {
		px := side * postSpanX
		b.stoneBase.addBox(mbnbVec3{px, plinthH * 0.42, 0}, postW*1.95, plinthH*0.84, D*0.56)
		b.stoneBase.addBox(mbnbVec3{px, plinthH * 0.92, 0}, postW*1.65, plinthH*0.16, D*0.46)
		// Base cross-foot timber skid
		b.woodPrimary.addBox(mbnbVec3{px, plinthH + postW*0.35, 0}, postW*1.35, postW*0.70, D*0.68)
		// Iron anchor straps clamping post to stone plinth
		for _, zSide := range []float64{-1, 1} {
			b.ironDark.addBox(mbnbVec3{px, plinthH + postW*0.75, zSide * (postW * 0.56)}, postW*0.35, postW*1.25, 0.016)
			b.ironDark.addBox(mbnbVec3{px, plinthH + postW*0.50, zSide * (postW * 0.60)}, 0.026, 0.026, 0.024)
			b.ironDark.addBox(mbnbVec3{px, plinthH + postW*1.05, zSide * (postW * 0.60)}, 0.026, 0.026, 0.024)
		}
		// Main vertical oak post
		postH := eaveY - plinthH + 0.04
		b.woodPrimary.addBox(mbnbVec3{px, plinthH + postH*0.5, 0}, postW, postH, postW)

		// Diagonal lower foot braces (front & back)
		for _, zSide := range []float64{-1, 1} {
			b.woodPrimary.addBeam(
				mbnbVec3{px, plinthH + postW*0.55, zSide * D * 0.28},
				mbnbVec3{px, plinthH + H*0.19, zSide * postW * 0.45},
				postW*0.55, postW*0.55,
			)
		}
		// Upper inward knee brace under top header beam
		b.woodPrimary.addBeam(
			mbnbVec3{px - side*postW*0.45, boardTopY - boardH*0.22, 0},
			mbnbVec3{px - side*(postW*0.45+boardW*0.16), eaveY - postW*0.45, 0},
			postW*0.52, postW*0.62,
		)
	}

	// Horizontal lower sill beam, shelf ledge, and top header lintel
	b.woodPrimary.addBox(mbnbVec3{0, boardBottomY - postW*0.42, 0}, postSpanX*2.0+postW*1.1, postW*0.82, postW*0.92)
	// Front utility ledge along bottom of board
	b.woodPrimary.addBox(mbnbVec3{0, boardBottomY - postW*0.20, boardThick*0.5 + 0.045}, boardW+0.08, 0.045, 0.095)
	// Top header beam
	b.woodPrimary.addBox(mbnbVec3{0, eaveY - postW*0.32, 0}, postSpanX*2.0+postW*1.8, postW*0.88, postW*1.05)

	// Forged iron corner straps on the main timber frame
	for _, sx := range []float64{-1, 1} {
		for _, yPos := range []float64{boardBottomY - postW*0.42, eaveY - postW*0.32} {
			b.ironDark.addBox(mbnbVec3{sx * postSpanX, yPos, postW*0.52 + 0.008}, postW*1.15, postW*0.42, 0.016)
			b.ironDark.addBox(mbnbVec3{sx * postSpanX, yPos, -(postW*0.52 + 0.008)}, postW*1.15, postW*0.42, 0.016)
		}
	}

	// 2. Slatted wooden backing board (horizontal planks with subtle variation)
	numPlanks := 7
	plankH := boardH / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		py := boardBottomY + (float64(i)+0.5)*plankH
		zJitter := b.rng.rangeFloat(-0.004, 0.004)
		target := b.woodPrimary
		if i%2 == 1 {
			target = b.woodSecondary
		}
		target.addBox(mbnbVec3{0, py, boardZ + zJitter}, boardW, plankH*0.94, boardThick)
	}

	// Molded front border trim around the notice area
	trimT := 0.042
	b.woodSecondary.addBox(mbnbVec3{0, boardTopY - trimT*0.4, boardZ + boardThick*0.5 + 0.014}, boardW+0.02, trimT, 0.032)
	b.woodSecondary.addBox(mbnbVec3{0, boardBottomY + trimT*0.4, boardZ + boardThick*0.5 + 0.014}, boardW+0.02, trimT, 0.032)
	b.woodSecondary.addBox(mbnbVec3{-boardW*0.5 + trimT*0.4, (boardTopY + boardBottomY) * 0.5, boardZ + boardThick*0.5 + 0.014}, trimT, boardH, 0.032)
	b.woodSecondary.addBox(mbnbVec3{boardW*0.5 - trimT*0.4, (boardTopY + boardBottomY) * 0.5, boardZ + boardThick*0.5 + 0.014}, trimT, boardH, 0.032)

	// Rear structural reinforcement battens and X-brace (complete 360-degree silhouette)
	rearZ := boardZ - boardThick*0.5 - 0.022
	b.woodPrimary.addBox(mbnbVec3{-boardW * 0.30, (boardTopY + boardBottomY) * 0.5, rearZ}, 0.065, boardH*0.96, 0.042)
	b.woodPrimary.addBox(mbnbVec3{boardW * 0.30, (boardTopY + boardBottomY) * 0.5, rearZ}, 0.065, boardH*0.96, 0.042)
	b.woodPrimary.addBeam(
		mbnbVec3{-boardW * 0.42, boardBottomY + 0.06, rearZ - 0.01},
		mbnbVec3{boardW * 0.42, boardTopY - 0.06, rearZ - 0.01},
		0.052, 0.032,
	)
	b.woodPrimary.addBeam(
		mbnbVec3{boardW * 0.42, boardBottomY + 0.06, rearZ - 0.01},
		mbnbVec3{-boardW * 0.42, boardTopY - 0.06, rearZ - 0.01},
		0.052, 0.032,
	)

	// 3. Pitched wooden shingle eaves (gabled roof canopy)
	roofW := W + 0.16
	roofHalfZ := D * 0.58
	roofRise := ridgeY - eaveY
	slopeLen := math.Hypot(roofHalfZ, roofRise)
	slopeAngle := math.Atan2(roofRise, roofHalfZ)

	// Ridge beam and gable end triangles
	b.woodPrimary.addBox(mbnbVec3{0, ridgeY - 0.045, 0}, roofW*0.98, 0.08, 0.08)
	for _, sx := range []float64{-1, 1} {
		gx := sx * (postSpanX)
		b.woodSecondary.addBeam(mbnbVec3{gx, eaveY, -roofHalfZ * 0.92}, mbnbVec3{gx, ridgeY - 0.03, 0}, 0.065, 0.065)
		b.woodSecondary.addBeam(mbnbVec3{gx, eaveY, roofHalfZ * 0.92}, mbnbVec3{gx, ridgeY - 0.03, 0}, 0.065, 0.065)
		// Gable end horizontal infill plank
		b.woodPrimary.addBox(mbnbVec3{gx, eaveY + roofRise*0.35, 0}, 0.045, roofRise*0.55, roofHalfZ*1.12)
	}
	// Center rafter pair
	b.woodPrimary.addBeam(mbnbVec3{0, eaveY, -roofHalfZ * 0.92}, mbnbVec3{0, ridgeY - 0.03, 0}, 0.06, 0.06)
	b.woodPrimary.addBeam(mbnbVec3{0, eaveY, roofHalfZ * 0.92}, mbnbVec3{0, ridgeY - 0.03, 0}, 0.06, 0.06)

	// Overlapping wooden shingle rows on both front (+Z) and rear (-Z) roof slopes
	shingleRows := 4
	shinglesPerRow := 9
	shingleW := roofW / float64(shinglesPerRow)
	for _, zSide := range []float64{-1, 1} {
		// Under-sheathing board
		midZ := zSide * roofHalfZ * 0.5
		midY := eaveY + roofRise*0.5
		// Local axes for the roof plane
		ux := mbnbVec3{1, 0, 0}
		// Along slope from eave toward ridge
		uz := mbnbVec3{0, math.Sin(slopeAngle), -zSide * math.Cos(slopeAngle)}.norm()
		uy := uz.cross(ux).norm()
		if uy.y < 0 {
			uy = uy.mul(-1)
		}
		b.woodPrimary.addOrientedBox(mbnbVec3{0, midY, midZ}, ux, uy, uz, roofW, 0.032, slopeLen+0.04)

		rowStep := slopeLen / float64(shingleRows)
		for row := 0; row < shingleRows; row++ {
			t := (float64(row) + 0.5) / float64(shingleRows)
			centerAlong := (t - 0.5) * slopeLen
			rowLift := 0.028 + float64(row)*0.004
			stagger := 0.0
			if row%2 == 1 {
				stagger = shingleW * 0.35
			}
			for col := 0; col < shinglesPerRow; col++ {
				cx := -roofW*0.5 + (float64(col)+0.5)*shingleW + stagger
				if cx > roofW*0.48 {
					cx -= roofW
				}
				jitter := b.rng.rangeFloat(-0.005, 0.005)
				shinglePos := mbnbVec3{cx, midY, midZ}.
					add(uz.mul(centerAlong)).
					add(uy.mul(rowLift + jitter))
				b.woodSecondary.addOrientedBox(shinglePos, ux, uy, uz, shingleW*0.92, 0.022, rowStep*1.18)
			}
		}
	}

	// Forged-iron ridge cap & gable peak finials
	b.ironDark.addBox(mbnbVec3{0, ridgeY + 0.015, 0}, roofW+0.04, 0.038, 0.075)
	for _, sx := range []float64{-1, 1} {
		fx := sx * (roofW * 0.48)
		b.ironDark.addCylinder(mbnbVec3{fx, ridgeY + 0.02, 0}, mbnbVec3{fx, ridgeY + 0.14, 0}, 0.018, 0.004, 6, true, true)
		b.ironDark.addBox(mbnbVec3{fx, ridgeY + 0.06, 0}, 0.045, 0.022, 0.045)
	}

	// 4. Layered curled parchment flyers, iron nails, crimson wax seals, and dagger-pinned contract
	frontZ := boardZ + boardThick*0.5 + 0.006
	innerW := boardW - 0.16
	innerH := boardH - 0.16
	b.populateNotices(opts.Notices, innerW, innerH, boardBottomY+0.08, frontZ, true, false)

	// Signature dagger pinning a featured red-sealed bounty contract
	if opts.Notices > 0 {
		dagX := innerW * 0.28
		dagY := boardBottomY + boardH*0.64
		b.addPinnedDagger(mbnbVec3{dagX, dagY, frontZ + 0.018})
	}

	// 5. Hanging wrought-iron lantern on the right post under the eaves
	lanternX := postSpanX + postW*0.5 + 0.24
	lanternAnchorY := eaveY - 0.10
	// S-scroll wrought-iron bracket arm
	b.ironDark.addBox(mbnbVec3{postSpanX + postW*0.5 + 0.13, lanternAnchorY, 0}, 0.28, 0.028, 0.028)
	b.ironDark.addBeam(
		mbnbVec3{postSpanX + postW*0.5, lanternAnchorY - 0.18, 0},
		mbnbVec3{postSpanX + postW*0.5 + 0.20, lanternAnchorY, 0},
		0.022, 0.022,
	)
	b.ironDark.addCylinder(mbnbVec3{lanternX, lanternAnchorY - 0.02, 0}, mbnbVec3{lanternX, lanternAnchorY + 0.03, 0}, 0.018, 0.018, 8, true, true)
	b.addMedievalLantern(mbnbVec3{lanternX, lanternAnchorY - 0.02, 0})
}

func (b *mbnbBuilder) addPinnedDagger(tip mbnbVec3) {
	// Dagger angled slightly upward-outward from the board (+Z, +Y, +X)
	dir := mbnbVec3{0.24, 0.34, 0.91}.norm()
	up := mbnbVec3{-0.22, 0.92, -0.31}.norm()
	side := up.cross(dir).norm()
	up = dir.cross(side).norm()

	// Blade embedded into board, extending outward
	bladeLen := 0.14
	bladeMid := tip.add(dir.mul(bladeLen * 0.5))
	b.steelBright.addOrientedBox(bladeMid, dir, up, side, bladeLen, 0.008, 0.026)
	// Fuller center ridge
	b.steelBright.addOrientedBox(bladeMid.add(dir.mul(0.01)), dir, up, side, bladeLen*0.75, 0.012, 0.008)

	// Crossguard
	guardPos := tip.add(dir.mul(bladeLen + 0.008))
	b.ironDark.addOrientedBox(guardPos, dir, up, side, 0.018, 0.016, 0.095)
	// Quillon tips
	b.ironDark.addOrientedBox(guardPos.add(side.mul(0.048)), dir, up, side, 0.022, 0.022, 0.016)
	b.ironDark.addOrientedBox(guardPos.sub(side.mul(0.048)), dir, up, side, 0.022, 0.022, 0.016)

	// Leather-wrapped grip
	gripStart := guardPos.add(dir.mul(0.012))
	gripEnd := gripStart.add(dir.mul(0.105))
	b.woodSecondary.addCylinder(gripStart, gripEnd, 0.013, 0.011, 8, true, true)

	// Iron pommel
	pommelEnd := gripEnd.add(dir.mul(0.028))
	b.ironDark.addCylinder(gripEnd, pommelEnd, 0.018, 0.012, 8, true, true)
}

func (b *mbnbBuilder) addMedievalLantern(hookTop mbnbVec3) {
	// Short iron suspension chain
	for i := 0; i < 3; i++ {
		ly := hookTop.y - 0.025 - float64(i)*0.036
		if i%2 == 0 {
			b.ironDark.addBox(mbnbVec3{hookTop.x, ly, hookTop.z}, 0.012, 0.040, 0.024)
		} else {
			b.ironDark.addBox(mbnbVec3{hookTop.x, ly, hookTop.z}, 0.024, 0.040, 0.012)
		}
	}
	capTopY := hookTop.y - 0.135
	capBaseY := capTopY - 0.075
	bodyH := 0.21
	bodyBotY := capBaseY - bodyH

	// Pitched lantern hood & finial
	b.ironDark.addCylinder(mbnbVec3{hookTop.x, capBaseY, hookTop.z}, mbnbVec3{hookTop.x, capTopY, hookTop.z}, 0.105, 0.028, 6, true, true)
	b.ironDark.addCylinder(mbnbVec3{hookTop.x, capTopY, hookTop.z}, mbnbVec3{hookTop.x, capTopY + 0.032, hookTop.z}, 0.016, 0.016, 6, true, true)

	// Glowing lantern core glass
	b.emissiveGlow.addCylinder(mbnbVec3{hookTop.x, bodyBotY + 0.015, hookTop.z}, mbnbVec3{hookTop.x, capBaseY - 0.01, hookTop.z}, 0.064, 0.074, 6, true, true)

	// Wrought-iron corner mullions & bottom pan
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		dx := math.Cos(ang) * 0.082
		dz := math.Sin(ang) * 0.082
		b.ironDark.addBeam(
			mbnbVec3{hookTop.x + dx*0.86, bodyBotY, hookTop.z + dz*0.86},
			mbnbVec3{hookTop.x + dx, capBaseY, hookTop.z + dz},
			0.012, 0.012,
		)
	}
	b.ironDark.addCylinder(mbnbVec3{hookTop.x, bodyBotY - 0.025, hookTop.z}, mbnbVec3{hookTop.x, bodyBotY + 0.015, hookTop.z}, 0.072, 0.086, 6, true, true)
	// Bottom finial drop
	b.ironDark.addCylinder(mbnbVec3{hookTop.x, bodyBotY - 0.055, hookTop.z}, mbnbVec3{hookTop.x, bodyBotY - 0.025, hookTop.z}, 0.006, 0.024, 6, true, true)
}

// ---------------------------------------------------------------------------
// Style 2: Western Sheriff's Wanted-Poster Board
// ---------------------------------------------------------------------------

func (b *mbnbBuilder) buildWestern(opts mbnbOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	postW := math.Max(0.10, W*0.062)
	postSpanX := W*0.5 - postW*0.85
	skidH := 0.09
	boardBottomY := H * 0.32
	boardTopY := H * 0.78
	headerTopY := H * 0.90
	boardH := boardTopY - boardBottomY
	boardW := postSpanX*2.0 - postW*0.85
	boardThick := 0.048

	// 1. Rustic timber skid feet & vertical sun-bleached pine posts
	for _, side := range []float64{-1, 1} {
		px := side * postSpanX
		// Grounded timber foot skid at y=0
		b.stoneBase.addBox(mbnbVec3{px, skidH * 0.5, 0}, postW*1.55, skidH, D*0.82)
		// Main vertical post
		postH := H - skidH - 0.06
		b.woodPrimary.addBox(mbnbVec3{px, skidH + postH*0.5, 0}, postW, postH, postW)
		// Front/back angled foot struts
		for _, zSide := range []float64{-1, 1} {
			b.woodPrimary.addBeam(
				mbnbVec3{px, skidH + 0.01, zSide * D * 0.34},
				mbnbVec3{px, skidH + H*0.20, zSide * postW * 0.40},
				postW*0.52, postW*0.52,
			)
		}
		// Iron tie-rings on side posts for hanging chain
		b.ironDark.addBox(mbnbVec3{px - side*postW*0.55, boardBottomY - 0.06, postW * 0.35}, 0.032, 0.032, 0.032)
	}

	// Horizontal rails & bottom sill
	b.woodPrimary.addBox(mbnbVec3{0, boardBottomY - 0.04, 0}, postSpanX*2.0+postW*1.2, 0.075, postW*0.90)
	b.woodPrimary.addBox(mbnbVec3{0, boardTopY + 0.035, 0}, postSpanX*2.0+postW*1.2, 0.070, postW*0.90)
	b.woodPrimary.addBox(mbnbVec3{0, headerTopY + 0.02, 0}, postSpanX*2.0+postW*1.4, 0.075, postW*0.95)

	// 2. Vertical sun-bleached pine backing planks
	numPlanks := 9
	plankW := boardW / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		px := -boardW*0.5 + (float64(i)+0.5)*plankW
		zOff := b.rng.rangeFloat(-0.005, 0.005)
		target := b.woodPrimary
		if i%2 == 1 {
			target = b.woodSecondary
		}
		target.addBox(mbnbVec3{px, (boardBottomY + boardTopY) * 0.5, zOff}, plankW*0.93, boardH, boardThick)
	}
	// Rear horizontal cleats
	b.woodSecondary.addBox(mbnbVec3{0, boardBottomY + boardH*0.25, -boardThick*0.5 - 0.02}, boardW*0.98, 0.075, 0.038)
	b.woodSecondary.addBox(mbnbVec3{0, boardBottomY + boardH*0.75, -boardThick*0.5 - 0.02}, boardW*0.98, 0.075, 0.038)

	// Header signboard panel ("WANTED" crest fascia)
	headerH := headerTopY - boardTopY - 0.04
	headerMidY := (boardTopY + headerTopY) * 0.5
	b.woodSecondary.addBox(mbnbVec3{0, headerMidY, 0.01}, boardW*0.96, headerH, boardThick*0.85)

	// 3. Slanted shed-style plank rain hood
	hoodW := W + 0.12
	hoodDepth := D * 0.92
	hoodFrontY := H - 0.03
	hoodBackY := headerTopY + 0.04
	hoodMidY := (hoodFrontY + hoodBackY) * 0.5
	hoodAngle := math.Atan2(hoodFrontY-hoodBackY, hoodDepth)
	hoodLen := math.Hypot(hoodDepth, hoodFrontY-hoodBackY)
	ux := mbnbVec3{1, 0, 0}
	uz := mbnbVec3{0, math.Sin(hoodAngle), math.Cos(hoodAngle)}.norm()
	uy := uz.cross(ux).norm()
	if uy.y < 0 {
		uy = uy.mul(-1)
	}
	// Individual weathered roof planks across the shed hood
	roofPlanks := 7
	rpW := hoodW / float64(roofPlanks)
	for i := 0; i < roofPlanks; i++ {
		rx := -hoodW*0.5 + (float64(i)+0.5)*rpW
		target := b.woodSecondary
		if i%2 == 0 {
			target = b.woodPrimary
		}
		target.addOrientedBox(mbnbVec3{rx, hoodMidY, 0.05}, ux, uy, uz, rpW*0.94, 0.035, hoodLen)
	}
	// Front rain-hood fascia lip
	b.woodPrimary.addBox(mbnbVec3{0, hoodFrontY - 0.03, 0.05 + hoodDepth*0.49}, hoodW, 0.065, 0.032)

	// 4. Horseshoe crest & 6-point brass sheriff's star on the header
	crestZ := boardThick*0.5 + 0.026
	b.addHorseshoe(mbnbVec3{0, headerMidY - 0.01, crestZ}, math.Min(headerH*0.44, 0.11))
	b.addSheriffStar(mbnbVec3{0, headerMidY - 0.01, crestZ + 0.012}, math.Min(headerH*0.24, 0.06))

	// 5. Layered weathered wanted posters with iron tacks & crimson bounty stamps
	frontZ := boardThick*0.5 + 0.008
	b.populateNotices(opts.Notices, boardW-0.14, boardH-0.14, boardBottomY+0.07, frontZ, true, false)

	// 6. Draped iron chain across the lower apron between posts
	chainY := boardBottomY - 0.07
	chainSpan := postSpanX*2.0 - postW*1.1
	chainLinks := 14
	for i := 0; i < chainLinks; i++ {
		t0 := float64(i) / float64(chainLinks)
		t1 := float64(i+1) / float64(chainLinks)
		x0 := -chainSpan*0.5 + t0*chainSpan
		x1 := -chainSpan*0.5 + t1*chainSpan
		sag0 := 0.16 * 4.0 * t0 * (1.0 - t0)
		sag1 := 0.16 * 4.0 * t1 * (1.0 - t1)
		p0 := mbnbVec3{x0, chainY - sag0, postW * 0.42}
		p1 := mbnbVec3{x1, chainY - sag1, postW * 0.42}
		thick := 0.018
		depth := 0.026
		if i%2 == 1 {
			thick, depth = depth, thick
		}
		b.ironDark.addBeam(p0, p1, thick, depth)
	}

	// 7. Hanging Old West oil lamp on the right post
	lampX := postSpanX + postW*0.5 + 0.22
	lampTopY := boardTopY + 0.05
	b.ironDark.addBox(mbnbVec3{postSpanX + postW*0.5 + 0.11, lampTopY, 0}, 0.24, 0.024, 0.024)
	b.ironDark.addBeam(
		mbnbVec3{postSpanX + postW*0.5, lampTopY - 0.16, 0},
		mbnbVec3{postSpanX + postW*0.5 + 0.18, lampTopY, 0},
		0.018, 0.018,
	)
	b.addOilLamp(mbnbVec3{lampX, lampTopY - 0.01, 0})
}

func (b *mbnbBuilder) addHorseshoe(center mbnbVec3, radius float64) {
	segs := 10
	// Open at the top (lucky upright U-shape): angles from -0.15*pi around bottom to 1.15*pi
	startAng := -0.15 * math.Pi
	endAng := 1.15 * math.Pi
	for i := 0; i < segs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		p0 := mbnbVec3{center.x + math.Cos(a0)*radius, center.y - math.Sin(a0)*radius, center.z}
		p1 := mbnbVec3{center.x + math.Cos(a1)*radius, center.y - math.Sin(a1)*radius, center.z}
		b.ironDark.addBeam(p0, p1, 0.020, 0.016)
	}
}

func (b *mbnbBuilder) addSheriffStar(center mbnbVec3, radius float64) {
	// 6-point star built from two opposing triangles + center medallion
	b.steelBright.addCylinder(
		mbnbVec3{center.x, center.y, center.z - 0.008},
		mbnbVec3{center.x, center.y, center.z + 0.008},
		radius*0.48, radius*0.48, 6, true, true,
	)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		tip := mbnbVec3{center.x + math.Cos(ang)*radius, center.y + math.Sin(ang)*radius, center.z}
		b.steelBright.addBeam(center, tip, 0.014, 0.012)
		b.steelBright.addCylinder(
			mbnbVec3{tip.x, tip.y, tip.z - 0.007},
			mbnbVec3{tip.x, tip.y, tip.z + 0.007},
			0.009, 0.009, 6, true, true,
		)
	}
}

func (b *mbnbBuilder) addOilLamp(hookTop mbnbVec3) {
	// Bail wire & top cap
	b.ironDark.addCylinder(mbnbVec3{hookTop.x, hookTop.y - 0.055, hookTop.z}, hookTop, 0.006, 0.006, 6, true, true)
	hoodTopY := hookTop.y - 0.055
	hoodBotY := hoodTopY - 0.055
	chimneyBotY := hoodBotY - 0.16
	fountBotY := chimneyBotY - 0.075

	// Vented metal hood
	b.ironDark.addCylinder(mbnbVec3{hookTop.x, hoodBotY, hookTop.z}, mbnbVec3{hookTop.x, hoodTopY, hookTop.z}, 0.068, 0.026, 10, true, true)
	// Bulbous glowing glass chimney (two stacked frustums)
	midY := (hoodBotY + chimneyBotY) * 0.5
	b.emissiveGlow.addCylinder(mbnbVec3{hookTop.x, midY, hookTop.z}, mbnbVec3{hookTop.x, hoodBotY, hookTop.z}, 0.064, 0.044, 10, false, true)
	b.emissiveGlow.addCylinder(mbnbVec3{hookTop.x, chimneyBotY, hookTop.z}, mbnbVec3{hookTop.x, midY, hookTop.z}, 0.046, 0.064, 10, true, false)

	// Side protective wire tubes
	for _, sx := range []float64{-1, 1} {
		b.ironDark.addBeam(
			mbnbVec3{hookTop.x + sx*0.078, fountBotY + 0.04, hookTop.z},
			mbnbVec3{hookTop.x + sx*0.078, hoodBotY + 0.01, hookTop.z},
			0.010, 0.010,
		)
		b.ironDark.addBeam(
			mbnbVec3{hookTop.x + sx*0.078, hoodBotY + 0.01, hookTop.z},
			mbnbVec3{hookTop.x + sx*0.036, hoodTopY - 0.01, hookTop.z},
			0.010, 0.010,
		)
	}
	// Brass fuel fount base
	b.steelBright.addCylinder(mbnbVec3{hookTop.x, fountBotY, hookTop.z}, mbnbVec3{hookTop.x, chimneyBotY, hookTop.z}, 0.082, 0.062, 10, true, true)
}

// ---------------------------------------------------------------------------
// Style 3: Cyberpunk Digital Bounty Contract Terminal
// ---------------------------------------------------------------------------

func (b *mbnbBuilder) buildCyberpunk(opts mbnbOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	plinthH := 0.14
	bodyW := W * 0.84
	bodyD := D * 0.54
	pylonW := math.Max(0.11, W*0.095)
	pylonX := bodyW*0.5 + pylonW*0.42
	visorY := H - 0.18
	screenBotY := H * 0.42
	screenTopY := visorY - 0.08
	screenH := screenTopY - screenBotY
	screenW := bodyW - 0.10

	// 1. Heavy beveled polymer & steel base plinth grounded at y=0
	b.stoneBase.addBox(mbnbVec3{0, plinthH * 0.35, 0.04}, W*0.96, plinthH*0.70, D*0.86)
	b.woodPrimary.addBox(mbnbVec3{0, plinthH * 0.85, 0.02}, W*0.88, plinthH*0.30, D*0.74)

	// 2. Main steel chassis & twin armored side pylons
	chassisH := visorY - plinthH
	b.woodPrimary.addBox(mbnbVec3{0, plinthH + chassisH*0.5, -0.04}, bodyW, chassisH, bodyD)

	for _, side := range []float64{-1, 1} {
		px := side * pylonX
		b.woodSecondary.addBox(mbnbVec3{px, plinthH + chassisH*0.52, -0.02}, pylonW, chassisH*1.04, bodyD*1.12)
		// Armored rib plates along pylon exterior
		for r := 0; r < 5; r++ {
			ry := plinthH + 0.25 + float64(r)*(chassisH-0.45)/4.0
			b.ironDark.addBox(mbnbVec3{px + side*(pylonW*0.48), ry, -0.02}, 0.024, 0.14, bodyD*0.82)
		}
		// Vertical neon accent light strip on front edge of each pylon
		b.emissiveGlow.addBox(mbnbVec3{px, (screenBotY + screenTopY) * 0.5, bodyD*0.56 + 0.008}, 0.020, screenH*0.92, 0.018)
	}

	// Rear cooling heat-sink fins & maintenance conduits
	rearZ := -0.04 - bodyD*0.5
	b.woodSecondary.addBox(mbnbVec3{0, plinthH + chassisH*0.46, rearZ - 0.025}, bodyW*0.76, chassisH*0.72, 0.048)
	for i := 0; i < 6; i++ {
		fy := plinthH + chassisH*0.24 + float64(i)*0.11
		b.ironDark.addBox(mbnbVec3{0, fy, rearZ - 0.058}, bodyW*0.64, 0.022, 0.032)
	}
	for _, sx := range []float64{-1, 1} {
		b.ironDark.addCylinder(
			mbnbVec3{sx * bodyW * 0.34, plinthH, rearZ - 0.04},
			mbnbVec3{sx * bodyW * 0.34, visorY - 0.12, rearZ - 0.04},
			0.024, 0.024, 8, true, true,
		)
	}

	// 3. Cantilevered overhead neon header canopy & security camera pod
	canopyD := D * 0.88
	b.woodPrimary.addBox(mbnbVec3{0, visorY + 0.07, 0.08}, W*1.02, 0.16, canopyD)
	b.woodSecondary.addBox(mbnbVec3{0, visorY + 0.16, 0.04}, W*0.86, 0.045, canopyD*0.78)
	// Overhead neon header marquee bar
	b.emissiveGlow.addBox(mbnbVec3{0, visorY + 0.06, 0.08 + canopyD*0.5 + 0.01}, W*0.86, 0.068, 0.024)
	b.steelBright.addBox(mbnbVec3{0, visorY + 0.11, 0.08 + canopyD*0.5 + 0.005}, W*0.92, 0.018, 0.026)
	b.steelBright.addBox(mbnbVec3{0, visorY + 0.01, 0.08 + canopyD*0.5 + 0.005}, W*0.92, 0.018, 0.026)

	// Top security sensor camera & twin stub antennas
	b.ironDark.addBox(mbnbVec3{0, visorY - 0.02, 0.08 + canopyD*0.42}, 0.14, 0.055, 0.08)
	b.waxSeal.addCylinder(
		mbnbVec3{0, visorY - 0.02, 0.08 + canopyD*0.46},
		mbnbVec3{0, visorY - 0.02, 0.08 + canopyD*0.48},
		0.018, 0.018, 8, true, true,
	)
	for _, sx := range []float64{-1, 1} {
		ax := sx * (W * 0.36)
		b.steelBright.addCylinder(
			mbnbVec3{ax, visorY + 0.17, -0.06},
			mbnbVec3{ax, H + 0.02, -0.06},
			0.012, 0.005, 6, true, true,
		)
	}

	// 4. Recessed main holographic screen & active digital bounty contract tiles
	screenZ := -0.04 + bodyD*0.5
	// Titanium outer bezel
	b.steelBright.addBox(mbnbVec3{0, (screenBotY + screenTopY) * 0.5, screenZ + 0.008}, screenW+0.05, screenH+0.05, 0.022)
	// Dark glass screen backing
	b.parchLight.addBox(mbnbVec3{0, (screenBotY + screenTopY) * 0.5, screenZ + 0.016}, screenW, screenH, 0.018)

	// Populate holographic contract cards on and slightly in front of the screen
	b.populateNotices(opts.Notices, screenW-0.08, screenH-0.08, screenBotY+0.04, screenZ+0.028, false, true)

	// 5. Waist-high cantilevered console deck & biometric scanner pad
	deckY := screenBotY - 0.09
	deckD := D * 0.44
	deckZ := screenZ + deckD*0.5
	b.woodSecondary.addBox(mbnbVec3{0, deckY, deckZ}, bodyW*0.96, 0.095, deckD)
	// Angled support brackets under console deck
	for _, sx := range []float64{-1, 1} {
		b.ironDark.addBeam(
			mbnbVec3{sx * bodyW * 0.36, deckY - 0.24, screenZ + 0.01},
			mbnbVec3{sx * bodyW * 0.36, deckY - 0.03, deckZ + deckD*0.32},
			0.042, 0.048,
		)
	}
	// Recessed glowing biometric palm scanner pad (left-center)
	padX := -bodyW * 0.22
	b.steelBright.addBox(mbnbVec3{padX, deckY + 0.052, deckZ + 0.01}, 0.24, 0.016, deckD*0.62)
	b.emissiveGlow.addBox(mbnbVec3{padX, deckY + 0.062, deckZ + 0.01}, 0.19, 0.008, deckD*0.48)
	// Scanline bar across biometric pad
	b.waxSeal.addBox(mbnbVec3{padX, deckY + 0.068, deckZ + 0.01}, 0.17, 0.006, 0.014)

	// Armored keypad cluster (right-center)
	keyBaseX := bodyW * 0.14
	b.ironDark.addBox(mbnbVec3{keyBaseX, deckY + 0.052, deckZ + 0.01}, 0.26, 0.016, deckD*0.56)
	for r := 0; r < 3; r++ {
		for c := 0; c < 4; c++ {
			kx := keyBaseX - 0.085 + float64(c)*0.056
			kz := deckZ - 0.045 + float64(r)*0.048
			b.steelBright.addBox(mbnbVec3{kx, deckY + 0.064, kz}, 0.038, 0.012, 0.032)
		}
	}
	// Credit/data-chip reader slot on far right of deck
	slotX := bodyW * 0.36
	b.ironDark.addBox(mbnbVec3{slotX, deckY + 0.058, deckZ + 0.02}, 0.075, 0.024, 0.11)
	b.emissiveGlow.addBox(mbnbVec3{slotX, deckY + 0.071, deckZ + 0.02}, 0.052, 0.006, 0.012)
}

// ---------------------------------------------------------------------------
// Shared Notice / Poster / Holo Contract Population
// ---------------------------------------------------------------------------

func (b *mbnbBuilder) populateNotices(count int, areaW, areaH, bottomY, frontZ float64, physical, holo bool) {
	if count <= 0 || areaW <= 0.1 || areaH <= 0.1 {
		return
	}

	cols := int(math.Ceil(math.Sqrt(float64(count) * areaW / areaH)))
	if cols < 1 {
		cols = 1
	}
	if cols > 5 {
		cols = 5
	}
	rows := (count + cols - 1) / cols
	cellW := areaW / float64(cols)
	cellH := areaH / float64(rows)

	for i := 0; i < count; i++ {
		row := i / cols
		col := i % cols
		cx := -areaW*0.5 + (float64(col)+0.5)*cellW
		cy := bottomY + areaH - (float64(row)+0.5)*cellH

		if physical {
			// Subtle organic scatter & overlap for parchment flyers / wanted posters
			jx := b.rng.rangeFloat(-cellW*0.14, cellW*0.14)
			jy := b.rng.rangeFloat(-cellH*0.12, cellH*0.12)
			pw := math.Min(cellW*b.rng.rangeFloat(0.76, 0.96), 0.36)
			ph := math.Min(cellH*b.rng.rangeFloat(0.76, 0.96), 0.44)
			ang := b.rng.rangeFloat(-0.14, 0.14)
			curl := b.rng.rangeFloat(0.012, 0.030)
			// Deterministic Z layering prevents Z-fighting between overlapping sheets
			zLayer := frontZ + float64(i)*0.0032

			sheet := b.parchLight
			if (i+int(b.rng.nextUint64()%3))%2 == 1 {
				sheet = b.parchAged
			}
			center := mbnbVec3{cx + jx, cy + jy, zLayer}
			sheet.addCurledNotice(center, pw, ph, ang, curl, 0.0028)

			// Iron nail/tack head pinning top center (or top corners for wide notices)
			cosA, sinA := math.Cos(ang), math.Sin(ang)
			uy := mbnbVec3{-sinA, cosA, 0}
			nailPos := center.add(uy.mul(ph * 0.42))
			b.ironDark.addCylinder(
				mbnbVec3{nailPos.x, nailPos.y, zLayer - 0.004},
				mbnbVec3{nailPos.x, nailPos.y, zLayer + 0.011},
				0.0085, 0.0085, 6, true, true,
			)

			// Crimson wax seal on roughly half of the notices
			if i%2 == 0 || i == 0 {
				ux := mbnbVec3{cosA, sinA, 0}
				sealPos := center.add(ux.mul(pw * 0.22)).sub(uy.mul(ph * 0.24))
				sealZ := zLayer + curl*0.32 + 0.003
				b.waxSeal.addCylinder(
					mbnbVec3{sealPos.x, sealPos.y, sealZ - 0.003},
					mbnbVec3{sealPos.x, sealPos.y, sealZ + 0.006},
					0.019, 0.016, 8, true, true,
				)
				// Ribbon tail below wax seal
				b.waxSeal.addBox(mbnbVec3{sealPos.x, sealPos.y - 0.022, sealZ}, 0.012, 0.024, 0.003)
			}
		} else if holo {
			// Crisp glowing cyberpunk contract tile with slight holographic Z pop
			tw := cellW * 0.86
			th := cellH * 0.84
			zPop := frontZ + 0.006 + b.rng.rangeFloat(0.0, 0.018)
			// Dark translucent contract card slate
			b.parchAged.addBox(mbnbVec3{cx, cy, zPop}, tw, th, 0.008)
			// Top cyan glowing header bar
			b.emissiveGlow.addBox(mbnbVec3{cx, cy + th*0.42, zPop + 0.006}, tw*0.94, th*0.10, 0.006)
			// Left portrait frame highlight
			b.emissiveGlow.addBox(mbnbVec3{cx - tw*0.24, cy - th*0.02, zPop + 0.006}, tw*0.34, th*0.52, 0.005)
			// Right data text lines
			for line := 0; line < 3; line++ {
				ly := cy + th*0.14 - float64(line)*th*0.16
				b.steelBright.addBox(mbnbVec3{cx + tw*0.20, ly, zPop + 0.006}, tw*0.38, th*0.055, 0.005)
			}
			// Crimson/magenta priority bounty alert badge on high-value contracts
			if i%2 == 0 {
				b.waxSeal.addBox(mbnbVec3{cx + tw*0.20, cy - th*0.32, zPop + 0.007}, tw*0.36, th*0.11, 0.006)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Scene Assembly, Grounding, and GLB Export
// ---------------------------------------------------------------------------

func mbnbBuild(opts mbnbOptions) (*scenemodel.Built, mbnbReport, error) {
	opts = mbnbResolveOptions(opts)
	b := mbnbNewBuilder(opts.Seed)

	switch opts.Style {
	case "western":
		b.buildWestern(opts)
	case "cyberpunk":
		b.buildCyberpunk(opts)
	default:
		b.buildMedieval(opts)
	}

	pal := mbnbResolvePalette(opts.Style, opts.Lit)
	slots := []struct {
		sub  *mbnbSubmesh
		spec mbnbMaterialSpec
	}{
		{b.woodPrimary, pal.woodPrimary},
		{b.woodSecondary, pal.woodSecondary},
		{b.stoneBase, pal.stoneBase},
		{b.ironDark, pal.ironDark},
		{b.steelBright, pal.steelBright},
		{b.parchLight, pal.parchLight},
		{b.parchAged, pal.parchAged},
		{b.waxSeal, pal.waxSeal},
		{b.emissiveGlow, pal.emissiveGlow},
	}

	// Ground geometry cleanly at y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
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
			Material: scenemodel.Material{
				Name:      sl.spec.name,
				BaseColor: math3d.Vec4{X: sl.spec.color[0], Y: sl.spec.color[1], Z: sl.spec.color[2], W: 1},
				Emissive:  math3d.Vec3{X: sl.spec.emissive[0], Y: sl.spec.emissive[1], Z: sl.spec.emissive[2]},
				Roughness: sl.spec.roughness,
				Metallic:  sl.spec.metallic,
			},
		})
		matNames = append(matNames, sl.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bountyboard")
	if err := root.AddChild(node); err != nil {
		return nil, mbnbReport{}, fmt.Errorf("gen mesh noticeboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bountyboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bountyboard",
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

	rep := mbnbReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Notices:   opts.Notices,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbnbCleanVec3(bMin),
		BoundsMax: mbnbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbnbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbnbWriteGLB(outPath string, opts mbnbOptions) (mbnbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbnbReport{}, errors.New("gen mesh noticeboard: output path is required")
	}

	built, rep, err := mbnbBuild(opts)
	if err != nil {
		return mbnbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbnbReport{}, fmt.Errorf("gen mesh noticeboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbnbReport{}, fmt.Errorf("gen mesh noticeboard: mkdir: %w", err)
	}
	if err := mbnbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbnbReport{}, fmt.Errorf("gen mesh noticeboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbnbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshnoticeboard-*.tmp")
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
