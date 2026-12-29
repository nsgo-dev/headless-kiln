package meshfo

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mfdtDefaultPreset = "taco"
	mfdtDefaultScale  = 1.0
	mfdtDefaultSeed   = int64(1)
)

var MeshfoodtruckCommand = &clikit.Command{
	Name:    "meshfoodtruck",
	Summary: "Generate procedural urban street-food truck GLBs (taco, coffee, ramen, icecream, burger, cyber)",
	Define:  mfdtDefine,
}

type mfdtOptions struct {
	Preset string
	Scale  float64
	Open   bool
	Lit    bool
	Sign   bool
	Color  string
	Seed   int64
}

type mfdtReport struct {
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Scale       float64    `json:"scale"`
	Open        bool       `json:"open"`
	Lit         bool       `json:"lit"`
	Sign        bool       `json:"sign"`
	Color       string     `json:"color"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfdtResult struct {
	clikit.Result
	mfdtReport
}

func mfdtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    bool
		lit     bool
		sign    bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mfdtDefaultPreset, "food truck `style`: taco, coffee, ramen, icecream, burger, or cyber; kiln gen mesh icecreamtruck is the full version of icecream")
	fs.Float64Var(&scale, "scale", mfdtDefaultScale, "uniform `scale` multiplier (> 0)")
	clikit.OpenSwitchVar(fs, &open, "open", true, "open `fraction`, 0 or 1: open side serving hatch and fold-down counter")
	fs.BoolVar(&lit, "lit", true, "include warm lit serving window, headlights, lanterns, and menu sign")
	fs.BoolVar(&sign, "sign", true, "include sidewalk A-frame chalkboard menu and roof marquee")
	fs.StringVar(&color, "color", "", "optional body paint `color`: yellow, red, mint, pink, white, or cyber")
	fs.Int64Var(&seed, "seed", mfdtDefaultSeed, "deterministic PRNG `seed` for prop and signage variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh foodtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh foodtruck needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mfdtValidPreset(preset) {
			return clikit.Usagef("-style must be taco, coffee, ramen, icecream, burger, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" && !mfdtValidColor(color) {
			return clikit.Usagef("-color must be yellow, red, mint, pink, white, or cyber, got %q", color)
		}

		opts := mfdtOptions{
			Preset: preset,
			Scale:  scale,
			Open:   open,
			Lit:    lit,
			Sign:   sign,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mfdtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfdtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfoodtruck"},
			mfdtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, open=%t, lit=%t, sign=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Open, rep.Lit, rep.Sign, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mfdtValidPreset(p string) bool {
	switch p {
	case "taco", "coffee", "ramen", "icecream", "burger", "cyber":
		return true
	default:
		return false
	}
}

func mfdtValidColor(c string) bool {
	switch c {
	case "yellow", "red", "mint", "pink", "white", "cyber":
		return true
	default:
		return false
	}
}

func mfdtDefaultColorForPreset(preset string) string {
	switch preset {
	case "taco":
		return "yellow"
	case "coffee":
		return "mint"
	case "ramen":
		return "white"
	case "icecream":
		return "pink"
	case "burger":
		return "red"
	case "cyber":
		return "cyber"
	default:
		return "yellow"
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mfdtRNG struct {
	state uint64
}

func mfdtNewRNG(seed int64) *mfdtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfdtRNG{state: s}
}

func (r *mfdtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mfdtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mfdtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// -----------------------------------------------------------------------------
// Color & Palette
// -----------------------------------------------------------------------------

type mfdtPalette struct {
	bodyColor     [3]float64
	bodyRough     float32
	bodyMetal     float32
	accentColor   [3]float64
	accentRough   float32
	accentMetal   float32
	chromeColor   [3]float64
	chromeRough   float32
	chromeMetal   float32
	glassColor    [3]float64
	rubberColor   [3]float64
	interiorColor [3]float64
	interiorGlow  float32
	awningColor   [3]float64
	awningRough   float32
	signColor     [3]float64
	lightColor    [3]float64
	lightGlow     float32
	resolvedColor string
}

func mfdtSRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mfdtSRGBToLinear(float64(r) / 255.0),
		mfdtSRGBToLinear(float64(g) / 255.0),
		mfdtSRGBToLinear(float64(b) / 255.0),
	}
}

func mfdtSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mfdtBuildPalette(preset, colorOverride string, lit bool) mfdtPalette {
	p := mfdtPalette{
		bodyColor:     mfdtSRGB(238, 182, 42),
		bodyRough:     0.34,
		bodyMetal:     0.32,
		accentColor:   mfdtSRGB(206, 56, 36),
		accentRough:   0.38,
		accentMetal:   0.18,
		chromeColor:   mfdtSRGB(212, 218, 224),
		chromeRough:   0.18,
		chromeMetal:   0.90,
		glassColor:    mfdtSRGB(28, 44, 58),
		rubberColor:   mfdtSRGB(28, 30, 34),
		interiorColor: mfdtSRGB(255, 216, 148),
		interiorGlow:  1.4,
		awningColor:   mfdtSRGB(214, 68, 44),
		awningRough:   0.78,
		signColor:     mfdtSRGB(34, 40, 38),
		lightColor:    mfdtSRGB(255, 224, 152),
		lightGlow:     2.2,
	}

	switch preset {
	case "taco":
		p.bodyColor = mfdtSRGB(240, 184, 44)
		p.accentColor = mfdtSRGB(208, 58, 34)
		p.awningColor = mfdtSRGB(220, 96, 36)
		p.lightColor = mfdtSRGB(255, 226, 150)
	case "coffee":
		p.bodyColor = mfdtSRGB(148, 206, 188)
		p.bodyRough = 0.36
		p.bodyMetal = 0.24
		p.accentColor = mfdtSRGB(244, 236, 216)
		p.awningColor = mfdtSRGB(118, 76, 50)
		p.awningRough = 0.82
		p.interiorColor = mfdtSRGB(255, 214, 156)
		p.lightColor = mfdtSRGB(255, 218, 144)
	case "ramen":
		p.bodyColor = mfdtSRGB(234, 230, 220)
		p.bodyRough = 0.42
		p.bodyMetal = 0.22
		p.accentColor = mfdtSRGB(132, 84, 48)
		p.accentRough = 0.68
		p.accentMetal = 0.05
		p.awningColor = mfdtSRGB(34, 58, 108)
		p.awningRough = 0.85
		p.interiorColor = mfdtSRGB(255, 198, 126)
		p.lightColor = mfdtSRGB(242, 64, 42)
		p.lightGlow = 2.6
	case "icecream":
		p.bodyColor = mfdtSRGB(248, 248, 250)
		p.bodyRough = 0.28
		p.bodyMetal = 0.22
		p.accentColor = mfdtSRGB(244, 142, 178)
		p.awningColor = mfdtSRGB(246, 156, 188)
		p.interiorColor = mfdtSRGB(255, 232, 208)
		p.lightColor = mfdtSRGB(255, 238, 188)
	case "burger":
		p.bodyColor = mfdtSRGB(198, 36, 34)
		p.bodyRough = 0.30
		p.bodyMetal = 0.36
		p.accentColor = mfdtSRGB(246, 198, 38)
		p.awningColor = mfdtSRGB(238, 184, 34)
		p.interiorColor = mfdtSRGB(255, 214, 138)
		p.lightColor = mfdtSRGB(255, 214, 112)
		p.lightGlow = 2.4
	case "cyber":
		p.bodyColor = mfdtSRGB(38, 44, 58)
		p.bodyRough = 0.36
		p.bodyMetal = 0.62
		p.accentColor = mfdtSRGB(224, 48, 154)
		p.accentRough = 0.28
		p.accentMetal = 0.35
		p.chromeColor = mfdtSRGB(164, 178, 196)
		p.chromeRough = 0.24
		p.chromeMetal = 0.88
		p.awningColor = mfdtSRGB(28, 34, 48)
		p.awningRough = 0.42
		p.interiorColor = mfdtSRGB(255, 118, 204)
		p.interiorGlow = 1.9
		p.lightColor = mfdtSRGB(54, 238, 255)
		p.lightGlow = 3.2
	}

	resolved := mfdtDefaultColorForPreset(preset)
	if colorOverride != "" {
		resolved = colorOverride
		switch colorOverride {
		case "yellow":
			p.bodyColor = mfdtSRGB(240, 184, 44)
			if preset == "taco" || preset == "burger" {
				p.accentColor = mfdtSRGB(208, 58, 34)
			}
		case "red":
			p.bodyColor = mfdtSRGB(198, 36, 34)
			p.accentColor = mfdtSRGB(246, 198, 38)
		case "mint":
			p.bodyColor = mfdtSRGB(144, 208, 186)
			p.accentColor = mfdtSRGB(244, 236, 216)
		case "pink":
			p.bodyColor = mfdtSRGB(244, 146, 182)
			p.accentColor = mfdtSRGB(248, 246, 248)
		case "white":
			p.bodyColor = mfdtSRGB(242, 242, 244)
		case "cyber":
			p.bodyColor = mfdtSRGB(36, 42, 56)
			p.bodyMetal = 0.62
			p.accentColor = mfdtSRGB(224, 48, 154)
		}
	}
	p.resolvedColor = resolved

	if !lit {
		p.interiorColor = mfdtSRGB(72, 70, 66)
		p.interiorGlow = 0
		p.lightColor = mfdtSRGB(148, 152, 158)
		p.lightGlow = 0
	}

	return p
}

// -----------------------------------------------------------------------------
// Mesh Builder Primitives
// -----------------------------------------------------------------------------

type mfdtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfdtParts struct {
	body     *mfdtSubmesh
	accent   *mfdtSubmesh
	chrome   *mfdtSubmesh
	glass    *mfdtSubmesh
	rubber   *mfdtSubmesh
	interior *mfdtSubmesh
	awning   *mfdtSubmesh
	sign     *mfdtSubmesh
	light    *mfdtSubmesh
}

func mfdtNewParts() *mfdtParts {
	return &mfdtParts{
		body:     &mfdtSubmesh{},
		accent:   &mfdtSubmesh{},
		chrome:   &mfdtSubmesh{},
		glass:    &mfdtSubmesh{},
		rubber:   &mfdtSubmesh{},
		interior: &mfdtSubmesh{},
		awning:   &mfdtSubmesh{},
		sign:     &mfdtSubmesh{},
		light:    &mfdtSubmesh{},
	}
}

func (p *mfdtParts) all() []*mfdtSubmesh {
	return []*mfdtSubmesh{
		p.body, p.accent, p.chrome, p.glass, p.rubber,
		p.interior, p.awning, p.sign, p.light,
	}
}

func (p *mfdtParts) scaleAndGround(scale float64) ([3]float64, [3]float64) {
	s := float32(scale)
	minY := math.Inf(1)
	for _, sm := range p.all() {
		for i := range sm.positions {
			sm.positions[i].X *= s
			sm.positions[i].Y *= s
			sm.positions[i].Z *= s
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, sm := range p.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}
	return p.bounds()
}

func (p *mfdtParts) bounds() ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sm := range p.all() {
		for _, v := range sm.positions {
			found = true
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
	if !found {
		return [3]float64{}, [3]float64{}
	}
	return mfdtCleanVec3(bMin), mfdtCleanVec3(bMax)
}

func mfdtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mfdtV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mfdtAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mfdtSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mfdtScale(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mfdtCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mfdtNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (sm *mfdtSubmesh) addVertex(pos, norm math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, pos)
	sm.normals = append(sm.normals, mfdtNormalize(norm))
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mfdtSubmesh) addTri(a, b, c math3d.Vec3) {
	n := mfdtNormalize(mfdtCross(mfdtSub(b, a), mfdtSub(c, a)))
	i0 := sm.addVertex(a, n, 0, 0)
	i1 := sm.addVertex(b, n, 1, 0)
	i2 := sm.addVertex(c, n, 0.5, 1)
	sm.indices = append(sm.indices, i0, i1, i2)
}

func (sm *mfdtSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	n := mfdtNormalize(mfdtCross(mfdtSub(b, a), mfdtSub(c, a)))
	i0 := sm.addVertex(a, n, 0, 0)
	i1 := sm.addVertex(b, n, 1, 0)
	i2 := sm.addVertex(c, n, 1, 1)
	i3 := sm.addVertex(d, n, 0, 1)
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func (sm *mfdtSubmesh) addOrientedBox(center, ux, uy, uz math3d.Vec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) math3d.Vec3 {
		return mfdtAdd(center, mfdtAdd(mfdtAdd(mfdtScale(ux, x), mfdtScale(uy, y)), mfdtScale(uz, z)))
	}
	// +X
	sm.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz))
	// -X
	sm.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz))
	// +Y
	sm.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz))
	// -Y
	sm.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz))
	// +Z
	sm.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz))
	// -Z
	sm.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz))
}

func (sm *mfdtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addOrientedBox(
		mfdtV3(cx, cy, cz),
		mfdtV3(1, 0, 0),
		mfdtV3(0, 1, 0),
		mfdtV3(0, 0, 1),
		sx, sy, sz,
	)
}

func (sm *mfdtSubmesh) addBoxRotZ(cx, cy, cz, sx, sy, sz, angleRad float64) {
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	sm.addOrientedBox(
		mfdtV3(cx, cy, cz),
		mfdtV3(c, s, 0),
		mfdtV3(-s, c, 0),
		mfdtV3(0, 0, 1),
		sx, sy, sz,
	)
}

func (sm *mfdtSubmesh) addBoxRotY(cx, cy, cz, sx, sy, sz, angleRad float64) {
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	sm.addOrientedBox(
		mfdtV3(cx, cy, cz),
		mfdtV3(c, 0, -s),
		mfdtV3(0, 1, 0),
		mfdtV3(s, 0, c),
		sx, sy, sz,
	)
}

func (sm *mfdtSubmesh) addBoxRotX(cx, cy, cz, sx, sy, sz, angleRad float64) {
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	sm.addOrientedBox(
		mfdtV3(cx, cy, cz),
		mfdtV3(1, 0, 0),
		mfdtV3(0, c, s),
		mfdtV3(0, -s, c),
		sx, sy, sz,
	)
}

// addCylinder builds a capped cylinder/frustum between p0 (radius r0) and p1 (radius r1).
func (sm *mfdtSubmesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := mfdtSub(p1, p0)
	axisLen := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if axisLen < 1e-7 {
		return
	}
	dir := mfdtNormalize(axis)
	ref := mfdtV3(0, 1, 0)
	if math.Abs(float64(dir.Y)) > 0.9 {
		ref = mfdtV3(1, 0, 0)
	}
	u := mfdtNormalize(mfdtCross(ref, dir))
	v := mfdtNormalize(mfdtCross(dir, u))

	ring := func(center math3d.Vec3, r, theta float64) math3d.Vec3 {
		c, s := math.Cos(theta), math.Sin(theta)
		return mfdtAdd(center, mfdtAdd(mfdtScale(u, r*c), mfdtScale(v, r*s)))
	}

	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		a := ring(p0, r0, t0)
		b := ring(p0, r0, t1)
		c := ring(p1, r1, t1)
		d := ring(p1, r1, t0)
		if r0 > 1e-6 && r1 > 1e-6 {
			sm.addQuad(a, b, c, d)
		} else if r0 > 1e-6 {
			sm.addTri(a, b, p1)
		} else if r1 > 1e-6 {
			sm.addTri(p0, c, d)
		}
		if r0 > 1e-6 {
			sm.addTri(p0, b, a)
		}
		if r1 > 1e-6 {
			sm.addTri(p1, d, c)
		}
	}
}

func (sm *mfdtSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	pt := func(phi, theta float64) (math3d.Vec3, math3d.Vec3) {
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		pos := mfdtV3(cx+rx*cp*ct, cy+ry*sp, cz+rz*cp*st)
		norm := mfdtNormalize(mfdtV3(cp*ct/rx, sp/ry, cp*st/rz))
		return pos, norm
	}

	for r := 0; r < rings; r++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(r)/float64(rings)
		phi1 := -math.Pi*0.5 + math.Pi*float64(r+1)/float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00, n00 := pt(phi0, th0)
			p10, n10 := pt(phi1, th0)
			p11, n11 := pt(phi1, th1)
			p01, n01 := pt(phi0, th1)

			i00 := sm.addVertex(p00, n00, u0, v0)
			i10 := sm.addVertex(p10, n10, u0, v1)
			i11 := sm.addVertex(p11, n11, u1, v1)
			i01 := sm.addVertex(p01, n01, u1, v0)

			if r > 0 {
				sm.indices = append(sm.indices, i00, i10, i01)
			}
			if r < rings-1 {
				sm.indices = append(sm.indices, i10, i11, i01)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Food Truck Component Builders
// -----------------------------------------------------------------------------

func mfdtAddWheel(out *mfdtParts, x, y, z, radius, width float64, sideSign float64) {
	halfW := width * 0.5
	// Rubber tire cylinder along X axis.
	out.rubber.addCylinder(
		mfdtV3(x-halfW, y, z),
		mfdtV3(x+halfW, y, z),
		radius, radius, 18,
	)
	// Chrome wheel rim & hubcap on the outer side.
	rimX0 := x + sideSign*(halfW*0.35)
	rimX1 := x + sideSign*(halfW+0.025)
	out.chrome.addCylinder(
		mfdtV3(rimX0, y, z),
		mfdtV3(rimX1, y, z),
		radius*0.58, radius*0.54, 14,
	)
	hubX0 := x + sideSign*(halfW+0.02)
	hubX1 := x + sideSign*(halfW+0.055)
	out.chrome.addCylinder(
		mfdtV3(hubX0, y, z),
		mfdtV3(hubX1, y, z),
		radius*0.26, radius*0.18, 12,
	)
}

func mfdtAddWheelSet(out *mfdtParts, halfTrack, wheelY, wheelR, wheelW, frontZ, rearZ float64, dualRear bool) {
	// Front wheels.
	mfdtAddWheel(out, -halfTrack, wheelY, frontZ, wheelR, wheelW, -1)
	mfdtAddWheel(out, halfTrack, wheelY, frontZ, wheelR, wheelW, 1)
	// Rear wheels.
	if dualRear {
		mfdtAddWheel(out, -halfTrack+wheelW*0.52, wheelY, rearZ, wheelR, wheelW*0.85, -1)
		mfdtAddWheel(out, -halfTrack-wheelW*0.18, wheelY, rearZ, wheelR, wheelW*0.85, -1)
		mfdtAddWheel(out, halfTrack-wheelW*0.52, wheelY, rearZ, wheelR, wheelW*0.85, 1)
		mfdtAddWheel(out, halfTrack+wheelW*0.18, wheelY, rearZ, wheelR, wheelW*0.85, 1)
	} else {
		mfdtAddWheel(out, -halfTrack, wheelY, rearZ, wheelR, wheelW, -1)
		mfdtAddWheel(out, halfTrack, wheelY, rearZ, wheelR, wheelW, 1)
	}
	// Undercarriage axles.
	out.rubber.addCylinder(mfdtV3(-halfTrack, wheelY, frontZ), mfdtV3(halfTrack, wheelY, frontZ), 0.06, 0.06, 8)
	out.rubber.addCylinder(mfdtV3(-halfTrack, wheelY, rearZ), mfdtV3(halfTrack, wheelY, rearZ), 0.07, 0.07, 8)
}

func mfdtAddBumpersAndMirrors(out *mfdtParts, bodyW, floorY, frontZ, rearZ, cabTopY float64) {
	// Front & rear chrome bumpers with rubber bumperettes.
	out.chrome.addBox(0, floorY+0.06, frontZ+0.12, bodyW+0.14, 0.16, 0.16)
	out.rubber.addBox(-bodyW*0.32, floorY+0.06, frontZ+0.20, 0.10, 0.19, 0.05)
	out.rubber.addBox(bodyW*0.32, floorY+0.06, frontZ+0.20, 0.10, 0.19, 0.05)

	out.chrome.addBox(0, floorY+0.06, rearZ-0.11, bodyW+0.12, 0.16, 0.15)
	out.rubber.addBox(-bodyW*0.34, floorY+0.06, rearZ-0.19, 0.10, 0.18, 0.05)
	out.rubber.addBox(bodyW*0.34, floorY+0.06, rearZ-0.19, 0.10, 0.18, 0.05)

	// Side view mirrors on chrome arms.
	mirrorY := cabTopY - 0.52
	mirrorZ := frontZ - 0.55
	for _, s := range []float64{-1, 1} {
		armX := s * (bodyW*0.5 + 0.10)
		out.chrome.addBox(armX, mirrorY+0.12, mirrorZ, 0.22, 0.025, 0.025)
		out.chrome.addBox(armX, mirrorY-0.12, mirrorZ, 0.22, 0.025, 0.025)
		out.chrome.addBox(s*(bodyW*0.5+0.20), mirrorY, mirrorZ, 0.04, 0.28, 0.14)
	}
}

func mfdtAddServingWindow(out *mfdtParts, sideX, winZ, winLen, sillY, winH float64, open bool, awningStyle string, rng *mfdtRNG) {
	winTopY := sillY + winH
	winMidY := sillY + winH*0.5

	// Exterior chrome window frame around the serving cutout on +X.
	frameT := 0.055
	out.chrome.addBox(sideX+0.02, sillY, winZ, 0.08, frameT, winLen+frameT*2)
	out.chrome.addBox(sideX+0.02, winTopY, winZ, 0.08, frameT, winLen+frameT*2)
	out.chrome.addBox(sideX+0.02, winMidY, winZ-winLen*0.5, 0.08, winH, frameT)
	out.chrome.addBox(sideX+0.02, winMidY, winZ+winLen*0.5, 0.08, winH, frameT)

	// Recessed warm lit kitchen interior behind the window.
	out.interior.addBox(sideX-0.06, winMidY, winZ, 0.06, winH-0.05, winLen-0.05)
	// Interior stainless prep shelf & overhead range hood detail.
	out.chrome.addBox(sideX-0.01, sillY+0.05, winZ, 0.14, 0.04, winLen-0.08)

	if open {
		// Fold-down stainless order counter outside the serving window.
		counterD := 0.38
		out.chrome.addBox(sideX+counterD*0.5+0.02, sillY-0.02, winZ, counterD, 0.045, winLen+0.06)
		// Diagonal support brackets under counter.
		for _, dz := range []float64{-winLen * 0.36, winLen * 0.36} {
			out.chrome.addBoxRotZ(sideX+counterD*0.42, sillY-0.16, winZ+dz, counterD*0.75, 0.03, 0.035, 0.62)
		}

		// Condiment squeeze bottles & napkin dispenser on counter.
		bottleCount := 3 + int(rng.nextU64()%2)
		for i := 0; i < bottleCount; i++ {
			bz := winZ - winLen*0.34 + float64(i)*0.16 + rng.rangeFloat(-0.02, 0.02)
			bx := sideX + 0.14 + rng.rangeFloat(0, 0.12)
			bh := 0.17 + rng.rangeFloat(-0.02, 0.03)
			target := out.accent
			if i%2 == 1 {
				target = out.body
			}
			target.addCylinder(mfdtV3(bx, sillY+0.005, bz), mfdtV3(bx, sillY+bh, bz), 0.032, 0.030, 10)
			out.chrome.addCylinder(mfdtV3(bx, sillY+bh, bz), mfdtV3(bx, sillY+bh+0.045, bz), 0.022, 0.008, 8)
		}
		// Stainless napkin dispenser on the opposite end of counter.
		out.chrome.addBox(sideX+0.20, sillY+0.085, winZ+winLen*0.34, 0.11, 0.15, 0.14)

		switch awningStyle {
		case "hatch":
			// Raised hydraulic awning hatch hinged at winTopY, tilted up ~62 deg.
			hatchAngle := -1.12
			hatchH := winH + 0.04
			cx := sideX + 0.04 + math.Sin(-hatchAngle)*hatchH*0.5
			cy := winTopY + math.Cos(-hatchAngle)*hatchH*0.5*0.35
			out.body.addBoxRotZ(cx, cy, winZ, 0.06, hatchH, winLen+0.04, hatchAngle)
			out.accent.addBoxRotZ(cx+0.015, cy+0.02, winZ, 0.02, hatchH*0.26, winLen+0.05, hatchAngle)
			// Hydraulic chrome struts supporting the raised hatch.
			for _, dz := range []float64{-winLen * 0.44, winLen * 0.44} {
				p0 := mfdtV3(sideX+0.04, sillY+winH*0.42, winZ+dz)
				p1 := mfdtV3(cx+0.12, cy-0.02, winZ+dz)
				out.chrome.addCylinder(p0, p1, 0.016, 0.014, 8)
			}
		case "striped":
			// Striped canvas awning with alternating fabric panels & scalloped front valance.
			awnD := 0.88
			awnSlope := -0.28
			stripes := 7
			stripeW := (winLen + 0.24) / float64(stripes)
			for i := 0; i < stripes; i++ {
				sz := winZ - (winLen+0.24)*0.5 + (float64(i)+0.5)*stripeW
				target := out.awning
				if i%2 == 1 {
					target = out.accent
				}
				target.addBoxRotZ(sideX+awnD*0.5, winTopY+0.08, sz, awnD, 0.04, stripeW*0.98, awnSlope)
				// Front scalloped valance drop.
				target.addBox(sideX+awnD-0.02, winTopY-0.14, sz, 0.035, 0.18, stripeW*0.98)
			}
			// Side chrome awning support arms.
			for _, dz := range []float64{-(winLen + 0.16) * 0.5, (winLen + 0.16) * 0.5} {
				out.chrome.addCylinder(
					mfdtV3(sideX+0.03, winTopY-0.36, winZ+dz),
					mfdtV3(sideX+awnD-0.04, winTopY-0.06, winZ+dz),
					0.018, 0.018, 8,
				)
			}
		case "cyber":
			// Angular armored gullwing serving hatch with neon accent strip.
			hatchAngle := -1.25
			hatchH := winH + 0.08
			cx := sideX + 0.06 + math.Sin(-hatchAngle)*hatchH*0.5
			cy := winTopY + 0.12
			out.awning.addBoxRotZ(cx, cy, winZ, 0.08, hatchH, winLen+0.12, hatchAngle)
			out.light.addBoxRotZ(cx+0.02, cy-0.04, winZ, 0.03, 0.05, winLen+0.06, hatchAngle)
			for _, dz := range []float64{-winLen * 0.45, winLen * 0.45} {
				out.chrome.addCylinder(
					mfdtV3(sideX+0.04, sillY+winH*0.55, winZ+dz),
					mfdtV3(cx+0.10, cy-0.02, winZ+dz),
					0.022, 0.018, 8,
				)
			}
		}
	} else {
		// Closed serving hatch flush against the window frame & counter folded down.
		out.body.addBox(sideX+0.045, winMidY, winZ, 0.05, winH-0.02, winLen-0.02)
		out.chrome.addBox(sideX+0.08, sillY+0.14, winZ, 0.03, 0.04, 0.26)
		// Folded-down stainless counter hanging vertically beneath sill.
		out.chrome.addBox(sideX+0.04, sillY-0.21, winZ, 0.04, 0.36, winLen+0.04)
	}
}

func mfdtAddRoofExhaust(out *mfdtParts, roofY, zPos float64, wide bool) {
	w := 0.72
	l := 0.92
	if wide {
		w = 0.96
		l = 1.18
	}
	// Stainless commercial exhaust hood box with angled top & louvers.
	out.chrome.addBox(-0.18, roofY+0.18, zPos, w, 0.36, l)
	out.chrome.addBox(-0.18, roofY+0.39, zPos, w*0.82, 0.08, l*0.84)
	// Exhaust vent stack.
	out.chrome.addCylinder(mfdtV3(-0.18, roofY+0.36, zPos-l*0.24), mfdtV3(-0.18, roofY+0.68, zPos-l*0.24), 0.11, 0.12, 12)
	out.chrome.addCylinder(mfdtV3(-0.18, roofY+0.68, zPos-l*0.24), mfdtV3(-0.18, roofY+0.74, zPos-l*0.24), 0.16, 0.04, 12)
	// Compact rooftop AC box behind or ahead of exhaust.
	out.body.addBox(0.24, roofY+0.13, zPos-l*0.95, 0.74, 0.26, 0.78)
	out.chrome.addBox(0.24, roofY+0.13, zPos-l*0.95+0.40, 0.56, 0.14, 0.03)
}

func mfdtAddAFrameChalkboard(out *mfdtParts, x, z float64, yaw float64, cyber bool) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	ux := mfdtV3(c, 0, -s)
	uy := mfdtV3(0, 1, 0)
	uz := mfdtV3(s, 0, c)

	boardW := 0.56
	boardH := 0.88
	tilt := 0.20

	// Two leaning chalkboard panels forming an A-frame resting at y=0.
	for _, side := range []float64{-1, 1} {
		ang := side * tilt
		ca, sa := math.Cos(ang), math.Sin(ang)
		puy := mfdtAdd(mfdtScale(uy, ca), mfdtScale(uz, sa))
		puz := mfdtAdd(mfdtScale(uy, -sa), mfdtScale(uz, ca))
		center := mfdtAdd(mfdtV3(x, boardH*0.5, z), mfdtScale(uz, -side*0.16))

		// Frame & legs.
		frameMat := out.accent
		if cyber {
			frameMat = out.chrome
		}
		frameMat.addOrientedBox(center, ux, puy, puz, boardW+0.08, boardH+0.06, 0.04)
		// Dark chalkboard / glowing holo face.
		faceCenter := mfdtAdd(center, mfdtScale(puz, -side*0.024))
		if cyber {
			out.light.addOrientedBox(faceCenter, ux, puy, puz, boardW-0.04, boardH-0.14, 0.015)
		} else {
			out.sign.addOrientedBox(faceCenter, ux, puy, puz, boardW-0.02, boardH-0.12, 0.015)
			// Chalk menu header stripe.
			out.light.addOrientedBox(mfdtAdd(faceCenter, mfdtScale(puy, boardH*0.24)), ux, puy, puz, boardW*0.65, 0.06, 0.02)
		}
	}
	// Top hinge bar.
	out.chrome.addOrientedBox(mfdtV3(x, boardH+0.02, z), ux, uy, uz, boardW+0.10, 0.04, 0.06)
}

func mfdtAddHeadlightsAndTaillights(out *mfdtParts, bodyW, floorY, frontZ, rearZ float64, round bool) {
	hlY := floorY + 0.52
	tlY := floorY + 0.44
	for _, s := range []float64{-1, 1} {
		hx := s * (bodyW*0.5 - 0.26)
		if round {
			out.chrome.addCylinder(mfdtV3(hx, hlY, frontZ-0.02), mfdtV3(hx, hlY, frontZ+0.05), 0.13, 0.13, 14)
			out.light.addCylinder(mfdtV3(hx, hlY, frontZ+0.03), mfdtV3(hx, hlY, frontZ+0.065), 0.105, 0.105, 14)
		} else {
			out.chrome.addBox(hx, hlY, frontZ+0.02, 0.28, 0.16, 0.06)
			out.light.addBox(hx, hlY, frontZ+0.045, 0.23, 0.12, 0.03)
		}
		// Taillights.
		out.accent.addBox(hx, tlY, rearZ-0.025, 0.16, 0.22, 0.05)
		out.light.addBox(hx, tlY+0.04, rearZ-0.04, 0.12, 0.10, 0.025)
	}
}

// -----------------------------------------------------------------------------
// Preset Builders
// -----------------------------------------------------------------------------

// mfdtBuildTaco builds a classic boxy step-van street taco truck.
func mfdtBuildTaco(opts mfdtOptions, rng *mfdtRNG, out *mfdtParts) {
	bodyW := 2.15
	bodyL := 5.50
	floorY := 0.46
	bodyH := 2.10
	roofY := floorY + bodyH
	frontZ := bodyL * 0.5
	rearZ := -bodyL * 0.5

	// Main cargo/kitchen box (-2.75 .. +1.55).
	cargoL := 4.30
	cargoCenterZ := rearZ + cargoL*0.5
	out.body.addBox(0, floorY+bodyH*0.5, cargoCenterZ, bodyW, bodyH, cargoL)

	// Stepped front cab (+1.55 .. +2.75).
	cabL := 1.20
	cabCenterZ := frontZ - cabL*0.5
	out.body.addBox(0, floorY+0.62, cabCenterZ, bodyW-0.04, 1.24, cabL)
	// Upper cab windshield frame.
	out.body.addBox(0, floorY+1.62, cabCenterZ-0.14, bodyW-0.06, 0.84, cabL-0.28)
	// Slightly raked front windshield glass.
	out.glass.addBoxRotX(0, floorY+1.58, frontZ-0.26, bodyW-0.24, 0.68, 0.06, -0.18)
	// Side cab windows.
	for _, s := range []float64{-1, 1} {
		out.glass.addBox(s*(bodyW*0.5-0.01), floorY+1.58, cabCenterZ-0.10, 0.05, 0.58, 0.72)
	}
	// Front chrome radiator grille.
	out.chrome.addBox(0, floorY+0.52, frontZ+0.015, bodyW*0.54, 0.44, 0.04)
	for i := -2; i <= 2; i++ {
		out.rubber.addBox(0, floorY+0.52+float64(i)*0.075, frontZ+0.035, bodyW*0.48, 0.025, 0.02)
	}

	// Fiesta accent belt stripe wrapping around sides & rear.
	stripeY := floorY + 0.58
	out.accent.addBox(-bodyW*0.5-0.01, stripeY, cargoCenterZ, 0.03, 0.24, cargoL+0.02)
	out.accent.addBox(bodyW*0.5+0.01, stripeY, cargoCenterZ, 0.03, 0.24, cargoL+0.02)
	out.accent.addBox(0, stripeY, rearZ-0.01, bodyW+0.02, 0.24, 0.03)
	// Roof trim edge.
	out.chrome.addBox(0, roofY+0.03, cargoCenterZ, bodyW+0.06, 0.06, cargoL+0.06)

	// Rear double doors seam & step.
	out.chrome.addBox(0, floorY+0.95, rearZ-0.02, 0.04, 1.72, 0.03)
	out.chrome.addBox(-0.12, floorY+0.95, rearZ-0.04, 0.05, 0.14, 0.04)
	out.chrome.addBox(0.12, floorY+0.95, rearZ-0.04, 0.05, 0.14, 0.04)

	// Wheels, bumpers, mirrors, headlights.
	mfdtAddWheelSet(out, bodyW*0.5-0.12, 0.38, 0.38, 0.26, frontZ-0.92, rearZ+1.18, false)
	mfdtAddBumpersAndMirrors(out, bodyW, floorY, frontZ, rearZ, roofY)
	mfdtAddHeadlightsAndTaillights(out, bodyW, floorY, frontZ, rearZ, true)

	// Side serving window on +X.
	mfdtAddServingWindow(out, bodyW*0.5, -0.35, 2.25, floorY+0.78, 0.96, opts.Open, "hatch", rng)

	// Roof exhaust hood & AC unit.
	mfdtAddRoofExhaust(out, roofY, -0.75, false)

	// Roof taco marquee sign + sidewalk A-frame chalkboard.
	if opts.Sign {
		signZ := 0.85
		// Mounting brackets & marquee base.
		out.chrome.addBox(0, roofY+0.08, signZ, 1.55, 0.12, 0.28)
		out.accent.addBox(0, roofY+0.34, signZ, 1.48, 0.42, 0.18)
		out.light.addBox(0, roofY+0.34, signZ+0.095, 1.32, 0.28, 0.03)
		out.light.addBox(0, roofY+0.34, signZ-0.095, 1.32, 0.28, 0.03)
		// Sculpted oversized taco shell perched above marquee.
		tacoY := roofY + 0.62
		out.body.addSphere(0, tacoY, signZ, 0.56, 0.34, 0.16, 10, 14)
		out.accent.addSphere(0, tacoY+0.12, signZ, 0.48, 0.16, 0.19, 8, 12)
		// Sidewalk A-frame chalkboard menu on +X.
		mfdtAddAFrameChalkboard(out, bodyW*0.5+0.92, 1.25, -0.22+rng.rangeFloat(-0.12, 0.12), false)
	}
}

// mfdtBuildCoffee builds a retro rounded pastel European barista camper van.
func mfdtBuildCoffee(opts mfdtOptions, rng *mfdtRNG, out *mfdtParts) {
	bodyW := 1.94
	bodyL := 4.55
	floorY := 0.40
	lowerH := 0.92
	upperH := 0.88
	roofY := floorY + lowerH + upperH
	frontZ := bodyL * 0.5
	rearZ := -bodyL * 0.5

	// Lower pastel body hull.
	out.body.addBox(0, floorY+lowerH*0.5, 0, bodyW, lowerH, bodyL)
	// Upper cream/accent greenhouse with rounded chamfered roof layers.
	out.accent.addBox(0, floorY+lowerH+upperH*0.42, -0.05, bodyW-0.08, upperH*0.84, bodyL-0.22)
	out.accent.addBox(0, roofY-0.02, -0.06, bodyW-0.28, 0.18, bodyL-0.46)
	out.accent.addBox(0, roofY+0.08, -0.06, bodyW-0.56, 0.10, bodyL-0.78)

	// Retro V-nose front trim & chrome emblem medallion.
	out.chrome.addBox(0, floorY+lowerH+0.02, frontZ+0.015, bodyW-0.04, 0.06, 0.04)
	out.chrome.addCylinder(mfdtV3(0, floorY+0.66, frontZ), mfdtV3(0, floorY+0.66, frontZ+0.05), 0.17, 0.17, 16)
	// Split vintage front windshield.
	out.glass.addBoxRotX(-0.42, floorY+lowerH+0.40, frontZ-0.06, 0.76, 0.56, 0.05, -0.14)
	out.glass.addBoxRotX(0.42, floorY+lowerH+0.40, frontZ-0.06, 0.76, 0.56, 0.05, -0.14)
	// Side cab windows.
	for _, s := range []float64{-1, 1} {
		out.glass.addBox(s*(bodyW*0.5-0.03), floorY+lowerH+0.40, frontZ-0.68, 0.05, 0.52, 0.74)
	}
	// Corrugated retro side ribs on driver side (-X).
	for i := 0; i < 4; i++ {
		ry := floorY + 0.24 + float64(i)*0.16
		out.chrome.addBox(-bodyW*0.5-0.01, ry, -0.35, 0.025, 0.03, bodyL-1.10)
	}

	// Wheels, bumpers, mirrors, round vintage headlights.
	mfdtAddWheelSet(out, bodyW*0.5-0.10, 0.34, 0.34, 0.23, frontZ-0.84, rearZ+0.96, false)
	mfdtAddBumpersAndMirrors(out, bodyW, floorY, frontZ, rearZ, roofY)
	mfdtAddHeadlightsAndTaillights(out, bodyW, floorY, frontZ, rearZ, true)

	// Side barista serving window with striped canvas awning.
	mfdtAddServingWindow(out, bodyW*0.5, -0.35, 1.95, floorY+0.72, 0.84, opts.Open, "striped", rng)

	// Espresso machine & stacked paper coffee cups on the open counter.
	if opts.Open {
		ex := bodyW*0.5 + 0.16
		ey := floorY + 0.72
		// Chrome espresso machine.
		out.chrome.addBox(ex, ey+0.18, -0.95, 0.26, 0.34, 0.34)
		out.accent.addBox(ex+0.12, ey+0.26, -0.95, 0.04, 0.14, 0.28)
		// Stacked paper cups.
		for i := 0; i < 3; i++ {
			out.accent.addCylinder(
				mfdtV3(ex+0.04, ey+0.01+float64(i)*0.07, -0.52),
				mfdtV3(ex+0.04, ey+0.09+float64(i)*0.07, -0.52),
				0.032, 0.040, 10,
			)
		}
	}

	// Vintage roof rack with wooden slats & coffee crate.
	rackY := roofY + 0.18
	out.chrome.addBox(0, rackY, -0.72, bodyW-0.54, 0.04, 1.75)
	for _, s := range []float64{-1, 1} {
		out.chrome.addBox(s*(bodyW*0.5-0.27), rackY+0.07, -0.72, 0.03, 0.12, 1.75)
	}
	out.awning.addBox(-0.14, rackY+0.20, -0.88, 0.62, 0.34, 0.56)

	if opts.Sign {
		// Circular retro coffee-cup roof emblem sign.
		signZ := 0.82
		out.chrome.addCylinder(mfdtV3(0, roofY+0.10, signZ), mfdtV3(0, roofY+0.32, signZ), 0.05, 0.05, 10)
		out.awning.addCylinder(mfdtV3(0, roofY+0.64, signZ-0.06), mfdtV3(0, roofY+0.64, signZ+0.06), 0.36, 0.36, 18)
		out.light.addCylinder(mfdtV3(0, roofY+0.64, signZ-0.07), mfdtV3(0, roofY+0.64, signZ+0.07), 0.28, 0.28, 16)
		// Sidewalk A-frame chalkboard menu.
		mfdtAddAFrameChalkboard(out, bodyW*0.5+0.88, 1.05, -0.18+rng.rangeFloat(-0.10, 0.10), false)
	}
}

// mfdtBuildRamen builds a Japanese night-market kei-truck ramen mobile stall.
func mfdtBuildRamen(opts mfdtOptions, rng *mfdtRNG, out *mfdtParts) {
	cabW := 1.62
	stallW := 1.72
	totalL := 3.95
	floorY := 0.42
	frontZ := totalL * 0.5
	rearZ := -totalL * 0.5

	// Compact flat-nose Japanese kei-truck cab (+0.78 .. +1.975).
	cabL := 1.20
	cabZ := frontZ - cabL*0.5
	cabH := 1.48
	out.body.addBox(0, floorY+cabH*0.5, cabZ, cabW, cabH, cabL)
	// Steep vertical kei windshield & side windows.
	out.glass.addBoxRotX(0, floorY+1.04, frontZ-0.04, cabW-0.18, 0.56, 0.05, -0.08)
	for _, s := range []float64{-1, 1} {
		out.glass.addBox(s*(cabW*0.5-0.01), floorY+1.04, cabZ-0.04, 0.04, 0.50, 0.66)
	}

	// Truck bed chassis & timber-framed ramen stall box (-1.975 .. +0.72).
	stallL := 2.70
	stallZ := rearZ + stallL*0.5
	stallH := 1.88
	roofY := floorY + stallH
	out.body.addBox(0, floorY+0.34, stallZ, stallW, 0.68, stallL)
	// Timber corner posts & upper wooden stall walls.
	out.accent.addBox(0, floorY+0.68+(stallH-0.68)*0.5, stallZ, stallW-0.04, stallH-0.68, stallL-0.04)
	// Pitched wooden eaves roof overhanging the +X serving side.
	out.accent.addBoxRotZ(0.18, roofY+0.12, stallZ, stallW+0.72, 0.11, stallL+0.24, -0.14)
	out.chrome.addBox(0, roofY+0.19, stallZ, stallW+0.14, 0.05, stallL+0.26)

	// Compact kei-truck wheels, bumpers, rectangular headlights.
	mfdtAddWheelSet(out, cabW*0.5-0.08, 0.30, 0.30, 0.20, frontZ-0.58, rearZ+0.78, false)
	mfdtAddBumpersAndMirrors(out, cabW, floorY, frontZ, rearZ, floorY+cabH)
	mfdtAddHeadlightsAndTaillights(out, cabW, floorY, frontZ, rearZ, false)

	// Ramen stall serving opening on +X.
	winSillY := floorY + 0.72
	winH := 0.94
	winLen := stallL - 0.36
	out.interior.addBox(stallW*0.5-0.04, winSillY+winH*0.5, stallZ, 0.06, winH, winLen)

	if opts.Open {
		// Wooden/stainless ramen bar counter.
		out.accent.addBox(stallW*0.5+0.24, winSillY-0.02, stallZ, 0.48, 0.06, winLen+0.12)
		for _, dz := range []float64{-winLen * 0.38, winLen * 0.38} {
			out.accent.addBoxRotZ(stallW*0.5+0.20, winSillY-0.18, stallZ+dz, 0.34, 0.04, 0.04, 0.65)
		}

		// Hanging fabric noren curtains (5 panels with subtle deterministic sway).
		norenCount := 5
		panelW := (winLen - 0.08) / float64(norenCount)
		for i := 0; i < norenCount; i++ {
			nz := stallZ - winLen*0.5 + 0.04 + (float64(i)+0.5)*panelW
			sway := rng.rangeFloat(-0.08, 0.08)
			out.awning.addBoxRotZ(stallW*0.5+0.06, winSillY+winH-0.20, nz, 0.025, 0.42, panelW*0.86, sway)
		}

		// Ramen bowls on the counter.
		for i := 0; i < 2; i++ {
			bz := stallZ - 0.45 + float64(i)*0.82
			out.body.addCylinder(mfdtV3(stallW*0.5+0.24, winSillY+0.01, bz), mfdtV3(stallW*0.5+0.24, winSillY+0.10, bz), 0.06, 0.11, 12)
			out.accent.addCylinder(mfdtV3(stallW*0.5+0.24, winSillY+0.085, bz), mfdtV3(stallW*0.5+0.24, winSillY+0.095, bz), 0.095, 0.095, 12)
		}

		// Two compact wooden street stools on the sidewalk beside the counter.
		for _, sz := range []float64{stallZ - 0.55, stallZ + 0.45} {
			sx := stallW*0.5 + 0.68
			stoolH := 0.46
			out.accent.addBox(sx, stoolH, sz, 0.30, 0.04, 0.30)
			for _, lx := range []float64{-0.11, 0.11} {
				for _, lz := range []float64{-0.11, 0.11} {
					out.accent.addBox(sx+lx, stoolH*0.5, sz+lz, 0.035, stoolH, 0.035)
				}
			}
		}
	} else {
		// Closed wooden shutters.
		out.accent.addBox(stallW*0.5+0.02, winSillY+winH*0.5, stallZ, 0.05, winH, winLen)
	}

	// Glowing red chochin paper lanterns hanging under the +X eaves.
	for i := 0; i < 3; i++ {
		lz := stallZ - 0.85 + float64(i)*0.85
		lx := stallW*0.5 + 0.44
		ly := roofY - 0.24 + rng.rangeFloat(-0.02, 0.02)
		out.chrome.addCylinder(mfdtV3(lx, roofY+0.04, lz), mfdtV3(lx, ly+0.18, lz), 0.008, 0.008, 6)
		out.rubber.addCylinder(mfdtV3(lx, ly+0.15, lz), mfdtV3(lx, ly+0.19, lz), 0.065, 0.065, 10)
		out.light.addSphere(lx, ly, lz, 0.11, 0.16, 0.11, 8, 12)
		out.rubber.addCylinder(mfdtV3(lx, ly-0.19, lz), mfdtV3(lx, ly-0.15, lz), 0.065, 0.065, 10)
	}

	// Roof exhaust flue.
	out.chrome.addCylinder(mfdtV3(-0.32, roofY+0.16, stallZ-0.65), mfdtV3(-0.32, roofY+0.78, stallZ-0.65), 0.09, 0.09, 12)
	out.chrome.addCylinder(mfdtV3(-0.32, roofY+0.78, stallZ-0.65), mfdtV3(-0.32, roofY+0.86, stallZ-0.65), 0.15, 0.04, 12)

	if opts.Sign {
		// Rooftop illuminated ramen signboard & sidewalk A-frame menu.
		out.accent.addBox(0, roofY+0.44, stallZ+0.72, 1.18, 0.46, 0.14)
		out.light.addBox(0, roofY+0.44, stallZ+0.795, 1.04, 0.34, 0.025)
		out.light.addBox(0, roofY+0.44, stallZ+0.645, 1.04, 0.34, 0.025)
		mfdtAddAFrameChalkboard(out, stallW*0.5+0.84, frontZ-0.38, -0.25+rng.rangeFloat(-0.10, 0.10), false)
	}
}

// mfdtBuildIceCream builds a classic white-and-pink neighborhood ice-cream van.
func mfdtBuildIceCream(opts mfdtOptions, rng *mfdtRNG, out *mfdtParts) {
	bodyW := 2.04
	bodyL := 4.95
	floorY := 0.42
	bodyH := 1.98
	roofY := floorY + bodyH
	frontZ := bodyL * 0.5
	rearZ := -bodyL * 0.5

	// Main white step-van body with pastel pink lower skirt & rounded roof cap.
	out.body.addBox(0, floorY+bodyH*0.5, -0.15, bodyW, bodyH, bodyL-0.45)
	out.body.addBox(0, roofY+0.07, -0.15, bodyW-0.26, 0.14, bodyL-0.68)
	// Pastel pink lower skirt wrapping sides and rear.
	skirtH := 0.56
	out.accent.addBox(-bodyW*0.5-0.01, floorY+skirtH*0.5, -0.15, 0.03, skirtH, bodyL-0.43)
	out.accent.addBox(bodyW*0.5+0.01, floorY+skirtH*0.5, -0.15, 0.03, skirtH, bodyL-0.43)
	out.accent.addBox(0, floorY+skirtH*0.5, rearZ-0.01, bodyW+0.02, skirtH, 0.03)

	// Friendly rounded front cab nose.
	cabL := 0.72
	cabZ := frontZ - cabL*0.5
	out.body.addBox(0, floorY+0.58, cabZ, bodyW-0.06, 1.16, cabL)
	out.accent.addBox(0, floorY+0.28, frontZ+0.01, bodyW-0.08, 0.54, 0.03)
	out.glass.addBoxRotX(0, floorY+1.46, frontZ-0.34, bodyW-0.26, 0.64, 0.05, -0.22)
	for _, s := range []float64{-1, 1} {
		out.glass.addBox(s*(bodyW*0.5-0.01), floorY+1.46, frontZ-0.84, 0.05, 0.56, 0.68)
	}

	// Wheels, bumpers, mirrors, round headlights.
	mfdtAddWheelSet(out, bodyW*0.5-0.11, 0.35, 0.35, 0.24, frontZ-0.86, rearZ+1.06, false)
	mfdtAddBumpersAndMirrors(out, bodyW, floorY, frontZ, rearZ, roofY)
	mfdtAddHeadlightsAndTaillights(out, bodyW, floorY, frontZ, rearZ, true)

	// Serving window with striped pastel awning.
	mfdtAddServingWindow(out, bodyW*0.5, -0.45, 2.05, floorY+0.74, 0.88, opts.Open, "striped", rng)

	// Twin rooftop megaphone PA speakers for the ice-cream jingle.
	for _, sx := range []float64{-0.46, 0.46} {
		out.chrome.addCylinder(mfdtV3(sx, roofY+0.12, frontZ-1.02), mfdtV3(sx, roofY+0.30, frontZ-1.02), 0.04, 0.04, 8)
		out.chrome.addCylinder(mfdtV3(sx, roofY+0.34, frontZ-1.14), mfdtV3(sx, roofY+0.34, frontZ-0.78), 0.05, 0.16, 12)
	}

	// Compact roof AC unit.
	out.body.addBox(0, roofY+0.22, rearZ+0.95, 0.82, 0.24, 0.86)

	if opts.Sign {
		// Oversized pastel ice-cream cone sign mounted on the roof.
		coneZ := 0.25
		coneBaseY := roofY + 0.16
		out.chrome.addCylinder(mfdtV3(0, coneBaseY-0.04, coneZ), mfdtV3(0, coneBaseY+0.08, coneZ), 0.24, 0.20, 12)
		// Waffle cone (inverted cone pointing down).
		out.awning.addCylinder(mfdtV3(0, coneBaseY+0.04, coneZ), mfdtV3(0, coneBaseY+0.74, coneZ), 0.05, 0.28, 14)
		// Stacked pastel ice-cream scoops on top.
		out.accent.addSphere(0, coneBaseY+0.88, coneZ, 0.30, 0.26, 0.30, 10, 14)
		out.light.addSphere(0, coneBaseY+1.16, coneZ, 0.23, 0.21, 0.23, 10, 14)
		out.accent.addSphere(0, coneBaseY+1.37, coneZ, 0.08, 0.08, 0.08, 8, 10)
		// Sidewalk A-frame menu board.
		mfdtAddAFrameChalkboard(out, bodyW*0.5+0.88, 1.08, -0.20+rng.rangeFloat(-0.10, 0.10), false)
	}
}

// mfdtBuildBurger builds a bold red-and-yellow gourmet burger food truck.
func mfdtBuildBurger(opts mfdtOptions, rng *mfdtRNG, out *mfdtParts) {
	bodyW := 2.22
	bodyL := 5.80
	floorY := 0.48
	bodyH := 2.14
	roofY := floorY + bodyH
	frontZ := bodyL * 0.5
	rearZ := -bodyL * 0.5

	// Heavy-duty extended kitchen box.
	cargoL := 4.55
	cargoZ := rearZ + cargoL*0.5
	out.body.addBox(0, floorY+bodyH*0.5, cargoZ, bodyW, bodyH, cargoL)

	// Bold front truck cab.
	cabL := 1.25
	cabZ := frontZ - cabL*0.5
	out.body.addBox(0, floorY+0.64, cabZ, bodyW-0.04, 1.28, cabL)
	out.body.addBox(0, floorY+1.66, cabZ-0.16, bodyW-0.06, 0.86, cabL-0.30)
	out.glass.addBoxRotX(0, floorY+1.62, frontZ-0.28, bodyW-0.24, 0.70, 0.06, -0.16)
	for _, s := range []float64{-1, 1} {
		out.glass.addBox(s*(bodyW*0.5-0.01), floorY+1.62, cabZ-0.12, 0.05, 0.58, 0.74)
	}

	// Heavy chrome grille & dual vertical rear exhaust pipes.
	out.chrome.addBox(0, floorY+0.56, frontZ+0.02, bodyW*0.60, 0.48, 0.05)
	for _, sx := range []float64{-bodyW*0.5 + 0.14, bodyW*0.5 - 0.14} {
		out.chrome.addCylinder(mfdtV3(sx, floorY+0.20, rearZ-0.06), mfdtV3(sx, roofY+0.36, rearZ-0.06), 0.045, 0.045, 10)
	}

	// Bold yellow racing stripe & checker blocks along the beltline.
	stripeY := floorY + 0.56
	out.accent.addBox(-bodyW*0.5-0.01, stripeY, cargoZ, 0.03, 0.28, cargoL+0.02)
	out.accent.addBox(bodyW*0.5+0.01, stripeY, cargoZ, 0.03, 0.28, cargoL+0.02)
	out.accent.addBox(0, stripeY, rearZ-0.01, bodyW+0.02, 0.28, 0.03)
	out.chrome.addBox(0, roofY+0.03, cargoZ, bodyW+0.06, 0.06, cargoL+0.06)

	// Dual rear wheels, bumpers, mirrors, rectangular headlights.
	mfdtAddWheelSet(out, bodyW*0.5-0.14, 0.40, 0.40, 0.26, frontZ-0.96, rearZ+1.26, true)
	mfdtAddBumpersAndMirrors(out, bodyW, floorY, frontZ, rearZ, roofY)
	mfdtAddHeadlightsAndTaillights(out, bodyW, floorY, frontZ, rearZ, false)

	// Wide serving window with raised hydraulic awning hatch.
	mfdtAddServingWindow(out, bodyW*0.5, -0.38, 2.48, floorY+0.80, 0.98, opts.Open, "hatch", rng)

	// Heavy-duty wide roof exhaust hood.
	mfdtAddRoofExhaust(out, roofY, -0.82, true)

	if opts.Sign {
		// Wide backlit roof menu marquee + sculpted layered burger emblem.
		signZ := 0.96
		out.chrome.addBox(0, roofY+0.08, signZ, 1.88, 0.12, 0.26)
		out.accent.addBox(0, roofY+0.42, signZ, 1.82, 0.56, 0.18)
		out.light.addBox(0, roofY+0.42, signZ+0.095, 1.66, 0.42, 0.03)
		out.light.addBox(0, roofY+0.42, signZ-0.095, 1.66, 0.42, 0.03)
		// Sculpted burger on top of marquee (bottom bun, patty, cheese, top bun).
		by := roofY + 0.76
		out.awning.addCylinder(mfdtV3(0, by, signZ), mfdtV3(0, by+0.10, signZ), 0.34, 0.34, 14)
		out.sign.addCylinder(mfdtV3(0, by+0.10, signZ), mfdtV3(0, by+0.20, signZ), 0.36, 0.36, 14)
		out.accent.addBox(0, by+0.21, signZ, 0.64, 0.035, 0.64)
		out.awning.addSphere(0, by+0.24, signZ, 0.35, 0.22, 0.35, 8, 14)
		// Sidewalk A-frame chalkboard menu.
		mfdtAddAFrameChalkboard(out, bodyW*0.5+0.96, 1.38, -0.24+rng.rangeFloat(-0.10, 0.10), false)
	}
}

// mfdtBuildCyber builds a futuristic cyberpunk glowing neon noodle-bar hover-van.
func mfdtBuildCyber(opts mfdtOptions, rng *mfdtRNG, out *mfdtParts) {
	bodyW := 2.24
	bodyL := 5.40
	floorY := 0.54
	bodyH := 1.92
	roofY := floorY + bodyH
	frontZ := bodyL * 0.5
	rearZ := -bodyL * 0.5

	// Angular chamfered hover-van hull.
	out.body.addBox(0, floorY+bodyH*0.46, -0.10, bodyW, bodyH*0.86, bodyL-0.55)
	// Tapered roof armor deck.
	out.body.addBox(0, roofY-0.04, -0.14, bodyW-0.32, 0.22, bodyL-0.90)
	// Raked sci-fi nose wedge.
	out.body.addBoxRotX(0, floorY+0.52, frontZ-0.32, bodyW-0.08, 0.92, 0.72, 0.26)
	// Armored visor brow & wrap-around cyber windshield.
	out.glass.addBoxRotX(0, floorY+1.36, frontZ-0.46, bodyW-0.16, 0.68, 0.08, -0.44)
	out.awning.addBox(0, floorY+1.72, frontZ-0.56, bodyW-0.12, 0.14, 0.42)

	// Glowing neon side & front trim strips.
	out.light.addBox(0, floorY+0.58, frontZ-0.02, bodyW-0.24, 0.08, 0.08)
	out.accent.addBox(-bodyW*0.5-0.02, floorY+0.42, -0.10, 0.04, 0.10, bodyL-0.70)
	out.accent.addBox(bodyW*0.5+0.02, floorY+0.42, -0.10, 0.04, 0.10, bodyL-0.70)
	out.light.addBox(0, floorY+0.48, rearZ-0.02, bodyW-0.28, 0.10, 0.06)

	// 4 underslung vectored hover thruster pods + grounded landing skids at y=0.
	thrusterCoords := [][2]float64{
		{-bodyW*0.5 + 0.12, frontZ - 1.05},
		{bodyW*0.5 - 0.12, frontZ - 1.05},
		{-bodyW*0.5 + 0.12, rearZ + 1.08},
		{bodyW*0.5 - 0.12, rearZ + 1.08},
	}
	for _, tc := range thrusterCoords {
		tx, tz := tc[0], tc[1]
		// Armored thruster shroud.
		out.chrome.addCylinder(mfdtV3(tx, 0.20, tz), mfdtV3(tx, floorY+0.08, tz), 0.36, 0.42, 14)
		// Glowing downward thruster emitter core.
		out.light.addCylinder(mfdtV3(tx, 0.14, tz), mfdtV3(tx, 0.22, tz), 0.26, 0.30, 14)
	}
	// Grounded twin landing skids resting cleanly on y=0.
	for _, sx := range []float64{-bodyW*0.5 + 0.36, bodyW*0.5 - 0.36} {
		out.rubber.addBox(sx, 0.04, -0.05, 0.14, 0.08, bodyL-1.45)
		out.chrome.addBox(sx, 0.28, frontZ-1.15, 0.08, 0.44, 0.12)
		out.chrome.addBox(sx, 0.28, rearZ+1.15, 0.08, 0.44, 0.12)
	}

	// Rear reactor cooling fins.
	for i := -2; i <= 2; i++ {
		out.chrome.addBox(float64(i)*0.26, floorY+1.12, rearZ-0.06, 0.06, 0.72, 0.16)
	}

	// Cyber serving bay on +X with gullwing hatch.
	mfdtAddServingWindow(out, bodyW*0.5, -0.25, 2.30, floorY+0.68, 0.92, opts.Open, "cyber", rng)

	// Rooftop cooling rack & twin comms antennas.
	out.chrome.addBox(-0.22, roofY+0.18, -0.95, 1.05, 0.28, 1.25)
	for _, sx := range []float64{-0.68, -0.46} {
		out.chrome.addCylinder(mfdtV3(sx, roofY+0.22, rearZ+0.55), mfdtV3(sx, roofY+1.18, rearZ+0.55), 0.018, 0.008, 8)
		out.light.addSphere(sx, roofY+1.20, rearZ+0.55, 0.04, 0.04, 0.04, 6, 8)
	}

	if opts.Sign {
		// Holographic kanji/menu signage panels on angled roof pylons.
		for i, dz := range []float64{0.35, 1.15} {
			out.chrome.addBox(0.32, roofY+0.26, dz, 0.08, 0.42, 0.08)
			h := 0.62 + float64(i)*0.18
			out.light.addBox(0.36, roofY+0.56+float64(i)*0.10, dz, 0.04, h, 0.56)
			out.accent.addBox(0.36, roofY+0.56+float64(i)*0.10+h*0.5+0.03, dz, 0.06, 0.05, 0.60)
		}
		// Large vertical neon holo-blade on roof.
		out.light.addBox(-0.26, roofY+0.78, 0.68, 0.04, 0.92, 1.22)
		out.accent.addBox(-0.26, roofY+0.30, 0.68, 0.10, 0.08, 1.28)
		// Sidewalk cyber holo-kiosk A-frame sign.
		mfdtAddAFrameChalkboard(out, bodyW*0.5+0.96, 1.28, -0.22+rng.rangeFloat(-0.12, 0.12), true)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly & GLB Export
// -----------------------------------------------------------------------------

func mfdtBuildFoodTruck(opts mfdtOptions) (*scenemodel.Built, mfdtReport, error) {
	if !mfdtValidPreset(opts.Preset) {
		return nil, mfdtReport{}, fmt.Errorf("gen mesh foodtruck: unsupported style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mfdtReport{}, fmt.Errorf("gen mesh foodtruck: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Color != "" && !mfdtValidColor(opts.Color) {
		return nil, mfdtReport{}, fmt.Errorf("gen mesh foodtruck: unsupported color %q", opts.Color)
	}

	rng := mfdtNewRNG(opts.Seed)
	pal := mfdtBuildPalette(opts.Preset, opts.Color, opts.Lit)
	out := mfdtNewParts()

	switch opts.Preset {
	case "taco":
		mfdtBuildTaco(opts, rng, out)
	case "coffee":
		mfdtBuildCoffee(opts, rng, out)
	case "ramen":
		mfdtBuildRamen(opts, rng, out)
	case "icecream":
		mfdtBuildIceCream(opts, rng, out)
	case "burger":
		mfdtBuildBurger(opts, rng, out)
	case "cyber":
		mfdtBuildCyber(opts, rng, out)
	}

	bMin, bMax := out.scaleAndGround(opts.Scale)

	type matDef struct {
		name string
		sm   *mfdtSubmesh
		mat  scenemodel.Material
	}
	matDefs := []matDef{
		{
			name: "foodtruck_body",
			sm:   out.body,
			mat: scenemodel.Material{
				Name: "foodtruck_body",
				BaseColor: math3d.Vec4{
					X: float32(pal.bodyColor[0]),
					Y: float32(pal.bodyColor[1]),
					Z: float32(pal.bodyColor[2]),
					W: 1.0,
				},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			name: "foodtruck_accent",
			sm:   out.accent,
			mat: scenemodel.Material{
				Name: "foodtruck_accent",
				BaseColor: math3d.Vec4{
					X: float32(pal.accentColor[0]),
					Y: float32(pal.accentColor[1]),
					Z: float32(pal.accentColor[2]),
					W: 1.0,
				},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			name: "foodtruck_chrome",
			sm:   out.chrome,
			mat: scenemodel.Material{
				Name: "foodtruck_chrome",
				BaseColor: math3d.Vec4{
					X: float32(pal.chromeColor[0]),
					Y: float32(pal.chromeColor[1]),
					Z: float32(pal.chromeColor[2]),
					W: 1.0,
				},
				Roughness: pal.chromeRough,
				Metallic:  pal.chromeMetal,
			},
		},
		{
			name: "foodtruck_glass",
			sm:   out.glass,
			mat: scenemodel.Material{
				Name: "foodtruck_glass",
				BaseColor: math3d.Vec4{
					X: float32(pal.glassColor[0]),
					Y: float32(pal.glassColor[1]),
					Z: float32(pal.glassColor[2]),
					W: 1.0,
				},
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			name: "foodtruck_rubber",
			sm:   out.rubber,
			mat: scenemodel.Material{
				Name: "foodtruck_rubber",
				BaseColor: math3d.Vec4{
					X: float32(pal.rubberColor[0]),
					Y: float32(pal.rubberColor[1]),
					Z: float32(pal.rubberColor[2]),
					W: 1.0,
				},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			name: "foodtruck_interior",
			sm:   out.interior,
			mat: scenemodel.Material{
				Name: "foodtruck_interior",
				BaseColor: math3d.Vec4{
					X: float32(pal.interiorColor[0]),
					Y: float32(pal.interiorColor[1]),
					Z: float32(pal.interiorColor[2]),
					W: 1.0,
				},
				Roughness: 0.45,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(pal.interiorColor[0]) * pal.interiorGlow,
					Y: float32(pal.interiorColor[1]) * pal.interiorGlow,
					Z: float32(pal.interiorColor[2]) * pal.interiorGlow,
				},
			},
		},
		{
			name: "foodtruck_awning",
			sm:   out.awning,
			mat: scenemodel.Material{
				Name: "foodtruck_awning",
				BaseColor: math3d.Vec4{
					X: float32(pal.awningColor[0]),
					Y: float32(pal.awningColor[1]),
					Z: float32(pal.awningColor[2]),
					W: 1.0,
				},
				Roughness: pal.awningRough,
				Metallic:  0.05,
			},
		},
		{
			name: "foodtruck_sign",
			sm:   out.sign,
			mat: scenemodel.Material{
				Name: "foodtruck_sign",
				BaseColor: math3d.Vec4{
					X: float32(pal.signColor[0]),
					Y: float32(pal.signColor[1]),
					Z: float32(pal.signColor[2]),
					W: 1.0,
				},
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
		{
			name: "foodtruck_light",
			sm:   out.light,
			mat: scenemodel.Material{
				Name: "foodtruck_light",
				BaseColor: math3d.Vec4{
					X: float32(pal.lightColor[0]),
					Y: float32(pal.lightColor[1]),
					Z: float32(pal.lightColor[2]),
					W: 1.0,
				},
				Roughness: 0.20,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(pal.lightColor[0]) * pal.lightGlow,
					Y: float32(pal.lightColor[1]) * pal.lightGlow,
					Z: float32(pal.lightColor[2]) * pal.lightGlow,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   md.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.name)
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("foodtruck")
	if err := root.AddChild(node); err != nil {
		return nil, mfdtReport{}, fmt.Errorf("gen mesh foodtruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"foodtruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "foodtruck",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := mfdtReport{
		Preset:      opts.Preset,
		Scale:       opts.Scale,
		Open:        opts.Open,
		Lit:         opts.Lit,
		Sign:        opts.Sign,
		Color:       pal.resolvedColor,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mfdtWriteGLB(outPath string, opts mfdtOptions) (mfdtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfdtReport{}, errors.New("gen mesh foodtruck: output path is required")
	}
	built, rep, err := mfdtBuildFoodTruck(opts)
	if err != nil {
		return mfdtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfdtReport{}, fmt.Errorf("gen mesh foodtruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfdtReport{}, fmt.Errorf("gen mesh foodtruck: mkdir: %w", err)
	}
	if err := mfdtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfdtReport{}, fmt.Errorf("gen mesh foodtruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mfdtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfoodtruck-*.tmp")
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
