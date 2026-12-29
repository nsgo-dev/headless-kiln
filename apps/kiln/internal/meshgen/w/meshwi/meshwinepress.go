package meshwi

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
	mwnpDefaultStyle = "basket"
	mwnpDefaultPress = 0.45
	mwnpDefaultProps = true
	mwnpDefaultSeed  = int64(1)
	mwnpMinDim       = 0.4
	mwnpMaxDim       = 8.0
)

var MeshwinepressCommand = &clikit.Command{
	Name:    "meshwinepress",
	Summary: "Generate procedural medieval vineyard wine press, lever-beam press, and Roman olive-oil press GLBs (basket, beam, olive)",
	Define:  mwnpDefine,
}

type mwnpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Press  float64
	Props  bool
	Seed   int64
}

type mwnpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Press     float64    `json:"press"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mwnpResult struct {
	clikit.Result
	mwnpReport
}

func mwnpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		press   float64
		props   bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwnpDefaultStyle, "press `style`: basket (vineyard stave basket), beam (monastery lever-beam), or olive (Roman stone basin); kiln gen mesh olivepress is the full version of olive")
	fs.Float64Var(&width, "width", 0, "target overall `width` along X in meters (0 = style default; 0.4..8.0)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` along Z in meters (0 = style default; 0.4..8.0)")
	fs.Float64Var(&height, "height", 0, "target overall `height` along Y in meters (0 = style default; 0.4..8.0)")
	fs.Float64Var(&press, "press", mwnpDefaultPress, "screw/beam compression `ratio` (0.0 = raised, 1.0 = fully pressed)")
	fs.BoolVar(&props, "props", mwnpDefaultProps, "include catch bucket, wicker grape basket, or terracotta amphora props")
	fs.Int64Var(&seed, "seed", mwnpDefaultSeed, "deterministic PRNG `seed` for grape, stave, and prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh winepress takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh winepress needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mwnpValidStyle(styleNorm) {
			return clikit.Usagef("-style must be basket, beam, or olive, got %q", style)
		}

		if err := mwnpValidateDim("width", width); err != nil {
			return err
		}
		if err := mwnpValidateDim("depth", depth); err != nil {
			return err
		}
		if err := mwnpValidateDim("height", height); err != nil {
			return err
		}
		if math.IsNaN(press) || math.IsInf(press, 0) || press < 0 || press > 1 {
			return clikit.Usagef("-press must be in [0, 1], got %v", press)
		}

		opts := mwnpOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Press:  press,
			Props:  props,
			Seed:   seed,
		}

		rep, err := mwnpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwnpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwinepress"},
			mwnpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, press=%.2f, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Press, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwnpValidStyle(style string) bool {
	switch style {
	case "basket", "beam", "olive":
		return true
	default:
		return false
	}
}

func mwnpValidateDim(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || (v != 0 && (v < mwnpMinDim || v > mwnpMaxDim)) {
		return clikit.Usagef("-%s must be 0 or in [%v, %v], got %v", name, mwnpMinDim, mwnpMaxDim, v)
	}
	return nil
}

// -----------------------------------------------------------------------------
// Math & Deterministic PRNG
// -----------------------------------------------------------------------------

type mwnpVec3 struct {
	x, y, z float64
}

func mwnpAdd(a, b mwnpVec3) mwnpVec3 { return mwnpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mwnpSub(a, b mwnpVec3) mwnpVec3 { return mwnpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mwnpScale(a mwnpVec3, s float64) mwnpVec3 {
	return mwnpVec3{a.x * s, a.y * s, a.z * s}
}
func mwnpDot(a, b mwnpVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func mwnpCross(a, b mwnpVec3) mwnpVec3 {
	return mwnpVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mwnpLen(a mwnpVec3) float64 { return math.Sqrt(mwnpDot(a, a)) }
func mwnpNorm(a mwnpVec3) mwnpVec3 {
	l := mwnpLen(a)
	if l <= 1e-12 {
		return mwnpVec3{0, 1, 0}
	}
	return mwnpScale(a, 1.0/l)
}
func mwnpLerp(a, b mwnpVec3, t float64) mwnpVec3 {
	return mwnpVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mwnpRotX(v mwnpVec3, a float64) mwnpVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mwnpVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func mwnpRotY(v mwnpVec3, a float64) mwnpVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mwnpVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func mwnpRotZ(v mwnpVec3, a float64) mwnpVec3 {
	if a == 0 {
		return v
	}
	c, s := math.Cos(a), math.Sin(a)
	return mwnpVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

func mwnpBasisFromAxis(axis mwnpVec3) (u, v, w mwnpVec3) {
	w = mwnpNorm(axis)
	ref := mwnpVec3{0, 1, 0}
	if math.Abs(mwnpDot(w, ref)) > 0.95 {
		ref = mwnpVec3{1, 0, 0}
	}
	u = mwnpNorm(mwnpCross(ref, w))
	v = mwnpCross(w, u)
	return u, v, w
}

type mwnpRNG struct {
	state uint64
}

func mwnpNewRNG(seed int64) *mwnpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwnpRNG{state: s}
}

func (r *mwnpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwnpRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mwnpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Submesh & Material Buckets
// -----------------------------------------------------------------------------

type mwnpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mwnpSubmesh) addVertex(p, n mwnpVec3, u, v float64) uint32 {
	nn := mwnpNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mwnpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mwnpSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mwnpSubmesh) empty() bool {
	return len(s.positions) == 0 || len(s.indices) == 0
}

func (s *mwnpSubmesh) transform(offset, scale mwnpVec3) {
	invSx, invSy, invSz := 1.0/scale.x, 1.0/scale.y, 1.0/scale.z
	for i := range s.positions {
		p := s.positions[i]
		s.positions[i] = math3d.Vec3{
			X: float32((float64(p.X) + offset.x) * scale.x),
			Y: float32((float64(p.Y) + offset.y) * scale.y),
			Z: float32((float64(p.Z) + offset.z) * scale.z),
		}
		n := s.normals[i]
		nn := mwnpNorm(mwnpVec3{
			x: float64(n.X) * invSx,
			y: float64(n.Y) * invSy,
			z: float64(n.Z) * invSz,
		})
		s.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
	}
}

type mwnpMatSpec struct {
	name      string
	color     [3]float32
	roughness float32
	metallic  float32
}

type mwnpMaterials struct {
	oak        *mwnpSubmesh
	stained    *mwnpSubmesh
	iron       *mwnpSubmesh
	stone      *mwnpSubmesh
	grapes     *mwnpSubmesh
	fiber      *mwnpSubmesh
	terracotta *mwnpSubmesh
	liquid     *mwnpSubmesh
}

func mwnpNewMaterials() *mwnpMaterials {
	return &mwnpMaterials{
		oak:        &mwnpSubmesh{},
		stained:    &mwnpSubmesh{},
		iron:       &mwnpSubmesh{},
		stone:      &mwnpSubmesh{},
		grapes:     &mwnpSubmesh{},
		fiber:      &mwnpSubmesh{},
		terracotta: &mwnpSubmesh{},
		liquid:     &mwnpSubmesh{},
	}
}

func (m *mwnpMaterials) entries(style string) []struct {
	spec mwnpMatSpec
	sub  *mwnpSubmesh
} {
	liquidSpec := mwnpMatSpec{
		name:      "winepress_red_wine",
		color:     [3]float32{0.26, 0.04, 0.09},
		roughness: 0.14,
		metallic:  0.02,
	}
	if style == "olive" {
		liquidSpec = mwnpMatSpec{
			name:      "winepress_olive_oil",
			color:     [3]float32{0.48, 0.42, 0.11},
			roughness: 0.12,
			metallic:  0.02,
		}
	}
	return []struct {
		spec mwnpMatSpec
		sub  *mwnpSubmesh
	}{
		{mwnpMatSpec{name: "winepress_aged_oak", color: [3]float32{0.36, 0.23, 0.13}, roughness: 0.72, metallic: 0.0}, m.oak},
		{mwnpMatSpec{name: "winepress_stained_wood", color: [3]float32{0.29, 0.12, 0.14}, roughness: 0.62, metallic: 0.0}, m.stained},
		{mwnpMatSpec{name: "winepress_forged_iron", color: [3]float32{0.15, 0.16, 0.18}, roughness: 0.42, metallic: 0.88}, m.iron},
		{mwnpMatSpec{name: "winepress_carved_limestone", color: [3]float32{0.72, 0.68, 0.60}, roughness: 0.86, metallic: 0.0}, m.stone},
		{mwnpMatSpec{name: "winepress_purple_grapes", color: [3]float32{0.25, 0.09, 0.29}, roughness: 0.34, metallic: 0.0}, m.grapes},
		{mwnpMatSpec{name: "winepress_woven_fiber", color: [3]float32{0.62, 0.50, 0.30}, roughness: 0.88, metallic: 0.0}, m.fiber},
		{mwnpMatSpec{name: "winepress_terracotta", color: [3]float32{0.70, 0.35, 0.22}, roughness: 0.74, metallic: 0.0}, m.terracotta},
		{liquidSpec, m.liquid},
	}
}

// -----------------------------------------------------------------------------
// Geometry Primitives
// -----------------------------------------------------------------------------

func mwnpAddBox(sub *mwnpSubmesh, center, size mwnpVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	rot := func(v mwnpVec3) mwnpVec3 {
		v = mwnpRotX(v, rx)
		v = mwnpRotY(v, ry)
		v = mwnpRotZ(v, rz)
		return v
	}
	faces := []struct {
		n mwnpVec3
		v [4]mwnpVec3
	}{
		{mwnpVec3{0, 0, 1}, [4]mwnpVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{mwnpVec3{0, 0, -1}, [4]mwnpVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{mwnpVec3{1, 0, 0}, [4]mwnpVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{mwnpVec3{-1, 0, 0}, [4]mwnpVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{mwnpVec3{0, 1, 0}, [4]mwnpVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{mwnpVec3{0, -1, 0}, [4]mwnpVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mwnpNorm(rot(f.n))
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			p := mwnpAdd(center, rot(f.v[i]))
			idx[i] = sub.addVertex(p, rn, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mwnpAddBeam(sub *mwnpSubmesh, p0, p1 mwnpVec3, w, d float64) {
	axis := mwnpSub(p1, p0)
	if mwnpLen(axis) <= 1e-9 {
		return
	}
	u, v, ax := mwnpBasisFromAxis(axis)
	hw, hd := w*0.5, d*0.5
	b0 := [4]mwnpVec3{
		mwnpAdd(p0, mwnpAdd(mwnpScale(u, -hw), mwnpScale(v, -hd))),
		mwnpAdd(p0, mwnpAdd(mwnpScale(u, hw), mwnpScale(v, -hd))),
		mwnpAdd(p0, mwnpAdd(mwnpScale(u, hw), mwnpScale(v, hd))),
		mwnpAdd(p0, mwnpAdd(mwnpScale(u, -hw), mwnpScale(v, hd))),
	}
	b1 := [4]mwnpVec3{
		mwnpAdd(p1, mwnpAdd(mwnpScale(u, -hw), mwnpScale(v, -hd))),
		mwnpAdd(p1, mwnpAdd(mwnpScale(u, hw), mwnpScale(v, -hd))),
		mwnpAdd(p1, mwnpAdd(mwnpScale(u, hw), mwnpScale(v, hd))),
		mwnpAdd(p1, mwnpAdd(mwnpScale(u, -hw), mwnpScale(v, hd))),
	}
	center := mwnpLerp(p0, p1, 0.5)
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		n := mwnpNorm(mwnpCross(mwnpSub(b0[j], b0[i]), mwnpSub(b1[i], b0[i])))
		mid := mwnpScale(mwnpAdd(mwnpAdd(b0[i], b0[j]), mwnpAdd(b1[i], b1[j])), 0.25)
		if mwnpDot(n, mwnpSub(mid, center)) < 0 {
			n = mwnpScale(n, -1)
		}
		i0 := sub.addVertex(b0[i], n, 0, 0)
		i1 := sub.addVertex(b0[j], n, 1, 0)
		i2 := sub.addVertex(b1[j], n, 1, 1)
		i3 := sub.addVertex(b1[i], n, 0, 1)
		triN := mwnpCross(mwnpSub(b0[j], b0[i]), mwnpSub(b1[j], b0[i]))
		if mwnpDot(triN, n) >= 0 {
			sub.addQuad(i0, i1, i2, i3)
		} else {
			sub.addQuad(i0, i3, i2, i1)
		}
	}
	nBot := mwnpScale(ax, -1)
	cb := [4]uint32{
		sub.addVertex(b0[0], nBot, 0, 0),
		sub.addVertex(b0[3], nBot, 0, 1),
		sub.addVertex(b0[2], nBot, 1, 1),
		sub.addVertex(b0[1], nBot, 1, 0),
	}
	sub.addQuad(cb[0], cb[1], cb[2], cb[3])

	ct := [4]uint32{
		sub.addVertex(b1[0], ax, 0, 0),
		sub.addVertex(b1[1], ax, 1, 0),
		sub.addVertex(b1[2], ax, 1, 1),
		sub.addVertex(b1[3], ax, 0, 1),
	}
	sub.addQuad(ct[0], ct[1], ct[2], ct[3])
}

func mwnpAddCylinder(sub *mwnpSubmesh, p0, p1 mwnpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mwnpSub(p1, p0)
	length := mwnpLen(axis)
	if length <= 1e-9 || segs < 3 {
		return
	}
	u, v, w := mwnpBasisFromAxis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mwnpAdd(mwnpScale(u, ca), mwnpScale(v, sa))
		n := mwnpNorm(mwnpAdd(radial, mwnpScale(w, slope)))
		ring0[i] = sub.addVertex(mwnpAdd(p0, mwnpScale(radial, r0)), n, t, 0)
		ring1[i] = sub.addVertex(mwnpAdd(p1, mwnpScale(radial, r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}
	if cap0 && r0 > 1e-6 {
		nBot := mwnpScale(w, -1)
		cIdx := sub.addVertex(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwnpAdd(mwnpScale(u, ca), mwnpScale(v, sa))
			capRing[i] = sub.addVertex(mwnpAdd(p0, mwnpScale(radial, r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := sub.addVertex(p1, w, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mwnpAdd(mwnpScale(u, ca), mwnpScale(v, sa))
			capRing[i] = sub.addVertex(mwnpAdd(p1, mwnpScale(radial, r1)), w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mwnpAddHollowCylinder appends a cylindrical ring wall with inner and outer radii.
func mwnpAddHollowCylinder(sub *mwnpSubmesh, center mwnpVec3, y0, y1, rIn, rOut float64, segs int) {
	if segs < 3 || y1 <= y0 || rOut <= rIn {
		return
	}
	outBot := make([]uint32, segs+1)
	outTop := make([]uint32, segs+1)
	inBot := make([]uint32, segs+1)
	inTop := make([]uint32, segs+1)
	topIn := make([]uint32, segs+1)
	topOut := make([]uint32, segs+1)
	botIn := make([]uint32, segs+1)
	botOut := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mwnpVec3{ca, 0, sa}
		pOut0 := mwnpVec3{center.x + ca*rOut, y0, center.z + sa*rOut}
		pOut1 := mwnpVec3{center.x + ca*rOut, y1, center.z + sa*rOut}
		pIn0 := mwnpVec3{center.x + ca*rIn, y0, center.z + sa*rIn}
		pIn1 := mwnpVec3{center.x + ca*rIn, y1, center.z + sa*rIn}

		outBot[i] = sub.addVertex(pOut0, rad, t, 0)
		outTop[i] = sub.addVertex(pOut1, rad, t, 1)
		inBot[i] = sub.addVertex(pIn0, mwnpScale(rad, -1), t, 0)
		inTop[i] = sub.addVertex(pIn1, mwnpScale(rad, -1), t, 1)

		topIn[i] = sub.addVertex(pIn1, mwnpVec3{0, 1, 0}, t, 0)
		topOut[i] = sub.addVertex(pOut1, mwnpVec3{0, 1, 0}, t, 1)
		botIn[i] = sub.addVertex(pIn0, mwnpVec3{0, -1, 0}, t, 0)
		botOut[i] = sub.addVertex(pOut0, mwnpVec3{0, -1, 0}, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addQuad(outBot[i], outTop[i], outTop[i+1], outBot[i+1])
		sub.addQuad(inBot[i], inBot[i+1], inTop[i+1], inTop[i])
		sub.addQuad(topIn[i], topIn[i+1], topOut[i+1], topOut[i])
		sub.addQuad(botIn[i], botIn[i+1], botOut[i+1], botOut[i])
	}
}

func mwnpAddTorus(sub *mwnpSubmesh, center, axis mwnpVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 {
		return
	}
	u, v, w := mwnpBasisFromAxis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		tu := float64(i) / float64(majSegs)
		phi := 2.0 * math.Pi * tu
		cphi, sphi := math.Cos(phi), math.Sin(phi)
		rad := mwnpAdd(mwnpScale(u, cphi), mwnpScale(v, sphi))
		ringCenter := mwnpAdd(center, mwnpScale(rad, majorR))
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			theta := 2.0 * math.Pi * tv
			cth, sth := math.Cos(theta), math.Sin(theta)
			n := mwnpNorm(mwnpAdd(mwnpScale(rad, cth), mwnpScale(w, sth)))
			p := mwnpAdd(ringCenter, mwnpScale(n, minorR))
			grid[i][j] = sub.addVertex(p, n, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			sub.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func mwnpAddSphere(sub *mwnpSubmesh, center mwnpVec3, r float64, segs, rings int) {
	if segs < 6 || rings < 4 || r <= 1e-6 {
		return
	}
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		tv := float64(j) / float64(rings)
		phi := math.Pi * tv
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			theta := 2.0 * math.Pi * tu
			n := mwnpVec3{sinP * math.Cos(theta), cosP, sinP * math.Sin(theta)}
			p := mwnpAdd(center, mwnpScale(n, r))
			grid[j][i] = sub.addVertex(p, n, tu, tv)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			sub.addQuad(grid[j][i], grid[j][i+1], grid[j+1][i+1], grid[j+1][i])
		}
	}
}

// mwnpAddLathe revolves a (radius, y) profile around Y centered at (cx, cz).
func mwnpAddLathe(sub *mwnpSubmesh, cx, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	nP := len(profile)
	grid := make([][]uint32, nP)
	for j := 0; j < nP; j++ {
		r, y := profile[j][0], profile[j][1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case j == nP-1:
			dr = r - profile[nP-2][0]
			dy = y - profile[nP-2][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		// Outward normal in (r, y) plane: (dy, -dr)
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl <= 1e-9 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}
		tv := float64(j) / float64(nP-1)
		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			ang := 2.0 * math.Pi * tu
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mwnpVec3{cx + ca*r, y, cz + sa*r}
			n := mwnpNorm(mwnpVec3{ca * nr, ny, sa * nr})
			grid[j][i] = sub.addVertex(p, n, tu, tv)
		}
	}
	for j := 0; j < nP-1; j++ {
		for i := 0; i < segs; i++ {
			sub.addQuad(grid[j][i], grid[j+1][i], grid[j+1][i+1], grid[j][i+1])
		}
	}
	if capBot && profile[0][0] > 1e-5 {
		r, y := profile[0][0], profile[0][1]
		nBot := mwnpVec3{0, -1, 0}
		cIdx := sub.addVertex(mwnpVec3{cx, y, cz}, nBot, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = sub.addVertex(mwnpVec3{cx + ca*r, y, cz + sa*r}, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ring[i], ring[i+1])
		}
	}
	if capTop && profile[nP-1][0] > 1e-5 {
		r, y := profile[nP-1][0], profile[nP-1][1]
		nTop := mwnpVec3{0, 1, 0}
		cIdx := sub.addVertex(mwnpVec3{cx, y, cz}, nTop, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ring[i] = sub.addVertex(mwnpVec3{cx + ca*r, y, cz + sa*r}, nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ring[i], ring[i+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Vineyard / Press Sub-Assemblies
// -----------------------------------------------------------------------------

// mwnpAddThreadedScrew builds a vertical screw shaft with annular thread ridges and a top cap.
func mwnpAddThreadedScrew(sub *mwnpSubmesh, cx, cz, yBot, yTop, shaftR, threadR float64, pitch float64) {
	mwnpAddCylinder(sub, mwnpVec3{cx, yBot, cz}, mwnpVec3{cx, yTop, cz}, shaftR, shaftR, 14, true, true)
	minorR := (threadR - shaftR) * 0.65
	if minorR < 0.004 {
		minorR = 0.004
	}
	for y := yBot + pitch; y < yTop-pitch*0.6; y += pitch {
		mwnpAddTorus(sub, mwnpVec3{cx, y, cz}, mwnpVec3{0, 1, 0}, shaftR+minorR*0.5, minorR, 14, 6)
	}
	// Top finial cap
	mwnpAddCylinder(sub, mwnpVec3{cx, yTop, cz}, mwnpVec3{cx, yTop + shaftR*0.9, cz}, shaftR*1.35, shaftR*0.95, 12, true, true)
}

// mwnpAddCatchBucket builds a staved oak catch bucket with iron hoops, bail handle, and liquid surface.
func mwnpAddCatchBucket(mats *mwnpMaterials, cx, cz, rBot, rTop, height float64, liquidFill float64) {
	staves := 14
	for i := 0; i < staves; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(staves)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mwnpVec3{cx + ca*rBot, 0.0, cz + sa*rBot}
		p1 := mwnpVec3{cx + ca*rTop, height, cz + sa*rTop}
		staveW := 2.0 * math.Pi * ((rBot + rTop) * 0.5) / float64(staves) * 0.94
		mwnpAddBeam(mats.oak, p0, p1, staveW, 0.018)
	}
	// Wooden bottom disc
	mwnpAddCylinder(mats.stained, mwnpVec3{cx, 0.012, cz}, mwnpVec3{cx, 0.032, cz}, rBot*0.95, rBot*0.95, 14, true, true)
	// Two forged iron hoops
	for _, frac := range []float64{0.25, 0.78} {
		ry := rBot + (rTop-rBot)*frac + 0.011
		y := height * frac
		mwnpAddHollowCylinder(mats.iron, mwnpVec3{cx, 0, cz}, y-0.011, y+0.011, ry-0.004, ry+0.005, 18)
	}
	// Forged iron ears and tilted bail handle
	for _, sx := range []float64{-1, 1} {
		mwnpAddBox(mats.iron, mwnpVec3{cx + sx*(rTop+0.012), height - 0.01, cz}, mwnpVec3{0.014, 0.045, 0.022}, 0, 0, 0)
	}
	bailSegs := 12
	var prev mwnpVec3
	for i := 0; i <= bailSegs; i++ {
		t := float64(i) / float64(bailSegs)
		ang := math.Pi * t
		bx := cx + math.Cos(ang)*(rTop+0.015)
		by := height + math.Sin(ang)*(rTop*0.85)*0.55
		bz := cz - math.Sin(ang)*(rTop*0.85)*0.75
		cur := mwnpVec3{bx, by, bz}
		if i > 0 {
			mwnpAddCylinder(mats.iron, prev, cur, 0.007, 0.007, 8, true, true)
		}
		prev = cur
	}
	// Liquid surface inside bucket
	if liquidFill > 0.05 {
		ly := height * liquidFill
		lr := rBot + (rTop-rBot)*liquidFill - 0.012
		mwnpAddCylinder(mats.liquid, mwnpVec3{cx, ly - 0.015, cz}, mwnpVec3{cx, ly, cz}, lr, lr, 16, false, true)
	}
}

// mwnpAddWickerGrapeBasket builds a woven wicker harvest basket filled with clustered purple grapes.
func mwnpAddWickerGrapeBasket(mats *mwnpMaterials, rng *mwnpRNG, cx, cz, rBot, rTop, height float64) {
	// Tapered woven shell built from stacked horizontal weave rings + vertical ribs
	rings := 8
	for i := 0; i < rings; i++ {
		t0 := float64(i) / float64(rings)
		t1 := float64(i+1) / float64(rings)
		yMid := (t0 + t1) * 0.5 * height
		rMid := rBot + (rTop-rBot)*((t0+t1)*0.5)
		mwnpAddTorus(mats.fiber, mwnpVec3{cx, yMid, cz}, mwnpVec3{0, 1, 0}, rMid, (height/float64(rings))*0.56, 18, 6)
	}
	// Bottom base disc
	mwnpAddCylinder(mats.fiber, mwnpVec3{cx, 0.0, cz}, mwnpVec3{cx, 0.022, cz}, rBot, rBot, 16, true, true)
	// Braided rim lip
	mwnpAddTorus(mats.fiber, mwnpVec3{cx, height, cz}, mwnpVec3{0, 1, 0}, rTop, 0.022, 20, 8)
	// Twin woven side handles
	for _, sx := range []float64{-1, 1} {
		hCenter := mwnpVec3{cx + sx*(rTop+0.02), height - 0.01, cz}
		mwnpAddTorus(mats.fiber, hCenter, mwnpVec3{0, 0, 1}, 0.042, 0.012, 12, 6)
	}

	// Mound of purple grape clusters heaped inside the basket
	mwnpAddCylinder(mats.grapes, mwnpVec3{cx, height * 0.45, cz}, mwnpVec3{cx, height * 0.90, cz}, rTop*0.86, rTop*0.88, 14, false, true)
	grapeCount := 36
	for i := 0; i < grapeCount; i++ {
		radFrac := math.Sqrt(rng.float01()) * 0.86
		ang := rng.rangeF(0, 2*math.Pi)
		gx := cx + math.Cos(ang)*rTop*radFrac
		gz := cz + math.Sin(ang)*rTop*radFrac
		dome := (1.0 - radFrac*radFrac) * 0.11
		gy := height*0.88 + dome + rng.rangeF(-0.015, 0.025)
		gr := rng.rangeF(0.024, 0.036)
		mwnpAddSphere(mats.grapes, mwnpVec3{gx, gy, gz}, gr, 8, 6)
	}
	// A small spilled cluster resting on the floor beside the basket
	spillAngle := rng.rangeF(-0.4, 0.4)
	sx := cx + math.Cos(spillAngle)*(rBot+0.07)
	sz := cz + math.Sin(spillAngle)*(rBot+0.07)
	for i := 0; i < 6; i++ {
		ox := rng.rangeF(-0.035, 0.035)
		oz := rng.rangeF(-0.035, 0.035)
		gr := rng.rangeF(0.018, 0.025)
		mwnpAddSphere(mats.grapes, mwnpVec3{sx + ox, gr, sz + oz}, gr, 7, 5)
	}
}

// mwnpAddAmphora builds a classical terracotta two-handled Roman amphora resting in a wooden ring stand.
func mwnpAddAmphora(mats *mwnpMaterials, cx, cz, height float64, withOil bool) {
	// Low oak/stone ring stand so the pointed/narrow amphora foot stands securely on Y=0
	mwnpAddHollowCylinder(mats.oak, mwnpVec3{cx, 0, cz}, 0.0, height*0.14, height*0.14, height*0.19, 16)

	profile := [][2]float64{
		{height * 0.055, height * 0.01},
		{height * 0.11, height * 0.10},
		{height * 0.21, height * 0.26},
		{height * 0.27, height * 0.46},
		{height * 0.25, height * 0.64},
		{height * 0.15, height * 0.77},
		{height * 0.10, height * 0.85},
		{height * 0.105, height * 0.94},
		{height * 0.145, height * 0.98},
		{height * 0.135, height * 1.00},
		{height * 0.088, height * 0.98},
		{height * 0.082, height * 0.86},
	}
	mwnpAddLathe(mats.terracotta, cx, cz, profile, 20, true, false)

	// Twin arched terracotta handles from shoulder to neck
	for _, sx := range []float64{-1, 1} {
		pts := []mwnpVec3{
			{cx + sx*height*0.10, height * 0.91, cz},
			{cx + sx*height*0.20, height * 0.90, cz},
			{cx + sx*height*0.26, height * 0.78, cz},
			{cx + sx*height*0.23, height * 0.62, cz},
		}
		for i := 0; i < len(pts)-1; i++ {
			mwnpAddCylinder(mats.terracotta, pts[i], pts[i+1], height*0.022, height*0.022, 8, true, true)
		}
	}
	if withOil {
		mwnpAddCylinder(mats.liquid, mwnpVec3{cx, height * 0.88, cz}, mwnpVec3{cx, height * 0.92, cz}, height*0.08, height*0.08, 14, false, true)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Basket — Medieval European Vineyard Slatted Oak Stave Wine Press
// -----------------------------------------------------------------------------

func mwnpBuildBasket(mats *mwnpMaterials, rng *mwnpRNG, opts mwnpOptions) {
	// Stand dimensions
	trayW, trayD := 0.96, 0.96
	trayY := 0.58
	trayThick := 0.09
	legW := 0.095
	legInset := 0.36

	// 4 sturdy oak legs with foot pads
	legCoords := [4][2]float64{
		{-legInset, -legInset},
		{legInset, -legInset},
		{legInset, legInset},
		{-legInset, legInset},
	}
	for _, c := range legCoords {
		// Foot shoe
		mwnpAddBox(mats.oak, mwnpVec3{c[0], 0.02, c[1]}, mwnpVec3{legW * 1.25, 0.04, legW * 1.25}, 0, 0, 0)
		// Main leg post
		mwnpAddBox(mats.oak, mwnpVec3{c[0], trayY * 0.5, c[1]}, mwnpVec3{legW, trayY, legW}, 0, 0, 0)
		// Diagonal knee brace up toward tray underside
		braceStart := mwnpVec3{c[0] * 0.88, trayY * 0.42, c[1] * 0.88}
		braceEnd := mwnpVec3{c[0] * 0.42, trayY - 0.03, c[1] * 0.42}
		mwnpAddBeam(mats.oak, braceStart, braceEnd, 0.055, 0.055)
	}
	// Lower H-frame cross stretchers
	stretcherY := 0.20
	mwnpAddBox(mats.oak, mwnpVec3{-legInset, stretcherY, 0}, mwnpVec3{0.065, 0.075, legInset * 2}, 0, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{legInset, stretcherY, 0}, mwnpVec3{0.065, 0.075, legInset * 2}, 0, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{0, stretcherY, 0}, mwnpVec3{legInset * 2, 0.075, 0.07}, 0, 0, 0)

	// Heavy oak catch-tray base & raised perimeter curb
	mwnpAddBox(mats.oak, mwnpVec3{0, trayY + trayThick*0.5, 0}, mwnpVec3{trayW, trayThick, trayD}, 0, 0, 0)
	curbH := 0.07
	curbT := 0.065
	curbY := trayY + trayThick + curbH*0.5
	// Back, left, right curbs
	mwnpAddBox(mats.oak, mwnpVec3{0, curbY, -trayD*0.5 + curbT*0.5}, mwnpVec3{trayW, curbH, curbT}, 0, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{-trayW*0.5 + curbT*0.5, curbY, 0}, mwnpVec3{curbT, curbH, trayD}, 0, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{trayW*0.5 - curbT*0.5, curbY, 0}, mwnpVec3{curbT, curbH, trayD}, 0, 0, 0)
	// Front curb split for drainage spout
	spoutHalfW := 0.065
	frontSegW := (trayW - spoutHalfW*2) * 0.5
	mwnpAddBox(mats.oak, mwnpVec3{-trayW*0.5 + frontSegW*0.5, curbY, trayD*0.5 - curbT*0.5}, mwnpVec3{frontSegW, curbH, curbT}, 0, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{trayW*0.5 - frontSegW*0.5, curbY, trayD*0.5 - curbT*0.5}, mwnpVec3{frontSegW, curbH, curbT}, 0, 0, 0)

	// Protruding oak drainage spout at +Z
	spoutLen := 0.24
	spoutZ := trayD*0.5 + spoutLen*0.5 - 0.02
	mwnpAddBox(mats.stained, mwnpVec3{0, trayY + trayThick + 0.005, spoutZ}, mwnpVec3{spoutHalfW * 2, 0.022, spoutLen}, 0.08, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{-spoutHalfW - 0.012, trayY + trayThick + 0.032, spoutZ}, mwnpVec3{0.024, 0.055, spoutLen}, 0.08, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{spoutHalfW + 0.012, trayY + trayThick + 0.032, spoutZ}, mwnpVec3{0.024, 0.055, spoutLen}, 0.08, 0, 0)

	// Wine-stained catch floor & shallow pool of red wine
	bedY := trayY + trayThick
	mwnpAddBox(mats.stained, mwnpVec3{0, bedY + 0.006, 0}, mwnpVec3{trayW - curbT*2, 0.012, trayD - curbT*2}, 0, 0, 0)
	mwnpAddBox(mats.liquid, mwnpVec3{0, bedY + 0.016, 0}, mwnpVec3{trayW - curbT*2.2, 0.008, trayD - curbT*2.2}, 0, 0, 0)
	// Wine stream along spout and pouring down into catch bucket
	mwnpAddBox(mats.liquid, mwnpVec3{0, bedY + 0.018, spoutZ}, mwnpVec3{spoutHalfW * 1.4, 0.010, spoutLen}, 0.08, 0, 0)
	spoutTipZ := trayD*0.5 + spoutLen - 0.03
	if opts.Props {
		mwnpAddCylinder(mats.liquid, mwnpVec3{0, 0.30, spoutTipZ}, mwnpVec3{0, bedY + 0.002, spoutTipZ}, 0.012, 0.018, 10, true, true)
	}

	// Slatted oak stave basket (20 individual staves with gaps)
	basketR := 0.33
	staveCount := 20
	staveBot := bedY + 0.02
	staveTop := bedY + 0.62
	staveH := staveTop - staveBot
	staveW := 2.0 * math.Pi * basketR / float64(staveCount) * 0.78
	for i := 0; i < staveCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(staveCount)
		jitter := rng.rangeF(-0.003, 0.003)
		sx := math.Cos(ang) * (basketR + jitter)
		sz := math.Sin(ang) * (basketR + jitter)
		mwnpAddBox(mats.oak, mwnpVec3{sx, (staveBot + staveTop) * 0.5, sz}, mwnpVec3{0.028, staveH, staveW}, 0, -ang, 0)
	}

	// Forged black iron hoops clamping the stave basket, with bolted tension lugs
	for _, frac := range []float64{0.16, 0.50, 0.84} {
		hy := staveBot + staveH*frac
		mwnpAddHollowCylinder(mats.iron, mwnpVec3{0, 0, 0}, hy-0.018, hy+0.018, basketR+0.012, basketR+0.026, 28)
		for _, side := range []float64{-1, 1} {
			lx := side * (basketR + 0.042)
			mwnpAddBox(mats.iron, mwnpVec3{lx, hy, -0.018}, mwnpVec3{0.042, 0.038, 0.016}, 0, 0, 0)
			mwnpAddBox(mats.iron, mwnpVec3{lx, hy, 0.018}, mwnpVec3{0.042, 0.038, 0.016}, 0, 0, 0)
			mwnpAddCylinder(mats.iron, mwnpVec3{lx, hy, -0.036}, mwnpVec3{lx, hy, 0.036}, 0.008, 0.008, 8, true, true)
		}
	}

	// Compressed grape mash inside the stave cage
	mashTop := staveBot + staveH*(0.76-0.28*opts.Press)
	mwnpAddCylinder(mats.grapes, mwnpVec3{0, staveBot, 0}, mwnpVec3{0, mashTop, 0}, basketR-0.022, basketR-0.022, 20, false, true)

	// Twin-half wine-stained oak press lid + stacked oak cribbing press blocks
	lidThick := 0.045
	mwnpAddCylinder(mats.stained, mwnpVec3{0, mashTop, 0}, mwnpVec3{0, mashTop + lidThick, 0}, basketR-0.028, basketR-0.028, 22, true, true)
	blockY := mashTop + lidThick
	for layer := 0; layer < 2; layer++ {
		bh := 0.068
		cy := blockY + float64(layer)*bh + bh*0.5
		if layer%2 == 0 {
			mwnpAddBox(mats.oak, mwnpVec3{0, cy, -0.10}, mwnpVec3{0.44, bh, 0.08}, 0, 0, 0)
			mwnpAddBox(mats.oak, mwnpVec3{0, cy, 0.10}, mwnpVec3{0.44, bh, 0.08}, 0, 0, 0)
		} else {
			mwnpAddBox(mats.oak, mwnpVec3{-0.10, cy, 0}, mwnpVec3{0.08, bh, 0.44}, 0, 0, 0)
			mwnpAddBox(mats.oak, mwnpVec3{0.10, cy, 0}, mwnpVec3{0.08, bh, 0.44}, 0, 0, 0)
		}
	}

	// Central vertical threaded iron screw
	screwTop := bedY + 1.14
	mwnpAddThreadedScrew(mats.iron, 0, 0, bedY+0.01, screwTop, 0.032, 0.044, 0.036)

	// Iron ratchet collar & spoked capstan press wheel seated atop the press blocks
	wheelY := blockY + 0.136 + 0.065
	mwnpAddCylinder(mats.iron, mwnpVec3{0, wheelY - 0.065, 0}, mwnpVec3{0, wheelY + 0.045, 0}, 0.075, 0.062, 16, true, true)
	wheelR := 0.34
	mwnpAddTorus(mats.iron, mwnpVec3{0, wheelY, 0}, mwnpVec3{0, 1, 0}, wheelR, 0.022, 28, 10)
	for i := 0; i < 6; i++ {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		pEnd := mwnpVec3{math.Cos(ang) * wheelR, wheelY, math.Sin(ang) * wheelR}
		mwnpAddCylinder(mats.iron, mwnpVec3{0, wheelY, 0}, pEnd, 0.016, 0.014, 8, true, true)
	}
	// Two upright capstan grip handles on the wheel rim
	for _, side := range []float64{-1, 1} {
		hx := side * wheelR
		mwnpAddCylinder(mats.oak, mwnpVec3{hx, wheelY + 0.015, 0}, mwnpVec3{hx, wheelY + 0.145, 0}, 0.018, 0.022, 10, true, true)
		mwnpAddCylinder(mats.iron, mwnpVec3{hx, wheelY - 0.01, 0}, mwnpVec3{hx, wheelY + 0.02, 0}, 0.024, 0.024, 10, true, true)
	}

	// Props: oak catch bucket under spout + wicker basket of purple grapes beside press
	if opts.Props {
		mwnpAddCatchBucket(mats, 0, spoutTipZ+0.02, 0.16, 0.21, 0.34, 0.78)
		mwnpAddWickerGrapeBasket(mats, rng, 0.68, -0.18, 0.19, 0.26, 0.32)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Beam — Monumental Medieval Monastery Lever-Beam Timber Wine Press
// -----------------------------------------------------------------------------

func mwnpBuildBeam(mats *mwnpMaterials, rng *mwnpRNG, opts mwnpOptions) {
	// Coordinate layout along X:
	//   anchor twin-posts at x = -1.15
	//   press bed & oak crib at x = -0.25
	//   vertical screw & stone counterweight at x = +1.15

	anchorX := -1.15
	bedX := -0.25
	weightX := 1.15

	// Heavy ground sleeper sill beams under the entire press
	mwnpAddBox(mats.oak, mwnpVec3{0.0, 0.075, -0.42}, mwnpVec3{2.95, 0.15, 0.18}, 0, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{0.0, 0.075, 0.42}, mwnpVec3{2.95, 0.15, 0.18}, 0, 0, 0)
	for _, tx := range []float64{-1.25, -0.60, 0.10, 0.85, 1.32} {
		mwnpAddBox(mats.oak, mwnpVec3{tx, 0.07, 0}, mwnpVec3{0.16, 0.14, 1.06}, 0, 0, 0)
	}

	// Massive twin vertical oak anchor cheek posts at anchorX
	postH := 2.05
	for _, sz := range []float64{-0.26, 0.26} {
		mwnpAddBox(mats.oak, mwnpVec3{anchorX, 0.14 + postH*0.5, sz}, mwnpVec3{0.24, postH, 0.20}, 0, 0, 0)
		// Diagonal timber buttress bracing each cheek post
		mwnpAddBeam(mats.oak, mwnpVec3{anchorX - 0.32, 0.15, sz}, mwnpVec3{anchorX - 0.06, 1.05, sz}, 0.11, 0.11)
		// Iron reinforcement collars around cheek posts
		for _, cy := range []float64{0.65, 1.48, 1.95} {
			mwnpAddBox(mats.iron, mwnpVec3{anchorX, cy, sz}, mwnpVec3{0.26, 0.045, 0.22}, 0, 0, 0)
		}
	}
	// Overhead lintel cap tying the twin cheek posts
	mwnpAddBox(mats.oak, mwnpVec3{anchorX, 0.14 + postH + 0.09, 0}, mwnpVec3{0.30, 0.18, 0.86}, 0, 0, 0)

	// Heavy iron fulcrum pivot pin piercing both cheek posts
	pivotY := 1.46
	mwnpAddCylinder(mats.iron, mwnpVec3{anchorX, pivotY, -0.44}, mwnpVec3{anchorX, pivotY, 0.44}, 0.042, 0.042, 14, true, true)

	// Raised oak press bed table at bedX
	bedTop := 0.72
	bedW, bedD := 0.98, 0.98
	for _, ox := range []float64{-0.36, 0.36} {
		for _, oz := range []float64{-0.36, 0.36} {
			mwnpAddBox(mats.oak, mwnpVec3{bedX + ox, 0.14 + (bedTop-0.14)*0.5, oz}, mwnpVec3{0.13, bedTop - 0.14, 0.13}, 0, 0, 0)
		}
	}
	mwnpAddBox(mats.oak, mwnpVec3{bedX, bedTop - 0.06, 0}, mwnpVec3{bedW, 0.12, bedD}, 0, 0, 0)
	// Wine-stained bed surface & perimeter rim
	mwnpAddBox(mats.stained, mwnpVec3{bedX, bedTop + 0.01, 0}, mwnpVec3{bedW - 0.12, 0.02, bedD - 0.12}, 0, 0, 0)
	mwnpAddBox(mats.liquid, mwnpVec3{bedX, bedTop + 0.022, 0}, mwnpVec3{bedW - 0.16, 0.008, bedD - 0.16}, 0, 0, 0)
	for _, oz := range []float64{-bedD*0.5 + 0.03, bedD*0.5 - 0.03} {
		mwnpAddBox(mats.oak, mwnpVec3{bedX, bedTop + 0.035, oz}, mwnpVec3{bedW, 0.07, 0.06}, 0, 0, 0)
	}
	mwnpAddBox(mats.oak, mwnpVec3{bedX - bedW*0.5 + 0.03, bedTop + 0.035, 0}, mwnpVec3{0.06, 0.07, bedD}, 0, 0, 0)
	mwnpAddBox(mats.oak, mwnpVec3{bedX + bedW*0.5 - 0.03, bedTop + 0.035, 0}, mwnpVec3{0.06, 0.07, bedD}, 0, 0, 0)

	// Front drainage spout at +Z of press bed
	spoutZ := bedD*0.5 + 0.14
	mwnpAddBox(mats.stained, mwnpVec3{bedX, bedTop + 0.012, spoutZ}, mwnpVec3{0.14, 0.024, 0.28}, 0.08, 0, 0)
	mwnpAddBox(mats.liquid, mwnpVec3{bedX, bedTop + 0.026, spoutZ}, mwnpVec3{0.10, 0.009, 0.27}, 0.08, 0, 0)
	if opts.Props {
		mwnpAddCylinder(mats.liquid, mwnpVec3{bedX, 0.34, spoutZ + 0.12}, mwnpVec3{bedX, bedTop + 0.004, spoutZ + 0.12}, 0.014, 0.020, 10, true, true)
	}

	// Slatted square timber crib cage & grape mash on press bed
	cribH := 0.44
	cribHalf := 0.34
	for layer := 0; layer < 5; layer++ {
		ly := bedTop + 0.055 + float64(layer)*0.082
		if layer%2 == 0 {
			mwnpAddBox(mats.oak, mwnpVec3{bedX, ly, -cribHalf}, mwnpVec3{cribHalf * 2.15, 0.056, 0.056}, 0, 0, 0)
			mwnpAddBox(mats.oak, mwnpVec3{bedX, ly, cribHalf}, mwnpVec3{cribHalf * 2.15, 0.056, 0.056}, 0, 0, 0)
		} else {
			mwnpAddBox(mats.oak, mwnpVec3{bedX - cribHalf, ly, 0}, mwnpVec3{0.056, 0.056, cribHalf * 2.15}, 0, 0, 0)
			mwnpAddBox(mats.oak, mwnpVec3{bedX + cribHalf, ly, 0}, mwnpVec3{0.056, 0.056, cribHalf * 2.15}, 0, 0, 0)
		}
	}
	mashH := cribH * (0.82 - 0.22*opts.Press)
	mwnpAddBox(mats.grapes, mwnpVec3{bedX, bedTop + 0.02 + mashH*0.5, 0}, mwnpVec3{cribHalf * 1.82, mashH, cribHalf * 1.82}, 0, 0, 0)

	// Press platen & stacked oak blocks transmitting beam force onto mash
	beamAngle := -0.05 - 0.10*opts.Press // downward tilt toward +X as pressed
	beamYAtBed := pivotY + (bedX-anchorX)*math.Tan(beamAngle)
	platenY := bedTop + 0.02 + mashH
	mwnpAddBox(mats.stained, mwnpVec3{bedX, platenY + 0.03, 0}, mwnpVec3{cribHalf * 1.76, 0.06, cribHalf * 1.76}, 0, 0, 0)
	blockGap := beamYAtBed - 0.13 - (platenY + 0.06)
	if blockGap > 0.04 {
		mwnpAddBox(mats.oak, mwnpVec3{bedX, platenY + 0.06 + blockGap*0.5, 0}, mwnpVec3{0.34, blockGap, 0.34}, 0, 0, 0)
	}

	// Massive overhead hewn oak lever beam spanning from anchorX-0.25 to weightX+0.32
	beamStart := mwnpVec3{anchorX - 0.24, pivotY - 0.24*math.Tan(beamAngle), 0}
	beamEnd := mwnpVec3{weightX + 0.34, pivotY + (weightX+0.34-anchorX)*math.Tan(beamAngle), 0}
	mwnpAddBeam(mats.oak, beamStart, beamEnd, 0.26, 0.28)
	// Forged iron reinforcement bands along the massive lever beam
	for _, frac := range []float64{0.18, 0.42, 0.68, 0.90} {
		bp := mwnpLerp(beamStart, beamEnd, frac)
		mwnpAddBox(mats.iron, bp, mwnpVec3{0.055, 0.30, 0.285}, 0, 0, beamAngle)
	}

	// Giant carved limestone counterweight & vertical wooden/iron screw at weightX
	beamYAtWeight := pivotY + (weightX-anchorX)*math.Tan(beamAngle)
	stoneLift := 0.06 + 0.22*opts.Press
	stoneH := 0.56
	stoneR := 0.34
	// Octagonal carved limestone counterweight cylinder
	mwnpAddCylinder(mats.stone, mwnpVec3{weightX, stoneLift, 0}, mwnpVec3{weightX, stoneLift + stoneH, 0}, stoneR, stoneR*0.96, 8, true, true)
	// Iron sling bands & clevis collar around counterweight
	mwnpAddHollowCylinder(mats.iron, mwnpVec3{weightX, 0, 0}, stoneLift+stoneH*0.24, stoneLift+stoneH*0.32, stoneR-0.005, stoneR+0.018, 16)
	mwnpAddHollowCylinder(mats.iron, mwnpVec3{weightX, 0, 0}, stoneLift+stoneH*0.68, stoneLift+stoneH*0.76, stoneR-0.005, stoneR+0.018, 16)
	mwnpAddCylinder(mats.iron, mwnpVec3{weightX, stoneLift + stoneH, 0}, mwnpVec3{weightX, stoneLift + stoneH + 0.08, 0}, 0.11, 0.09, 12, true, true)

	// Vertical threaded screw rising from counterweight through lever beam
	screwTop := beamYAtWeight + 0.52
	mwnpAddThreadedScrew(mats.iron, weightX, 0, stoneLift+stoneH+0.05, screwTop, 0.044, 0.058, 0.042)
	// Cross-bar capstan nut collar & turning levers below the lever beam
	capY := stoneLift + stoneH + 0.22
	mwnpAddCylinder(mats.oak, mwnpVec3{weightX, capY - 0.07, 0}, mwnpVec3{weightX, capY + 0.07, 0}, 0.11, 0.11, 12, true, true)
	mwnpAddCylinder(mats.oak, mwnpVec3{weightX - 0.44, capY, 0}, mwnpVec3{weightX + 0.44, capY, 0}, 0.026, 0.026, 10, true, true)
	mwnpAddCylinder(mats.oak, mwnpVec3{weightX, capY, -0.44}, mwnpVec3{weightX, capY, 0.44}, 0.026, 0.026, 10, true, true)

	// Props: oak collecting vat under spout + wicker grape harvest basket
	if opts.Props {
		mwnpAddCatchBucket(mats, bedX, spoutZ+0.14, 0.20, 0.25, 0.38, 0.80)
		mwnpAddWickerGrapeBasket(mats, rng, bedX-0.54, 0.68, 0.20, 0.27, 0.34)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Olive — Mediterranean Stone Basin & Twin-Post Wooden Screw Olive Press
// -----------------------------------------------------------------------------

func mwnpBuildOlive(mats *mwnpMaterials, rng *mwnpRNG, opts mwnpOptions) {
	// Stepped carved limestone foundation plinth grounded at Y=0
	mwnpAddCylinder(mats.stone, mwnpVec3{0, 0.0, 0}, mwnpVec3{0, 0.14, 0}, 0.72, 0.70, 24, true, true)
	// Heavy carved circular limestone press basin
	basinBot := 0.14
	basinTop := 0.54
	basinR := 0.56
	mwnpAddCylinder(mats.stone, mwnpVec3{0, basinBot, 0}, mwnpVec3{0, basinTop, 0}, basinR, basinR, 28, true, true)
	// Raised carved outer stone rim forming an annular oil channel around the central press platform
	mwnpAddHollowCylinder(mats.stone, mwnpVec3{0, 0, 0}, basinTop, basinTop+0.11, basinR-0.09, basinR, 28)
	// Raised central stone pressing island inside the oil channel
	mwnpAddCylinder(mats.stone, mwnpVec3{0, basinTop, 0}, mwnpVec3{0, basinTop + 0.055, 0}, basinR-0.17, basinR-0.17, 24, false, true)
	// Golden olive oil filling the annular stone groove
	mwnpAddHollowCylinder(mats.liquid, mwnpVec3{0, 0, 0}, basinTop+0.005, basinTop+0.038, basinR-0.17, basinR-0.09, 24)

	// Carved protruding limestone runoff spout at +Z
	spoutZ := basinR + 0.12
	mwnpAddBox(mats.stone, mwnpVec3{0, basinTop + 0.005, spoutZ}, mwnpVec3{0.18, 0.075, 0.28}, 0.06, 0, 0)
	mwnpAddBox(mats.stone, mwnpVec3{-0.075, basinTop + 0.055, spoutZ}, mwnpVec3{0.032, 0.05, 0.28}, 0.06, 0, 0)
	mwnpAddBox(mats.stone, mwnpVec3{0.075, basinTop + 0.055, spoutZ}, mwnpVec3{0.032, 0.05, 0.28}, 0.06, 0, 0)
	mwnpAddBox(mats.liquid, mwnpVec3{0, basinTop + 0.042, spoutZ}, mwnpVec3{0.11, 0.012, 0.27}, 0.06, 0, 0)
	if opts.Props {
		mwnpAddCylinder(mats.liquid, mwnpVec3{0, 0.44, spoutZ + 0.12}, mwnpVec3{0, basinTop + 0.03, spoutZ + 0.12}, 0.011, 0.016, 10, true, true)
	}

	// Twin carved limestone post-socket blocks flanking the basin at +/-X
	postX := 0.68
	postH := 1.72
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		mwnpAddBox(mats.stone, mwnpVec3{px, 0.20, 0}, mwnpVec3{0.30, 0.40, 0.34}, 0, 0, 0)
		// Stout square oak upright standard
		mwnpAddBox(mats.oak, mwnpVec3{px, 0.40 + postH*0.5, 0}, mwnpVec3{0.17, postH, 0.17}, 0, 0, 0)
		// Wooden locking wedges & iron tie-straps at stone socket
		mwnpAddBox(mats.iron, mwnpVec3{px, 0.46, 0}, mwnpVec3{0.19, 0.04, 0.19}, 0, 0, 0)
		mwnpAddBox(mats.iron, mwnpVec3{px, 1.62, 0}, mwnpVec3{0.19, 0.04, 0.19}, 0, 0, 0)
		// Angled timber knee braces supporting the cross-head lintel
		mwnpAddBeam(mats.oak, mwnpVec3{px - sx*0.04, 1.32, 0}, mwnpVec3{px - sx*0.30, 1.68, 0}, 0.09, 0.09)
	}

	// Heavy mortised oak cross-head lintel beam spanning the twin uprights
	lintelY := 1.76
	mwnpAddBox(mats.oak, mwnpVec3{0, lintelY, 0}, mwnpVec3{postX*2 + 0.44, 0.22, 0.24}, 0, 0, 0)
	// Iron reinforcement brackets at lintel joints
	for _, sx := range []float64{-1, 1} {
		mwnpAddBox(mats.iron, mwnpVec3{sx * postX, lintelY, 0}, mwnpVec3{0.22, 0.24, 0.26}, 0, 0, 0)
	}
	// Central forged iron threaded nut plate on lintel
	mwnpAddCylinder(mats.iron, mwnpVec3{0, lintelY - 0.13, 0}, mwnpVec3{0, lintelY + 0.14, 0}, 0.11, 0.11, 14, true, true)

	// Stack of 6 woven esparto fiber press mats (scourtins) compressed on the stone island
	matBaseY := basinTop + 0.055
	matCount := 6
	matThick := 0.068 - 0.020*opts.Press
	matR := 0.34
	for i := 0; i < matCount; i++ {
		y0 := matBaseY + float64(i)*matThick
		yMid := y0 + matThick*0.5
		rJitter := rng.rangeF(-0.012, 0.012)
		ox := rng.rangeF(-0.008, 0.008)
		oz := rng.rangeF(-0.008, 0.008)
		rCur := matR + rJitter
		mwnpAddCylinder(mats.fiber, mwnpVec3{ox, y0, oz}, mwnpVec3{ox, y0 + matThick*0.92, oz}, rCur, rCur, 20, true, true)
		mwnpAddTorus(mats.fiber, mwnpVec3{ox, yMid, oz}, mwnpVec3{0, 1, 0}, rCur, matThick*0.46, 20, 6)
	}

	// Heavy circular oak follower press disc resting atop the stacked fiber mats
	stackTop := matBaseY + float64(matCount)*matThick
	discThick := 0.095
	mwnpAddCylinder(mats.stained, mwnpVec3{0, stackTop, 0}, mwnpVec3{0, stackTop + discThick, 0}, matR+0.02, matR+0.01, 22, true, true)
	mwnpAddBox(mats.oak, mwnpVec3{0, stackTop + discThick + 0.045, 0}, mwnpVec3{0.54, 0.09, 0.18}, 0, 0, 0)

	// Central vertical wooden/iron screw descending from above lintel onto the follower disc
	screwBot := stackTop + discThick + 0.09
	screwTop := lintelY + 0.38
	mwnpAddThreadedScrew(mats.iron, 0, 0, screwBot, screwTop, 0.048, 0.064, 0.044)
	// Lower capstan hub & horizontal turning lever bar
	capY := screwBot + 0.12
	mwnpAddCylinder(mats.oak, mwnpVec3{0, capY - 0.08, 0}, mwnpVec3{0, capY + 0.08, 0}, 0.10, 0.10, 14, true, true)
	mwnpAddCylinder(mats.oak, mwnpVec3{-0.52, capY, 0}, mwnpVec3{0.52, capY, 0}, 0.026, 0.026, 10, true, true)
	mwnpAddHollowCylinder(mats.iron, mwnpVec3{0, 0, 0}, capY-0.085, capY-0.055, 0.098, 0.112, 16)

	// Props: terracotta amphora collection jar beneath stone spout + spare stacked mats
	if opts.Props {
		mwnpAddAmphora(mats, 0, spoutZ+0.12, 0.48, true)
		// Spare woven fiber press mats stacked neatly beside the stone plinth
		for i := 0; i < 3; i++ {
			my := float64(i) * 0.052
			ox := rng.rangeF(-0.01, 0.01)
			oz := rng.rangeF(-0.01, 0.01)
			mwnpAddCylinder(mats.fiber, mwnpVec3{0.76 + ox, my, 0.46 + oz}, mwnpVec3{0.76 + ox, my + 0.048, 0.46 + oz}, 0.24, 0.24, 18, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Grounding, Scaling & GLB Export
// -----------------------------------------------------------------------------

func mwnpBuild(opts mwnpOptions) (*scenemodel.Built, mwnpReport, error) {
	if !mwnpValidStyle(opts.Style) {
		return nil, mwnpReport{}, fmt.Errorf("gen mesh winepress: unsupported style %q", opts.Style)
	}

	rng := mwnpNewRNG(opts.Seed)
	mats := mwnpNewMaterials()

	switch opts.Style {
	case "basket":
		mwnpBuildBasket(mats, rng, opts)
	case "beam":
		mwnpBuildBeam(mats, rng, opts)
	case "olive":
		mwnpBuildOlive(mats, rng, opts)
	}

	entries := mats.entries(opts.Style)

	// Compute raw bounds for grounding (Y=0) and optional axis scaling.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, e := range entries {
		for _, p := range e.sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	offset := mwnpVec3{
		x: -(rawMin[0] + rawMax[0]) * 0.5,
		y: -rawMin[1],
		z: -(rawMin[2] + rawMax[2]) * 0.5,
	}
	scale := mwnpVec3{x: sx, y: sy, z: sz}

	var parts []scenemodel.Part
	var matNames []string
	for _, e := range entries {
		if e.sub.empty() {
			continue
		}
		e.sub.transform(offset, scale)
		id := uint32(len(parts))
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: e.sub.positions,
			Normals:   e.sub.normals,
			UVs:       e.sub.uvs,
			Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
		})
		mat := scenemodel.Material{
			Name: e.spec.name,
			BaseColor: math3d.Vec4{
				X: e.spec.color[0],
				Y: e.spec.color[1],
				Z: e.spec.color[2],
				W: 1.0,
			},
			Roughness: e.spec.roughness,
			Metallic:  e.spec.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, e.spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("winepress")
	if err := root.AddChild(node); err != nil {
		return nil, mwnpReport{}, fmt.Errorf("gen mesh winepress: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"winepress": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "winepress",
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

	cleanMin := mwnpCleanVec3(bMin)
	cleanMax := mwnpCleanVec3(bMax)
	rep := mwnpReport{
		Style:     opts.Style,
		Width:     mwnpRound4(cleanMax[0] - cleanMin[0]),
		Depth:     mwnpRound4(cleanMax[2] - cleanMin[2]),
		Height:    mwnpRound4(cleanMax[1] - cleanMin[1]),
		Press:     opts.Press,
		Props:     opts.Props,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mwnpWriteGLB(outPath string, opts mwnpOptions) (mwnpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwnpReport{}, errors.New("gen mesh winepress: output path is required")
	}
	built, rep, err := mwnpBuild(opts)
	if err != nil {
		return mwnpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwnpReport{}, fmt.Errorf("gen mesh winepress: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwnpReport{}, fmt.Errorf("gen mesh winepress: mkdir: %w", err)
	}
	if err := mwnpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwnpReport{}, fmt.Errorf("gen mesh winepress: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwnpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwnpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwnpCleanZero(v[0]), mwnpCleanZero(v[1]), mwnpCleanZero(v[2])}
}

func mwnpRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func mwnpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwinepress-*.tmp")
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
