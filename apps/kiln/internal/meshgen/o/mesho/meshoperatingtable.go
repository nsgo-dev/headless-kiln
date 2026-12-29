package mesho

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshoperatingtableCommand = &clikit.Command{
	Name:    "meshoperatingtable",
	Summary: "Generate procedural surgical operating table, overhead lamp, and Mayo tray GLBs (modern, vintage, dental, cyber, field, abandoned)",
	Define:  moptTblDefine,
}

const (
	moptDefaultPreset = "modern"
	moptDefaultScale  = 1.0
	moptDefaultLamp   = true
	moptDefaultTray   = true
	moptDefaultLit    = true
	moptDefaultSeed   = int64(1)

	moptMatFrame   = 0
	moptMatCushion = 1
	moptMatMetal   = 2
	moptMatAccent  = 3
	moptMatLens    = 4
	moptMatGlass   = 5
	moptMatCount   = 6
)

type moptOptions struct {
	preset string
	scale  float64
	lamp   bool
	tray   bool
	lit    bool
	finish string
	seed   int64
}

type moptTblResult struct {
	clikit.Result
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Lamp      bool       `json:"lamp"`
	Tray      bool       `json:"tray"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func moptTblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lamp    bool
		tray    bool
		lit     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", moptDefaultPreset, "table `style`: modern, vintage, dental, cyber, field, or abandoned")
	fs.Float64Var(&scale, "scale", moptDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&lamp, "lamp", moptDefaultLamp, "include articulated overhead surgical shadowless lamp")
	fs.BoolVar(&tray, "tray", moptDefaultTray, "include wheeled stainless-steel Mayo surgical instrument stand")
	fs.BoolVar(&lit, "lit", moptDefaultLit, "enable emissive overhead surgical lamp pods and displays")
	fs.StringVar(&finish, "finish", "", "surface `finish`: steel, clinical, vintage, rusted, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", moptDefaultSeed, "deterministic PRNG `seed` for instrument and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh operatingtable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh operatingtable needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "modern", "vintage", "dental", "cyber", "field", "abandoned":
		default:
			return clikit.Usagef("-style must be modern, vintage, dental, cyber, field, or abandoned, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "steel", "clinical", "vintage", "rusted", "cyber":
			default:
				return clikit.Usagef("-finish must be steel, clinical, vintage, rusted, or cyber, got %q", finish)
			}
		}

		opts := moptOptions{
			preset: preset,
			scale:  scale,
			lamp:   lamp,
			tray:   tray,
			lit:    lit,
			finish: finish,
			seed:   seed,
		}

		built, doc, err := moptBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh operatingtable: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh operatingtable: mkdir: %w", err)
		}
		if err := moptWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh operatingtable: write %s: %w", outPath, err)
		}

		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshoperatingtable"}
		doc.Output = outPath
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, lamp=%t, tray=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.Scale, doc.Lamp, doc.Tray, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type moptPalette struct {
	frameColor   [3]float32
	frameRough   float32
	frameMetal   float32
	cushionColor [3]float32
	cushionRough float32
	cushionMetal float32
	metalColor   [3]float32
	metalRough   float32
	metalMetal   float32
	accentColor  [3]float32
	accentRough  float32
	accentMetal  float32
	lensColor    [3]float32
	lensEmissive [3]float32
	glassColor   [3]float32
	glassRough   float32
	glassMetal   float32
}

func moptDefaultFinishForPreset(preset string) string {
	switch preset {
	case "vintage":
		return "vintage"
	case "dental":
		return "clinical"
	case "cyber":
		return "cyber"
	case "abandoned":
		return "rusted"
	default:
		return "steel"
	}
}

func moptResolvePalette(preset, finish string, lit bool) (string, moptPalette) {
	resolved := finish
	explicit := resolved != ""
	if !explicit {
		resolved = moptDefaultFinishForPreset(preset)
	}

	var p moptPalette
	switch resolved {
	case "clinical":
		p = moptPalette{
			frameColor:   [3]float32{0.82, 0.86, 0.89},
			frameRough:   0.28,
			frameMetal:   0.10,
			cushionColor: [3]float32{0.16, 0.44, 0.46},
			cushionRough: 0.62,
			cushionMetal: 0.00,
			metalColor:   [3]float32{0.78, 0.82, 0.86},
			metalRough:   0.18,
			metalMetal:   0.92,
			accentColor:  [3]float32{0.22, 0.34, 0.45},
			accentRough:  0.48,
			accentMetal:  0.15,
			lensColor:    [3]float32{0.92, 0.97, 1.00},
			lensEmissive: [3]float32{2.2, 2.5, 2.7},
			glassColor:   [3]float32{0.10, 0.22, 0.28},
			glassRough:   0.12,
			glassMetal:   0.08,
		}
	case "vintage":
		p = moptPalette{
			frameColor:   [3]float32{0.76, 0.72, 0.64},
			frameRough:   0.44,
			frameMetal:   0.08,
			cushionColor: [3]float32{0.22, 0.10, 0.08},
			cushionRough: 0.68,
			cushionMetal: 0.00,
			metalColor:   [3]float32{0.62, 0.48, 0.20},
			metalRough:   0.32,
			metalMetal:   0.86,
			accentColor:  [3]float32{0.16, 0.15, 0.14},
			accentRough:  0.60,
			accentMetal:  0.35,
			lensColor:    [3]float32{0.98, 0.88, 0.66},
			lensEmissive: [3]float32{2.4, 1.85, 0.95},
			glassColor:   [3]float32{0.18, 0.24, 0.20},
			glassRough:   0.16,
			glassMetal:   0.05,
		}
	case "rusted":
		p = moptPalette{
			frameColor:   [3]float32{0.28, 0.14, 0.09},
			frameRough:   0.86,
			frameMetal:   0.34,
			cushionColor: [3]float32{0.12, 0.11, 0.09},
			cushionRough: 0.90,
			cushionMetal: 0.00,
			metalColor:   [3]float32{0.34, 0.31, 0.28},
			metalRough:   0.74,
			metalMetal:   0.56,
			accentColor:  [3]float32{0.19, 0.09, 0.06},
			accentRough:  0.88,
			accentMetal:  0.22,
			lensColor:    [3]float32{0.72, 0.76, 0.56},
			lensEmissive: [3]float32{0.95, 1.05, 0.62},
			glassColor:   [3]float32{0.14, 0.16, 0.12},
			glassRough:   0.46,
			glassMetal:   0.08,
		}
	case "cyber":
		p = moptPalette{
			frameColor:   [3]float32{0.11, 0.13, 0.17},
			frameRough:   0.42,
			frameMetal:   0.62,
			cushionColor: [3]float32{0.08, 0.09, 0.12},
			cushionRough: 0.54,
			cushionMetal: 0.05,
			metalColor:   [3]float32{0.48, 0.54, 0.62},
			metalRough:   0.24,
			metalMetal:   0.88,
			accentColor:  [3]float32{0.06, 0.54, 0.62},
			accentRough:  0.34,
			accentMetal:  0.35,
			lensColor:    [3]float32{0.18, 0.92, 1.00},
			lensEmissive: [3]float32{0.35, 2.40, 2.80},
			glassColor:   [3]float32{0.05, 0.26, 0.34},
			glassRough:   0.10,
			glassMetal:   0.12,
		}
	default: // "steel"
		p = moptPalette{
			frameColor:   [3]float32{0.62, 0.66, 0.70},
			frameRough:   0.32,
			frameMetal:   0.82,
			cushionColor: [3]float32{0.13, 0.15, 0.18},
			cushionRough: 0.70,
			cushionMetal: 0.00,
			metalColor:   [3]float32{0.78, 0.82, 0.86},
			metalRough:   0.22,
			metalMetal:   0.92,
			accentColor:  [3]float32{0.12, 0.36, 0.42},
			accentRough:  0.48,
			accentMetal:  0.18,
			lensColor:    [3]float32{0.94, 0.98, 1.00},
			lensEmissive: [3]float32{2.3, 2.5, 2.7},
			glassColor:   [3]float32{0.08, 0.14, 0.18},
			glassRough:   0.14,
			glassMetal:   0.10,
		}
	}

	// Field preset defaults to olive-drab painted military steel unless the user explicitly requested a finish.
	if preset == "field" && !explicit {
		p.frameColor = [3]float32{0.24, 0.28, 0.17}
		p.frameRough = 0.66
		p.frameMetal = 0.25
		p.cushionColor = [3]float32{0.28, 0.26, 0.19}
		p.cushionRough = 0.84
		p.accentColor = [3]float32{0.16, 0.18, 0.12}
		p.lensColor = [3]float32{0.98, 0.94, 0.80}
		p.lensEmissive = [3]float32{2.2, 2.0, 1.4}
	}

	if !lit {
		p.lensEmissive = [3]float32{0, 0, 0}
		p.lensColor = [3]float32{
			p.lensColor[0] * 0.45,
			p.lensColor[1] * 0.45,
			p.lensColor[2] * 0.45,
		}
	}

	return resolved, p
}

// moptRNG is a deterministic splitmix64 PRNG.
type moptRNG struct {
	state uint64
}

func moptNewRNG(seed int64) *moptRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &moptRNG{state: s}
}

func (r *moptRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *moptRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *moptRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

type moptVec3 struct {
	x, y, z float64
}

func moptV(x, y, z float64) moptVec3 { return moptVec3{x, y, z} }

func (a moptVec3) add(b moptVec3) moptVec3 { return moptVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a moptVec3) sub(b moptVec3) moptVec3 { return moptVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a moptVec3) scale(s float64) moptVec3 {
	return moptVec3{a.x * s, a.y * s, a.z * s}
}
func (a moptVec3) dot(b moptVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a moptVec3) cross(b moptVec3) moptVec3 {
	return moptVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func (a moptVec3) len() float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func (a moptVec3) norm() moptVec3 {
	l := a.len()
	if l < 1e-12 {
		return moptVec3{0, 1, 0}
	}
	return moptVec3{a.x / l, a.y / l, a.z / l}
}

func moptRotX(v moptVec3, rad float64) moptVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return moptVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
}

func moptRotY(v moptVec3, rad float64) moptVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return moptVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func moptRotZ(v moptVec3, rad float64) moptVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return moptVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
}

type moptSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *moptSubmesh) addVertex(p, n moptVec3, u, v float64) uint32 {
	n = n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *moptSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *moptSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type moptBuilder struct {
	subs [moptMatCount]*moptSubmesh
	rng  *moptRNG
}

func moptNewBuilder(seed int64) *moptBuilder {
	b := &moptBuilder{rng: moptNewRNG(seed)}
	for i := range b.subs {
		b.subs[i] = &moptSubmesh{}
	}
	return b
}

// addBox adds an axis-aligned box centered at c with half-extents hx, hy, hz.
func (b *moptBuilder) addBox(mat int, c moptVec3, hx, hy, hz float64) {
	b.addOrientedBox(mat, c, moptV(1, 0, 0), moptV(0, 1, 0), moptV(0, 0, 1), hx, hy, hz)
}

// addOrientedBox adds a box centered at c with orthonormal axes ux, uy, uz and half-extents hx, hy, hz.
func (b *moptBuilder) addOrientedBox(mat int, c, ux, uy, uz moptVec3, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	sub := b.subs[mat]
	ux = ux.norm()
	uy = uy.norm()
	uz = ux.cross(uy).norm()
	uy = uz.cross(ux).norm()

	faces := []struct {
		n      moptVec3
		uAxis  moptVec3
		vAxis  moptVec3
		d      float64
		hu, hv float64
	}{
		{ux, uz.scale(-1), uy, hx, hz, hy},
		{ux.scale(-1), uz, uy, hx, hz, hy},
		{uy, ux, uz.scale(-1), hy, hx, hz},
		{uy.scale(-1), ux, uz, hy, hx, hz},
		{uz, ux, uy, hz, hx, hy},
		{uz.scale(-1), ux.scale(-1), uy, hz, hx, hy},
	}

	for _, f := range faces {
		fc := c.add(f.n.scale(f.d))
		du := f.uAxis.scale(f.hu)
		dv := f.vAxis.scale(f.hv)
		p0 := fc.sub(du).sub(dv)
		p1 := fc.add(du).sub(dv)
		p2 := fc.add(du).add(dv)
		p3 := fc.sub(du).add(dv)
		v0 := sub.addVertex(p0, f.n, 0, 0)
		v1 := sub.addVertex(p1, f.n, 1, 0)
		v2 := sub.addVertex(p2, f.n, 1, 1)
		v3 := sub.addVertex(p3, f.n, 0, 1)
		sub.addQuad(v0, v1, v2, v3)
	}
}

// addRotatedBox adds a box centered at c rotated by rx, ry, rz radians (XYZ order).
func (b *moptBuilder) addRotatedBox(mat int, c moptVec3, hx, hy, hz, rx, ry, rz float64) {
	rot := func(v moptVec3) moptVec3 {
		v = moptRotX(v, rx)
		v = moptRotY(v, ry)
		v = moptRotZ(v, rz)
		return v
	}
	b.addOrientedBox(mat, c, rot(moptV(1, 0, 0)), rot(moptV(0, 1, 0)), rot(moptV(0, 0, 1)), hx, hy, hz)
}

// addCushion adds a softly beveled padded cushion box centered at c with rotation rx, ry, rz.
func (b *moptBuilder) addCushion(mat int, c moptVec3, hx, hy, hz, rx, ry, rz float64) {
	bevel := math.Min(hy*0.35, math.Min(hx, hz)*0.18)
	if bevel < 0.004 {
		b.addRotatedBox(mat, c, hx, hy, hz, rx, ry, rz)
		return
	}
	rot := func(v moptVec3) moptVec3 {
		v = moptRotX(v, rx)
		v = moptRotY(v, ry)
		v = moptRotZ(v, rz)
		return v
	}
	ux := rot(moptV(1, 0, 0))
	uy := rot(moptV(0, 1, 0))
	uz := rot(moptV(0, 0, 1))
	// Main lower body + slightly inset upper crown for a plush surgical pad profile.
	b.addOrientedBox(mat, c.sub(uy.scale(bevel*0.35)), ux, uy, uz, hx, hy-bevel*0.35, hz)
	b.addOrientedBox(mat, c.add(uy.scale(hy-bevel*0.5)), ux, uy, uz, hx-bevel, bevel*0.5, hz-bevel)
}

// addFrustum adds a capped cylinder/frustum between p0 and p1 with radii r0 and r1.
func (b *moptBuilder) addFrustum(mat int, p0, p1 moptVec3, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := axis.scale(1.0 / length)
	ref := moptV(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = moptV(1, 0, 0)
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()

	sub := b.subs[mat]
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := uAxis.scale(ca).add(vAxis.scale(sa))
		n := rad.add(dir.scale(slope)).norm()
		ring0[i] = sub.addVertex(p0.add(rad.scale(r0)), n, t, 0)
		ring1[i] = sub.addVertex(p1.add(rad.scale(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if r0 > 1e-6 {
		nBot := dir.scale(-1)
		c0 := sub.addVertex(p0, nBot, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := uAxis.scale(ca).add(vAxis.scale(sa))
			capRing[i] = sub.addVertex(p0.add(rad.scale(r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(c0, capRing[i+1], capRing[i])
		}
	}
	if r1 > 1e-6 {
		nTop := dir
		c1 := sub.addVertex(p1, nTop, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := uAxis.scale(ca).add(vAxis.scale(sa))
			capRing[i] = sub.addVertex(p1.add(rad.scale(r1)), nTop, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(c1, capRing[i], capRing[i+1])
		}
	}
}

func (b *moptBuilder) addCylinder(mat int, p0, p1 moptVec3, r float64, segs int) {
	b.addFrustum(mat, p0, p1, r, r, segs)
}

func (b *moptBuilder) addSphere(mat int, c moptVec3, r float64, stacks, slices int) {
	if r <= 1e-6 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	sub := b.subs[mat]
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			n := moptV(sp*math.Cos(theta), cp, sp*math.Sin(theta))
			grid[i][j] = sub.addVertex(c.add(n.scale(r)), n, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			d := grid[i][j+1]
			cIdx := grid[i+1][j+1]
			bIdx := grid[i+1][j]
			if i > 0 {
				sub.addTri(a, d, bIdx)
			}
			if i < stacks-1 {
				sub.addTri(d, cIdx, bIdx)
			}
		}
	}
}

// addTorus adds a torus centered at c with axis along normal, major radius R, tube radius r.
func (b *moptBuilder) addTorus(mat int, c, normal moptVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	dir := normal.norm()
	ref := moptV(0, 1, 0)
	if math.Abs(dir.dot(ref)) > 0.95 {
		ref = moptV(1, 0, 0)
	}
	uAxis := dir.cross(ref).norm()
	vAxis := dir.cross(uAxis).norm()
	sub := b.subs[mat]

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := uAxis.scale(ct).add(vAxis.scale(st))
		ringCenter := c.add(rad.scale(majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := rad.scale(cp).add(dir.scale(sp)).norm()
			grid[i][j] = sub.addVertex(ringCenter.add(n.scale(minorR)), n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (b *moptBuilder) addCaster(c moptVec3) {
	// Fork + wheel resting at y = c.y - 0.032.
	b.addCylinder(moptMatMetal, moptV(c.x, c.y+0.025, c.z), moptV(c.x, c.y+0.055, c.z), 0.012, 10)
	b.addCylinder(moptMatAccent, moptV(c.x, c.y+0.025, c.z-0.012), moptV(c.x, c.y+0.025, c.z+0.012), 0.025, 12)
}

// addMayoTray builds a wheeled stainless-steel Mayo surgical instrument stand at (ox, 0, oz).
func (b *moptBuilder) addMayoTray(ox, oz, yaw, tiltZ float64, vintage bool, scattered bool) {
	rot := func(v moptVec3) moptVec3 {
		v = moptRotZ(v, tiltZ)
		v = moptRotY(v, yaw)
		return v.add(moptV(ox, 0, oz))
	}

	if vintage {
		// Three splayed enameled iron legs with brass claw feet and glass-top stand.
		hub := rot(moptV(0, 0.24, 0))
		for i := 0; i < 3; i++ {
			ang := float64(i) * 2 * math.Pi / 3
			foot := rot(moptV(math.Cos(ang)*0.24, 0.015, math.Sin(ang)*0.24))
			b.addCylinder(moptMatFrame, hub, foot, 0.014, 10)
			b.addSphere(moptMatMetal, foot, 0.020, 6, 10)
		}
		b.addCylinder(moptMatFrame, hub, rot(moptV(0, 0.88, 0)), 0.018, 12)
		b.addTorus(moptMatMetal, rot(moptV(0, 0.90, 0)), moptV(0, 1, 0), 0.23, 0.012, 20, 8)
		b.addCylinder(moptMatGlass, rot(moptV(0, 0.892, 0)), rot(moptV(0, 0.904, 0)), 0.22, 20)
		// Apothecary bottles + metal basin.
		b.addCylinder(moptMatGlass, rot(moptV(-0.08, 0.904, -0.05)), rot(moptV(-0.08, 0.995, -0.05)), 0.024, 12)
		b.addCylinder(moptMatMetal, rot(moptV(-0.08, 0.995, -0.05)), rot(moptV(-0.08, 1.018, -0.05)), 0.012, 10)
		b.addCylinder(moptMatGlass, rot(moptV(-0.02, 0.904, -0.08)), rot(moptV(-0.02, 0.975, -0.08)), 0.020, 12)
		b.addFrustum(moptMatMetal, rot(moptV(0.07, 0.904, 0.03)), rot(moptV(0.07, 0.942, 0.03)), 0.055, 0.072, 14)
		return
	}

	// Standard stainless U-base with 4 casters.
	baseY := 0.055
	b.addCylinder(moptMatMetal, rot(moptV(-0.20, baseY, -0.18)), rot(moptV(-0.20, baseY, 0.18)), 0.014, 10)
	b.addCylinder(moptMatMetal, rot(moptV(-0.20, baseY, -0.18)), rot(moptV(0.22, baseY, -0.18)), 0.014, 10)
	b.addCylinder(moptMatMetal, rot(moptV(-0.20, baseY, 0.18)), rot(moptV(0.22, baseY, 0.18)), 0.014, 10)
	for _, pt := range []moptVec3{
		moptV(-0.20, 0, -0.18), moptV(-0.20, 0, 0.18),
		moptV(0.20, 0, -0.18), moptV(0.20, 0, 0.18),
	} {
		b.addCaster(rot(pt))
	}

	// Telescoping vertical stainless post with height-lock collar.
	postBottom := rot(moptV(-0.20, baseY, 0))
	postMid := rot(moptV(-0.20, 0.56, 0))
	postTop := rot(moptV(-0.20, 0.95, 0))
	b.addCylinder(moptMatMetal, postBottom, postMid, 0.018, 12)
	b.addCylinder(moptMatAccent, rot(moptV(-0.20, 0.54, 0)), rot(moptV(-0.20, 0.59, 0)), 0.024, 12)
	b.addCylinder(moptMatMetal, postMid, postTop, 0.013, 12)

	// Cantilever support arm and lipped stainless Mayo tray.
	b.addCylinder(moptMatMetal, postTop, rot(moptV(0.06, 0.95, 0)), 0.012, 10)
	trayCenter := rot(moptV(0.02, 0.965, 0))
	b.addRotatedBox(moptMatMetal, trayCenter, 0.25, 0.008, 0.175, 0, yaw, tiltZ)
	// Four raised rim lips.
	b.addRotatedBox(moptMatMetal, rot(moptV(0.02, 0.978, 0.172)), 0.25, 0.014, 0.006, 0, yaw, tiltZ)
	b.addRotatedBox(moptMatMetal, rot(moptV(0.02, 0.978, -0.172)), 0.25, 0.014, 0.006, 0, yaw, tiltZ)
	b.addRotatedBox(moptMatMetal, rot(moptV(0.268, 0.978, 0)), 0.006, 0.014, 0.175, 0, yaw, tiltZ)
	b.addRotatedBox(moptMatMetal, rot(moptV(-0.228, 0.978, 0)), 0.006, 0.014, 0.175, 0, yaw, tiltZ)

	// Surgical instruments arranged on the tray: kidney basin, scalpels, forceps, gauze pack.
	b.addFrustum(moptMatMetal, rot(moptV(0.12, 0.973, -0.05)), rot(moptV(0.12, 1.005, -0.05)), 0.052, 0.068, 14)
	for i := 0; i < 4; i++ {
		zOff := -0.10 + float64(i)*0.042 + b.rng.rangeF(-0.006, 0.006)
		angle := yaw + b.rng.rangeF(-0.08, 0.08)
		b.addRotatedBox(moptMatMetal, rot(moptV(-0.06, 0.978, zOff)), 0.085, 0.003, 0.006, 0, angle, tiltZ)
		// Ring handle for hemostats/forceps on alternate tools.
		if i%2 == 1 {
			b.addTorus(moptMatMetal, rot(moptV(-0.145, 0.980, zOff+0.010)), moptV(0, 1, 0), 0.011, 0.0025, 10, 6)
			b.addTorus(moptMatMetal, rot(moptV(-0.145, 0.980, zOff-0.010)), moptV(0, 1, 0), 0.011, 0.0025, 10, 6)
		}
	}
	b.addRotatedBox(moptMatCushion, rot(moptV(0.08, 0.984, 0.08)), 0.055, 0.012, 0.042, 0, yaw+0.12, tiltZ)

	if scattered {
		// Fallen kidney basin and instruments on the floor beside the knocked-askew stand.
		b.addFrustum(moptMatMetal, moptV(ox+0.34, 0.002, oz+0.26), moptV(ox+0.34, 0.032, oz+0.26), 0.050, 0.064, 12)
		b.addRotatedBox(moptMatMetal, moptV(ox+0.22, 0.005, oz+0.36), 0.08, 0.003, 0.006, 0, 0.65, 0)
		b.addRotatedBox(moptMatMetal, moptV(ox+0.42, 0.005, oz+0.12), 0.075, 0.003, 0.006, 0, -0.45, 0)
	}
}

// addOverheadSurgicalLamp builds a floor-column articulated surgical shadowless lamp.
func (b *moptBuilder) addOverheadSurgicalLamp(ox, oz float64, droop float64, damaged bool) {
	// Heavy circular floor column base & vertical mast behind head end.
	b.addCylinder(moptMatFrame, moptV(ox, 0.0, oz), moptV(ox, 0.07, oz), 0.24, 18)
	b.addCylinder(moptMatFrame, moptV(ox, 0.07, oz), moptV(ox, 2.30, oz), 0.055, 14)
	b.addCylinder(moptMatMetal, moptV(ox, 2.26, oz), moptV(ox, 2.38, oz), 0.070, 14)

	// Articulated dual-segment boom arm reaching over the operating table center.
	j1 := moptV(ox, 2.32, oz)
	j2 := moptV(ox*0.35, 2.34-droop*0.4, oz*0.25)
	j3 := moptV(0.05, 1.98-droop, 0.0)
	b.addCylinder(moptMatMetal, j1, j2, 0.028, 12)
	b.addSphere(moptMatAccent, j2, 0.042, 8, 12)
	b.addCylinder(moptMatMetal, j2, j3, 0.024, 12)
	b.addSphere(moptMatAccent, j3, 0.038, 8, 12)

	// Curved C-yoke supporting the multi-pod surgical light dome.
	domeCenter := moptV(0.05, 1.84-droop, 0.0)
	tiltX := 0.0
	tiltZ := 0.0
	if damaged {
		tiltX = 0.24
		tiltZ = -0.32
	}
	rot := func(v moptVec3) moptVec3 {
		v = moptRotX(v, tiltX)
		v = moptRotZ(v, tiltZ)
		return v.add(domeCenter)
	}

	b.addCylinder(moptMatMetal, j3, rot(moptV(0, 0.09, 0)), 0.018, 10)
	// Outer dome shell (frustum + top cap + bumper ring).
	b.addFrustum(moptMatFrame, rot(moptV(0, 0.0, 0)), rot(moptV(0, 0.085, 0)), 0.34, 0.20, 24)
	b.addTorus(moptMatAccent, rot(moptV(0, 0.006, 0)), moptRotZ(moptRotX(moptV(0, 1, 0), tiltX), tiltZ), 0.345, 0.014, 24, 8)
	// Central sterilizable positioning handle.
	b.addCylinder(moptMatAccent, rot(moptV(0, -0.11, 0)), rot(moptV(0, -0.005, 0)), 0.018, 10)

	// Ring of 6 multi-pod surgical LED lenses + inner central lens ring.
	podCount := 6
	for i := 0; i < podCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(podCount)
		px := math.Cos(ang) * 0.19
		pz := math.Sin(ang) * 0.19
		mat := moptMatLens
		if damaged && i%2 == 1 {
			mat = moptMatGlass
		}
		b.addCylinder(mat, rot(moptV(px, -0.010, pz)), rot(moptV(px, 0.006, pz)), 0.066, 12)
	}
	if !damaged {
		b.addCylinder(moptMatLens, rot(moptV(0, -0.008, 0)), rot(moptV(0, 0.004, 0)), 0.072, 12)
	}
}

func (b *moptBuilder) buildModern(opts moptOptions) {
	// Heavy T-shaped stainless baseplate resting on 4 rubber leveling feet.
	footPos := [][2]float64{{-0.50, -0.22}, {-0.50, 0.22}, {0.38, -0.26}, {0.38, 0.26}}
	for _, fp := range footPos {
		b.addCylinder(moptMatAccent, moptV(fp[0], 0.0, fp[1]), moptV(fp[0], 0.022, fp[1]), 0.036, 12)
	}
	b.addBox(moptMatFrame, moptV(-0.06, 0.056, 0), 0.50, 0.034, 0.28)
	b.addBox(moptMatFrame, moptV(-0.06, 0.095, 0), 0.36, 0.016, 0.22)
	// Foot-pedal hydraulic brake bar.
	b.addBox(moptMatAccent, moptV(-0.56, 0.06, 0), 0.04, 0.012, 0.14)

	// Telescoping electro-hydraulic pedestal column with bellows ribs.
	b.addBox(moptMatFrame, moptV(-0.08, 0.34, 0), 0.16, 0.24, 0.15)
	for i := 0; i < 4; i++ {
		y := 0.57 + float64(i)*0.032
		b.addBox(moptMatAccent, moptV(-0.08, y, 0), 0.145, 0.010, 0.135)
	}
	b.addBox(moptMatMetal, moptV(-0.08, 0.65, 0), 0.13, 0.11, 0.12)

	// Under-table chassis spine + side accessory rails on standoffs.
	b.addBox(moptMatFrame, moptV(0.0, 0.77, 0), 0.94, 0.032, 0.25)
	for _, side := range []float64{-1, 1} {
		railZ := side * 0.305
		b.addBox(moptMatMetal, moptV(0.0, 0.785, railZ), 0.92, 0.014, 0.008)
		for _, sx := range []float64{-0.78, -0.25, 0.25, 0.78} {
			b.addCylinder(moptMatMetal, moptV(sx, 0.785, side*0.25), moptV(sx, 0.785, railZ), 0.008, 8)
		}
	}

	// 5-section segmented padded surgical cushions: headrest, upper torso, pelvic/seat, split leg sections.
	b.addCushion(moptMatCushion, moptV(-0.82, 0.845, 0), 0.16, 0.042, 0.24, 0, 0, -0.08)
	b.addCushion(moptMatCushion, moptV(-0.34, 0.842, 0), 0.29, 0.044, 0.265, 0, 0, 0)
	b.addCushion(moptMatCushion, moptV(0.18, 0.842, 0), 0.21, 0.044, 0.265, 0, 0, 0)
	// Twin split leg rests.
	b.addCushion(moptMatCushion, moptV(0.68, 0.840, -0.135), 0.26, 0.042, 0.118, 0, 0, 0)
	b.addCushion(moptMatCushion, moptV(0.68, 0.840, 0.135), 0.26, 0.042, 0.118, 0, 0, 0)

	// Articulated padded arm boards clamped to both side rails.
	for _, side := range []float64{-1, 1} {
		b.addBox(moptMatMetal, moptV(-0.32, 0.79, side*0.33), 0.055, 0.020, 0.025)
		b.addBox(moptMatFrame, moptV(-0.32, 0.812, side*0.56), 0.072, 0.012, 0.22)
		b.addCushion(moptMatCushion, moptV(-0.32, 0.842, side*0.56), 0.075, 0.022, 0.22, 0, 0, 0)
	}

	// Wired hand-control pendant resting at head rail.
	b.addRotatedBox(moptMatAccent, moptV(-0.72, 0.74, -0.32), 0.045, 0.075, 0.016, 0.15, 0, 0)
	b.addRotatedBox(moptMatLens, moptV(-0.72, 0.78, -0.335), 0.025, 0.016, 0.004, 0.15, 0, 0)

	if opts.lamp {
		b.addOverheadSurgicalLamp(-0.88, -0.68, 0.0, false)
	}
	if opts.tray {
		b.addMayoTray(0.45, 0.76, -0.35, 0.0, false, false)
	}
}

func (b *moptBuilder) buildVintage(opts moptOptions) {
	// Ornate 1920s white-enameled cast-iron splayed 4-foot claw base.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2 + math.Pi/4
		cx, cz := math.Cos(ang), math.Sin(ang)
		b.addFrustum(moptMatFrame, moptV(cx*0.10, 0.16, cz*0.10), moptV(cx*0.42, 0.035, cz*0.42), 0.055, 0.032, 10)
		b.addSphere(moptMatMetal, moptV(cx*0.44, 0.024, cz*0.44), 0.026, 8, 10)
	}

	// Central fluted cast-iron column with decorative brass collar rings.
	b.addFrustum(moptMatFrame, moptV(0, 0.08, 0), moptV(0, 0.74, 0), 0.12, 0.085, 16)
	b.addTorus(moptMatMetal, moptV(0, 0.18, 0), moptV(0, 1, 0), 0.115, 0.016, 18, 8)
	b.addTorus(moptMatMetal, moptV(0, 0.68, 0), moptV(0, 1, 0), 0.092, 0.015, 18, 8)

	// Brass gear-rack tilt quadrant and twin spoked hand-crank wheels.
	b.addBox(moptMatMetal, moptV(0.0, 0.72, 0.14), 0.22, 0.06, 0.015)
	for _, sx := range []float64{-0.22, 0.22} {
		hub := moptV(sx, 0.70, 0.26)
		b.addCylinder(moptMatMetal, moptV(sx, 0.70, 0.09), hub, 0.014, 10)
		b.addTorus(moptMatMetal, hub, moptV(0, 0, 1), 0.085, 0.010, 18, 8)
		for k := 0; k < 4; k++ {
			a := float64(k) * math.Pi / 2
			b.addCylinder(moptMatMetal, hub, hub.add(moptV(math.Cos(a)*0.085, math.Sin(a)*0.085, 0)), 0.006, 6)
		}
		b.addCylinder(moptMatAccent, hub.add(moptV(0.075, 0, 0)), hub.add(moptV(0.075, 0, 0.055)), 0.011, 8)
	}

	// Enameled steel tabletop with raised drain trough lip & aged leather pads.
	b.addBox(moptMatFrame, moptV(0, 0.80, 0), 0.92, 0.025, 0.28)
	b.addBox(moptMatFrame, moptV(0, 0.825, 0.275), 0.92, 0.018, 0.010)
	b.addBox(moptMatFrame, moptV(0, 0.825, -0.275), 0.92, 0.018, 0.010)
	b.addCushion(moptMatCushion, moptV(-0.68, 0.855, 0), 0.18, 0.036, 0.24, 0, 0, -0.14)
	b.addCushion(moptMatCushion, moptV(-0.12, 0.848, 0), 0.34, 0.034, 0.25, 0, 0, 0)
	b.addCushion(moptMatCushion, moptV(0.54, 0.848, 0), 0.29, 0.034, 0.25, 0, 0, 0)

	// Leather restraint straps + brass side cleats + curved stirrup rods.
	for _, sx := range []float64{-0.24, 0.34} {
		b.addBox(moptMatAccent, moptV(sx, 0.885, 0), 0.032, 0.006, 0.255)
	}
	for _, side := range []float64{-1, 1} {
		b.addCylinder(moptMatMetal, moptV(0.84, 0.80, side*0.26), moptV(0.92, 1.08, side*0.32), 0.012, 10)
		b.addTorus(moptMatMetal, moptV(0.92, 1.11, side*0.32), moptV(1, 0, 0), 0.055, 0.010, 14, 8)
	}

	// Vintage hanging enameled dome reflector lamp on curved iron pipe stanchion.
	if opts.lamp {
		b.addCylinder(moptMatAccent, moptV(-0.98, 0.0, -0.52), moptV(-0.98, 0.06, -0.52), 0.20, 16)
		b.addCylinder(moptMatAccent, moptV(-0.98, 0.06, -0.52), moptV(-0.98, 2.22, -0.52), 0.028, 12)
		b.addCylinder(moptMatAccent, moptV(-0.98, 2.22, -0.52), moptV(-0.08, 2.22, 0.0), 0.024, 12)
		b.addCylinder(moptMatMetal, moptV(-0.08, 2.22, 0.0), moptV(-0.08, 1.94, 0.0), 0.012, 10)
		// Classic wide dome reflector shade.
		b.addFrustum(moptMatFrame, moptV(-0.08, 1.78, 0), moptV(-0.08, 1.94, 0), 0.29, 0.075, 22)
		b.addTorus(moptMatMetal, moptV(-0.08, 1.78, 0), moptV(0, 1, 0), 0.29, 0.010, 22, 8)
		b.addSphere(moptMatLens, moptV(-0.08, 1.81, 0), 0.062, 10, 14)
	}
	if opts.tray {
		b.addMayoTray(0.46, 0.72, -0.25, 0.0, true, false)
	}
}

func (b *moptBuilder) buildDental(opts moptOptions) {
	// Contoured sculpted clinical baseplate + angled hydraulic lift column.
	b.addBox(moptMatFrame, moptV(-0.05, 0.045, 0), 0.44, 0.045, 0.27)
	b.addCylinder(moptMatFrame, moptV(-0.05, 0.09, 0), moptV(0.05, 0.48, 0), 0.11, 16)
	b.addBox(moptMatFrame, moptV(0.06, 0.50, 0), 0.26, 0.055, 0.20)

	// Reclining contoured anatomical dental chair cushions.
	// Seat pan.
	b.addCushion(moptMatCushion, moptV(0.10, 0.58, 0), 0.27, 0.055, 0.26, 0, 0, -0.10)
	// Sloped leg rest + footrest.
	b.addCushion(moptMatCushion, moptV(0.56, 0.49, 0), 0.23, 0.048, 0.24, 0, 0, -0.42)
	b.addRotatedBox(moptMatAccent, moptV(0.76, 0.34, 0), 0.10, 0.020, 0.23, 0, 0, -0.58)
	// Reclined ergonomic backrest (~32 deg from horizontal).
	b.addCushion(moptMatCushion, moptV(-0.34, 0.80, 0), 0.32, 0.050, 0.24, 0, 0, 0.56)
	b.addRotatedBox(moptMatFrame, moptV(-0.36, 0.76, 0), 0.31, 0.024, 0.22, 0, 0, 0.56)
	// Articulated horseshoe headrest pillow.
	b.addCylinder(moptMatMetal, moptV(-0.60, 0.96, 0), moptV(-0.70, 1.04, 0), 0.016, 10)
	b.addCushion(moptMatCushion, moptV(-0.74, 1.08, 0), 0.095, 0.042, 0.13, 0, 0, 0.25)

	// Curved padded armrests.
	for _, side := range []float64{-1, 1} {
		b.addCylinder(moptMatMetal, moptV(0.02, 0.56, side*0.27), moptV(0.02, 0.74, side*0.30), 0.018, 10)
		b.addCushion(moptMatCushion, moptV(0.08, 0.75, side*0.31), 0.22, 0.026, 0.045, 0, 0, -0.08)
	}

	// Side-mounted clinical delivery unit column + ceramic spit-bowl cuspidor.
	b.addCylinder(moptMatFrame, moptV(-0.08, 0.08, -0.38), moptV(-0.08, 0.88, -0.38), 0.075, 14)
	b.addBox(moptMatFrame, moptV(-0.08, 0.72, -0.46), 0.14, 0.18, 0.12)
	// Ceramic spit-bowl cuspidor & chrome faucet spout.
	b.addFrustum(moptMatFrame, moptV(0.02, 0.78, -0.42), moptV(0.02, 0.90, -0.42), 0.075, 0.135, 16)
	b.addCylinder(moptMatGlass, moptV(0.02, 0.88, -0.42), moptV(0.02, 0.902, -0.42), 0.118, 16)
	b.addCylinder(moptMatMetal, moptV(-0.08, 0.90, -0.46), moptV(-0.02, 1.00, -0.44), 0.010, 8)
	b.addCylinder(moptMatMetal, moptV(-0.02, 1.00, -0.44), moptV(0.03, 0.96, -0.42), 0.008, 8)

	// Swinging articulated drill/handpiece instrument tray arm on the right side.
	b.addCylinder(moptMatMetal, moptV(-0.08, 0.84, -0.38), moptV(0.26, 0.92, -0.26), 0.016, 10)
	b.addCylinder(moptMatMetal, moptV(0.26, 0.92, -0.26), moptV(0.32, 0.92, 0.12), 0.014, 10)
	b.addBox(moptMatFrame, moptV(0.32, 0.94, 0.24), 0.18, 0.026, 0.14)
	b.addBox(moptMatMetal, moptV(0.32, 0.97, 0.24), 0.16, 0.006, 0.12)
	// Three handpiece/drill holsters.
	for i := 0; i < 3; i++ {
		hx := 0.22 + float64(i)*0.09
		b.addCylinder(moptMatAccent, moptV(hx, 0.88, 0.37), moptV(hx, 0.97, 0.35), 0.012, 8)
		b.addCylinder(moptMatMetal, moptV(hx, 0.97, 0.35), moptV(hx, 1.03, 0.34), 0.007, 8)
	}

	// Articulated overhead dental exam lamp on pantograph arm.
	if opts.lamp {
		b.addCylinder(moptMatMetal, moptV(-0.08, 0.88, -0.38), moptV(-0.08, 1.72, -0.38), 0.024, 12)
		b.addCylinder(moptMatMetal, moptV(-0.08, 1.72, -0.38), moptV(-0.34, 1.94, -0.18), 0.018, 10)
		b.addCylinder(moptMatMetal, moptV(-0.34, 1.94, -0.18), moptV(-0.46, 1.76, 0.0), 0.016, 10)
		// Rectangular curved dental reflector head with dual side handles.
		b.addRotatedBox(moptMatFrame, moptV(-0.48, 1.70, 0), 0.12, 0.045, 0.17, 0, 0, -0.42)
		b.addRotatedBox(moptMatLens, moptV(-0.46, 1.66, 0), 0.095, 0.012, 0.14, 0, 0, -0.42)
		for _, side := range []float64{-1, 1} {
			b.addCylinder(moptMatAccent, moptV(-0.48, 1.68, side*0.18), moptV(-0.44, 1.62, side*0.21), 0.010, 8)
		}
	}
	if opts.tray {
		b.addMayoTray(0.55, 0.78, -0.45, 0.0, false, false)
	}
}

func (b *moptBuilder) buildCyber(opts moptOptions) {
	// Heavy angular armored hexagonal pedestal base with neon trim strips.
	b.addFrustum(moptMatFrame, moptV(0, 0.0, 0), moptV(0, 0.14, 0), 0.62, 0.50, 6)
	b.addTorus(moptMatLens, moptV(0, 0.07, 0), moptV(0, 1, 0), 0.56, 0.012, 6, 6)
	b.addFrustum(moptMatFrame, moptV(0, 0.14, 0), moptV(0, 0.68, 0), 0.24, 0.18, 6)
	// Twin angled hydraulic strut pistons flanking the central pedestal.
	for _, side := range []float64{-1, 1} {
		b.addCylinder(moptMatMetal, moptV(-0.18, 0.12, side*0.28), moptV(-0.08, 0.72, side*0.22), 0.028, 10)
		b.addCylinder(moptMatAccent, moptV(0.18, 0.12, side*0.28), moptV(0.12, 0.72, side*0.22), 0.024, 10)
	}

	// Armored cyber-surgery cradle + ribbed synth-leather cushions.
	b.addRotatedBox(moptMatFrame, moptV(0.0, 0.74, 0), 0.96, 0.048, 0.32, 0, 0, 0.06)
	for i := 0; i < 6; i++ {
		x := -0.70 + float64(i)*0.28
		y := 0.805 + x*0.06
		b.addCushion(moptMatCushion, moptV(x, y, 0), 0.12, 0.036, 0.26, 0, 0, 0.06)
	}

	// Neural-interface headrest halo ring with occipital data jacks.
	haloCenter := moptV(-0.84, 0.94, 0)
	b.addTorus(moptMatMetal, haloCenter, moptV(1, 0.25, 0), 0.22, 0.018, 20, 8)
	b.addTorus(moptMatLens, haloCenter, moptV(1, 0.25, 0), 0.20, 0.007, 20, 6)
	for _, side := range []float64{-1, 1} {
		b.addCylinder(moptMatAccent, haloCenter.add(moptV(0, 0, side*0.22)), haloCenter.add(moptV(0, 0, side*0.14)), 0.016, 8)
	}

	// Forearm & ankle magnetic restraint cuffs.
	for _, side := range []float64{-1, 1} {
		b.addTorus(moptMatAccent, moptV(-0.22, 0.86, side*0.32), moptV(1, 0, 0), 0.055, 0.012, 12, 6)
		b.addTorus(moptMatAccent, moptV(0.68, 0.90, side*0.16), moptV(1, 0, 0), 0.055, 0.012, 12, 6)
	}

	// Twin articulated multi-jointed robotic laser/scalpel surgical arms mounted to chassis sides.
	for _, side := range []float64{-1, 1} {
		shoulder := moptV(-0.42, 0.78, side*0.36)
		elbow := moptV(-0.34, 1.38, side*0.56)
		wrist := moptV(-0.08, 1.32, side*0.24)
		tip := moptV(-0.02, 1.12, side*0.10)

		b.addSphere(moptMatFrame, shoulder, 0.065, 8, 12)
		b.addCylinder(moptMatMetal, shoulder, elbow, 0.032, 10)
		b.addCylinder(moptMatAccent, shoulder.add(moptV(0.04, 0, 0)), elbow.add(moptV(0.04, 0, 0)), 0.014, 8)
		b.addSphere(moptMatAccent, elbow, 0.052, 8, 12)
		b.addCylinder(moptMatMetal, elbow, wrist, 0.024, 10)
		b.addSphere(moptMatFrame, wrist, 0.036, 8, 10)
		b.addFrustum(moptMatMetal, wrist, tip, 0.022, 0.008, 10)
		// Glowing laser/scalpel emitter tip.
		b.addSphere(moptMatLens, tip, 0.014, 6, 8)
	}

	// Floating cantilevered holographic diagnostics display on right side boom.
	b.addCylinder(moptMatMetal, moptV(0.18, 0.74, -0.32), moptV(0.28, 1.24, -0.54), 0.018, 10)
	b.addRotatedBox(moptMatFrame, moptV(0.28, 1.34, -0.56), 0.24, 0.15, 0.012, 0.22, -0.35, 0)
	b.addRotatedBox(moptMatGlass, moptV(0.27, 1.34, -0.545), 0.22, 0.13, 0.005, 0.22, -0.35, 0)
	b.addRotatedBox(moptMatLens, moptV(0.26, 1.38, -0.538), 0.16, 0.018, 0.004, 0.22, -0.35, 0)
	b.addRotatedBox(moptMatLens, moptV(0.26, 1.31, -0.538), 0.11, 0.012, 0.004, 0.22, -0.35, 0)

	// Dual-ring cybernetic gantry arch overhead lamp.
	if opts.lamp {
		archSegs := 14
		for i := 0; i < archSegs; i++ {
			a0 := float64(i) / float64(archSegs) * math.Pi
			a1 := float64(i+1) / float64(archSegs) * math.Pi
			p0 := moptV(-0.10, 0.10+math.Sin(a0)*2.05, math.Cos(a0)*0.86)
			p1 := moptV(-0.10, 0.10+math.Sin(a1)*2.05, math.Cos(a1)*0.86)
			b.addCylinder(moptMatFrame, p0, p1, 0.042, 10)
		}
		// Base anchors for gantry arch.
		b.addBox(moptMatFrame, moptV(-0.10, 0.06, 0.86), 0.14, 0.06, 0.12)
		b.addBox(moptMatFrame, moptV(-0.10, 0.06, -0.86), 0.14, 0.06, 0.12)
		// Three angled optical scanner/light pods along the top arch.
		for _, offZ := range []float64{-0.32, 0.0, 0.32} {
			podY := 2.02 - math.Abs(offZ)*0.22
			b.addFrustum(moptMatFrame, moptV(-0.10, podY+0.08, offZ), moptV(-0.10, podY-0.04, offZ), 0.08, 0.13, 12)
			b.addCylinder(moptMatLens, moptV(-0.10, podY-0.048, offZ), moptV(-0.10, podY-0.034, offZ), 0.105, 12)
		}
	}
	if opts.tray {
		b.addMayoTray(0.50, 0.82, -0.30, 0.0, false, false)
	}
}

func (b *moptBuilder) buildField(opts moptOptions) {
	// Collapsible X-frame tubular olive-drab steel folding legs with mud-plate feet.
	for _, side := range []float64{-1, 1} {
		z := side * 0.28
		// X-frame pair 1 (head half) & pair 2 (foot half).
		for _, cx := range []float64{-0.46, 0.46} {
			b.addCylinder(moptMatFrame, moptV(cx-0.30, 0.02, z), moptV(cx+0.30, 0.78, z), 0.020, 10)
			b.addCylinder(moptMatFrame, moptV(cx+0.30, 0.02, z), moptV(cx-0.30, 0.78, z), 0.020, 10)
			// Central hinge knuckle bolt.
			b.addCylinder(moptMatMetal, moptV(cx, 0.40, z-0.028), moptV(cx, 0.40, z+0.028), 0.018, 10)
			// Wide mud-plate feet.
			b.addBox(moptMatAccent, moptV(cx-0.30, 0.012, z), 0.055, 0.012, 0.045)
			b.addBox(moptMatAccent, moptV(cx+0.30, 0.012, z), 0.055, 0.012, 0.045)
		}
	}
	// Longitudinal & lateral cross-braces.
	for _, cx := range []float64{-0.76, -0.16, 0.16, 0.76} {
		b.addCylinder(moptMatFrame, moptV(cx, 0.78, -0.28), moptV(cx, 0.78, 0.28), 0.018, 10)
	}
	b.addCylinder(moptMatFrame, moptV(-0.46, 0.40, -0.28), moptV(-0.46, 0.40, 0.28), 0.015, 8)
	b.addCylinder(moptMatFrame, moptV(0.46, 0.40, -0.28), moptV(0.46, 0.40, 0.28), 0.015, 8)

	// Folding litter tabletop rails + carry handles + canvas-wrapped segmented field pads.
	for _, side := range []float64{-1, 1} {
		b.addCylinder(moptMatFrame, moptV(-1.05, 0.80, side*0.28), moptV(1.05, 0.80, side*0.28), 0.022, 10)
		b.addCylinder(moptMatAccent, moptV(-1.06, 0.80, side*0.28), moptV(-0.92, 0.80, side*0.28), 0.026, 10)
		b.addCylinder(moptMatAccent, moptV(0.92, 0.80, side*0.28), moptV(1.06, 0.80, side*0.28), 0.026, 10)
	}
	b.addBox(moptMatFrame, moptV(0, 0.80, 0), 0.88, 0.016, 0.27)
	b.addCushion(moptMatCushion, moptV(-0.58, 0.84, 0), 0.27, 0.030, 0.25, 0, 0, -0.05)
	b.addCushion(moptMatCushion, moptV(0.0, 0.838, 0), 0.28, 0.030, 0.25, 0, 0, 0)
	b.addCushion(moptMatCushion, moptV(0.58, 0.838, 0), 0.27, 0.030, 0.25, 0, 0, 0)
	// Canvas cinch straps.
	for _, sx := range []float64{-0.26, 0.26} {
		b.addBox(moptMatAccent, moptV(sx, 0.87, 0), 0.036, 0.006, 0.26)
	}

	// Corner-clamped portable IV pole with hanging saline pouch.
	b.addCylinder(moptMatMetal, moptV(-0.78, 0.78, 0.30), moptV(-0.78, 1.88, 0.30), 0.011, 10)
	b.addCylinder(moptMatMetal, moptV(-0.88, 1.86, 0.30), moptV(-0.68, 1.86, 0.30), 0.008, 8)
	b.addBox(moptMatGlass, moptV(-0.86, 1.72, 0.30), 0.042, 0.075, 0.022)

	// Portable tripod battery floodlight stand.
	if opts.lamp {
		lx, lz := -0.78, -0.72
		hub := moptV(lx, 0.52, lz)
		for i := 0; i < 3; i++ {
			a := float64(i)*2*math.Pi/3 + 0.3
			b.addCylinder(moptMatFrame, hub, moptV(lx+math.Cos(a)*0.36, 0.015, lz+math.Sin(a)*0.36), 0.016, 8)
		}
		// Portable olive battery pack at tripod base.
		b.addBox(moptMatFrame, moptV(lx, 0.11, lz), 0.14, 0.11, 0.10)
		b.addBox(moptMatAccent, moptV(lx, 0.23, lz), 0.09, 0.015, 0.02)
		// Telescoping mast + twin ruggedized LED floodlight heads.
		b.addCylinder(moptMatMetal, moptV(lx, 0.22, lz), moptV(lx, 1.98, lz), 0.018, 10)
		b.addCylinder(moptMatFrame, moptV(lx-0.22, 1.98, lz), moptV(lx+0.22, 1.98, lz), 0.014, 8)
		for _, offX := range []float64{-0.16, 0.16} {
			hc := moptV(lx+offX, 2.04, lz+0.04)
			b.addRotatedBox(moptMatFrame, hc, 0.11, 0.075, 0.055, 0.42, 0.35, 0)
			b.addRotatedBox(moptMatLens, hc.add(moptV(0.02, -0.02, 0.045)), 0.092, 0.058, 0.010, 0.42, 0.35, 0)
		}
	}
	if opts.tray {
		b.addMayoTray(0.48, 0.72, -0.20, 0.0, false, false)
	}
}

func (b *moptBuilder) buildAbandoned(opts moptOptions) {
	// Subtle deterministic ominous tilt from corroded sunken base foot.
	tiltZ := b.rng.rangeF(-0.045, -0.025)
	tiltX := b.rng.rangeF(-0.025, 0.025)
	rot := func(v moptVec3) moptVec3 {
		v = moptRotX(v, tiltX)
		v = moptRotZ(v, tiltZ)
		return v
	}

	// Corroded heavy pedestal base + pedestal column.
	b.addRotatedBox(moptMatFrame, rot(moptV(-0.05, 0.06, 0)), 0.48, 0.042, 0.28, tiltX, 0, tiltZ)
	b.addRotatedBox(moptMatFrame, rot(moptV(-0.06, 0.42, 0)), 0.15, 0.32, 0.14, tiltX, 0, tiltZ)
	b.addRotatedBox(moptMatMetal, rot(moptV(-0.06, 0.68, 0)), 0.12, 0.09, 0.11, tiltX, 0, tiltZ)

	// Rusted tabletop chassis frame.
	b.addRotatedBox(moptMatFrame, rot(moptV(0, 0.78, 0)), 0.94, 0.032, 0.26, tiltX, 0, tiltZ)

	// One intact rusted side rail, one bent/hanging broken rail on the opposite side.
	b.addRotatedBox(moptMatMetal, rot(moptV(0, 0.79, 0.30)), 0.90, 0.014, 0.008, tiltX, 0, tiltZ)
	b.addRotatedBox(moptMatMetal, moptV(0.08, 0.62, -0.32), 0.86, 0.014, 0.008, 0.18, 0.06, -0.36)

	// Askew, sagged weathered cushions (headrest displaced slightly).
	b.addCushion(moptMatCushion, rot(moptV(-0.80, 0.84, 0.03)), 0.16, 0.038, 0.23, tiltX+0.05, 0.08, tiltZ-0.12)
	b.addCushion(moptMatCushion, rot(moptV(-0.30, 0.84, 0)), 0.30, 0.040, 0.26, tiltX, -0.02, tiltZ)
	b.addCushion(moptMatCushion, rot(moptV(0.26, 0.835, -0.02)), 0.24, 0.038, 0.25, tiltX-0.03, 0.04, tiltZ+0.02)
	b.addCushion(moptMatCushion, rot(moptV(0.72, 0.82, 0.01)), 0.22, 0.036, 0.24, tiltX, -0.06, tiltZ-0.14)

	// Dangling torn restraint straps hanging off the table sides.
	b.addRotatedBox(moptMatAccent, moptV(-0.22, 0.68, 0.29), 0.026, 0.14, 0.006, 0.08, 0, 0.10)
	b.addRotatedBox(moptMatAccent, moptV(0.32, 0.66, -0.29), 0.026, 0.16, 0.006, -0.10, 0, -0.14)

	// Bent, drooping overhead surgical lamp with tilted cracked dome.
	if opts.lamp {
		b.addOverheadSurgicalLamp(-0.88, -0.68, 0.28, true)
	}
	// Knocked-askew Mayo stand + scattered instruments on floor.
	if opts.tray {
		b.addMayoTray(0.48, 0.78, -0.58, 0.08, false, true)
	}
}

func moptBuild(opts moptOptions) (*scenemodel.Built, moptTblResult, error) {
	finish, pal := moptResolvePalette(opts.preset, opts.finish, opts.lit)
	b := moptNewBuilder(opts.seed)

	switch opts.preset {
	case "modern":
		b.buildModern(opts)
	case "vintage":
		b.buildVintage(opts)
	case "dental":
		b.buildDental(opts)
	case "cyber":
		b.buildCyber(opts)
	case "field":
		b.buildField(opts)
	case "abandoned":
		b.buildAbandoned(opts)
	default:
		return nil, moptTblResult{}, fmt.Errorf("gen mesh operatingtable: unsupported style %q", opts.preset)
	}

	// Apply uniform scale and ground strictly on y = 0.
	scale := float32(opts.scale)
	minY := math.Inf(1)
	for _, sub := range b.subs {
		for i := range sub.positions {
			sub.positions[i].X *= scale
			sub.positions[i].Y *= scale
			sub.positions[i].Z *= scale
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sub := range b.subs {
			for i := range sub.positions {
				sub.positions[i].Y -= shift
			}
		}
	}

	mats := [moptMatCount]scenemodel.Material{
		{
			Name:      "operatingtable_frame",
			BaseColor: math3d.Vec4{X: pal.frameColor[0], Y: pal.frameColor[1], Z: pal.frameColor[2], W: 1},
			Roughness: pal.frameRough,
			Metallic:  pal.frameMetal,
		},
		{
			Name:      "operatingtable_cushion",
			BaseColor: math3d.Vec4{X: pal.cushionColor[0], Y: pal.cushionColor[1], Z: pal.cushionColor[2], W: 1},
			Roughness: pal.cushionRough,
			Metallic:  pal.cushionMetal,
		},
		{
			Name:      "operatingtable_metal",
			BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1},
			Roughness: pal.metalRough,
			Metallic:  pal.metalMetal,
		},
		{
			Name:      "operatingtable_accent",
			BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
			Roughness: pal.accentRough,
			Metallic:  pal.accentMetal,
		},
		{
			Name:      "operatingtable_lens",
			BaseColor: math3d.Vec4{X: pal.lensColor[0], Y: pal.lensColor[1], Z: pal.lensColor[2], W: 1},
			Roughness: 0.14,
			Metallic:  0.0,
			Emissive:  math3d.Vec3{X: pal.lensEmissive[0], Y: pal.lensEmissive[1], Z: pal.lensEmissive[2]},
		},
		{
			Name:      "operatingtable_glass",
			BaseColor: math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: 1},
			Roughness: pal.glassRough,
			Metallic:  pal.glassMetal,
		},
	}

	parts := make([]scenemodel.Part, 0, moptMatCount)
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i, sub := range b.subs {
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sub.indices) / 3
		for _, v := range sub.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("operating_table")
	if err := root.AddChild(node); err != nil {
		return nil, moptTblResult{}, fmt.Errorf("gen mesh operatingtable: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"operating_table": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "operating_table",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	doc := moptTblResult{
		Preset:    opts.preset,
		Finish:    finish,
		Scale:     opts.scale,
		Lamp:      opts.lamp,
		Tray:      opts.tray,
		Lit:       opts.lit,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: moptCleanVec3(bMin),
		BoundsMax: moptCleanVec3(bMax),
	}
	return built, doc, nil
}

func moptCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func moptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshoperatingtable-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
