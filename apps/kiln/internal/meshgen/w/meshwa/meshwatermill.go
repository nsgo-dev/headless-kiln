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

var MeshwatermillCommand = &clikit.Command{
	Name:    "meshwatermill",
	Summary: "Generate procedural medieval riverside watermill building landmark GLBs (medieval, stone, frontier, japanese, ruined, dual)",
	Define:  mwmlWatermillDefine,
}

const (
	mwmlDefaultPreset     = "medieval"
	mwmlDefaultScale      = 1.0
	mwmlDefaultWheelAngle = 0.0
	mwmlDefaultFlume      = true
	mwmlDefaultSacks      = true
	mwmlDefaultSeed       = int64(1)
)

type mwmlOptions struct {
	Preset     string
	Scale      float64
	WheelAngle float64
	Flume      bool
	Sacks      bool
	Finish     string
	Seed       int64
}

type mwmlReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Finish     string     `json:"finish"`
	Scale      float64    `json:"scale"`
	WheelAngle float64    `json:"wheelAngle"`
	Flume      bool       `json:"flume"`
	Sacks      bool       `json:"sacks"`
	Seed       int64      `json:"seed"`
	Materials  int        `json:"materials"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	MinY       float64    `json:"minY"`
	MaxY       float64    `json:"maxY"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mwmlWatermillResult struct {
	clikit.Result
	mwmlReport
}

func mwmlWatermillDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		wheelAngle float64
		flume      bool
		sacks      bool
		finish     string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mwmlDefaultPreset, "watermill `style`: medieval, stone, frontier, japanese, ruined, or dual")
	fs.Float64Var(&scale, "scale", mwmlDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&wheelAngle, "wheel-angle", mwmlDefaultWheelAngle, "waterwheel rotation angle in `degrees` (0..360)")
	fs.BoolVar(&flume, "flume", mwmlDefaultFlume, "include elevated wooden water flume chute")
	fs.BoolVar(&sacks, "sacks", mwmlDefaultSacks, "include stacked grain/flour sacks and millstone by entrance")
	fs.StringVar(&finish, "finish", "", "material `finish` palette override: medieval, stone, frontier, japanese, or mossy (empty uses style default)")
	fs.Int64Var(&seed, "seed", mwmlDefaultSeed, "deterministic PRNG `seed` for structural and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh watermill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh watermill needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mwmlValidPreset(preset) {
			return clikit.Usagef("-style must be medieval, stone, frontier, japanese, ruined, or dual, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(wheelAngle) || math.IsInf(wheelAngle, 0) || wheelAngle < 0 || wheelAngle > 360 {
			return clikit.Usagef("-wheel-angle must be finite and in [0, 360], got %v", wheelAngle)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mwmlValidFinish(finish) {
			return clikit.Usagef("-finish must be medieval, stone, frontier, japanese, or mossy, got %q", finish)
		}

		opts := mwmlOptions{
			Preset:     preset,
			Scale:      scale,
			WheelAngle: wheelAngle,
			Flume:      flume,
			Sacks:      sacks,
			Finish:     finish,
			Seed:       seed,
		}

		rep, err := mwmlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwmlWatermillResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshwatermill"},
			mwmlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.3g, wheel=%.1fdeg, flume=%t, sacks=%t, mats=%d, verts=%d, tris=%d, y=[%.3g..%.3g])\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.WheelAngle, rep.Flume, rep.Sacks,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mwmlValidPreset(p string) bool {
	switch p {
	case "medieval", "stone", "frontier", "japanese", "ruined", "dual":
		return true
	default:
		return false
	}
}

func mwmlValidFinish(f string) bool {
	switch f {
	case "medieval", "stone", "frontier", "japanese", "mossy":
		return true
	default:
		return false
	}
}

func mwmlDefaultFinishForPreset(preset string) string {
	switch preset {
	case "stone":
		return "stone"
	case "frontier":
		return "frontier"
	case "japanese":
		return "japanese"
	case "ruined":
		return "mossy"
	default:
		return "medieval"
	}
}

// mwmlRNG is a deterministic xorshift64* PRNG.
type mwmlRNG struct {
	state uint64
}

func mwmlNewRNG(seed int64) *mwmlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mwmlRNG{state: s}
}

func (r *mwmlRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mwmlRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mwmlRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mwmlSubmesh accumulates triangle geometry for a single material slot.
type mwmlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwmlSubmesh) addTri(p0, p1, p2, n math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mwmlSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func mwmlVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mwmlVec2(u, v float64) math3d.Vec2 {
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

func mwmlSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mwmlAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mwmlScaleVec(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mwmlCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mwmlNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mwmlAddBox(m *mwmlSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z face
	m.addQuad(mwmlVec3(x0, y0, z1), mwmlVec3(x1, y0, z1), mwmlVec3(x1, y1, z1), mwmlVec3(x0, y1, z1),
		mwmlVec3(0, 0, 1), mwmlVec2(0, 0), mwmlVec2(sx, 0), mwmlVec2(sx, sy), mwmlVec2(0, sy))
	// -Z face
	m.addQuad(mwmlVec3(x1, y0, z0), mwmlVec3(x0, y0, z0), mwmlVec3(x0, y1, z0), mwmlVec3(x1, y1, z0),
		mwmlVec3(0, 0, -1), mwmlVec2(0, 0), mwmlVec2(sx, 0), mwmlVec2(sx, sy), mwmlVec2(0, sy))
	// +X face
	m.addQuad(mwmlVec3(x1, y0, z1), mwmlVec3(x1, y0, z0), mwmlVec3(x1, y1, z0), mwmlVec3(x1, y1, z1),
		mwmlVec3(1, 0, 0), mwmlVec2(0, 0), mwmlVec2(sz, 0), mwmlVec2(sz, sy), mwmlVec2(0, sy))
	// -X face
	m.addQuad(mwmlVec3(x0, y0, z0), mwmlVec3(x0, y0, z1), mwmlVec3(x0, y1, z1), mwmlVec3(x0, y1, z0),
		mwmlVec3(-1, 0, 0), mwmlVec2(0, 0), mwmlVec2(sz, 0), mwmlVec2(sz, sy), mwmlVec2(0, sy))
	// +Y face
	m.addQuad(mwmlVec3(x0, y1, z1), mwmlVec3(x1, y1, z1), mwmlVec3(x1, y1, z0), mwmlVec3(x0, y1, z0),
		mwmlVec3(0, 1, 0), mwmlVec2(0, 0), mwmlVec2(sx, 0), mwmlVec2(sx, sz), mwmlVec2(0, sz))
	// -Y face
	m.addQuad(mwmlVec3(x0, y0, z0), mwmlVec3(x1, y0, z0), mwmlVec3(x1, y0, z1), mwmlVec3(x0, y0, z1),
		mwmlVec3(0, -1, 0), mwmlVec2(0, 0), mwmlVec2(sx, 0), mwmlVec2(sx, sz), mwmlVec2(0, sz))
}

func mwmlOrthonormalBasis(dir math3d.Vec3) (u, v math3d.Vec3) {
	ref := mwmlVec3(0, 1, 0)
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = mwmlVec3(1, 0, 0)
	}
	u = mwmlNormalize(mwmlCross(ref, dir))
	v = mwmlNormalize(mwmlCross(dir, u))
	return u, v
}

// mwmlAddBeam adds a rectangular beam from p0 to p1 with cross-section w x h.
func mwmlAddBeam(m *mwmlSubmesh, p0, p1 math3d.Vec3, w, h float64) {
	diff := mwmlSub(p1, p0)
	length := math.Sqrt(float64(diff.X)*float64(diff.X) + float64(diff.Y)*float64(diff.Y) + float64(diff.Z)*float64(diff.Z))
	if length < 1e-6 || w <= 0 || h <= 0 {
		return
	}
	dir := mwmlNormalize(diff)
	u, v := mwmlOrthonormalBasis(dir)
	hw, hh := w*0.5, h*0.5

	corner := func(base math3d.Vec3, su, sv float64) math3d.Vec3 {
		return mwmlAdd(base, mwmlAdd(mwmlScaleVec(u, su*hw), mwmlScaleVec(v, sv*hh)))
	}

	a0 := corner(p0, -1, -1)
	a1 := corner(p0, 1, -1)
	a2 := corner(p0, 1, 1)
	a3 := corner(p0, -1, 1)
	b0 := corner(p1, -1, -1)
	b1 := corner(p1, 1, -1)
	b2 := corner(p1, 1, 1)
	b3 := corner(p1, -1, 1)

	negU := mwmlScaleVec(u, -1)
	negV := mwmlScaleVec(v, -1)
	negD := mwmlScaleVec(dir, -1)

	// 4 side faces
	m.addQuad(a0, a1, b1, b0, negV, mwmlVec2(0, 0), mwmlVec2(w, 0), mwmlVec2(w, length), mwmlVec2(0, length))
	m.addQuad(a1, a2, b2, b1, u, mwmlVec2(0, 0), mwmlVec2(h, 0), mwmlVec2(h, length), mwmlVec2(0, length))
	m.addQuad(a2, a3, b3, b2, v, mwmlVec2(0, 0), mwmlVec2(w, 0), mwmlVec2(w, length), mwmlVec2(0, length))
	m.addQuad(a3, a0, b0, b3, negU, mwmlVec2(0, 0), mwmlVec2(h, 0), mwmlVec2(h, length), mwmlVec2(0, length))
	// End caps
	m.addQuad(a3, a2, a1, a0, negD, mwmlVec2(0, 0), mwmlVec2(w, 0), mwmlVec2(w, h), mwmlVec2(0, h))
	m.addQuad(b0, b1, b2, b3, dir, mwmlVec2(0, 0), mwmlVec2(w, 0), mwmlVec2(w, h), mwmlVec2(0, h))
}

// mwmlAddCylinder adds a cylinder or frustum from p0 (radius r0) to p1 (radius r1).
func mwmlAddCylinder(m *mwmlSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 8
	}
	diff := mwmlSub(p1, p0)
	length := math.Sqrt(float64(diff.X)*float64(diff.X) + float64(diff.Y)*float64(diff.Y) + float64(diff.Z)*float64(diff.Z))
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dir := mwmlNormalize(diff)
	u, v := mwmlOrthonormalBasis(dir)

	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	radNormals := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mwmlAdd(mwmlScaleVec(u, ca), mwmlScaleVec(v, sa))
		radNormals[i] = mwmlNormalize(radial)
		ring0[i] = mwmlAdd(p0, mwmlScaleVec(radial, r0))
		ring1[i] = mwmlAdd(p1, mwmlScaleVec(radial, r1))
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		n := mwmlNormalize(mwmlAdd(radNormals[i], radNormals[ni]))
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addQuad(ring0[i], ring0[ni], ring1[ni], ring1[i], n,
			mwmlVec2(u0, 0), mwmlVec2(u1, 0), mwmlVec2(u1, length), mwmlVec2(u0, length))
	}

	if cap0 && r0 > 0 {
		n0 := mwmlScaleVec(dir, -1)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(p0, ring0[ni], ring0[i], n0, mwmlVec2(0.5, 0.5), mwmlVec2(1, 0.5), mwmlVec2(0.5, 1))
		}
	}
	if cap1 && r1 > 0 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(p1, ring1[i], ring1[ni], dir, mwmlVec2(0.5, 0.5), mwmlVec2(1, 0.5), mwmlVec2(0.5, 1))
		}
	}
}

// mwmlAddRing adds a flat hollow wheel shroud ring centered at c with normal along +X.
func mwmlAddRingX(m *mwmlSubmesh, cx, cy, cz, innerR, outerR, thickness, angleRad float64, segs int) {
	if segs < 6 || outerR <= innerR || thickness <= 0 {
		return
	}
	hx := thickness * 0.5
	for i := 0; i < segs; i++ {
		a0 := angleRad + 2.0*math.Pi*float64(i)/float64(segs)
		a1 := angleRad + 2.0*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// 8 corners of ring segment
		in0L := mwmlVec3(cx-hx, cy+s0*innerR, cz+c0*innerR)
		in1L := mwmlVec3(cx-hx, cy+s1*innerR, cz+c1*innerR)
		out0L := mwmlVec3(cx-hx, cy+s0*outerR, cz+c0*outerR)
		out1L := mwmlVec3(cx-hx, cy+s1*outerR, cz+c1*outerR)

		in0R := mwmlVec3(cx+hx, cy+s0*innerR, cz+c0*innerR)
		in1R := mwmlVec3(cx+hx, cy+s1*innerR, cz+c1*innerR)
		out0R := mwmlVec3(cx+hx, cy+s0*outerR, cz+c0*outerR)
		out1R := mwmlVec3(cx+hx, cy+s1*outerR, cz+c1*outerR)

		midA := (a0 + a1) * 0.5
		nOut := mwmlNormalize(mwmlVec3(0, math.Sin(midA), math.Cos(midA)))
		nIn := mwmlScaleVec(nOut, -1)

		// +X face
		m.addQuad(in0R, in1R, out1R, out0R, mwmlVec3(1, 0, 0),
			mwmlVec2(0, 0), mwmlVec2(0, 1), mwmlVec2(1, 1), mwmlVec2(1, 0))
		// -X face
		m.addQuad(in1L, in0L, out0L, out1L, mwmlVec3(-1, 0, 0),
			mwmlVec2(0, 0), mwmlVec2(0, 1), mwmlVec2(1, 1), mwmlVec2(1, 0))
		// Outer rim
		m.addQuad(out0L, out0R, out1R, out1L, nOut,
			mwmlVec2(0, 0), mwmlVec2(0, 1), mwmlVec2(1, 1), mwmlVec2(1, 0))
		// Inner rim
		m.addQuad(in0R, in0L, in1L, in1R, nIn,
			mwmlVec2(0, 0), mwmlVec2(0, 1), mwmlVec2(1, 1), mwmlVec2(1, 0))
	}
}

// mwmlGroups holds the multi-material submesh buckets for a watermill.
type mwmlGroups struct {
	stone   *mwmlSubmesh
	plaster *mwmlSubmesh
	timber  *mwmlSubmesh
	roof    *mwmlSubmesh
	wheel   *mwmlSubmesh
	iron    *mwmlSubmesh
	flume   *mwmlSubmesh
	window  *mwmlSubmesh
	sacks   *mwmlSubmesh
}

func mwmlNewGroups() *mwmlGroups {
	return &mwmlGroups{
		stone:   &mwmlSubmesh{},
		plaster: &mwmlSubmesh{},
		timber:  &mwmlSubmesh{},
		roof:    &mwmlSubmesh{},
		wheel:   &mwmlSubmesh{},
		iron:    &mwmlSubmesh{},
		flume:   &mwmlSubmesh{},
		window:  &mwmlSubmesh{},
		sacks:   &mwmlSubmesh{},
	}
}

func mwmlHexToLinear(hex string) [3]float32 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float32{0.5, 0.5, 0.5}
	}
	hexVal := func(b byte) int {
		switch {
		case b >= '0' && b <= '9':
			return int(b - '0')
		case b >= 'a' && b <= 'f':
			return int(b-'a') + 10
		case b >= 'A' && b <= 'F':
			return int(b-'A') + 10
		default:
			return 0
		}
	}
	toLin := func(hi, lo byte) float32 {
		v := float64(hexVal(hi)*16+hexVal(lo)) / 255.0
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return [3]float32{toLin(s[0], s[1]), toLin(s[2], s[3]), toLin(s[4], s[5])}
}

func mwmlColor(hex string) math3d.Vec4 {
	c := mwmlHexToLinear(hex)
	return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1}
}

type mwmlPalette struct {
	stone   scenemodel.Material
	plaster scenemodel.Material
	timber  scenemodel.Material
	roof    scenemodel.Material
	wheel   scenemodel.Material
	iron    scenemodel.Material
	flume   scenemodel.Material
	window  scenemodel.Material
	sacks   scenemodel.Material
}

func mwmlBuildPalette(finish string) mwmlPalette {
	var (
		stoneHex   = "#7A746B"
		plasterHex = "#E4DAC6"
		timberHex  = "#4A3321"
		roofHex    = "#6D3A28"
		wheelHex   = "#3E2B1C"
		ironHex    = "#35393E"
		flumeHex   = "#5A4632"
		windowHex  = "#F5C26B"
		sacksHex   = "#C2A87E"

		roofRough   float32 = 0.82
		plasterRgh  float32 = 0.88
		windowEmiss float32 = 0.85
	)

	switch finish {
	case "stone":
		stoneHex = "#6E7072"
		plasterHex = "#8A8882"
		timberHex = "#3F2E20"
		roofHex = "#48525C"
		wheelHex = "#362518"
		flumeHex = "#4E4133"
		roofRough = 0.78
		plasterRgh = 0.90
	case "frontier":
		stoneHex = "#787066"
		plasterHex = "#8C643E"
		timberHex = "#5A3C22"
		roofHex = "#5B432F"
		wheelHex = "#46301D"
		flumeHex = "#634A30"
		plasterRgh = 0.84
	case "japanese":
		stoneHex = "#666A6E"
		plasterHex = "#EAE4D3"
		timberHex = "#352218"
		roofHex = "#2E353D"
		wheelHex = "#6F5A34"
		flumeHex = "#54412D"
		windowHex = "#F7D99B"
		roofRough = 0.58
	case "mossy":
		stoneHex = "#5D6656"
		plasterHex = "#7B7F6E"
		timberHex = "#3A3228"
		roofHex = "#4C473C"
		wheelHex = "#2F2B21"
		flumeHex = "#444938"
		windowHex = "#363A38"
		windowEmiss = 0.0
	}

	winCol := mwmlColor(windowHex)
	var winEmiss math3d.Vec3
	if windowEmiss > 0 {
		winEmiss = math3d.Vec3{
			X: winCol.X * windowEmiss,
			Y: winCol.Y * windowEmiss,
			Z: winCol.Z * windowEmiss,
		}
	}

	return mwmlPalette{
		stone: scenemodel.Material{
			Name:      "watermill_stone",
			BaseColor: mwmlColor(stoneHex),
			Roughness: 0.92,
			Metallic:  0.0,
		},
		plaster: scenemodel.Material{
			Name:      "watermill_plaster",
			BaseColor: mwmlColor(plasterHex),
			Roughness: plasterRgh,
			Metallic:  0.0,
		},
		timber: scenemodel.Material{
			Name:      "watermill_timber",
			BaseColor: mwmlColor(timberHex),
			Roughness: 0.84,
			Metallic:  0.0,
		},
		roof: scenemodel.Material{
			Name:        "watermill_roof",
			DoubleSided: true,
			BaseColor:   mwmlColor(roofHex),
			Roughness:   roofRough,
			Metallic:    0.04,
		},
		wheel: scenemodel.Material{
			Name:      "watermill_wheel",
			BaseColor: mwmlColor(wheelHex),
			Roughness: 0.72,
			Metallic:  0.0,
		},
		iron: scenemodel.Material{
			Name:      "watermill_iron",
			BaseColor: mwmlColor(ironHex),
			Roughness: 0.44,
			Metallic:  0.82,
		},
		flume: scenemodel.Material{
			Name:      "watermill_flume",
			BaseColor: mwmlColor(flumeHex),
			Roughness: 0.76,
			Metallic:  0.0,
		},
		window: scenemodel.Material{
			Name:      "watermill_window",
			BaseColor: winCol,
			Emissive:  winEmiss,
			Roughness: 0.24,
			Metallic:  0.05,
		},
		sacks: scenemodel.Material{
			Name:      "watermill_sacks",
			BaseColor: mwmlColor(sacksHex),
			Roughness: 0.95,
			Metallic:  0.0,
		},
	}
}

// mwmlAddGableRoof builds a pitched gable roof with ridge along the Z axis.
func mwmlAddGableRoof(g *mwmlGroups, cx, baseY, cz, width, depth, ridgeH, overhangX, overhangZ, thickness float64, gableMat *mwmlSubmesh) {
	halfW := width * 0.5
	halfD := depth * 0.5
	totHalfW := halfW + overhangX
	totHalfD := halfD + overhangZ

	slopeLen := math.Hypot(totHalfW, ridgeH)
	// Slope angle from horizontal
	nx := ridgeH / slopeLen
	ny := totHalfW / slopeLen

	// Helper to add one roof slope slab
	addSlope := func(sign float64) {
		eaveX := cx + sign*totHalfW
		eaveY := baseY - overhangX*(ridgeH/halfW)
		ridgeX := cx
		ridgeY := baseY + ridgeH

		nTop := mwmlNormalize(mwmlVec3(sign*nx, ny, 0))
		off := mwmlScaleVec(nTop, thickness)

		z0, z1 := cz-totHalfD, cz+totHalfD

		pE0 := mwmlVec3(eaveX, eaveY, z0)
		pE1 := mwmlVec3(eaveX, eaveY, z1)
		pR0 := mwmlVec3(ridgeX, ridgeY, z0)
		pR1 := mwmlVec3(ridgeX, ridgeY, z1)

		tE0 := mwmlAdd(pE0, off)
		tE1 := mwmlAdd(pE1, off)
		tR0 := mwmlAdd(pR0, off)
		tR1 := mwmlAdd(pR1, off)

		nBot := mwmlScaleVec(nTop, -1)
		if sign > 0 {
			// Top surface (+X slope)
			g.roof.addQuad(tR0, tR1, tE1, tE0, nTop, mwmlVec2(0, 0), mwmlVec2(depth, 0), mwmlVec2(depth, slopeLen), mwmlVec2(0, slopeLen))
			// Bottom surface
			g.roof.addQuad(pE0, pE1, pR1, pR0, nBot, mwmlVec2(0, 0), mwmlVec2(depth, 0), mwmlVec2(depth, slopeLen), mwmlVec2(0, slopeLen))
			// Eave fascia
			nEave := mwmlNormalize(mwmlVec3(ny, -nx, 0))
			g.timber.addQuad(pE1, pE0, tE0, tE1, nEave, mwmlVec2(0, 0), mwmlVec2(0, depth), mwmlVec2(thickness, depth), mwmlVec2(thickness, 0))
			// Front (+Z) bargeboard edge
			g.timber.addQuad(pR1, pE1, tE1, tR1, mwmlVec3(0, 0, 1), mwmlVec2(0, 0), mwmlVec2(slopeLen, 0), mwmlVec2(slopeLen, thickness), mwmlVec2(0, thickness))
			// Back (-Z) bargeboard edge
			g.timber.addQuad(pE0, pR0, tR0, tE0, mwmlVec3(0, 0, -1), mwmlVec2(0, 0), mwmlVec2(slopeLen, 0), mwmlVec2(slopeLen, thickness), mwmlVec2(0, thickness))
		} else {
			// Top surface (-X slope)
			g.roof.addQuad(tE0, tE1, tR1, tR0, nTop, mwmlVec2(0, 0), mwmlVec2(depth, 0), mwmlVec2(depth, slopeLen), mwmlVec2(0, slopeLen))
			// Bottom surface
			g.roof.addQuad(pR0, pR1, pE1, pE0, nBot, mwmlVec2(0, 0), mwmlVec2(depth, 0), mwmlVec2(depth, slopeLen), mwmlVec2(0, slopeLen))
			// Eave fascia
			nEave := mwmlNormalize(mwmlVec3(-ny, -nx, 0))
			g.timber.addQuad(pE0, pE1, tE1, tE0, nEave, mwmlVec2(0, 0), mwmlVec2(0, depth), mwmlVec2(thickness, depth), mwmlVec2(thickness, 0))
			// Front (+Z) bargeboard edge
			g.timber.addQuad(pE1, pR1, tR1, tE1, mwmlVec3(0, 0, 1), mwmlVec2(0, 0), mwmlVec2(slopeLen, 0), mwmlVec2(slopeLen, thickness), mwmlVec2(0, thickness))
			// Back (-Z) bargeboard edge
			g.timber.addQuad(pR0, pE0, tE0, tR0, mwmlVec3(0, 0, -1), mwmlVec2(0, 0), mwmlVec2(slopeLen, 0), mwmlVec2(slopeLen, thickness), mwmlVec2(0, thickness))
		}
	}

	addSlope(1)
	addSlope(-1)

	// Ridge cap beam
	mwmlAddBox(g.roof, cx, baseY+ridgeH+thickness*0.9, cz, thickness*1.4, thickness*1.2, depth+overhangZ*2+0.06)

	// Gable infill triangles at +Z and -Z
	if gableMat != nil {
		gzFront := cz + halfD
		gzBack := cz - halfD
		gableMat.addTri(
			mwmlVec3(cx-halfW, baseY, gzFront),
			mwmlVec3(cx+halfW, baseY, gzFront),
			mwmlVec3(cx, baseY+ridgeH, gzFront),
			mwmlVec3(0, 0, 1),
			mwmlVec2(0, 0), mwmlVec2(width, 0), mwmlVec2(halfW, ridgeH),
		)
		gableMat.addTri(
			mwmlVec3(cx+halfW, baseY, gzBack),
			mwmlVec3(cx-halfW, baseY, gzBack),
			mwmlVec3(cx, baseY+ridgeH, gzBack),
			mwmlVec3(0, 0, -1),
			mwmlVec2(0, 0), mwmlVec2(width, 0), mwmlVec2(halfW, ridgeH),
		)
	}
}

// mwmlAddCurvedJapaneseRoof builds a concave curved tiled roof with upturned eaves.
func mwmlAddCurvedJapaneseRoof(g *mwmlGroups, cx, baseY, cz, width, depth, ridgeH, overhangX, overhangZ, thickness float64) {
	halfW := width * 0.5
	halfD := depth * 0.5
	totHalfW := halfW + overhangX
	totHalfD := halfD + overhangZ
	steps := 7

	// Curved profile y(t) for t in [0..1] from ridge to eave (concave sweep)
	profile := func(t float64) (xOff, yOff float64) {
		xOff = t * totHalfW
		// Steep near ridge, flattening and gently lifting at eave
		yOff = ridgeH * math.Pow(1.0-t, 1.55)
		if t > 0.78 {
			u := (t - 0.78) / 0.22
			yOff += 0.14 * u * u
		}
		return xOff, yOff
	}

	z0, z1 := cz-totHalfD, cz+totHalfD
	for _, sign := range []float64{1, -1} {
		for i := 0; i < steps; i++ {
			t0 := float64(i) / float64(steps)
			t1 := float64(i+1) / float64(steps)
			x0, y0 := profile(t0)
			x1, y1 := profile(t1)

			p0a := mwmlVec3(cx+sign*x0, baseY+y0, z0)
			p0b := mwmlVec3(cx+sign*x0, baseY+y0, z1)
			p1a := mwmlVec3(cx+sign*x1, baseY+y1, z0)
			p1b := mwmlVec3(cx+sign*x1, baseY+y1, z1)

			dx := (x1 - x0) * sign
			dy := y1 - y0
			var nTop math3d.Vec3
			if sign > 0 {
				nTop = mwmlNormalize(mwmlVec3(-dy, dx, 0))
			} else {
				nTop = mwmlNormalize(mwmlVec3(dy, -dx, 0))
			}
			off := mwmlScaleVec(nTop, thickness)

			t0a := mwmlAdd(p0a, off)
			t0b := mwmlAdd(p0b, off)
			t1a := mwmlAdd(p1a, off)
			t1b := mwmlAdd(p1b, off)

			nBot := mwmlScaleVec(nTop, -1)
			if sign > 0 {
				g.roof.addQuad(t0a, t0b, t1b, t1a, nTop, mwmlVec2(0, t0), mwmlVec2(depth, t0), mwmlVec2(depth, t1), mwmlVec2(0, t1))
				g.roof.addQuad(p1a, p1b, p0b, p0a, nBot, mwmlVec2(0, t0), mwmlVec2(depth, t0), mwmlVec2(depth, t1), mwmlVec2(0, t1))
				g.timber.addQuad(p0b, p1b, t1b, t0b, mwmlVec3(0, 0, 1), mwmlVec2(0, 0), mwmlVec2(1, 0), mwmlVec2(1, 1), mwmlVec2(0, 1))
				g.timber.addQuad(p1a, p0a, t0a, t1a, mwmlVec3(0, 0, -1), mwmlVec2(0, 0), mwmlVec2(1, 0), mwmlVec2(1, 1), mwmlVec2(0, 1))
			} else {
				g.roof.addQuad(t1a, t1b, t0b, t0a, nTop, mwmlVec2(0, t0), mwmlVec2(depth, t0), mwmlVec2(depth, t1), mwmlVec2(0, t1))
				g.roof.addQuad(p0a, p0b, p1b, p1a, nBot, mwmlVec2(0, t0), mwmlVec2(depth, t0), mwmlVec2(depth, t1), mwmlVec2(0, t1))
				g.timber.addQuad(p1b, p0b, t0b, t1b, mwmlVec3(0, 0, 1), mwmlVec2(0, 0), mwmlVec2(1, 0), mwmlVec2(1, 1), mwmlVec2(0, 1))
				g.timber.addQuad(p0a, p1a, t1a, t0a, mwmlVec3(0, 0, -1), mwmlVec2(0, 0), mwmlVec2(1, 0), mwmlVec2(1, 1), mwmlVec2(0, 1))
			}
		}
	}

	// Ornate ridge beam with upturned finial caps
	mwmlAddBox(g.roof, cx, baseY+ridgeH+thickness*1.2, cz, 0.34, 0.28, depth+overhangZ*2+0.25)
	mwmlAddBox(g.roof, cx, baseY+ridgeH+thickness*1.65, cz+totHalfD+0.05, 0.38, 0.22, 0.28)
	mwmlAddBox(g.roof, cx, baseY+ridgeH+thickness*1.65, cz-totHalfD-0.05, 0.38, 0.22, 0.28)

	// Gable infill
	g.plaster.addTri(
		mwmlVec3(cx-halfW, baseY, cz+halfD),
		mwmlVec3(cx+halfW, baseY, cz+halfD),
		mwmlVec3(cx, baseY+ridgeH*0.92, cz+halfD),
		mwmlVec3(0, 0, 1),
		mwmlVec2(0, 0), mwmlVec2(width, 0), mwmlVec2(halfW, ridgeH),
	)
	g.plaster.addTri(
		mwmlVec3(cx+halfW, baseY, cz-halfD),
		mwmlVec3(cx-halfW, baseY, cz-halfD),
		mwmlVec3(cx, baseY+ridgeH*0.92, cz-halfD),
		mwmlVec3(0, 0, -1),
		mwmlVec2(0, 0), mwmlVec2(width, 0), mwmlVec2(halfW, ridgeH),
	)
}

// mwmlAddWaterwheel builds a detailed rotating spoked wooden or bamboo waterwheel mounted with axle along X.
func mwmlAddWaterwheel(g *mwmlGroups, cx, cy, cz, radius, wheelW, axleInnerX, angleDeg float64, spokes, buckets int, bamboo, ruined bool, rng *mwmlRNG) {
	angleRad := angleDeg * math.Pi / 180.0
	halfW := wheelW * 0.5
	rimThick := 0.10
	shroudOuter := radius
	shroudInner := radius * 0.78

	// Iron axle shaft extending from inside the mill wall past the wheel hub
	outerTipX := cx + halfW + 0.32
	if axleInnerX > cx {
		outerTipX = cx - halfW - 0.32
	}
	mwmlAddCylinder(g.iron, mwmlVec3(axleInnerX, cy, cz), mwmlVec3(outerTipX, cy, cz), 0.14, 0.14, 12, true, true)

	// Heavy wooden hub drum + iron clamping bands
	mwmlAddCylinder(g.wheel, mwmlVec3(cx-halfW-0.06, cy, cz), mwmlVec3(cx+halfW+0.06, cy, cz), 0.34, 0.34, 14, true, true)
	mwmlAddCylinder(g.iron, mwmlVec3(cx-halfW-0.08, cy, cz), mwmlVec3(cx-halfW+0.02, cy, cz), 0.36, 0.36, 14, true, true)
	mwmlAddCylinder(g.iron, mwmlVec3(cx+halfW-0.02, cy, cz), mwmlVec3(cx+halfW+0.08, cy, cz), 0.36, 0.36, 14, true, true)

	// Dual shroud rings
	mwmlAddRingX(g.wheel, cx-halfW+rimThick*0.5, cy, cz, shroudInner, shroudOuter, rimThick, angleRad, 24)
	mwmlAddRingX(g.wheel, cx+halfW-rimThick*0.5, cy, cz, shroudInner, shroudOuter, rimThick, angleRad, 24)

	// Iron rim reinforcement bands on outer circumference
	if !bamboo {
		mwmlAddRingX(g.iron, cx-halfW+rimThick*0.5, cy, cz, shroudOuter-0.03, shroudOuter+0.02, rimThick*0.65, angleRad, 24)
		mwmlAddRingX(g.iron, cx+halfW-rimThick*0.5, cy, cz, shroudOuter-0.03, shroudOuter+0.02, rimThick*0.65, angleRad, 24)
	}

	// Radial spokes on both sides of the wheel
	for i := 0; i < spokes; i++ {
		if ruined && rng.float64() < 0.22 {
			continue
		}
		a := angleRad + 2.0*math.Pi*float64(i)/float64(spokes)
		dy := math.Sin(a)
		dz := math.Cos(a)
		spLen := shroudOuter * 0.94
		if ruined && rng.float64() < 0.25 {
			spLen *= rng.rangeFloat(0.45, 0.78)
		}
		for _, sx := range []float64{cx - halfW + rimThick*0.5, cx + halfW - rimThick*0.5} {
			p0 := mwmlVec3(sx, cy+dy*0.26, cz+dz*0.26)
			p1 := mwmlVec3(sx, cy+dy*spLen, cz+dz*spLen)
			mwmlAddBeam(g.wheel, p0, p1, 0.11, 0.11)
		}
	}

	// Angled paddles / buckets around the rim
	for i := 0; i < buckets; i++ {
		if ruined && rng.float64() < 0.38 {
			continue
		}
		a := angleRad + 2.0*math.Pi*float64(i)/float64(buckets)
		tilt := 0.26
		if ruined {
			tilt += rng.rangeFloat(-0.22, 0.22)
		}
		rIn := shroudInner * 1.02
		rOut := shroudOuter * 1.04
		y0 := cy + math.Sin(a)*rIn
		z0 := cz + math.Cos(a)*rIn
		y1 := cy + math.Sin(a+tilt)*rOut
		z1 := cz + math.Cos(a+tilt)*rOut

		p0 := mwmlVec3(cx-halfW+0.04, (y0+y1)*0.5, (z0+z1)*0.5)
		p1 := mwmlVec3(cx+halfW-0.04, (y0+y1)*0.5, (z0+z1)*0.5)
		if bamboo {
			mwmlAddCylinder(g.wheel, p0, p1, 0.085, 0.085, 8, true, true)
		} else {
			// Paddle plank oriented along the bucket tangent
			mwmlAddBeam(g.wheel, p0, p1, 0.055, (rOut-rIn)*1.05)
		}
	}
}

// mwmlAddMillraceTrough builds the stone-walled water channel underneath a side waterwheel.
func mwmlAddMillraceTrough(g *mwmlGroups, cx, baseY, cz, width, length, wallH float64) {
	halfW := width * 0.5
	wallT := 0.34
	// Stone floor bed
	mwmlAddBox(g.stone, cx, baseY+0.12, cz, width+wallT*2, 0.24, length)
	// Outer and inner stone race walls
	mwmlAddBox(g.stone, cx+halfW+wallT*0.5, baseY+wallH*0.5, cz, wallT, wallH, length)
	mwmlAddBox(g.stone, cx-halfW-wallT*0.5, baseY+wallH*0.5, cz, wallT, wallH, length)
	// Coping stones along the outer wall
	mwmlAddBox(g.stone, cx+halfW+wallT*0.5, baseY+wallH+0.06, cz, wallT+0.08, 0.12, length+0.08)
}

// mwmlAddFlume builds an elevated wooden aqueduct trough on trestle bents feeding the waterwheel.
func mwmlAddFlume(g *mwmlGroups, wheelX, wheelTopY, wheelZ, length float64, ruined bool) {
	troughW := 0.72
	troughH := 0.44
	wallT := 0.07
	startZ := wheelZ - length
	endZ := wheelZ + 0.35
	midZ := (startZ + endZ) * 0.5
	totLen := endZ - startZ
	yFloor := wheelTopY + 0.18

	// Bottom plank bed and side walls of U-trough
	mwmlAddBox(g.flume, wheelX, yFloor, midZ, troughW, wallT, totLen)
	mwmlAddBox(g.flume, wheelX-troughW*0.5+wallT*0.5, yFloor+troughH*0.5, midZ, wallT, troughH, totLen)
	mwmlAddBox(g.flume, wheelX+troughW*0.5-wallT*0.5, yFloor+troughH*0.5, midZ, wallT, troughH, totLen)

	// Cross yoke ties every ~1.2m
	bents := 3
	if ruined {
		bents = 2
	}
	for i := 0; i < bents; i++ {
		t := float64(i) / float64(bents)
		bz := startZ + 0.4 + t*(totLen-1.1)
		// Top yoke tie
		mwmlAddBox(g.timber, wheelX, yFloor+troughH+0.04, bz, troughW+0.14, 0.07, 0.09)
		// Underside crossbeam
		mwmlAddBox(g.timber, wheelX, yFloor-0.12, bz, troughW+0.26, 0.14, 0.14)
		// Splayed A-frame trestle legs down to ground y=0
		mwmlAddBeam(g.timber, mwmlVec3(wheelX-troughW*0.42, yFloor-0.14, bz), mwmlVec3(wheelX-troughW*0.78, 0, bz), 0.14, 0.14)
		mwmlAddBeam(g.timber, mwmlVec3(wheelX+troughW*0.42, yFloor-0.14, bz), mwmlVec3(wheelX+troughW*0.78, 0, bz), 0.14, 0.14)
		// Horizontal mid-brace
		mwmlAddBox(g.timber, wheelX, yFloor*0.48, bz, troughW*1.25, 0.10, 0.10)
		// Stone footing pads
		mwmlAddBox(g.stone, wheelX-troughW*0.78, 0.12, bz, 0.30, 0.24, 0.30)
		mwmlAddBox(g.stone, wheelX+troughW*0.78, 0.12, bz, 0.30, 0.24, 0.30)
	}
}

// mwmlAddSacksAndMillstone places stacked burlap flour sacks and a leaning stone millstone near the entrance.
func mwmlAddSacksAndMillstone(g *mwmlGroups, x, baseY, z float64, rng *mwmlRNG) {
	// Stack of 5 plump grain/flour sacks
	sackPos := [][4]float64{
		{x - 0.35, baseY, z + 0.18, 0.24},
		{x + 0.08, baseY, z + 0.22, 0.25},
		{x - 0.14, baseY, z - 0.18, 0.24},
		{x - 0.16, baseY + 0.56, z + 0.12, 0.22},
		{x + 0.42, baseY, z - 0.06, 0.22},
	}
	for _, sp := range sackPos {
		sx := sp[0] + rng.rangeFloat(-0.03, 0.03)
		sy := sp[1]
		sz := sp[2] + rng.rangeFloat(-0.03, 0.03)
		rad := sp[3]
		h := rad * 2.5
		// Lower belly
		mwmlAddCylinder(g.sacks, mwmlVec3(sx, sy, sz), mwmlVec3(sx, sy+h*0.45, sz), rad*0.92, rad*1.08, 10, true, false)
		// Upper taper
		mwmlAddCylinder(g.sacks, mwmlVec3(sx, sy+h*0.45, sz), mwmlVec3(sx, sy+h*0.86, sz), rad*1.08, rad*0.45, 10, false, true)
		// Tied neck ruffle
		mwmlAddCylinder(g.sacks, mwmlVec3(sx, sy+h*0.86, sz), mwmlVec3(sx, sy+h, sz), rad*0.35, rad*0.58, 8, false, true)
		// Cordage tie band
		mwmlAddCylinder(g.timber, mwmlVec3(sx, sy+h*0.83, sz), mwmlVec3(sx, sy+h*0.88, sz), rad*0.48, rad*0.48, 8, false, false)
	}

	// Leaning carved millstone disc
	msX := x + 1.05
	msY := baseY + 0.52
	msZ := z - 0.28
	mwmlAddCylinder(g.stone, mwmlVec3(msX, msY, msZ-0.11), mwmlVec3(msX, msY+0.04, msZ+0.11), 0.52, 0.52, 18, true, true)
	// Iron rynd/hub in the eye of the millstone
	mwmlAddCylinder(g.iron, mwmlVec3(msX, msY, msZ-0.12), mwmlVec3(msX, msY+0.04, msZ+0.12), 0.11, 0.11, 8, true, true)
}

// mwmlAddWindow adds a framed cottage window with muntin crossbars on a Z-facing or X-facing wall.
func mwmlAddWindow(g *mwmlGroups, cx, cy, cz, w, h float64, facing string) {
	frameT := 0.08
	depth := 0.10
	switch facing {
	case "+z", "-z":
		sign := 1.0
		if facing == "-z" {
			sign = -1.0
		}
		mwmlAddBox(g.window, cx, cy, cz+sign*0.02, w-frameT, h-frameT, 0.04)
		// Outer frame
		mwmlAddBox(g.timber, cx, cy+h*0.5, cz+sign*depth*0.4, w+frameT, frameT, depth)
		mwmlAddBox(g.timber, cx, cy-h*0.5, cz+sign*depth*0.5, w+frameT*1.6, frameT*1.2, depth*1.3)
		mwmlAddBox(g.timber, cx-w*0.5, cy, cz+sign*depth*0.4, frameT, h, depth)
		mwmlAddBox(g.timber, cx+w*0.5, cy, cz+sign*depth*0.4, frameT, h, depth)
		// Cross muntins
		mwmlAddBox(g.timber, cx, cy, cz+sign*depth*0.45, 0.04, h-frameT, 0.05)
		mwmlAddBox(g.timber, cx, cy, cz+sign*depth*0.45, w-frameT, 0.04, 0.05)
	case "+x", "-x":
		sign := 1.0
		if facing == "-x" {
			sign = -1.0
		}
		mwmlAddBox(g.window, cx+sign*0.02, cy, cz, 0.04, h-frameT, w-frameT)
		mwmlAddBox(g.timber, cx+sign*depth*0.4, cy+h*0.5, cz, depth, frameT, w+frameT)
		mwmlAddBox(g.timber, cx+sign*depth*0.5, cy-h*0.5, cz, depth*1.3, frameT*1.2, w+frameT*1.6)
		mwmlAddBox(g.timber, cx+sign*depth*0.4, cy, cz-w*0.5, depth, h, frameT)
		mwmlAddBox(g.timber, cx+sign*depth*0.4, cy, cz+w*0.5, depth, h, frameT)
		mwmlAddBox(g.timber, cx+sign*depth*0.45, cy, cz, 0.05, h-frameT, 0.04)
		mwmlAddBox(g.timber, cx+sign*depth*0.45, cy, cz, 0.05, 0.04, w-frameT)
	}
}

// mwmlAddDoor adds a heavy planked wooden door with stone threshold and iron strap hinges on the +Z face.
func mwmlAddDoor(g *mwmlGroups, cx, baseY, z, w, h float64) {
	// Stone threshold step
	mwmlAddBox(g.stone, cx, baseY+0.09, z+0.26, w+0.44, 0.18, 0.56)
	// Door leaf
	mwmlAddBox(g.timber, cx, baseY+h*0.5+0.12, z+0.03, w, h, 0.09)
	// Heavy timber doorframe
	mwmlAddBox(g.timber, cx-w*0.5-0.06, baseY+h*0.5+0.12, z+0.06, 0.12, h+0.12, 0.16)
	mwmlAddBox(g.timber, cx+w*0.5+0.06, baseY+h*0.5+0.12, z+0.06, 0.12, h+0.12, 0.16)
	mwmlAddBox(g.timber, cx, baseY+h+0.18, z+0.07, w+0.30, 0.14, 0.18)
	// Iron strap hinges and ring handle
	mwmlAddBox(g.iron, cx-w*0.26, baseY+h*0.76+0.12, z+0.085, w*0.46, 0.06, 0.03)
	mwmlAddBox(g.iron, cx-w*0.26, baseY+h*0.28+0.12, z+0.085, w*0.46, 0.06, 0.03)
	mwmlAddBox(g.iron, cx+w*0.32, baseY+h*0.50+0.12, z+0.10, 0.07, 0.12, 0.06)
}

// mwmlAddDormerHoist builds a grain-hoist gable dormer with projecting pulley beam and hanging hook.
func mwmlAddDormerHoist(g *mwmlGroups, cx, baseY, zFront, w, h float64) {
	// Dormer box & loft hatch
	mwmlAddBox(g.plaster, cx, baseY+h*0.45, zFront-0.45, w, h*0.9, 1.1)
	mwmlAddBox(g.timber, cx, baseY+h*0.42, zFront+0.12, w*0.64, h*0.72, 0.08)
	// Small gable cap over dormer
	mwmlAddGableRoof(g, cx, baseY+h*0.9, zFront-0.35, w+0.14, 1.3, 0.65, 0.18, 0.25, 0.10, g.plaster)
	// Projecting hoist beam
	beamY := baseY + h*0.9 + 0.24
	mwmlAddBox(g.timber, cx, beamY, zFront+0.55, 0.16, 0.16, 1.55)
	// Iron pulley wheel & hanging rope/hook
	mwmlAddCylinder(g.iron, mwmlVec3(cx-0.05, beamY-0.18, zFront+1.18), mwmlVec3(cx+0.05, beamY-0.18, zFront+1.18), 0.13, 0.13, 12, true, true)
	mwmlAddCylinder(g.sacks, mwmlVec3(cx, beamY-0.28, zFront+1.18), mwmlVec3(cx, beamY-1.35, zFront+1.18), 0.025, 0.025, 6, true, true)
	mwmlAddBox(g.iron, cx, beamY-1.42, zFront+1.18, 0.08, 0.14, 0.08)
}

// mwmlAddHalfTimberFraming adds dark timber posts, sill/plate beams, and diagonal braces around a story box.
func mwmlAddHalfTimberFraming(g *mwmlGroups, cx, baseY, cz, w, h, d float64) {
	hw, hd := w*0.5, d*0.5
	t := 0.14
	out := 0.03

	// Corner posts
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mwmlAddBox(g.timber, cx+sx*(hw+out), baseY+h*0.5, cz+sz*(hd+out), t, h+0.04, t)
		}
	}
	// Horizontal sill and top wall plates
	for _, y := range []float64{baseY + t*0.5, baseY + h - t*0.5} {
		mwmlAddBox(g.timber, cx, y, cz+hd+out, w+t, t, t)
		mwmlAddBox(g.timber, cx, y, cz-hd-out, w+t, t, t)
		mwmlAddBox(g.timber, cx+hw+out, y, cz, t, t, d+t)
		mwmlAddBox(g.timber, cx-hw-out, y, cz, t, t, d+t)
	}
	// Intermediate vertical studs and diagonal braces on front & back walls
	for _, sz := range []float64{-1, 1} {
		wz := cz + sz*(hd+out)
		for _, frac := range []float64{-0.33, 0.33} {
			mwmlAddBox(g.timber, cx+frac*w, baseY+h*0.5, wz, t*0.82, h, t*0.82)
		}
		// Corner diagonal braces
		mwmlAddBeam(g.timber, mwmlVec3(cx-hw, baseY+0.12, wz), mwmlVec3(cx-hw+0.85, baseY+h-0.12, wz), t*0.72, t*0.72)
		mwmlAddBeam(g.timber, mwmlVec3(cx+hw, baseY+0.12, wz), mwmlVec3(cx+hw-0.85, baseY+h-0.12, wz), t*0.72, t*0.72)
	}
	// Intermediate studs on side walls
	for _, sx := range []float64{-1, 1} {
		wx := cx + sx*(hw+out)
		for _, frac := range []float64{-0.33, 0.0, 0.33} {
			mwmlAddBox(g.timber, wx, baseY+h*0.5, cz+frac*d, t*0.82, h, t*0.82)
		}
	}
}

// mwmlAddChimney builds a fieldstone chimney stack with stepped cap.
func mwmlAddChimney(g *mwmlGroups, cx, baseY, cz, height float64) {
	mwmlAddBox(g.stone, cx, baseY+height*0.5, cz, 0.84, height, 0.84)
	mwmlAddBox(g.stone, cx, baseY+height+0.08, cz, 1.02, 0.16, 1.02)
	mwmlAddBox(g.stone, cx, baseY+height+0.24, cz, 0.62, 0.18, 0.62)
}

// mwmlAddStoneSluiceArch builds an arched stone sluice tunnel base under a millhouse.
func mwmlAddStoneSluiceArch(g *mwmlGroups, cx, baseY, cz, totalW, height, depth, archSpan, archH float64) {
	pierW := (totalW - archSpan) * 0.5
	if pierW < 0.4 {
		pierW = 0.4
	}
	// Left and right masonry piers flanking the canal
	mwmlAddBox(g.stone, cx-archSpan*0.5-pierW*0.5, baseY+height*0.5, cz, pierW, height, depth)
	mwmlAddBox(g.stone, cx+archSpan*0.5+pierW*0.5, baseY+height*0.5, cz, pierW, height, depth)

	// Spandrel wall above the arch crown
	crownY := baseY + archH
	if height > archH {
		mwmlAddBox(g.stone, cx, crownY+(height-archH)*0.5, cz, archSpan, height-archH, depth)
	}

	// Voussoir arch stones along the semicircular vault
	segs := 10
	r := archSpan * 0.5
	springY := crownY - r
	if springY < baseY+0.2 {
		springY = baseY + 0.2
		r = crownY - springY
	}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := (a0 + a1) * 0.5
		vx := cx + math.Cos(am)*(r+0.14)
		vy := springY + math.Sin(am)*(r+0.14)
		mwmlAddBox(g.stone, vx, vy, cz, 0.34, 0.34, depth+0.08)
	}
	// Canal bed slab
	mwmlAddBox(g.stone, cx, baseY+0.10, cz, totalW+0.3, 0.20, depth+0.8)
}

func mwmlBuildMedieval(g *mwmlGroups, cfg mwmlOptions, rng *mwmlRNG) {
	w, d := 5.6, 7.2
	stoneH := 2.4
	upperH := 2.5
	ridgeH := 2.7

	// Ground-story stone foundation
	mwmlAddBox(g.stone, 0, stoneH*0.5, 0, w, stoneH, d)
	// Stone foundation plinth skirt
	mwmlAddBox(g.stone, 0, 0.22, 0, w+0.28, 0.44, d+0.28)
	// Corner quoins
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for row := 0; row < 4; row++ {
				mwmlAddBox(g.stone, sx*(w*0.5+0.04), 0.55+float64(row)*0.52, sz*(d*0.5+0.04), 0.32, 0.32, 0.32)
			}
		}
	}

	// Jettying 2nd-story half-timbered plaster cottage
	upW, upD := w+0.36, d+0.36
	mwmlAddBox(g.plaster, 0, stoneH+upperH*0.5, 0, upW, upperH, upD)
	mwmlAddHalfTimberFraming(g, 0, stoneH, 0, upW, upperH, upD)

	// Steep pitched shingle roof
	mwmlAddGableRoof(g, 0, stoneH+upperH, 0, upW, upD, ridgeH, 0.45, 0.55, 0.16, g.plaster)

	// Dormer grain-hoist pulley beam on front gable
	mwmlAddDormerHoist(g, 0, stoneH+upperH-0.55, upD*0.5, 1.75, 1.55)

	// Chimney on -X side
	mwmlAddChimney(g, -w*0.36, stoneH+upperH+0.6, -d*0.25, 3.1)

	// Entrance door and glowing cottage windows
	mwmlAddDoor(g, -0.85, 0, d*0.5, 1.15, 2.05)
	mwmlAddWindow(g, 1.35, 1.35, d*0.5, 0.95, 0.95, "+z")
	mwmlAddWindow(g, -1.55, stoneH+1.25, upD*0.5, 0.90, 0.95, "+z")
	mwmlAddWindow(g, 1.55, stoneH+1.25, upD*0.5, 0.90, 0.95, "+z")
	mwmlAddWindow(g, 0, stoneH+1.25, -upD*0.5, 1.05, 0.95, "-z")
	mwmlAddWindow(g, -upW*0.5, stoneH+1.25, 0.4, 0.95, 0.95, "-x")

	// Large spoked wooden side waterwheel on +X in stone millrace trough
	wheelR := 2.15
	wheelW := 0.88
	wheelX := w*0.5 + wheelW*0.5 + 0.34
	wheelY := wheelR + 0.30
	wheelZ := 0.25
	mwmlAddMillraceTrough(g, wheelX, 0, wheelZ, wheelW+0.42, d+1.8, 1.15)
	mwmlAddWaterwheel(g, wheelX, wheelY, wheelZ, wheelR, wheelW, w*0.5-0.45, cfg.WheelAngle, 8, 16, false, false, rng)

	if cfg.Flume {
		mwmlAddFlume(g, wheelX, wheelY+wheelR, wheelZ, 4.4, false)
	}
	if cfg.Sacks {
		mwmlAddSacksAndMillstone(g, 0.85, 0, d*0.5+0.95, rng)
	}
}

func mwmlBuildStone(g *mwmlGroups, cfg mwmlOptions, rng *mwmlRNG) {
	w, d := 6.6, 8.0
	baseH := 2.6
	upperH := 2.5
	ridgeH := 2.4

	// Heavy fieldstone base with arched sluice tunnel
	mwmlAddStoneSluiceArch(g, 0, 0, 0, w, baseH, d, 2.3, 2.05)

	// Upper stone millhouse story with buttresses
	mwmlAddBox(g.stone, 0, baseH+upperH*0.5, 0, w-0.24, upperH, d-0.24)
	for _, sx := range []float64{-1, 1} {
		for _, bz := range []float64{-d * 0.34, 0, d * 0.34} {
			mwmlAddBox(g.stone, sx*(w*0.5+0.12), baseH*0.62, bz, 0.46, baseH*1.24, 0.56)
		}
	}

	// Slate gable roof
	mwmlAddGableRoof(g, 0, baseH+upperH, 0, w-0.24, d-0.24, ridgeH, 0.38, 0.42, 0.18, g.stone)
	mwmlAddChimney(g, -w*0.32, baseH+upperH+0.5, -d*0.30, 3.0)

	// Side stair entry platform and arched windows
	mwmlAddBox(g.stone, -w*0.5-0.65, 0.55, d*0.28, 1.3, 1.1, 1.8)
	mwmlAddDoor(g, -w*0.32, 0, d*0.5, 1.10, 2.0)
	mwmlAddWindow(g, 1.95, baseH+1.25, (d-0.24)*0.5, 0.90, 1.15, "+z")
	mwmlAddWindow(g, -1.95, baseH+1.25, (d-0.24)*0.5, 0.90, 1.15, "+z")
	mwmlAddWindow(g, 0, baseH+1.25, -(d-0.24)*0.5, 1.05, 1.15, "-z")

	// Twin iron-rimmed waterwheels on +X flank
	wheelR := 1.95
	wheelW := 0.78
	wheelX := w*0.5 + wheelW*0.5 + 0.42
	wheelY := wheelR + 0.32
	mwmlAddMillraceTrough(g, wheelX, 0, 0, wheelW+0.44, d+2.2, 1.2)
	mwmlAddWaterwheel(g, wheelX, wheelY, -1.95, wheelR, wheelW, w*0.5-0.4, cfg.WheelAngle, 8, 16, false, false, rng)
	mwmlAddWaterwheel(g, wheelX, wheelY, 2.15, wheelR, wheelW, w*0.5-0.4, cfg.WheelAngle+22.5, 8, 16, false, false, rng)

	if cfg.Flume {
		mwmlAddFlume(g, wheelX, wheelY+wheelR, -1.95, 3.8, false)
	}
	if cfg.Sacks {
		mwmlAddSacksAndMillstone(g, -1.35, 0, d*0.5+1.0, rng)
	}
}

func mwmlBuildFrontier(g *mwmlGroups, cfg mwmlOptions, rng *mwmlRNG) {
	w, d := 5.8, 6.8
	plinthH := 1.0
	wallH := 3.6
	ridgeH := 2.3

	// Timber pilings & stone pier foundation
	mwmlAddBox(g.stone, 0, plinthH*0.5, 0, w, plinthH, d)

	// Board-and-batten timber-clad millhouse body
	mwmlAddBox(g.plaster, 0, plinthH+wallH*0.5, 0, w, wallH, d)
	// Exterior vertical battens / log corner notches
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for i := 0; i < 8; i++ {
				y := plinthH + 0.24 + float64(i)*0.44
				mwmlAddBox(g.timber, sx*(w*0.5+0.08), y, sz*(d*0.5+0.08), 0.36, 0.22, 0.36)
			}
		}
	}

	// Pitched cedar-shake roof
	mwmlAddGableRoof(g, 0, plinthH+wallH, 0, w, d, ridgeH, 0.55, 0.65, 0.15, g.plaster)

	// Front wooden porch dock with roof overhang & posts
	porchD := 2.0
	porchZ := d*0.5 + porchD*0.5
	mwmlAddBox(g.timber, 0, plinthH-0.06, porchZ, w+0.2, 0.16, porchD)
	// Porch support pilings
	for _, px := range []float64{-w * 0.45, -w * 0.15, w * 0.15, w * 0.45} {
		mwmlAddCylinder(g.timber, mwmlVec3(px, 0, d*0.5+porchD-0.18), mwmlVec3(px, plinthH-0.1, d*0.5+porchD-0.18), 0.13, 0.13, 8, true, true)
	}
	// Porch canopy posts & lean-to roof
	for _, px := range []float64{-w * 0.45, w * 0.45} {
		mwmlAddBox(g.timber, px, plinthH+1.35, d*0.5+porchD-0.18, 0.16, 2.7, 0.16)
	}
	mwmlAddBox(g.roof, 0, plinthH+2.78, porchZ+0.08, w+0.5, 0.14, porchD+0.45)
	// Porch steps
	for step := 0; step < 3; step++ {
		mwmlAddBox(g.timber, -0.7, 0.18+float64(step)*0.26, d*0.5+porchD+0.25+float64(2-step)*0.32, 1.5, 0.16, 0.34)
	}

	mwmlAddDoor(g, -0.7, plinthH, d*0.5, 1.12, 2.05)
	mwmlAddWindow(g, 1.35, plinthH+1.55, d*0.5, 0.95, 1.0, "+z")
	mwmlAddWindow(g, -w*0.5, plinthH+1.65, 0, 1.0, 1.0, "-x")

	// Side waterwheel on +X
	wheelR := 2.05
	wheelW := 0.85
	wheelX := w*0.5 + wheelW*0.5 + 0.32
	wheelY := wheelR + 0.25
	mwmlAddMillraceTrough(g, wheelX, 0, 0, wheelW+0.40, d+1.6, 1.0)
	mwmlAddWaterwheel(g, wheelX, wheelY, 0, wheelR, wheelW, w*0.5-0.4, cfg.WheelAngle, 8, 14, false, false, rng)

	if cfg.Flume {
		mwmlAddFlume(g, wheelX, wheelY+wheelR, 0, 4.2, false)
	}
	if cfg.Sacks {
		mwmlAddSacksAndMillstone(g, 1.1, plinthH+0.02, d*0.5+1.05, rng)
		// Extra leaning millstone on ground by porch
		mwmlAddCylinder(g.stone, mwmlVec3(2.35, 0.56, d*0.5+porchD+0.25), mwmlVec3(2.35, 0.60, d*0.5+porchD+0.47), 0.54, 0.54, 18, true, true)
	}
}

func mwmlBuildJapanese(g *mwmlGroups, cfg mwmlOptions, rng *mwmlRNG) {
	w, d := 5.2, 6.4
	baseH := 0.85
	wallH := 2.95
	ridgeH := 2.35

	// Dry-laid stone foundation plinth
	mwmlAddBox(g.stone, 0, baseH*0.5, 0, w+0.4, baseH, d+0.4)

	// Dark cedar timber frame & shoji plaster walls
	mwmlAddBox(g.plaster, 0, baseH+wallH*0.5, 0, w, wallH, d)
	mwmlAddHalfTimberFraming(g, 0, baseH, 0, w, wallH, d)

	// Wrap-around engawa wooden veranda on front & -X
	mwmlAddBox(g.timber, 0, baseH+0.06, d*0.5+0.55, w+0.6, 0.14, 1.1)
	mwmlAddBox(g.timber, -w*0.5-0.45, baseH+0.06, 0, 0.9, 0.14, d+0.6)

	// Sweeping curved tiled roof
	mwmlAddCurvedJapaneseRoof(g, 0, baseH+wallH, 0, w, d, ridgeH, 0.95, 0.95, 0.16)

	// Sliding shoji doors & warm lantern-lit windows
	mwmlAddDoor(g, 0, baseH, d*0.5, 1.45, 2.05)
	mwmlAddWindow(g, -1.65, baseH+1.55, d*0.5, 0.95, 0.95, "+z")
	mwmlAddWindow(g, 1.65, baseH+1.55, d*0.5, 0.95, 0.95, "+z")
	mwmlAddWindow(g, -w*0.5, baseH+1.55, 0, 1.35, 0.95, "-x")

	// Bamboo-paddle waterwheel on +X
	wheelR := 1.95
	wheelW := 0.72
	wheelX := w*0.5 + wheelW*0.5 + 0.34
	wheelY := wheelR + 0.24
	mwmlAddMillraceTrough(g, wheelX, 0, 0, wheelW+0.38, d+1.5, 0.92)
	mwmlAddWaterwheel(g, wheelX, wheelY, 0, wheelR, wheelW, w*0.5-0.35, cfg.WheelAngle, 10, 18, true, false, rng)

	if cfg.Flume {
		mwmlAddFlume(g, wheelX, wheelY+wheelR, 0, 3.9, false)
	}
	if cfg.Sacks {
		mwmlAddSacksAndMillstone(g, 1.25, baseH+0.12, d*0.5+0.65, rng)
	}
}

func mwmlBuildRuined(g *mwmlGroups, cfg mwmlOptions, rng *mwmlRNG) {
	w, d := 5.6, 7.0
	stoneH := 2.4
	upperH := 2.1

	// Crumbled mossy stone lower walls (open shell with broken heights)
	wallT := 0.48
	mwmlAddBox(g.stone, 0, 0.16, 0, w+0.24, 0.32, d+0.24)
	// Front wall (+Z) intact on left, lower on right
	mwmlAddBox(g.stone, -w*0.26, stoneH*0.5, d*0.5-wallT*0.5, w*0.48, stoneH, wallT)
	mwmlAddBox(g.stone, w*0.28, stoneH*0.36, d*0.5-wallT*0.5, w*0.44, stoneH*0.72, wallT)
	// Back wall (-Z) taller surviving gable stub
	mwmlAddBox(g.stone, 0, (stoneH+upperH)*0.5, -d*0.5+wallT*0.5, w, stoneH+upperH, wallT)
	// Left wall (-X) stepped down toward front
	mwmlAddBox(g.stone, -w*0.5+wallT*0.5, (stoneH+upperH*0.7)*0.5, -d*0.18, wallT, stoneH+upperH*0.7, d*0.64)
	mwmlAddBox(g.stone, -w*0.5+wallT*0.5, stoneH*0.42, d*0.32, wallT, stoneH*0.84, d*0.36)
	// Right wall (+X) carrying the wheel axle
	mwmlAddBox(g.stone, w*0.5-wallT*0.5, (stoneH+upperH*0.55)*0.5, 0, wallT, stoneH+upperH*0.55, d)

	// Half-collapsed roof: intact rear half + exposed broken rafters over front half
	mwmlAddGableRoof(g, 0, stoneH+upperH, -d*0.24, w, d*0.52, 2.2, 0.35, 0.35, 0.15, g.stone)
	for i := 0; i < 4; i++ {
		rz := 0.25 + float64(i)*0.82
		// Left broken rafter
		mwmlAddBeam(g.timber,
			mwmlVec3(-w*0.52, stoneH+upperH-0.1, rz),
			mwmlVec3(-0.35+rng.rangeFloat(-0.3, 0.2), stoneH+upperH+1.65+rng.rangeFloat(-0.4, 0.1), rz),
			0.14, 0.16)
		// Right broken rafter
		if i%2 == 0 {
			mwmlAddBeam(g.timber,
				mwmlVec3(w*0.52, stoneH+upperH-0.1, rz),
				mwmlVec3(0.45+rng.rangeFloat(-0.2, 0.3), stoneH+upperH+1.4+rng.rangeFloat(-0.35, 0.1), rz),
				0.14, 0.16)
		}
	}

	// Fallen rubble stones inside and outside
	for i := 0; i < 12; i++ {
		rx := rng.rangeFloat(-w*0.45, w*0.45)
		rz := rng.rangeFloat(-d*0.35, d*0.62)
		rs := rng.rangeFloat(0.28, 0.62)
		mwmlAddBox(g.stone, rx, rs*0.42, rz, rs, rs*0.72, rs*0.88)
	}

	// Broken waterwheel with missing paddles
	wheelR := 2.05
	wheelW := 0.82
	wheelX := w*0.5 + wheelW*0.5 + 0.34
	wheelY := wheelR + 0.26
	mwmlAddMillraceTrough(g, wheelX, 0, 0, wheelW+0.42, d+1.4, 0.95)
	mwmlAddWaterwheel(g, wheelX, wheelY, 0, wheelR, wheelW, w*0.5-0.45, cfg.WheelAngle, 8, 16, false, true, rng)

	if cfg.Flume {
		mwmlAddFlume(g, wheelX, wheelY+wheelR, 0, 3.6, true)
	}
	if cfg.Sacks {
		mwmlAddSacksAndMillstone(g, -0.95, 0, d*0.5+0.85, rng)
	}
}

func mwmlBuildDual(g *mwmlGroups, cfg mwmlOptions, rng *mwmlRNG) {
	w, d := 8.4, 7.6
	baseH := 2.7
	upperH := 2.7
	ridgeH := 3.0

	// Grand arched stone canal bridge base straddling central millrace
	mwmlAddStoneSluiceArch(g, 0, 0, 0, w, baseH, d, 3.1, 2.25)

	// Upper 2nd-story half-timbered grand town millhouse
	upW, upD := w+0.4, d+0.4
	mwmlAddBox(g.plaster, 0, baseH+upperH*0.5, 0, upW, upperH, upD)
	mwmlAddHalfTimberFraming(g, 0, baseH, 0, upW, upperH, upD)

	// Steep pitched roof with twin dormer grain-hoist lofts
	mwmlAddGableRoof(g, 0, baseH+upperH, 0, upW, upD, ridgeH, 0.48, 0.55, 0.18, g.plaster)
	mwmlAddDormerHoist(g, -2.1, baseH+upperH-0.55, upD*0.5, 1.7, 1.55)
	mwmlAddDormerHoist(g, 2.1, baseH+upperH-0.55, upD*0.5, 1.7, 1.55)
	mwmlAddChimney(g, 0, baseH+upperH+0.9, -d*0.32, 3.4)

	// Front doors & warm glowing town millhouse windows
	mwmlAddDoor(g, -2.85, 0, d*0.5, 1.15, 2.05)
	mwmlAddDoor(g, 2.85, 0, d*0.5, 1.15, 2.05)
	for _, wx := range []float64{-2.8, 0, 2.8} {
		mwmlAddWindow(g, wx, baseH+1.35, upD*0.5, 1.0, 1.05, "+z")
		mwmlAddWindow(g, wx, baseH+1.35, -upD*0.5, 1.0, 1.05, "-z")
	}

	// Twin flank waterwheels on both +X and -X sides
	wheelR := 2.25
	wheelW := 0.90
	wheelY := wheelR + 0.30
	rightX := w*0.5 + wheelW*0.5 + 0.36
	leftX := -(w*0.5 + wheelW*0.5 + 0.36)

	mwmlAddMillraceTrough(g, rightX, 0, 0, wheelW+0.44, d+2.0, 1.2)
	mwmlAddWaterwheel(g, rightX, wheelY, 0, wheelR, wheelW, w*0.5-0.45, cfg.WheelAngle, 8, 16, false, false, rng)

	mwmlAddMillraceTrough(g, leftX, 0, 0, wheelW+0.44, d+2.0, 1.2)
	mwmlAddWaterwheel(g, leftX, wheelY, 0, wheelR, wheelW, -(w*0.5 - 0.45), cfg.WheelAngle+15.0, 8, 16, false, false, rng)

	if cfg.Flume {
		mwmlAddFlume(g, rightX, wheelY+wheelR, 0, 4.4, false)
		mwmlAddFlume(g, leftX, wheelY+wheelR, 0, 4.4, false)
	}
	if cfg.Sacks {
		mwmlAddSacksAndMillstone(g, 2.55, 0, d*0.5+1.0, rng)
	}
}

func mwmlBuildModel(opts mwmlOptions) (*scenemodel.Built, mwmlReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwmlDefaultPreset
	}
	if !mwmlValidPreset(preset) {
		return nil, mwmlReport{}, fmt.Errorf("gen mesh watermill: unsupported style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mwmlReport{}, fmt.Errorf("gen mesh watermill: scale must be finite and > 0, got %v", opts.Scale)
	}
	if math.IsNaN(opts.WheelAngle) || math.IsInf(opts.WheelAngle, 0) || opts.WheelAngle < 0 || opts.WheelAngle > 360 {
		return nil, mwmlReport{}, fmt.Errorf("gen mesh watermill: wheel-angle must be in [0, 360], got %v", opts.WheelAngle)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mwmlDefaultFinishForPreset(preset)
	} else if !mwmlValidFinish(finish) {
		return nil, mwmlReport{}, fmt.Errorf("gen mesh watermill: unsupported finish %q", opts.Finish)
	}

	cfg := mwmlOptions{
		Preset:     preset,
		Scale:      opts.Scale,
		WheelAngle: opts.WheelAngle,
		Flume:      opts.Flume,
		Sacks:      opts.Sacks,
		Finish:     finish,
		Seed:       opts.Seed,
	}

	g := mwmlNewGroups()
	rng := mwmlNewRNG(cfg.Seed)

	switch cfg.Preset {
	case "medieval":
		mwmlBuildMedieval(g, cfg, rng)
	case "stone":
		mwmlBuildStone(g, cfg, rng)
	case "frontier":
		mwmlBuildFrontier(g, cfg, rng)
	case "japanese":
		mwmlBuildJapanese(g, cfg, rng)
	case "ruined":
		mwmlBuildRuined(g, cfg, rng)
	case "dual":
		mwmlBuildDual(g, cfg, rng)
	}

	pal := mwmlBuildPalette(cfg.Finish)
	slots := []struct {
		mesh *mwmlSubmesh
		mat  scenemodel.Material
	}{
		{g.stone, pal.stone},
		{g.plaster, pal.plaster},
		{g.timber, pal.timber},
		{g.roof, pal.roof},
		{g.wheel, pal.wheel},
		{g.iron, pal.iron},
		{g.flume, pal.flume},
		{g.window, pal.window},
		{g.sacks, pal.sacks},
	}

	// Apply uniform scale and ground cleanly on y = 0.
	minY := math.Inf(1)
	scaleF := float32(cfg.Scale)
	for _, sl := range slots {
		for i := range sl.mesh.positions {
			sl.mesh.positions[i].X *= scaleF
			sl.mesh.positions[i].Y *= scaleF
			sl.mesh.positions[i].Z *= scaleF
			if float64(sl.mesh.positions[i].Y) < minY {
				minY = float64(sl.mesh.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.mesh.positions {
				sl.mesh.positions[i].Y += shiftY
			}
		}
	}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range sl.mesh.positions {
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
		return nil, mwmlReport{}, errors.New("gen mesh watermill: generated empty mesh")
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("watermill")
	if err := root.AddChild(node); err != nil {
		return nil, mwmlReport{}, fmt.Errorf("gen mesh watermill: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"watermill": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "watermill",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	cleanVec := func(v [3]float64) [3]float64 {
		for i := range v {
			if math.Abs(v[i]) < 1e-6 {
				v[i] = 0
			}
		}
		return v
	}
	bMin = cleanVec(bMin)
	bMax = cleanVec(bMax)

	rep := mwmlReport{
		Preset:     cfg.Preset,
		Finish:     cfg.Finish,
		Scale:      cfg.Scale,
		WheelAngle: cfg.WheelAngle,
		Flume:      cfg.Flume,
		Sacks:      cfg.Sacks,
		Seed:       cfg.Seed,
		Materials:  len(parts),
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		MinY:       bMin[1],
		MaxY:       bMax[1],
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

func mwmlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwatermill-*.tmp")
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

func mwmlWriteGLB(outPath string, opts mwmlOptions) (mwmlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwmlReport{}, errors.New("gen mesh watermill: output path is required")
	}

	built, rep, err := mwmlBuildModel(opts)
	if err != nil {
		return mwmlReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwmlReport{}, fmt.Errorf("gen mesh watermill: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwmlReport{}, fmt.Errorf("gen mesh watermill: mkdir: %w", err)
	}
	if err := mwmlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwmlReport{}, fmt.Errorf("gen mesh watermill: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
