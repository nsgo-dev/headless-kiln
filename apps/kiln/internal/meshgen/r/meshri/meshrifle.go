package meshri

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrflDefaultPreset = "carbine"
	mrflDefaultScale  = 1.0
	mrflDefaultSeed   = int64(1)
)

var MeshrifleCommand = &clikit.Command{
	Name:    "meshrifle",
	Summary: "Generate procedural tactical rifle, sniper, lever-action, bullpup, sci-fi pulse rifle, and armory rack GLBs",
	Define:  mrflDefine,
}

type mrflOptions struct {
	Preset        string
	Scale         float64
	Scope         bool
	ScopeSet      bool
	Bipod         bool
	BipodSet      bool
	Suppressor    bool
	SuppressorSet bool
	Finish        string
	Seed          int64
}

type mrflReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Finish     string     `json:"finish"`
	Scale      float64    `json:"scale"`
	Scope      bool       `json:"scope"`
	Bipod      bool       `json:"bipod"`
	Suppressor bool       `json:"suppressor"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mrflResult struct {
	clikit.Result
	mrflReport
}

func mrflDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		scale      float64
		scope      bool
		bipod      bool
		suppressor bool
		finish     string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mrflDefaultPreset, "weapon `style`: carbine, sniper, lever, bullpup, scifi, or rack")
	fs.Float64Var(&scale, "scale", mrflDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&scope, "scope", false, "include telescopic or red-dot optic (default depends on style)")
	fs.BoolVar(&bipod, "bipod", false, "include folding front bipod (default true for sniper, false otherwise)")
	fs.BoolVar(&suppressor, "suppressor", false, "attach cylindrical muzzle suppressor (default true for sniper, false otherwise)")
	fs.StringVar(&finish, "finish", "", "surface `finish`: tactical, tan, wood, arctic, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mrflDefaultSeed, "deterministic PRNG `seed` for variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh rifle takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh rifle needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "carbine", "sniper", "lever", "bullpup", "scifi", "rack":
		default:
			return clikit.Usagef("-style must be carbine, sniper, lever, bullpup, scifi, or rack, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "tactical", "tan", "wood", "arctic", "scifi":
			default:
				return clikit.Usagef("-finish must be tactical, tan, wood, arctic, or scifi, got %q", finish)
			}
		}

		scopeSet, bipodSet, suppSet := false, false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "scope":
				scopeSet = true
			case "bipod":
				bipodSet = true
			case "suppressor":
				suppSet = true
			}
		})

		opts := mrflOptions{
			Preset:        preset,
			Scale:         scale,
			Scope:         scope,
			ScopeSet:      scopeSet,
			Bipod:         bipod,
			BipodSet:      bipodSet,
			Suppressor:    suppressor,
			SuppressorSet: suppSet,
			Finish:        finish,
			Seed:          seed,
		}

		rep, err := mrflWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrflResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrifle"},
			mrflReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scope=%v, bipod=%v, suppressor=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scope, rep.Bipod, rep.Suppressor,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mrflRNG is a deterministic splitmix64-backed PRNG.
type mrflRNG struct {
	state uint64
}

func mrflNewRNG(seed int64) *mrflRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mrflRNG{state: s}
}

func (r *mrflRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrflRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mrflRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mrflVec3 is a double-precision 3D vector used during procedural construction.
type mrflVec3 struct {
	x, y, z float64
}

func mrflAdd3(a, b mrflVec3) mrflVec3 {
	return mrflVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mrflSub3(a, b mrflVec3) mrflVec3 {
	return mrflVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mrflScale3(a mrflVec3, s float64) mrflVec3 {
	return mrflVec3{a.x * s, a.y * s, a.z * s}
}

func mrflDot3(a, b mrflVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mrflCross3(a, b mrflVec3) mrflVec3 {
	return mrflVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mrflNorm3(v mrflVec3) mrflVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return mrflVec3{0, 1, 0}
	}
	inv := 1.0 / l
	return mrflVec3{v.x * inv, v.y * inv, v.z * inv}
}

// mrflSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mrflSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrflSubmesh) addVertex(p, n mrflVec3, u, v float64) uint32 {
	n = mrflNorm3(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrflSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrflSubmesh) addFlatQuad(p0, p1, p2, p3 mrflVec3) {
	n := mrflNorm3(mrflCross3(mrflSub3(p1, p0), mrflSub3(p2, p0)))
	uLen := math.Sqrt(mrflDot3(mrflSub3(p1, p0), mrflSub3(p1, p0)))
	vLen := math.Sqrt(mrflDot3(mrflSub3(p3, p0), mrflSub3(p3, p0)))
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uLen, 0)
	i2 := m.addVertex(p2, n, uLen, vLen)
	i3 := m.addVertex(p3, n, 0, vLen)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mrflSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y0, y1 := cy-sy*0.5, cy+sy*0.5
	z0, z1 := cz-sz*0.5, cz+sz*0.5

	p000 := mrflVec3{x0, y0, z0}
	p100 := mrflVec3{x1, y0, z0}
	p110 := mrflVec3{x1, y1, z0}
	p010 := mrflVec3{x0, y1, z0}
	p001 := mrflVec3{x0, y0, z1}
	p101 := mrflVec3{x1, y0, z1}
	p111 := mrflVec3{x1, y1, z1}
	p011 := mrflVec3{x0, y1, z1}

	m.addFlatQuad(p001, p101, p111, p011) // +Z
	m.addFlatQuad(p100, p000, p010, p110) // -Z
	m.addFlatQuad(p101, p100, p110, p111) // +X
	m.addFlatQuad(p000, p001, p011, p010) // -X
	m.addFlatQuad(p011, p111, p110, p010) // +Y
	m.addFlatQuad(p000, p100, p101, p001) // -Y
}

// addTaperedBox creates a lofted trapezoidal prism along X from x0 to x1.
func (m *mrflSubmesh) addTaperedBox(x0, x1, y0Bot, y0Top, y1Bot, y1Top, z0Half, z1Half float64) {
	if x1 <= x0 || z0Half <= 0 || z1Half <= 0 {
		return
	}
	p000 := mrflVec3{x0, y0Bot, -z0Half}
	p001 := mrflVec3{x0, y0Bot, z0Half}
	p010 := mrflVec3{x0, y0Top, -z0Half}
	p011 := mrflVec3{x0, y0Top, z0Half}

	p100 := mrflVec3{x1, y1Bot, -z1Half}
	p101 := mrflVec3{x1, y1Bot, z1Half}
	p110 := mrflVec3{x1, y1Top, -z1Half}
	p111 := mrflVec3{x1, y1Top, z1Half}

	m.addFlatQuad(p001, p101, p111, p011) // +Z
	m.addFlatQuad(p100, p000, p010, p110) // -Z
	m.addFlatQuad(p101, p100, p110, p111) // +X
	m.addFlatQuad(p000, p001, p011, p010) // -X
	m.addFlatQuad(p011, p111, p110, p010) // +Y
	m.addFlatQuad(p000, p100, p101, p001) // -Y
}

// addOrientedBox adds a rectangular beam from p0 to p1 with cross-section (thick, width).
func (m *mrflSubmesh) addOrientedBox(p0, p1 mrflVec3, thick, width float64) {
	dir := mrflSub3(p1, p0)
	length := math.Sqrt(mrflDot3(dir, dir))
	if length < 1e-6 || thick <= 0 || width <= 0 {
		return
	}
	axis := mrflScale3(dir, 1.0/length)
	side := mrflVec3{0, 0, 1}
	if math.Abs(mrflDot3(axis, side)) > 0.92 {
		side = mrflVec3{0, 1, 0}
	}
	u := mrflNorm3(mrflCross3(side, axis)) // thickness axis in XY plane
	v := mrflNorm3(mrflCross3(axis, u))    // width axis (usually +Z)

	hu := mrflScale3(u, thick*0.5)
	hv := mrflScale3(v, width*0.5)

	a00 := mrflSub3(mrflSub3(p0, hu), hv)
	a10 := mrflSub3(mrflAdd3(p0, hu), hv)
	a11 := mrflAdd3(mrflAdd3(p0, hu), hv)
	a01 := mrflAdd3(mrflSub3(p0, hu), hv)

	b00 := mrflSub3(mrflSub3(p1, hu), hv)
	b10 := mrflSub3(mrflAdd3(p1, hu), hv)
	b11 := mrflAdd3(mrflAdd3(p1, hu), hv)
	b01 := mrflAdd3(mrflSub3(p1, hu), hv)

	// Verify orientation: u x v = axis.
	m.addFlatQuad(a01, a11, b11, b01) // +v
	m.addFlatQuad(a10, a00, b00, b10) // -v
	m.addFlatQuad(a11, a10, b10, b11) // +u
	m.addFlatQuad(a00, a01, b01, b00) // -u
	m.addFlatQuad(b00, b01, b11, b10) // +axis (end cap)
	m.addFlatQuad(a01, a00, a10, a11) // -axis (start cap)
}

// addCylinderBetween adds a smooth tapered cylinder between p0 and p1.
func (m *mrflSubmesh) addCylinderBetween(p0, p1 mrflVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := mrflSub3(p1, p0)
	length := math.Sqrt(mrflDot3(dir, dir))
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	axis := mrflScale3(dir, 1.0/length)
	ref := mrflVec3{0, 1, 0}
	if math.Abs(mrflDot3(axis, ref)) > 0.92 {
		ref = mrflVec3{1, 0, 0}
	}
	u := mrflNorm3(mrflCross3(ref, axis))
	v := mrflNorm3(mrflCross3(axis, u)) // u x v = axis

	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mrflAdd3(mrflScale3(u, ct), mrflScale3(v, st))
		n := mrflNorm3(mrflAdd3(rad, mrflScale3(axis, slope)))

		v0 := mrflAdd3(p0, mrflScale3(rad, r0))
		v1 := mrflAdd3(p1, mrflScale3(rad, r1))
		uf := float64(i) / float64(segs)
		ring0[i] = m.addVertex(v0, n, uf, 0)
		ring1[i] = m.addVertex(v1, n, uf, length)
	}
	for i := 0; i < segs; i++ {
		// Outward CCW: ring0[i], ring0[i+1], ring1[i+1], ring1[i].
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mrflScale3(axis, -1)
		center := m.addVertex(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mrflAdd3(mrflScale3(u, ct), mrflScale3(v, st))
			vp := mrflAdd3(p0, mrflScale3(rad, r0))
			capVerts[i] = m.addVertex(vp, n0, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capVerts[i+1], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		center := m.addVertex(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			theta := 2.0 * math.Pi * float64(i) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mrflAdd3(mrflScale3(u, ct), mrflScale3(v, st))
			vp := mrflAdd3(p1, mrflScale3(rad, r1))
			capVerts[i] = m.addVertex(vp, n1, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capVerts[i], capVerts[i+1])
		}
	}
}

func (m *mrflSubmesh) addCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	m.addCylinderBetween(mrflVec3{x0, cy, cz}, mrflVec3{x1, cy, cz}, r0, r1, segs, cap0, cap1)
}

func (m *mrflSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, segs int, cap0, cap1 bool) {
	m.addCylinderBetween(mrflVec3{cx, y0, cz}, mrflVec3{cx, y1, cz}, r0, r1, segs, cap0, cap1)
}

func (m *mrflSubmesh) addCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	m.addCylinderBetween(mrflVec3{cx, cy, z0}, mrflVec3{cx, cy, z1}, r0, r1, segs, cap0, cap1)
}

// addFlutedBarrelX creates a fluted cylindrical barrel along X with longitudinal grooves.
func (m *mrflSubmesh) addFlutedBarrelX(x0, x1, cy, cz, rOuter, rFlute float64, flutes, segsPerFlute int) {
	if x1 <= x0 || flutes < 3 || segsPerFlute < 2 {
		return
	}
	totalSegs := flutes * segsPerFlute
	length := x1 - x0

	radii := make([]float64, totalSegs+1)
	for i := 0; i <= totalSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(totalSegs)
		wave := 0.5 + 0.5*math.Cos(float64(flutes)*theta)
		radii[i] = rFlute + (rOuter-rFlute)*wave
	}

	ring0 := make([]uint32, totalSegs+1)
	ring1 := make([]uint32, totalSegs+1)
	for i := 0; i <= totalSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(totalSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		r := radii[i]
		n := mrflNorm3(mrflVec3{0, ct, st})
		uf := float64(i) / float64(totalSegs)
		ring0[i] = m.addVertex(mrflVec3{x0, cy + r*ct, cz + r*st}, n, uf, 0)
		ring1[i] = m.addVertex(mrflVec3{x1, cy + r*ct, cz + r*st}, n, uf, length)
	}
	for i := 0; i < totalSegs; i++ {
		// Axis +X, u=+Y, v=+Z => u x v = +X. Outward CCW: ring0[i], ring0[i+1], ring1[i+1], ring1[i].
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// End caps.
	c0 := m.addVertex(mrflVec3{x0, cy, cz}, mrflVec3{-1, 0, 0}, 0.5, 0.5)
	c1 := m.addVertex(mrflVec3{x1, cy, cz}, mrflVec3{1, 0, 0}, 0.5, 0.5)
	cap0 := make([]uint32, totalSegs+1)
	cap1 := make([]uint32, totalSegs+1)
	for i := 0; i <= totalSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(totalSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		r := radii[i]
		cap0[i] = m.addVertex(mrflVec3{x0, cy + r*ct, cz + r*st}, mrflVec3{-1, 0, 0}, 0.5+0.5*ct, 0.5+0.5*st)
		cap1[i] = m.addVertex(mrflVec3{x1, cy + r*ct, cz + r*st}, mrflVec3{1, 0, 0}, 0.5+0.5*ct, 0.5+0.5*st)
	}
	for i := 0; i < totalSegs; i++ {
		m.addTri(c0, cap0[i+1], cap0[i])
		m.addTri(c1, cap1[i], cap1[i+1])
	}
}

// addPicatinnyRailX builds a slotted Picatinny rail running along X.
func (m *mrflSubmesh) addPicatinnyRailX(x0, x1, yBase, cz, width, height, pitch float64) {
	if x1 <= x0 || pitch <= 0 {
		return
	}
	length := x1 - x0
	baseH := height * 0.45
	toothH := height * 0.55
	m.addBox((x0+x1)*0.5, yBase+baseH*0.5, cz, length, baseH, width*0.84)

	toothW := pitch * 0.52
	for x := x0 + pitch*0.5; x+toothW*0.5 <= x1; x += pitch {
		m.addBox(x, yBase+baseH+toothH*0.5, cz, toothW, toothH, width)
	}
}

// mrflMats holds the six PBR material submeshes for a weapon or rack.
type mrflMats struct {
	receiver  *mrflSubmesh // anodized receiver, barrel, rails, suppressor, rack frame
	furniture *mrflSubmesh // polymer or walnut stock, handguard, grip, rack wood base
	steel     *mrflSubmesh // brushed steel bolt, trigger, lever, bipod legs, hardware
	glass     *mrflSubmesh // tinted optic lens glass
	magazine  *mrflSubmesh // brass/steel magazine, lever brass receiver, collars
	emissive  *mrflSubmesh // glowing sci-fi coils, ammo counter, red-dot emitter
}

func mrflNewMats() *mrflMats {
	return &mrflMats{
		receiver:  &mrflSubmesh{},
		furniture: &mrflSubmesh{},
		steel:     &mrflSubmesh{},
		glass:     &mrflSubmesh{},
		magazine:  &mrflSubmesh{},
		emissive:  &mrflSubmesh{},
	}
}

func (m *mrflMats) allSubmeshes() []*mrflSubmesh {
	return []*mrflSubmesh{m.receiver, m.furniture, m.steel, m.glass, m.magazine, m.emissive}
}

// mrflTransformInto copies src into dst after rotating around Z (deg), then Y (deg), and translating.
func mrflTransformInto(dst, src *mrflMats, rotZDeg, rotYDeg float64, tx, ty, tz float64) {
	rz := rotZDeg * math.Pi / 180.0
	ry := rotYDeg * math.Pi / 180.0
	cz, sz := math.Cos(rz), math.Sin(rz)
	cy, sy := math.Cos(ry), math.Sin(ry)

	rotVec := func(x, y, z float64) (float64, float64, float64) {
		// First rotate around Z.
		x1 := x*cz - y*sz
		y1 := x*sz + y*cz
		z1 := z
		// Then rotate around Y.
		x2 := x1*cy + z1*sy
		y2 := y1
		z2 := -x1*sy + z1*cy
		return x2, y2, z2
	}

	copySub := func(d, s *mrflSubmesh) {
		if len(s.positions) == 0 {
			return
		}
		base := uint32(len(d.positions))
		for i := range s.positions {
			p := s.positions[i]
			n := s.normals[i]
			px, py, pz := rotVec(float64(p.X), float64(p.Y), float64(p.Z))
			nx, ny, nz := rotVec(float64(n.X), float64(n.Y), float64(n.Z))
			nn := mrflNorm3(mrflVec3{nx, ny, nz})
			d.positions = append(d.positions, math3d.Vec3{
				X: float32(px + tx),
				Y: float32(py + ty),
				Z: float32(pz + tz),
			})
			d.normals = append(d.normals, math3d.Vec3{
				X: float32(nn.x),
				Y: float32(nn.y),
				Z: float32(nn.z),
			})
			d.uvs = append(d.uvs, s.uvs[i])
		}
		for _, idx := range s.indices {
			d.indices = append(d.indices, base+idx)
		}
	}

	dList := dst.allSubmeshes()
	sList := src.allSubmeshes()
	for i := range dList {
		copySub(dList[i], sList[i])
	}
}

// mrflGroundAndScale applies uniform scale, centers X/Z around 0, and grounds minY to 0.
func mrflGroundAndScale(m *mrflMats, scale float64) ([3]float64, [3]float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	found := false

	for _, s := range m.allSubmeshes() {
		for _, p := range s.positions {
			found = true
			x, y, z := float64(p.X)*scale, float64(p.Y)*scale, float64(p.Z)*scale
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !found {
		return [3]float64{}, [3]float64{}
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	shiftY := -minY

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, s := range m.allSubmeshes() {
		for i, p := range s.positions {
			x := float64(p.X)*scale - cx
			y := float64(p.Y)*scale + shiftY
			z := float64(p.Z)*scale - cz
			if math.Abs(y) < 1e-7 {
				y = 0
			}
			s.positions[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			fx, fy, fz := float64(s.positions[i].X), float64(s.positions[i].Y), float64(s.positions[i].Z)
			if fx < bMin[0] {
				bMin[0] = fx
			}
			if fy < bMin[1] {
				bMin[1] = fy
			}
			if fz < bMin[2] {
				bMin[2] = fz
			}
			if fx > bMax[0] {
				bMax[0] = fx
			}
			if fy > bMax[1] {
				bMax[1] = fy
			}
			if fz > bMax[2] {
				bMax[2] = fz
			}
		}
	}
	return mrflCleanVec3(bMin), mrflCleanVec3(bMax)
}

func mrflCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// mrflPalette holds PBR colors and material parameters for a surface finish.
type mrflPalette struct {
	receiverCol   [3]float32
	receiverRough float32
	receiverMetal float32

	furnCol   [3]float32
	furnRough float32
	furnMetal float32

	steelCol   [3]float32
	steelRough float32
	steelMetal float32

	glassCol   [3]float32
	glassRough float32
	glassMetal float32

	magCol   [3]float32
	magRough float32
	magMetal float32

	emissiveCol [3]float32
}

func mrflResolveFinish(preset, requested string) string {
	if requested != "" {
		return requested
	}
	switch preset {
	case "lever":
		return "wood"
	case "scifi":
		return "scifi"
	default:
		return "tactical"
	}
}

func mrflResolveAttachments(opts mrflOptions) (scope, bipod, suppressor bool) {
	switch opts.Preset {
	case "sniper":
		scope, bipod, suppressor = true, true, true
	case "carbine":
		scope, bipod, suppressor = true, false, false
	case "bullpup":
		scope, bipod, suppressor = true, false, false
	case "scifi":
		scope, bipod, suppressor = true, false, false
	case "lever":
		scope, bipod, suppressor = false, false, false
	case "rack":
		scope, bipod, suppressor = true, false, false
	}
	if opts.ScopeSet {
		scope = opts.Scope
	}
	if opts.BipodSet {
		bipod = opts.Bipod
	}
	if opts.SuppressorSet {
		suppressor = opts.Suppressor
	}
	return scope, bipod, suppressor
}

func mrflPaletteForFinish(finish, preset string) mrflPalette {
	var p mrflPalette
	switch finish {
	case "tan":
		p = mrflPalette{
			receiverCol:   [3]float32{0.58, 0.50, 0.37},
			receiverRough: 0.42,
			receiverMetal: 0.72,
			furnCol:       [3]float32{0.66, 0.57, 0.42},
			furnRough:     0.68,
			furnMetal:     0.06,
			steelCol:      [3]float32{0.44, 0.43, 0.40},
			steelRough:    0.28,
			steelMetal:    0.90,
			glassCol:      [3]float32{0.12, 0.28, 0.36},
			glassRough:    0.08,
			glassMetal:    0.18,
			magCol:        [3]float32{0.46, 0.40, 0.30},
			magRough:      0.40,
			magMetal:      0.78,
			emissiveCol:   [3]float32{1.0, 0.42, 0.14},
		}
	case "wood":
		p = mrflPalette{
			receiverCol:   [3]float32{0.19, 0.21, 0.24},
			receiverRough: 0.32,
			receiverMetal: 0.86,
			furnCol:       [3]float32{0.34, 0.20, 0.11},
			furnRough:     0.54,
			furnMetal:     0.04,
			steelCol:      [3]float32{0.62, 0.64, 0.66},
			steelRough:    0.24,
			steelMetal:    0.94,
			glassCol:      [3]float32{0.10, 0.24, 0.28},
			glassRough:    0.08,
			glassMetal:    0.16,
			magCol:        [3]float32{0.76, 0.58, 0.24},
			magRough:      0.26,
			magMetal:      0.90,
			emissiveCol:   [3]float32{1.0, 0.55, 0.18},
		}
	case "arctic":
		p = mrflPalette{
			receiverCol:   [3]float32{0.76, 0.79, 0.82},
			receiverRough: 0.40,
			receiverMetal: 0.64,
			furnCol:       [3]float32{0.86, 0.89, 0.92},
			furnRough:     0.64,
			furnMetal:     0.06,
			steelCol:      [3]float32{0.52, 0.56, 0.60},
			steelRough:    0.26,
			steelMetal:    0.92,
			glassCol:      [3]float32{0.16, 0.36, 0.50},
			glassRough:    0.07,
			glassMetal:    0.18,
			magCol:        [3]float32{0.34, 0.38, 0.42},
			magRough:      0.36,
			magMetal:      0.82,
			emissiveCol:   [3]float32{0.25, 0.85, 1.0},
		}
	case "scifi":
		p = mrflPalette{
			receiverCol:   [3]float32{0.22, 0.25, 0.30},
			receiverRough: 0.30,
			receiverMetal: 0.84,
			furnCol:       [3]float32{0.14, 0.16, 0.19},
			furnRough:     0.58,
			furnMetal:     0.16,
			steelCol:      [3]float32{0.68, 0.73, 0.78},
			steelRough:    0.22,
			steelMetal:    0.95,
			glassCol:      [3]float32{0.10, 0.42, 0.56},
			glassRough:    0.06,
			glassMetal:    0.20,
			magCol:        [3]float32{0.30, 0.34, 0.40},
			magRough:      0.32,
			magMetal:      0.86,
			emissiveCol:   [3]float32{0.12, 0.88, 1.0},
		}
	default: // tactical
		p = mrflPalette{
			receiverCol:   [3]float32{0.18, 0.19, 0.21},
			receiverRough: 0.36,
			receiverMetal: 0.82,
			furnCol:       [3]float32{0.14, 0.15, 0.16},
			furnRough:     0.70,
			furnMetal:     0.08,
			steelCol:      [3]float32{0.56, 0.58, 0.61},
			steelRough:    0.26,
			steelMetal:    0.92,
			glassCol:      [3]float32{0.10, 0.26, 0.38},
			glassRough:    0.08,
			glassMetal:    0.16,
			magCol:        [3]float32{0.26, 0.27, 0.29},
			magRough:      0.34,
			magMetal:      0.84,
			emissiveCol:   [3]float32{1.0, 0.20, 0.15},
		}
	}

	if preset == "lever" && finish != "wood" {
		// Keep a warm brass accent on lever receiver/magazine unless explicitly monochrome.
		if finish == "tactical" {
			p.magCol = [3]float32{0.68, 0.53, 0.24}
			p.magMetal = 0.88
			p.magRough = 0.28
		}
	}
	return p
}

// --- Shared weapon attachment builders ---

func mrflAddMuzzleBrake(mats *mrflMats, xStart, cy, cz, radius, length float64) {
	mats.receiver.addCylinderX(xStart, xStart+length*0.25, cy, cz, radius*1.12, radius*1.18, 12, true, true)
	mats.receiver.addBox(xStart+length*0.62, cy, cz, length*0.76, radius*2.1, radius*2.4)
	// Side recoil baffle ribs.
	for i := 0; i < 2; i++ {
		bx := xStart + length*(0.42+0.28*float64(i))
		mats.steel.addBox(bx, cy, cz, length*0.09, radius*2.25, radius*2.55)
	}
	// Recessed bore tip.
	mats.steel.addCylinderX(xStart+length*0.92, xStart+length*1.04, cy, cz, radius*0.85, radius*0.78, 12, true, true)
}

func mrflAddSuppressor(mats *mrflMats, xStart, cy, cz, radius, length float64) {
	// Quick-detach locking collar.
	mats.steel.addCylinderX(xStart-0.012, xStart+0.018, cy, cz, radius*0.86, radius*0.92, 16, true, true)
	// Main cylindrical suppressor body.
	mats.receiver.addCylinderX(xStart+0.018, xStart+length-0.014, cy, cz, radius, radius, 20, true, true)
	// Heat-dissipation weld rings.
	rings := 3
	for i := 0; i < rings; i++ {
		rx := xStart + 0.045 + float64(i)*(length-0.08)/float64(rings)
		mats.steel.addCylinderX(rx, rx+0.008, cy, cz, radius*1.04, radius*1.04, 20, true, true)
	}
	// Tapered end cap.
	mats.steel.addCylinderX(xStart+length-0.014, xStart+length, cy, cz, radius, radius*0.72, 16, true, true)
}

func mrflAddRedDot(mats *mrflMats, cx, yRailTop, cz float64) {
	// Picatinny riser clamp.
	mats.steel.addBox(cx, yRailTop+0.009, cz, 0.046, 0.018, 0.028)
	mats.steel.addCylinderZ(cx-0.012, yRailTop+0.009, cz-0.018, cz+0.018, 0.004, 0.004, 8, true, true)
	mats.steel.addCylinderZ(cx+0.012, yRailTop+0.009, cz-0.018, cz+0.018, 0.004, 0.004, 8, true, true)

	// Tubular reflex optic body.
	yCenter := yRailTop + 0.036
	mats.receiver.addCylinderX(cx-0.036, cx+0.038, yCenter, cz, 0.018, 0.019, 16, true, true)
	// Protective hood frame.
	mats.furniture.addBox(cx, yCenter+0.017, cz, 0.056, 0.006, 0.038)
	mats.furniture.addBox(cx, yCenter, cz-0.019, 0.056, 0.034, 0.005)
	mats.furniture.addBox(cx, yCenter, cz+0.019, 0.056, 0.034, 0.005)
	// Elevation & windage adjustment caps.
	mats.steel.addCylinderY(cx+0.004, yCenter+0.018, yCenter+0.027, cz, 0.006, 0.006, 10, true, true)
	mats.steel.addCylinderZ(cx+0.004, yCenter, cz+0.018, cz+0.027, 0.006, 0.006, 10, true, true)
	// Front & rear tinted glass lenses.
	mats.glass.addCylinderX(cx+0.036, cx+0.041, yCenter, cz, 0.0155, 0.0155, 16, true, true)
	mats.glass.addCylinderX(cx-0.039, cx-0.034, yCenter, cz, 0.0145, 0.0145, 16, true, true)
	// Subtle glowing reticle emitter inside housing.
	mats.emissive.addBox(cx+0.012, yCenter, cz, 0.004, 0.004, 0.004)
}

func mrflAddTelescopicScope(mats *mrflMats, cx, yRailTop, cz, length float64) {
	yCenter := yRailTop + 0.044
	// Twin Picatinny scope rings.
	for _, dx := range []float64{-length * 0.20, length * 0.18} {
		rx := cx + dx
		mats.steel.addBox(rx, yRailTop+0.012, cz, 0.022, 0.024, 0.028)
		mats.steel.addCylinderX(rx-0.012, rx+0.012, yCenter, cz, 0.021, 0.021, 16, true, true)
		mats.steel.addCylinderZ(rx, yRailTop+0.012, cz-0.019, cz+0.019, 0.004, 0.004, 8, true, true)
	}

	// Main tube.
	xRear := cx - length*0.46
	xFront := cx + length*0.54
	mats.receiver.addCylinderX(xRear+0.07, xFront-0.09, yCenter, cz, 0.017, 0.017, 18, true, true)
	// Ocular eyepiece bell & zoom ring.
	mats.receiver.addCylinderX(xRear, xRear+0.07, yCenter, cz, 0.022, 0.018, 18, true, true)
	mats.furniture.addCylinderX(xRear+0.062, xRear+0.082, yCenter, cz, 0.021, 0.021, 16, true, true)
	// Flared objective bell + sunshade.
	mats.receiver.addCylinderX(xFront-0.09, xFront-0.04, yCenter, cz, 0.017, 0.028, 20, true, true)
	mats.receiver.addCylinderX(xFront-0.04, xFront, yCenter, cz, 0.028, 0.028, 20, true, true)
	// Turret saddle + elevation, windage, parallax turrets.
	mats.receiver.addBox(cx, yCenter, cz, 0.038, 0.038, 0.038)
	mats.steel.addCylinderY(cx, yCenter+0.018, yCenter+0.035, cz, 0.011, 0.010, 14, true, true)
	mats.steel.addCylinderZ(cx, yCenter, cz+0.018, cz+0.035, 0.011, 0.010, 14, true, true)
	mats.steel.addCylinderZ(cx, yCenter, cz-0.033, cz-0.018, 0.010, 0.011, 14, true, true)
	// Tinted objective and ocular glass lenses.
	mats.glass.addCylinderX(xFront-0.004, xFront+0.003, yCenter, cz, 0.0245, 0.0245, 20, true, true)
	mats.glass.addCylinderX(xRear-0.003, xRear+0.004, yCenter, cz, 0.0185, 0.0185, 18, true, true)
}

func mrflAddBipod(mats *mrflMats, xMount, yUnder, cz, legDrop float64) {
	// Rail clamp and swivel yoke.
	mats.steel.addBox(xMount, yUnder-0.010, cz, 0.044, 0.020, 0.030)
	mats.receiver.addCylinderY(xMount, yUnder-0.032, yUnder-0.012, cz, 0.013, 0.013, 12, true, true)

	// Twin splayed telescoping legs with springs and rubber feet.
	for _, side := range []float64{-1, 1} {
		pTop := mrflVec3{xMount, yUnder - 0.028, cz + side*0.012}
		pMid := mrflVec3{xMount + 0.022, yUnder - legDrop*0.58, cz + side*legDrop*0.36}
		pFoot := mrflVec3{xMount + 0.038, yUnder - legDrop, cz + side*legDrop*0.62}

		// Upper outer leg tube.
		mats.steel.addCylinderBetween(pTop, pMid, 0.0085, 0.008, 12, true, true)
		// Lower inner telescoping leg.
		mats.steel.addCylinderBetween(pMid, pFoot, 0.0065, 0.006, 12, true, true)
		// Tension coil spring strut.
		pSpr0 := mrflVec3{xMount - 0.016, yUnder - 0.024, cz + side*0.010}
		pSpr1 := mrflVec3{xMount + 0.006, yUnder - legDrop*0.34, cz + side*legDrop*0.20}
		mats.steel.addCylinderBetween(pSpr0, pSpr1, 0.0038, 0.0038, 8, true, true)
		// Rubberized foot pad.
		mats.furniture.addCylinderY(pFoot.x, pFoot.y-0.012, pFoot.y+0.006, pFoot.z, 0.013, 0.009, 12, true, true)
	}
}

// --- Preset builders ---

func mrflBuildCarbine(mats *mrflMats, scope, bipod, suppressor bool, rng *mrflRNG) {
	// Upper receiver & lower receiver.
	mats.receiver.addBox(0.0, 0.042, 0.0, 0.21, 0.044, 0.038)
	mats.receiver.addTaperedBox(-0.105, 0.095, -0.012, 0.024, -0.004, 0.024, 0.018, 0.018)
	// Magwell flare.
	mats.receiver.addBox(0.058, -0.018, 0.0, 0.068, 0.042, 0.032)
	// Ejection port cover, brass deflector, forward assist on +Z.
	mats.steel.addBox(0.025, 0.040, 0.021, 0.062, 0.016, 0.004)
	mats.receiver.addBox(-0.024, 0.042, 0.023, 0.018, 0.018, 0.010)
	mats.steel.addCylinderBetween(mrflVec3{-0.062, 0.034, 0.018}, mrflVec3{-0.088, 0.030, 0.029}, 0.006, 0.008, 10, true, true)
	// Rear T-charging handle.
	mats.steel.addBox(-0.112, 0.054, 0.0, 0.022, 0.010, 0.056)

	// Ventilated free-float handguard.
	mats.furniture.addBox(0.245, 0.036, 0.0, 0.28, 0.050, 0.042)
	// Handguard ventilation cooling ribs along sides.
	for i := 0; i < 6; i++ {
		vx := 0.135 + float64(i)*0.042
		mats.receiver.addBox(vx, 0.036, 0.022, 0.022, 0.012, 0.004)
		mats.receiver.addBox(vx, 0.036, -0.022, 0.022, 0.012, 0.004)
	}
	// Continuous top Picatinny rail (receiver + handguard).
	mats.receiver.addPicatinnyRailX(-0.098, 0.382, 0.064, 0.0, 0.022, 0.011, 0.012)
	// Lower accessory rail under handguard.
	mats.receiver.addPicatinnyRailX(0.18, 0.36, 0.004, 0.0, 0.020, 0.007, 0.014)

	// Barrel, gas block, and muzzle device.
	barrelY := 0.040
	mats.receiver.addCylinderX(0.10, 0.50, barrelY, 0.0, 0.0115, 0.010, 16, true, true)
	mats.steel.addBox(0.395, barrelY+0.006, 0.0, 0.030, 0.034, 0.022)
	if suppressor {
		mrflAddSuppressor(mats, 0.50, barrelY, 0.0, 0.019, 0.175)
	} else {
		mrflAddMuzzleBrake(mats, 0.50, barrelY, 0.0, 0.0105, 0.055)
	}

	// Curved 30-round box magazine (3 angled segments).
	magP0 := mrflVec3{0.058, -0.025, 0.0}
	magP1 := mrflVec3{0.064, -0.095, 0.0}
	magP2 := mrflVec3{0.078, -0.155, 0.0}
	magP3 := mrflVec3{0.098, -0.205, 0.0}
	mats.magazine.addOrientedBox(magP0, magP1, 0.058, 0.025)
	mats.magazine.addOrientedBox(magP1, magP2, 0.058, 0.025)
	mats.magazine.addOrientedBox(magP2, magP3, 0.058, 0.025)
	// Magazine floorplate.
	mats.furniture.addOrientedBox(mrflAdd3(magP3, mrflVec3{-0.002, 0.004, 0}), mrflAdd3(magP3, mrflVec3{0.005, -0.010, 0}), 0.064, 0.029)

	// Angled pistol grip + trigger guard + trigger.
	gripTop := mrflVec3{-0.068, -0.008, 0.0}
	gripBot := mrflVec3{-0.105, -0.118, 0.0}
	mats.furniture.addOrientedBox(gripTop, gripBot, 0.044, 0.030)
	mats.receiver.addBox(-0.018, -0.042, 0.0, 0.072, 0.006, 0.016)
	mats.receiver.addBox(0.018, -0.026, 0.0, 0.007, 0.032, 0.016)
	mats.steel.addOrientedBox(mrflVec3{-0.022, -0.008, 0.0}, mrflVec3{-0.014, -0.034, 0.0}, 0.006, 0.006)

	// Buffer tube + telescoping buttstock (seed subtly varies stock extension).
	stockExt := rng.rangeF(0.0, 0.035)
	mats.receiver.addCylinderX(-0.295-stockExt, -0.105, 0.038, 0.0, 0.0155, 0.0155, 14, true, true)
	xButt := -0.325 - stockExt
	mats.furniture.addTaperedBox(xButt, xButt+0.135, -0.068, 0.056, 0.008, 0.056, 0.020, 0.019)
	mats.furniture.addBox(xButt-0.008, -0.006, 0.0, 0.016, 0.128, 0.042)
	// Stock adjustment latch lever.
	mats.steel.addBox(xButt+0.075, -0.022, 0.0, 0.052, 0.014, 0.022)

	// Sights / optics.
	if scope {
		mrflAddRedDot(mats, 0.015, 0.075, 0.0)
		// Folded backup iron sights.
		mats.steel.addBox(-0.082, 0.080, 0.0, 0.026, 0.012, 0.024)
		mats.steel.addBox(0.365, 0.080, 0.0, 0.024, 0.012, 0.020)
	} else {
		// Deployed flip-up iron sights.
		mats.steel.addBox(-0.082, 0.094, 0.0, 0.018, 0.036, 0.024)
		mats.steel.addCylinderX(-0.092, -0.072, 0.104, 0.0, 0.007, 0.007, 10, true, true)
		mats.steel.addBox(0.365, 0.094, 0.0, 0.016, 0.038, 0.022)
		mats.steel.addBox(0.365, 0.102, 0.0, 0.005, 0.022, 0.004)
	}

	if bipod {
		mrflAddBipod(mats, 0.34, 0.006, 0.0, 0.22)
	}
}

func mrflBuildSniper(mats *mrflMats, scope, bipod, suppressor bool, rng *mrflRNG) {
	// Heavy bolt-action receiver.
	mats.receiver.addCylinderX(-0.11, 0.14, 0.044, 0.0, 0.021, 0.021, 18, true, true)
	mats.receiver.addBox(0.015, 0.024, 0.0, 0.25, 0.036, 0.040)
	// Full-length top rail on receiver & forend bridge.
	mats.receiver.addPicatinnyRailX(-0.095, 0.32, 0.064, 0.0, 0.022, 0.011, 0.013)

	// Cylindrical steel bolt body + swept tactical bolt handle on +Z.
	mats.steel.addCylinderX(-0.125, 0.095, 0.045, 0.0, 0.012, 0.012, 14, true, true)
	mats.steel.addCylinderBetween(mrflVec3{-0.068, 0.045, 0.014}, mrflVec3{-0.088, 0.020, 0.056}, 0.0055, 0.0055, 10, true, true)
	mats.steel.addCylinderBetween(mrflVec3{-0.088, 0.020, 0.056}, mrflVec3{-0.094, 0.010, 0.068}, 0.011, 0.011, 12, true, true)

	// Long free-floated fluted barrel.
	barrelY := 0.045
	mats.receiver.addCylinderX(0.14, 0.22, barrelY, 0.0, 0.017, 0.015, 16, true, true)
	mats.steel.addFlutedBarrelX(0.22, 0.64, barrelY, 0.0, 0.0145, 0.0115, 6, 4)
	mats.receiver.addCylinderX(0.64, 0.69, barrelY, 0.0, 0.0135, 0.0130, 16, true, true)

	if suppressor {
		mrflAddSuppressor(mats, 0.69, barrelY, 0.0, 0.022, 0.23)
	} else {
		mrflAddMuzzleBrake(mats, 0.69, barrelY, 0.0, 0.0135, 0.072)
	}

	// Precision chassis forend shroud.
	mats.furniture.addTaperedBox(0.10, 0.44, -0.006, 0.036, 0.004, 0.034, 0.022, 0.019)
	for i := 0; i < 5; i++ {
		vx := 0.16 + float64(i)*0.054
		mats.receiver.addBox(vx, 0.018, 0.022, 0.030, 0.010, 0.004)
		mats.receiver.addBox(vx, 0.018, -0.022, 0.030, 0.010, 0.004)
	}

	// Detachable heavy box magazine.
	mats.magazine.addBox(0.048, -0.046, 0.0, 0.082, 0.096, 0.028)
	mats.furniture.addBox(0.048, -0.098, 0.0, 0.088, 0.012, 0.032)

	// Vertical precision grip + trigger guard + match trigger.
	mats.furniture.addOrientedBox(mrflVec3{-0.078, 0.002, 0.0}, mrflVec3{-0.102, -0.108, 0.0}, 0.042, 0.032)
	mats.receiver.addBox(-0.028, -0.038, 0.0, 0.068, 0.006, 0.018)
	mats.steel.addOrientedBox(mrflVec3{-0.032, -0.004, 0.0}, mrflVec3{-0.026, -0.030, 0.0}, 0.005, 0.005)

	// Precision skeletonized buttstock with adjustable cheek riser & rear monopod.
	riserLift := rng.rangeF(0.0, 0.012)
	mats.furniture.addBox(-0.245, 0.026, 0.0, 0.27, 0.024, 0.036)
	mats.furniture.addOrientedBox(mrflVec3{-0.105, -0.088, 0.0}, mrflVec3{-0.375, -0.078, 0.0}, 0.022, 0.032)
	// Thick recoil buttpad.
	mats.furniture.addBox(-0.382, -0.024, 0.0, 0.024, 0.132, 0.042)
	// Adjustable cheek riser on twin brushed steel posts.
	mats.steel.addCylinderY(-0.20, 0.032, 0.056+riserLift, 0.0, 0.006, 0.006, 10, true, true)
	mats.steel.addCylinderY(-0.29, 0.032, 0.056+riserLift, 0.0, 0.006, 0.006, 10, true, true)
	mats.furniture.addBox(-0.245, 0.064+riserLift, 0.0, 0.145, 0.018, 0.040)
	// Rear folding monopod leg.
	mats.steel.addCylinderY(-0.355, -0.125, -0.082, 0.0, 0.008, 0.009, 10, true, true)
	mats.furniture.addCylinderY(-0.355, -0.138, -0.125, 0.0, 0.014, 0.011, 10, true, true)

	if scope {
		mrflAddTelescopicScope(mats, 0.045, 0.075, 0.0, 0.36)
	}
	if bipod {
		mrflAddBipod(mats, 0.40, 0.004, 0.0, 0.24)
	}
}

func mrflBuildLever(mats *mrflMats, scope, bipod, suppressor bool, rng *mrflRNG) {
	// Classic brass receiver (placed in magazine/brass slot for warm metallic contrast).
	mats.magazine.addBox(0.0, 0.024, 0.0, 0.185, 0.056, 0.034)
	// Top bolt slide and exposed cocking hammer.
	mats.steel.addBox(0.005, 0.050, 0.0, 0.135, 0.012, 0.020)
	mats.steel.addOrientedBox(mrflVec3{-0.088, 0.044, 0.0}, mrflVec3{-0.116, 0.068, 0.0}, 0.012, 0.010)
	// Side brass loading gate on +Z.
	mats.steel.addBox(0.028, 0.022, 0.019, 0.044, 0.016, 0.004)

	// Octagonal long barrel (8-segment cylinder) + tubular under-barrel magazine.
	barrelY := 0.040
	magY := 0.014
	mats.receiver.addCylinderX(0.092, 0.59, barrelY, 0.0, 0.0125, 0.0105, 8, true, true)
	mats.receiver.addCylinderX(0.092, 0.56, magY, 0.0, 0.0095, 0.0095, 14, true, true)
	mats.magazine.addCylinderX(0.555, 0.572, magY, 0.0, 0.0105, 0.0105, 14, true, true)

	// Sculpted walnut forend + brass barrel bands.
	mats.furniture.addTaperedBox(0.092, 0.34, -0.002, 0.036, 0.002, 0.032, 0.018, 0.015)
	mats.magazine.addBox(0.338, 0.026, 0.0, 0.016, 0.048, 0.034)
	mats.magazine.addBox(0.515, 0.028, 0.0, 0.014, 0.044, 0.024)

	// Straight-grip walnut buttstock + curved brass buttplate.
	stockDrop := rng.rangeF(0.0, 0.008)
	mats.furniture.addTaperedBox(-0.20, -0.09, -0.020, 0.024, -0.004, 0.034, 0.016, 0.016)
	mats.furniture.addTaperedBox(-0.42, -0.20, -0.095-stockDrop, 0.010, -0.020, 0.024, 0.020, 0.016)
	mats.magazine.addBox(-0.428, -0.042-stockDrop*0.5, 0.0, 0.016, 0.112, 0.042)

	// Iconic steel finger-loop cocking lever under the receiver.
	l0 := mrflVec3{-0.020, -0.004, 0.0}
	l1 := mrflVec3{-0.030, -0.048, 0.0}
	l2 := mrflVec3{-0.118, -0.056, 0.0}
	l3 := mrflVec3{-0.165, -0.028, 0.0}
	l4 := mrflVec3{-0.125, -0.008, 0.0}
	mats.steel.addCylinderBetween(l0, l1, 0.0055, 0.0055, 10, true, true)
	mats.steel.addCylinderBetween(l1, l2, 0.0055, 0.0055, 10, true, true)
	mats.steel.addCylinderBetween(l2, l3, 0.0055, 0.0055, 10, true, true)
	mats.steel.addCylinderBetween(l3, l4, 0.0055, 0.0055, 10, true, true)
	// Trigger inside loop.
	mats.steel.addOrientedBox(mrflVec3{-0.052, -0.002, 0.0}, mrflVec3{-0.046, -0.030, 0.0}, 0.005, 0.005)

	// Buckhorn rear sight & blade front sight.
	mats.steel.addBox(0.16, barrelY+0.018, 0.0, 0.028, 0.012, 0.014)
	mats.steel.addBox(0.57, barrelY+0.020, 0.0, 0.014, 0.018, 0.005)

	if scope {
		mrflAddTelescopicScope(mats, 0.05, 0.055, 0.0, 0.30)
	}
	if suppressor {
		mrflAddSuppressor(mats, 0.59, barrelY, 0.0, 0.017, 0.16)
	}
	if bipod {
		mrflAddBipod(mats, 0.32, 0.002, 0.0, 0.21)
	}
}

func mrflBuildBullpup(mats *mrflMats, scope, bipod, suppressor bool, rng *mrflRNG) {
	// Compact angular polymer bullpup outer shroud.
	mats.furniture.addTaperedBox(-0.29, 0.24, -0.044, 0.056, -0.024, 0.054, 0.025, 0.022)
	// Thick rear buttpad integrated behind the action.
	mats.furniture.addBox(-0.302, 0.004, 0.0, 0.024, 0.118, 0.052)
	// Upper anodized receiver spine + ejection port on +Z.
	mats.receiver.addBox(-0.04, 0.058, 0.0, 0.44, 0.020, 0.036)
	mats.steel.addBox(-0.14, 0.036, 0.026, 0.058, 0.020, 0.004)
	// Forward charging handle on -Z.
	mats.steel.addCylinderZ(0.14, 0.046, -0.042, -0.022, 0.006, 0.006, 10, true, true)

	// Integrated carry-handle optic bridge.
	mats.receiver.addOrientedBox(mrflVec3{-0.16, 0.064, 0.0}, mrflVec3{-0.11, 0.112, 0.0}, 0.022, 0.030)
	mats.receiver.addOrientedBox(mrflVec3{0.18, 0.062, 0.0}, mrflVec3{0.13, 0.112, 0.0}, 0.022, 0.030)
	mats.receiver.addBox(0.01, 0.112, 0.0, 0.26, 0.020, 0.032)
	mats.receiver.addPicatinnyRailX(-0.11, 0.13, 0.122, 0.0, 0.022, 0.009, 0.012)

	// Built-in compact optic lens inside carry handle.
	mats.glass.addCylinderX(0.11, 0.135, 0.112, 0.0, 0.009, 0.009, 14, true, true)
	mats.glass.addCylinderX(-0.115, -0.095, 0.112, 0.0, 0.009, 0.009, 14, true, true)

	// Rear-mounted bullpup magazine behind pistol grip.
	magLean := rng.rangeF(0.0, 0.012)
	mats.magazine.addOrientedBox(mrflVec3{-0.155, -0.030, 0.0}, mrflVec3{-0.138 + magLean, -0.175, 0.0}, 0.060, 0.026)
	mats.furniture.addBox(-0.136+magLean, -0.180, 0.0, 0.066, 0.012, 0.030)

	// Forward thumbhole pistol grip + full-hand knuckle guard + angled foregrip.
	mats.furniture.addOrientedBox(mrflVec3{0.045, -0.020, 0.0}, mrflVec3{0.018, -0.126, 0.0}, 0.040, 0.032)
	mats.furniture.addOrientedBox(mrflVec3{0.118, -0.024, 0.0}, mrflVec3{0.096, -0.124, 0.0}, 0.016, 0.028)
	mats.furniture.addBox(0.056, -0.124, 0.0, 0.088, 0.014, 0.030)
	mats.steel.addOrientedBox(mrflVec3{0.082, -0.026, 0.0}, mrflVec3{0.088, -0.056, 0.0}, 0.006, 0.006)
	// Forward angled grip.
	mats.furniture.addOrientedBox(mrflVec3{0.195, -0.022, 0.0}, mrflVec3{0.218, -0.085, 0.0}, 0.032, 0.028)

	// Protruding barrel & compensator/suppressor.
	barrelY := 0.032
	mats.receiver.addCylinderX(0.22, 0.34, barrelY, 0.0, 0.012, 0.011, 16, true, true)
	if suppressor {
		mrflAddSuppressor(mats, 0.34, barrelY, 0.0, 0.020, 0.165)
	} else {
		mrflAddMuzzleBrake(mats, 0.34, barrelY, 0.0, 0.011, 0.048)
	}

	if scope {
		mrflAddRedDot(mats, 0.01, 0.131, 0.0)
	}
	if bipod {
		mrflAddBipod(mats, 0.21, -0.024, 0.0, 0.20)
	}
}

func mrflBuildSciFi(mats *mrflMats, scope, bipod, suppressor bool, rng *mrflRNG) {
	// Armored futuristic receiver chassis.
	mats.receiver.addTaperedBox(-0.16, 0.18, -0.016, 0.072, -0.008, 0.066, 0.028, 0.026)
	mats.furniture.addBox(0.01, 0.024, 0.0, 0.28, 0.058, 0.058)
	// Side capacitor pods.
	for _, side := range []float64{-1, 1} {
		mats.steel.addCylinderX(-0.06, 0.12, 0.034, side*0.034, 0.011, 0.011, 12, true, true)
	}

	// Split twin parallel electromagnetic barrel rails (upper + lower rails with open core channel).
	mats.receiver.addTaperedBox(0.16, 0.58, 0.042, 0.068, 0.040, 0.058, 0.022, 0.016)
	mats.receiver.addTaperedBox(0.16, 0.56, -0.008, 0.016, -0.002, 0.016, 0.022, 0.016)
	// Internal brushed steel guide tracks.
	mats.steel.addBox(0.37, 0.039, 0.0, 0.40, 0.006, 0.026)
	mats.steel.addBox(0.36, 0.018, 0.0, 0.38, 0.006, 0.026)

	// Glowing electromagnetic energy core coils inside the split barrel channel.
	coilCount := 5
	if rng.float64() > 0.5 {
		coilCount = 6
	}
	for i := 0; i < coilCount; i++ {
		cx := 0.205 + float64(i)*0.31/float64(coilCount-1)
		mats.emissive.addCylinderX(cx-0.012, cx+0.012, 0.0285, 0.0, 0.0115, 0.0115, 14, true, true)
		// Heat-sink collar around each coil.
		mats.steel.addBox(cx, 0.0285, 0.0, 0.008, 0.054, 0.046)
	}
	// Glowing side energy conduit strips along receiver.
	mats.emissive.addBox(0.02, 0.048, 0.030, 0.18, 0.007, 0.004)
	mats.emissive.addBox(0.02, 0.048, -0.030, 0.18, 0.007, 0.004)

	// Angled rear digital ammo counter display.
	mats.furniture.addBox(-0.145, 0.068, 0.0, 0.044, 0.028, 0.044)
	mats.emissive.addBox(-0.168, 0.068, 0.0, 0.005, 0.018, 0.032)

	// Power-cell magazine + ergonomic grip + skeletal shock-absorber buttstock.
	mats.magazine.addOrientedBox(mrflVec3{0.085, -0.012, 0.0}, mrflVec3{0.105, -0.145, 0.0}, 0.058, 0.034)
	mats.emissive.addBox(0.095, -0.078, 0.019, 0.014, 0.078, 0.004)
	mats.emissive.addBox(0.095, -0.078, -0.019, 0.014, 0.078, 0.004)

	mats.furniture.addOrientedBox(mrflVec3{-0.075, -0.008, 0.0}, mrflVec3{-0.112, -0.118, 0.0}, 0.044, 0.032)
	mats.receiver.addBox(-0.024, -0.042, 0.0, 0.074, 0.008, 0.020)
	mats.steel.addOrientedBox(mrflVec3{-0.028, -0.010, 0.0}, mrflVec3{-0.020, -0.034, 0.0}, 0.006, 0.006)

	// Futuristic skeletal buttstock with hydraulic shock struts.
	mats.receiver.addBox(-0.265, 0.038, 0.0, 0.21, 0.024, 0.032)
	mats.steel.addCylinderBetween(mrflVec3{-0.155, -0.005, 0.0}, mrflVec3{-0.355, -0.048, 0.0}, 0.009, 0.009, 10, true, true)
	mats.furniture.addBox(-0.372, -0.004, 0.0, 0.026, 0.136, 0.046)

	if suppressor {
		// Cylindrical plasma dampener attached to split muzzle rails.
		mrflAddSuppressor(mats, 0.56, 0.0285, 0.0, 0.024, 0.165)
	}

	if scope {
		// Smart-link holographic visor optic.
		mats.receiver.addBox(0.015, 0.088, 0.0, 0.135, 0.028, 0.036)
		mats.furniture.addTaperedBox(-0.065, 0.095, 0.098, 0.114, 0.096, 0.108, 0.020, 0.018)
		mats.glass.addBox(0.084, 0.092, 0.0, 0.008, 0.026, 0.028)
		mats.glass.addBox(-0.054, 0.092, 0.0, 0.008, 0.024, 0.026)
		mats.emissive.addBox(0.015, 0.092, 0.020, 0.095, 0.005, 0.004)
		mats.emissive.addBox(0.015, 0.092, -0.020, 0.095, 0.005, 0.004)
	}

	if bipod {
		mrflAddBipod(mats, 0.44, -0.008, 0.0, 0.22)
	}
}

func mrflBuildRack(mats *mrflMats, scope, bipod, suppressor bool, rng *mrflRNG) {
	// Military armory steel-and-wood rack holding 4 upright rifles along X.
	rackW := 1.08
	rackD := 0.40
	rackH := 1.18

	// Heavy timber base plinth with raised lip and 4 buttstock cradle dividers.
	mats.furniture.addBox(0.0, 0.035, 0.0, rackW, 0.070, rackD)
	mats.receiver.addBox(0.0, 0.080, rackD*0.5-0.016, rackW, 0.024, 0.026)
	mats.receiver.addBox(0.0, 0.080, -rackD*0.5+0.016, rackW, 0.024, 0.026)

	// Side vertical steel frame posts + angled rear struts.
	for _, side := range []float64{-1, 1} {
		px := side * (rackW*0.5 - 0.028)
		mats.receiver.addBox(px, rackH*0.5+0.035, -0.10, 0.042, rackH, 0.042)
		mats.receiver.addOrientedBox(mrflVec3{px, 0.07, 0.14}, mrflVec3{px, rackH * 0.72, -0.09}, 0.028, 0.032)
		// Base steel corner brackets.
		mats.steel.addBox(px, 0.035, 0.0, 0.050, 0.076, rackD+0.012)
	}

	// Rear steel backboard header + horizontal structural crossbars.
	mats.receiver.addBox(0.0, rackH+0.015, -0.10, rackW, 0.056, 0.044)
	mats.furniture.addBox(0.0, 0.56, -0.115, rackW-0.08, 0.62, 0.024)
	// Upper barrel-rest crossbar with 4 notched steel barrel clasps.
	restY := 0.78
	restZ := -0.03
	mats.receiver.addBox(0.0, restY, restZ, rackW-0.06, 0.036, 0.052)

	// 4 rifle slots evenly spaced along X.
	slotPresets := []string{"carbine", "sniper", "carbine", "bullpup"}
	for i := 0; i < 4; i++ {
		sx := -0.345 + float64(i)*0.23
		// Base buttstock cradle divider ribs.
		if i < 3 {
			divX := sx + 0.115
			mats.furniture.addBox(divX, 0.095, 0.02, 0.022, 0.055, rackD-0.06)
		}
		// Steel U-clasp barrel rest prongs.
		mats.steel.addBox(sx-0.030, restY, restZ+0.042, 0.014, 0.030, 0.056)
		mats.steel.addBox(sx+0.030, restY, restZ+0.042, 0.014, 0.030, 0.056)

		// Build each upright rifle in its own temp mrflMats, rotate +90 deg around Z (muzzle up),
		// align its bottom to the rack plinth (y=0.070), and place into the slot.
		sub := mrflNewMats()
		pName := slotPresets[i]
		slotScope := scope
		slotBipod := bipod && pName == "sniper"
		slotSupp := suppressor || (pName == "sniper" && rng.float64() > 0.35)
		switch pName {
		case "sniper":
			mrflBuildSniper(sub, slotScope, slotBipod, slotSupp, rng)
		case "bullpup":
			mrflBuildBullpup(sub, slotScope, slotBipod, slotSupp, rng)
		default:
			mrflBuildCarbine(sub, slotScope, slotBipod, slotSupp, rng)
		}

		// Rotate muzzle up (+90 deg around Z) + slight seed-driven yaw.
		yaw := rng.rangeF(-4.0, 4.0)
		rotated := mrflNewMats()
		mrflTransformInto(rotated, sub, 90.0, yaw, 0, 0, 0)

		// Find rotated minY so buttstock rests cleanly on the wood plinth (y=0.070).
		minY := math.Inf(1)
		for _, sm := range rotated.allSubmeshes() {
			for _, v := range sm.positions {
				if float64(v.Y) < minY {
					minY = float64(v.Y)
				}
			}
		}
		if math.IsInf(minY, 1) {
			minY = 0
		}
		mrflTransformInto(mats, rotated, 0, 0, sx, 0.070-minY, 0.015)
	}
}

func mrflBuild(opts mrflOptions) (*scenemodel.Built, mrflReport, error) {
	finish := mrflResolveFinish(opts.Preset, opts.Finish)
	scope, bipod, suppressor := mrflResolveAttachments(opts)
	rng := mrflNewRNG(opts.Seed)
	mats := mrflNewMats()

	switch opts.Preset {
	case "carbine":
		mrflBuildCarbine(mats, scope, bipod, suppressor, rng)
	case "sniper":
		mrflBuildSniper(mats, scope, bipod, suppressor, rng)
	case "lever":
		mrflBuildLever(mats, scope, bipod, suppressor, rng)
	case "bullpup":
		mrflBuildBullpup(mats, scope, bipod, suppressor, rng)
	case "scifi":
		mrflBuildSciFi(mats, scope, bipod, suppressor, rng)
	case "rack":
		mrflBuildRack(mats, scope, bipod, suppressor, rng)
	default:
		return nil, mrflReport{}, fmt.Errorf("gen mesh rifle: unsupported style %q", opts.Preset)
	}

	bMin, bMax := mrflGroundAndScale(mats, opts.Scale)
	pal := mrflPaletteForFinish(finish, opts.Preset)

	type mrflMatDef struct {
		sub *mrflSubmesh
		mat scenemodel.Material
	}
	matDefs := []mrflMatDef{
		{
			sub: mats.receiver,
			mat: scenemodel.Material{
				Name:      "rifle_receiver",
				BaseColor: math3d.Vec4{X: pal.receiverCol[0], Y: pal.receiverCol[1], Z: pal.receiverCol[2], W: 1.0},
				Roughness: pal.receiverRough,
				Metallic:  pal.receiverMetal,
			},
		},
		{
			sub: mats.furniture,
			mat: scenemodel.Material{
				Name:      "rifle_furniture",
				BaseColor: math3d.Vec4{X: pal.furnCol[0], Y: pal.furnCol[1], Z: pal.furnCol[2], W: 1.0},
				Roughness: pal.furnRough,
				Metallic:  pal.furnMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "rifle_steel",
				BaseColor: math3d.Vec4{X: pal.steelCol[0], Y: pal.steelCol[1], Z: pal.steelCol[2], W: 1.0},
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "rifle_optic_glass",
				BaseColor: math3d.Vec4{X: pal.glassCol[0], Y: pal.glassCol[1], Z: pal.glassCol[2], W: 1.0},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
		{
			sub: mats.magazine,
			mat: scenemodel.Material{
				Name:      "rifle_magazine",
				BaseColor: math3d.Vec4{X: pal.magCol[0], Y: pal.magCol[1], Z: pal.magCol[2], W: 1.0},
				Roughness: pal.magRough,
				Metallic:  pal.magMetal,
			},
		},
		{
			sub: mats.emissive,
			mat: scenemodel.Material{
				Name:      "rifle_emissive",
				BaseColor: math3d.Vec4{X: pal.emissiveCol[0], Y: pal.emissiveCol[1], Z: pal.emissiveCol[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.emissiveCol[0] * 1.8, Y: pal.emissiveCol[1] * 1.8, Z: pal.emissiveCol[2] * 1.8},
				Roughness: 0.18,
				Metallic:  0.10,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("rifle")
	if err := root.AddChild(node); err != nil {
		return nil, mrflReport{}, fmt.Errorf("gen mesh rifle: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rifle": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "rifle",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mrflReport{
		Preset:     opts.Preset,
		Finish:     finish,
		Scale:      opts.Scale,
		Scope:      scope,
		Bipod:      bipod,
		Suppressor: suppressor,
		Seed:       opts.Seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

func mrflWriteGLB(outPath string, opts mrflOptions) (mrflReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrflReport{}, errors.New("gen mesh rifle: output path is required")
	}

	built, rep, err := mrflBuild(opts)
	if err != nil {
		return mrflReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrflReport{}, fmt.Errorf("gen mesh rifle: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrflReport{}, fmt.Errorf("gen mesh rifle: mkdir: %w", err)
	}
	if err := mrflWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrflReport{}, fmt.Errorf("gen mesh rifle: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mrflWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshrifle-*.tmp")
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
