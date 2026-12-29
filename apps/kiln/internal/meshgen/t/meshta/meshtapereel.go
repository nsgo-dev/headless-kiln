package meshta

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
	mtprDefaultPreset = "studio"
	mtprDefaultScale  = 1.0
	mtprDefaultReels  = "silver"
	mtprDefaultSeed   = int64(1)
)

var MeshtapereelCommand = &clikit.Command{
	Name:    "meshtapereel",
	Summary: "Generate procedural vintage reel-to-reel tape recorder, mainframe tape drive, wiretap Nagra, and mastering console GLBs",
	Define:  mtprTapeReelDefine,
}

type mtprOptions struct {
	Preset string
	Scale  float64
	Lit    bool
	Stand  bool
	Reels  string
	Seed   int64
}

type mtprReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Stand     bool       `json:"stand"`
	Reels     string     `json:"reels"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtprTapeReelResult struct {
	clikit.Result
	mtprReport
}

func mtprTapeReelDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		stand   bool
		reels   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtprDefaultPreset, "tape reel `style`: studio, computer, wiretap, mastering, desktop, or scifi; kiln gen mesh mainframe is the full version of computer")
	fs.Float64Var(&scale, "scale", mtprDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.BoolVar(&lit, "lit", true, "include glowing amber VU meters and transport status lamps")
	fs.BoolVar(&stand, "stand", true, "include rolling studio trolley, cabinet pedestal, or field cradle")
	fs.StringVar(&reels, "reels", mtprDefaultReels, "metallic reel `finish`: silver, gold, black, or red")
	fs.Int64Var(&seed, "seed", mtprDefaultSeed, "deterministic PRNG `seed` for reel angles, tape balance, and meter needles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tapereel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tapereel needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "studio", "computer", "wiretap", "mastering", "desktop", "scifi":
		default:
			return clikit.Usagef("-style must be studio, computer, wiretap, mastering, desktop, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		reels = strings.ToLower(strings.TrimSpace(reels))
		switch reels {
		case "silver", "gold", "black", "red":
		default:
			return clikit.Usagef("-reels must be silver, gold, black, or red, got %q", reels)
		}

		opts := mtprOptions{
			Preset: preset,
			Scale:  scale,
			Lit:    lit,
			Stand:  stand,
			Reels:  reels,
			Seed:   seed,
		}

		rep, err := mtprWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtprTapeReelResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtapereel"},
			mtprReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, lit=%t, stand=%t, reels=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Lit, rep.Stand, rep.Reels, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mtprRNG is a deterministic splitmix64 PRNG so CPU output is identical across platforms.
type mtprRNG struct {
	state uint64
}

func mtprNewRNG(seed int64) *mtprRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtprRNG{state: s}
}

func (r *mtprRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtprRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mtprRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// mtprVec3 is a float64 3D vector used for geometry construction before float32 packing.
type mtprVec3 struct {
	x, y, z float64
}

func mtprV(x, y, z float64) mtprVec3 { return mtprVec3{x, y, z} }

func (a mtprVec3) add(b mtprVec3) mtprVec3 { return mtprVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a mtprVec3) sub(b mtprVec3) mtprVec3 { return mtprVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a mtprVec3) mul(s float64) mtprVec3  { return mtprVec3{a.x * s, a.y * s, a.z * s} }
func (a mtprVec3) dot(b mtprVec3) float64  { return a.x*b.x + a.y*b.y + a.z*b.z }

func (a mtprVec3) cross(b mtprVec3) mtprVec3 {
	return mtprVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mtprVec3) length() float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func (a mtprVec3) norm() mtprVec3 {
	l := a.length()
	if l < 1e-12 {
		return mtprVec3{0, 1, 0}
	}
	return a.mul(1.0 / l)
}

// mtprBasis returns two orthonormal vectors perpendicular to axis.
func mtprBasis(axis mtprVec3) (mtprVec3, mtprVec3) {
	n := axis.norm()
	up := mtprV(0, 1, 0)
	if math.Abs(n.dot(up)) > 0.92 {
		up = mtprV(1, 0, 0)
	}
	u := up.cross(n).norm()
	v := n.cross(u).norm()
	return u, v
}

// mtprFrame represents a local orthonormal coordinate frame for placing tilted decks and bridges.
type mtprFrame struct {
	origin mtprVec3
	right  mtprVec3
	up     mtprVec3
	fwd    mtprVec3
}

func mtprIdentityFrame() mtprFrame {
	return mtprFrame{
		origin: mtprV(0, 0, 0),
		right:  mtprV(1, 0, 0),
		up:     mtprV(0, 1, 0),
		fwd:    mtprV(0, 0, 1),
	}
}

// mtprTiltedXFrame creates a frame pitched backward around X by angleRad (positive pitches top back toward -Z).
func mtprTiltedXFrame(origin mtprVec3, angleRad float64) mtprFrame {
	c := math.Cos(angleRad)
	s := math.Sin(angleRad)
	return mtprFrame{
		origin: origin,
		right:  mtprV(1, 0, 0),
		up:     mtprV(0, c, -s),
		fwd:    mtprV(0, s, c),
	}
}

func (f mtprFrame) point(x, y, z float64) mtprVec3 {
	return f.origin.add(f.right.mul(x)).add(f.up.mul(y)).add(f.fwd.mul(z))
}

func (f mtprFrame) dir(x, y, z float64) mtprVec3 {
	return f.right.mul(x).add(f.up.mul(y)).add(f.fwd.mul(z))
}

// mtprMesh accumulates geometry for a single material bucket.
type mtprMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtprMesh) addVertex(p, n mtprVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := n.norm()
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtprMesh) addQuad(p0, p1, p2, p3, n mtprVec3, uScale, vScale float64) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uScale, 0)
	i2 := m.addVertex(p2, n, uScale, vScale)
	i3 := m.addVertex(p3, n, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mtprMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(mtprV(cx, cy, cz), mtprV(1, 0, 0), mtprV(0, 1, 0), mtprV(0, 0, 1), sx, sy, sz)
}

func (m *mtprMesh) addFrameBox(f mtprFrame, lx, ly, lz, sx, sy, sz float64) {
	m.addOrientedBox(f.point(lx, ly, lz), f.right, f.up, f.fwd, sx, sy, sz)
}

func (m *mtprMesh) addOrientedBox(center, ux, uy, uz mtprVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	dx := ux.mul(hx)
	dy := uy.mul(hy)
	dz := uz.mul(hz)

	c := func(ix, iy, iz float64) mtprVec3 {
		return center.add(dx.mul(ix)).add(dy.mul(iy)).add(dz.mul(iz))
	}

	// +Z front
	m.addQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), uz, sx, sy)
	// -Z back
	m.addQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), uz.mul(-1), sx, sy)
	// +X right
	m.addQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), ux, sz, sy)
	// -X left
	m.addQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), ux.mul(-1), sz, sy)
	// +Y top
	m.addQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), uy, sx, sz)
	// -Y bottom
	m.addQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), uy.mul(-1), sx, sz)
}

// addCylinder builds a capped cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func (m *mtprMesh) addCylinder(p0, p1 mtprVec3, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	axis := p1.sub(p0)
	h := axis.length()
	if h < 1e-7 {
		return
	}
	dir := axis.mul(1.0 / h)
	u, v := mtprBasis(dir)

	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := u.mul(c0).add(v.mul(s0))
		rad1 := u.mul(c1).add(v.mul(s1))

		q0 := p0.add(rad0.mul(r0))
		q1 := p0.add(rad1.mul(r0))
		q2 := p1.add(rad1.mul(r1))
		q3 := p1.add(rad0.mul(r1))

		n0 := rad0.add(dir.mul(slope)).norm()
		n1 := rad1.add(dir.mul(slope)).norm()

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(q0, n0, u0, 0)
		i1 := m.addVertex(q1, n1, u1, 0)
		i2 := m.addVertex(q2, n1, u1, h)
		i3 := m.addVertex(q3, n0, u0, h)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}

	// Bottom cap (-dir).
	if r0 > 1e-7 {
		nBot := dir.mul(-1)
		cIdx := m.addVertex(p0, nBot, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			pt := p0.add(u.mul(c * r0)).add(v.mul(s * r0))
			ring[i] = m.addVertex(pt, nBot, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ring[next], ring[i])
		}
	}

	// Top cap (+dir).
	if r1 > 1e-7 {
		nTop := dir
		cIdx := m.addVertex(p1, nTop, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			pt := p1.add(u.mul(c * r1)).add(v.mul(s * r1))
			ring[i] = m.addVertex(pt, nTop, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, ring[i], ring[next])
		}
	}
}

// addRing builds a hollow cylindrical washer/ring centered at center along axis with thickness depth.
func (m *mtprMesh) addRing(center, axis mtprVec3, rInner, rOuter, depth float64, segs int) {
	if segs < 8 || rOuter <= rInner || depth <= 1e-7 {
		return
	}
	dir := axis.norm()
	u, v := mtprBasis(dir)
	p0 := center.sub(dir.mul(depth * 0.5))
	p1 := center.add(dir.mul(depth * 0.5))

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := u.mul(c0).add(v.mul(s0))
		rad1 := u.mul(c1).add(v.mul(s1))

		o00 := p0.add(rad0.mul(rOuter))
		o01 := p0.add(rad1.mul(rOuter))
		o11 := p1.add(rad1.mul(rOuter))
		o10 := p1.add(rad0.mul(rOuter))

		i00 := p0.add(rad0.mul(rInner))
		i01 := p0.add(rad1.mul(rInner))
		i11 := p1.add(rad1.mul(rInner))
		i10 := p1.add(rad0.mul(rInner))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer rim.
		vo0 := m.addVertex(o00, rad0, u0, 0)
		vo1 := m.addVertex(o01, rad1, u1, 0)
		vo2 := m.addVertex(o11, rad1, u1, depth)
		vo3 := m.addVertex(o10, rad0, u0, depth)
		m.indices = append(m.indices, vo0, vo1, vo2, vo0, vo2, vo3)

		// Inner rim (inward normals).
		vi0 := m.addVertex(i01, rad1.mul(-1), u1, 0)
		vi1 := m.addVertex(i00, rad0.mul(-1), u0, 0)
		vi2 := m.addVertex(i10, rad0.mul(-1), u0, depth)
		vi3 := m.addVertex(i11, rad1.mul(-1), u1, depth)
		m.indices = append(m.indices, vi0, vi1, vi2, vi0, vi2, vi3)

		// Front face (+dir).
		m.addQuad(i10, o10, o11, i11, dir, rOuter-rInner, (u1-u0)*rOuter)
		// Back face (-dir).
		m.addQuad(o00, i00, i01, o01, dir.mul(-1), rOuter-rInner, (u1-u0)*rOuter)
	}
}

// addRibbon builds a thin magnetic tape ribbon strip connecting p0 to p1 with width along widthDir.
func (m *mtprMesh) addRibbon(p0, p1, widthDir mtprVec3, tapeWidth, thickness float64) {
	span := p1.sub(p0)
	length := span.length()
	if length < 1e-6 {
		return
	}
	ux := span.mul(1.0 / length)
	uz := widthDir.norm()
	uy := uz.cross(ux).norm()
	uz = ux.cross(uy).norm()
	center := p0.add(p1).mul(0.5)
	m.addOrientedBox(center, ux, uy, uz, length, thickness, tapeWidth)
}

// mtprBuckets holds the distinct PBR material geometry buckets for the tape reel prop.
type mtprBuckets struct {
	aluminum *mtprMesh // Brushed aluminum faceplate, bezels, trim rails
	reel     *mtprMesh // 3-spoke metallic reels (silver/gold/black/red finish)
	tape     *mtprMesh // Dark brown/black wound magnetic tape & stretched tape ribbon
	cabinet  *mtprMesh // Oiled walnut cheeks/credenza or painted steel mainframe/bunker chassis
	chrome   *mtprMesh // Stainless steel capstan, tape heads, guide rollers, tubular frame
	dark     *mtprMesh // Rubber pinch rollers, caster wheels, switches, leather strap, headphones
	amber    *mtprMesh // Backlit warm amber VU meters & telemetry CRT bar
	lamp     *mtprMesh // Glowing red/green transport status lamps & mainframe blinkenlights
	glass    *mtprMesh // Smoked glass cabinet door, clear dust cover, VU glass lenses
}

func mtprNewBuckets() *mtprBuckets {
	return &mtprBuckets{
		aluminum: &mtprMesh{},
		reel:     &mtprMesh{},
		tape:     &mtprMesh{},
		cabinet:  &mtprMesh{},
		chrome:   &mtprMesh{},
		dark:     &mtprMesh{},
		amber:    &mtprMesh{},
		lamp:     &mtprMesh{},
		glass:    &mtprMesh{},
	}
}

func (b *mtprBuckets) all() []*mtprMesh {
	return []*mtprMesh{b.aluminum, b.reel, b.tape, b.cabinet, b.chrome, b.dark, b.amber, b.lamp, b.glass}
}

// mtprAddReelAssembly builds a classic 3-spoke metallic magnetic tape reel with NAB hub and wound tape pack.
func mtprAddReelAssembly(b *mtprBuckets, center, axis mtprVec3, outerR, tapeWidth, fillRatio, angleRad float64) {
	dir := axis.norm()
	u, v := mtprBasis(dir)

	flangeThick := math.Max(0.0018, outerR*0.015)
	hubR := outerR * 0.34
	rimInnerR := outerR * 0.87
	halfGap := tapeWidth * 0.52

	// Rear and front outer rings + inner hub collars.
	for _, side := range []float64{-1, 1} {
		fc := center.add(dir.mul(side * (halfGap + flangeThick*0.5)))
		b.reel.addRing(fc, dir, rimInnerR, outerR, flangeThick, 32)
		b.reel.addRing(fc, dir, hubR*0.42, hubR, flangeThick, 24)

		// 3 radial spokes connecting hub to outer rim (120 degrees apart).
		spokeLen := rimInnerR - hubR + outerR*0.04
		spokeW := outerR * 0.16
		spokeMidR := (hubR + rimInnerR) * 0.5
		for k := 0; k < 3; k++ {
			ang := angleRad + float64(k)*(2*math.Pi/3.0)
			cs, sn := math.Cos(ang), math.Sin(ang)
			radDir := u.mul(cs).add(v.mul(sn))
			tanDir := u.mul(-sn).add(v.mul(cs))
			sc := fc.add(radDir.mul(spokeMidR))
			b.reel.addOrientedBox(sc, radDir, tanDir, dir, spokeLen, spokeW, flangeThick)
		}
	}

	// Central NAB hub drum and stainless spindle lock cap.
	pBack := center.sub(dir.mul(halfGap + flangeThick))
	pFront := center.add(dir.mul(halfGap + flangeThick + outerR*0.09))
	b.dark.addCylinder(pBack, center.add(dir.mul(halfGap+flangeThick*0.8)), hubR*0.92, hubR*0.92, 24)
	b.chrome.addCylinder(center.add(dir.mul(halfGap+flangeThick*0.5)), pFront, hubR*0.40, hubR*0.30, 18)
	b.chrome.addCylinder(pFront, pFront.add(dir.mul(outerR*0.06)), hubR*0.14, hubR*0.12, 12)

	// Dark wound magnetic tape pack sandwiched between the flanges.
	clampedFill := math.Max(0.18, math.Min(0.92, fillRatio))
	tapeOuterR := hubR + (outerR*0.88-hubR)*clampedFill
	b.tape.addRing(center, dir, hubR*0.95, tapeOuterR, tapeWidth, 32)
}

// mtprAddVUMeter builds a recessed analog VU meter with backlit amber face, pivoted needle, and glass lens.
func mtprAddVUMeter(b *mtprBuckets, f mtprFrame, lx, ly, lz, w, h, d, needleAngle float64) {
	// Outer dark/aluminum bezel frame.
	b.dark.addFrameBox(f, lx, ly, lz+d*0.2, w+0.008, h+0.008, d)
	// Backlit warm amber meter face.
	b.amber.addFrameBox(f, lx, ly, lz+d*0.55, w*0.90, h*0.84, d*0.25)

	// Pivoted dark needle bar angled across the meter scale.
	pivot := f.point(lx, ly-h*0.32, lz+d*0.72)
	cs, sn := math.Cos(needleAngle), math.Sin(needleAngle)
	needleDir := f.up.mul(cs).add(f.right.mul(sn)).norm()
	needlePerp := f.fwd.cross(needleDir).norm()
	needleLen := h * 0.64
	b.dark.addOrientedBox(pivot.add(needleDir.mul(needleLen*0.5)), needlePerp, needleDir, f.fwd, 0.0022, needleLen, 0.0018)

	// Clear glass cover lens.
	b.glass.addFrameBox(f, lx, ly, lz+d*0.84, w*0.94, h*0.88, 0.0025)
}

// mtprAddKnob builds a knurled rotary control knob with aluminum cap and dark skirt.
func mtprAddKnob(b *mtprBuckets, f mtprFrame, lx, ly, lz, radius, depth float64) {
	p0 := f.point(lx, ly, lz)
	pMid := f.point(lx, ly, lz+depth*0.45)
	p1 := f.point(lx, ly, lz+depth)
	b.dark.addCylinder(p0, pMid, radius, radius*0.92, 16)
	b.aluminum.addCylinder(pMid, p1, radius*0.86, radius*0.78, 16)
}

// mtprAddCaster builds a rolling studio caster wheel grounded at y=0.
func mtprAddCaster(b *mtprBuckets, x, z, wheelR float64) {
	// Rubber wheel centered at y = wheelR.
	wThick := wheelR * 0.55
	p0 := mtprV(x-wThick*0.5, wheelR, z)
	p1 := mtprV(x+wThick*0.5, wheelR, z)
	b.dark.addCylinder(p0, p1, wheelR, wheelR, 14)
	// Steel axle & fork rising to y = wheelR*2.25.
	b.chrome.addCylinder(mtprV(x-wThick*0.75, wheelR, z), mtprV(x+wThick*0.75, wheelR, z), wheelR*0.24, wheelR*0.24, 10)
	b.chrome.addBox(x, wheelR*1.65, z, wThick*1.35, wheelR*1.1, wheelR*0.65)
	b.chrome.addCylinder(mtprV(x, wheelR*2.15, z), mtprV(x, wheelR*2.45, z), wheelR*0.45, wheelR*0.45, 12)
}

// mtprAddHeadAndTransport builds the stainless tape head bridge, capstan, pinch roller, guide rollers, and tape ribbon.
func mtprAddHeadAndTransport(b *mtprBuckets, f mtprFrame, reelX, reelY, deckZ, reelR, tapeW, fillL, fillR float64) {
	tapeZ := deckZ + 0.018
	// Tension guide rollers flanking the head bridge.
	guideY := reelY - reelR*1.12
	guideX := reelX * 0.88
	for _, sx := range []float64{-1, 1} {
		g0 := f.point(sx*guideX, guideY, deckZ)
		g1 := f.point(sx*guideX, guideY, tapeZ+tapeW*0.75)
		b.chrome.addCylinder(g0, g1, 0.012, 0.012, 14)
		b.chrome.addCylinder(f.point(sx*guideX, guideY, tapeZ+tapeW*0.65), f.point(sx*guideX, guideY, tapeZ+tapeW*0.92), 0.016, 0.016, 14)
	}

	// Stainless tape head bridge housing 3 precision heads (erase, record, playback).
	bridgeY := guideY - 0.012
	b.chrome.addFrameBox(f, 0, bridgeY+0.022, deckZ+0.020, reelX*0.96, 0.048, 0.036)
	b.aluminum.addFrameBox(f, 0, bridgeY+0.044, deckZ+0.024, reelX*0.98, 0.008, 0.040)
	for _, hx := range []float64{-reelX * 0.28, 0, reelX * 0.28} {
		b.chrome.addFrameBox(f, hx, bridgeY+0.005, tapeZ-0.004, 0.018, 0.022, 0.018)
	}

	// Capstan spindle + dark rubber pinch roller on the right side of the head block.
	capX := reelX * 0.56
	capY := bridgeY - 0.006
	b.chrome.addCylinder(f.point(capX, capY, deckZ), f.point(capX, capY, tapeZ+tapeW*0.85), 0.0055, 0.0055, 12)

	pinchX := capX + 0.002
	pinchY := capY - 0.024
	b.dark.addCylinder(f.point(pinchX, pinchY, deckZ+0.004), f.point(pinchX, pinchY, tapeZ+tapeW*0.65), 0.018, 0.018, 18)
	b.chrome.addCylinder(f.point(pinchX, pinchY, deckZ), f.point(pinchX, pinchY, tapeZ+tapeW*0.85), 0.007, 0.007, 12)

	// Continuous magnetic tape ribbon from left supply reel through guides, heads, capstan to right take-up reel.
	rL := reelR * (0.34 + 0.54*fillL)
	rR := reelR * (0.34 + 0.54*fillR)
	pts := []mtprVec3{
		f.point(-reelX-rL*0.85, reelY-rL*0.35, tapeZ),
		f.point(-guideX-0.011, guideY-0.005, tapeZ),
		f.point(-reelX*0.34, bridgeY-0.006, tapeZ),
		f.point(reelX*0.34, bridgeY-0.006, tapeZ),
		f.point(capX, capY-0.006, tapeZ),
		f.point(guideX+0.011, guideY-0.005, tapeZ),
		f.point(reelX+rR*0.85, reelY-rR*0.35, tapeZ),
	}
	for i := 0; i < len(pts)-1; i++ {
		b.tape.addRibbon(pts[i], pts[i+1], f.fwd, tapeW, 0.0014)
	}
}

// ============================================================================
// Preset Builders
// ============================================================================

// mtprBuildStudio builds a classic walnut-trimmed brushed-aluminum Revox/Ampex studio tape deck on a rolling trolley.
func mtprBuildStudio(b *mtprBuckets, rng *mtprRNG, stand bool) {
	deckW := 0.52
	deckH := 0.58
	deckD := 0.24

	tilt := 0.28 // ~16 degrees ergonomic studio angle
	deckBaseY := 0.02
	if stand {
		// Rolling tubular steel studio trolley with 4 casters and lower tape shelf.
		wheelR := 0.032
		trolleyW := deckW + 0.06
		trolleyD := 0.48
		legH := 0.62
		legTopY := wheelR*2.4 + legH

		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx := sx * (trolleyW * 0.45)
				cz := sz * (trolleyD * 0.42)
				mtprAddCaster(b, cx, cz, wheelR)
				b.chrome.addCylinder(mtprV(cx, wheelR*2.35, cz), mtprV(cx, legTopY, cz), 0.014, 0.014, 12)
			}
			// Side horizontal rails (lower + upper).
			rx := sx * (trolleyW * 0.45)
			b.chrome.addCylinder(mtprV(rx, wheelR*2.4+0.12, -trolleyD*0.42), mtprV(rx, wheelR*2.4+0.12, trolleyD*0.42), 0.011, 0.011, 10)
			b.chrome.addCylinder(mtprV(rx, legTopY-0.02, -trolleyD*0.42), mtprV(rx, legTopY-0.02, trolleyD*0.42), 0.012, 0.012, 10)
		}
		// Front/back crossbars.
		for _, sz := range []float64{-1, 1} {
			cz := sz * (trolleyD * 0.42)
			b.chrome.addCylinder(mtprV(-trolleyW*0.45, wheelR*2.4+0.12, cz), mtprV(trolleyW*0.45, wheelR*2.4+0.12, cz), 0.011, 0.011, 10)
			b.chrome.addCylinder(mtprV(-trolleyW*0.45, legTopY-0.02, cz), mtprV(trolleyW*0.45, legTopY-0.02, cz), 0.012, 0.012, 10)
		}
		// Lower walnut tape-box storage shelf with stacked archival reel boxes.
		shelfY := wheelR*2.4 + 0.135
		b.cabinet.addBox(0, shelfY, 0, trolleyW*0.86, 0.022, trolleyD*0.78)
		for i := 0; i < 4; i++ {
			bx := -0.14 + float64(i)*0.055
			b.dark.addBox(bx, shelfY+0.145, -0.02, 0.024, 0.265, 0.265)
		}
		// Cradle pivot brackets holding the angled deck.
		for _, sx := range []float64{-1, 1} {
			b.chrome.addBox(sx*(deckW*0.5+0.015), legTopY+0.14, -0.03, 0.018, 0.28, 0.055)
			b.chrome.addCylinder(mtprV(sx*(deckW*0.5-0.01), legTopY+0.25, -0.03), mtprV(sx*(deckW*0.5+0.032), legTopY+0.25, -0.03), 0.018, 0.018, 12)
		}
		deckBaseY = legTopY + 0.03
	} else {
		// Rubber feet directly under the deck when stand is omitted.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addCylinder(mtprV(sx*deckW*0.42, 0, sz*deckD*0.36), mtprV(sx*deckW*0.42, 0.02, sz*deckD*0.36), 0.018, 0.016, 12)
			}
		}
		tilt = 0.10
	}

	f := mtprTiltedXFrame(mtprV(0, deckBaseY+deckH*0.5, 0), tilt)
	frontZ := deckD * 0.5

	// Main brushed aluminum chassis + oiled walnut side cheeks and top trim.
	b.aluminum.addFrameBox(f, 0, 0, -0.006, deckW-0.044, deckH-0.024, deckD-0.012)
	for _, sx := range []float64{-1, 1} {
		b.cabinet.addFrameBox(f, sx*(deckW*0.5-0.014), 0, 0, 0.028, deckH, deckD+0.012)
	}
	b.cabinet.addFrameBox(f, 0, deckH*0.5-0.011, 0, deckW, 0.022, deckD+0.012)
	b.cabinet.addFrameBox(f, 0, -deckH*0.5+0.011, 0, deckW, 0.022, deckD+0.012)

	// Upper transport faceplate and lower preamp control strip.
	b.aluminum.addFrameBox(f, 0, 0.085, frontZ, deckW-0.056, deckH*0.64, 0.010)
	b.dark.addFrameBox(f, 0, -deckH*0.31, frontZ+0.002, deckW-0.056, deckH*0.31, 0.012)

	// Twin 10.5-inch (0.133m radius) 3-spoke metallic reels.
	reelR := 0.133
	reelX := 0.145
	reelY := 0.145
	tapeW := 0.0065
	fillL := rng.rangeF(0.62, 0.84)
	fillR := 1.0 - fillL + 0.18
	mtprAddReelAssembly(b, f.point(-reelX, reelY, frontZ+0.022), f.fwd, reelR, tapeW, fillL, rng.rangeF(0, 2*math.Pi))
	mtprAddReelAssembly(b, f.point(reelX, reelY, frontZ+0.022), f.fwd, reelR, tapeW, fillR, rng.rangeF(0, 2*math.Pi))

	// Tape head bridge, capstan, pinch roller, and continuous magnetic tape ribbon.
	mtprAddHeadAndTransport(b, f, reelX, reelY, frontZ+0.005, reelR, tapeW, fillL, fillR)

	// Twin backlit warm amber VU meters on lower control fascia.
	mtprAddVUMeter(b, f, -0.105, -0.155, frontZ+0.008, 0.095, 0.062, 0.016, rng.rangeF(-0.45, 0.35))
	mtprAddVUMeter(b, f, 0.015, -0.155, frontZ+0.008, 0.095, 0.062, 0.016, rng.rangeF(-0.40, 0.42))

	// 5 transport push-buttons (REW, FF, PLAY, STOP, REC) + glowing status lamps.
	for i := 0; i < 5; i++ {
		bx := -0.16 + float64(i)*0.044
		b.aluminum.addFrameBox(f, bx, -0.235, frontZ+0.016, 0.032, 0.022, 0.016)
		if i == 2 || i == 4 {
			b.lamp.addFrameBox(f, bx, -0.214, frontZ+0.014, 0.016, 0.009, 0.008)
		}
	}

	// Rotary record/playback level knobs on the right of the lower fascia.
	for row := 0; row < 2; row++ {
		for col := 0; col < 2; col++ {
			kx := 0.115 + float64(col)*0.065
			ky := -0.155 - float64(row)*0.072
			mtprAddKnob(b, f, kx, ky, frontZ+0.008, 0.018, 0.024)
		}
	}
	// Power & speed toggle switches + glowing power lamp.
	b.lamp.addFrameBox(f, -0.185, -0.150, frontZ+0.012, 0.014, 0.014, 0.010)
	b.chrome.addCylinder(f.point(-0.185, -0.185, frontZ+0.008), f.point(-0.185, -0.180, frontZ+0.028), 0.0035, 0.0028, 8)
}

// mtprBuildComputer builds a tall 1960s Cold-War IBM-style standing mainframe magnetic tape drive cabinet.
func mtprBuildComputer(b *mtprBuckets, rng *mtprRNG, stand bool) {
	cabW := 0.78
	cabD := 0.72
	lowerH := 0.0
	if stand {
		lowerH = 0.86
		// Recessed plinth + 4 heavy leveling feet.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addCylinder(mtprV(sx*(cabW*0.42), 0, sz*(cabD*0.40)), mtprV(sx*(cabW*0.42), 0.03, sz*(cabD*0.40)), 0.026, 0.026, 12)
			}
		}
		b.dark.addBox(0, 0.065, 0, cabW*0.92, 0.07, cabD*0.88)
		// Lower painted steel electronics cabinet bay.
		b.cabinet.addBox(0, 0.10+lowerH*0.5, 0, cabW, lowerH, cabD)
		// Front ventilation louvers.
		for i := 0; i < 6; i++ {
			ly := 0.22 + float64(i)*0.055
			b.dark.addBox(0, ly, cabD*0.5+0.004, cabW*0.76, 0.016, 0.010)
		}
	} else {
		// Low rubber feet for standalone upper transport unit.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addCylinder(mtprV(sx*(cabW*0.42), 0, sz*(cabD*0.40)), mtprV(sx*(cabW*0.42), 0.02, sz*(cabD*0.40)), 0.022, 0.022, 12)
			}
		}
		lowerH = 0.02
	}

	upperBaseY := 0.10 + lowerH
	if !stand {
		upperBaseY = 0.02
	}
	upperH := 0.96
	frontZ := cabD * 0.5

	// Upper cabinet shell surrounding the recessed tape & vacuum column bay.
	b.cabinet.addBox(0, upperBaseY+upperH*0.5, -0.05, cabW, upperH, cabD-0.10)
	// Side frames & top/bottom headers of the front recess.
	b.cabinet.addBox(-cabW*0.46, upperBaseY+upperH*0.5, frontZ-0.045, cabW*0.08, upperH, 0.09)
	b.cabinet.addBox(cabW*0.46, upperBaseY+upperH*0.5, frontZ-0.045, cabW*0.08, upperH, 0.09)
	b.cabinet.addBox(0, upperBaseY+upperH-0.08, frontZ-0.045, cabW, 0.16, 0.09)
	b.cabinet.addBox(0, upperBaseY+0.03, frontZ-0.045, cabW, 0.06, 0.09)

	// Brushed aluminum backplate inside the tape drive bay.
	bayBackZ := frontZ - 0.095
	b.aluminum.addBox(0, upperBaseY+upperH*0.46, bayBackZ, cabW*0.84, upperH*0.80, 0.012)

	// Dual vertical vacuum columns in the lower half of the drive bay with looped dark magnetic tape inside.
	colH := upperH * 0.42
	colY := upperBaseY + 0.08 + colH*0.5
	for _, sx := range []float64{-1, 1} {
		cx := sx * 0.165
		// Dark recessed vacuum channel + chrome side rails.
		b.dark.addBox(cx, colY, bayBackZ+0.016, 0.135, colH, 0.026)
		b.chrome.addBox(cx-0.072, colY, bayBackZ+0.020, 0.010, colH+0.01, 0.032)
		b.chrome.addBox(cx+0.072, colY, bayBackZ+0.020, 0.010, colH+0.01, 0.032)
		// Looped magnetic tape strip suspended inside the vacuum column.
		loopDepth := colH * rng.rangeF(0.55, 0.82)
		loopBotY := colY + colH*0.46 - loopDepth
		b.tape.addBox(cx-0.045, colY+colH*0.46-loopDepth*0.5, bayBackZ+0.028, 0.002, loopDepth, 0.013)
		b.tape.addBox(cx+0.045, colY+colH*0.46-loopDepth*0.5, bayBackZ+0.028, 0.002, loopDepth, 0.013)
		b.tape.addBox(cx, loopBotY, bayBackZ+0.028, 0.092, 0.003, 0.013)
	}

	// Twin large 10.5-inch 3-spoke reels mounted side-by-side above the vacuum columns.
	f := mtprIdentityFrame()
	reelR := 0.135
	reelX := 0.175
	reelY := upperBaseY + upperH*0.68
	fillL := rng.rangeF(0.55, 0.85)
	fillR := 1.0 - fillL + 0.15
	mtprAddReelAssembly(b, mtprV(-reelX, reelY, bayBackZ+0.032), mtprV(0, 0, 1), reelR, 0.0127, fillL, rng.rangeF(0, 2*math.Pi))
	mtprAddReelAssembly(b, mtprV(reelX, reelY, bayBackZ+0.032), mtprV(0, 0, 1), reelR, 0.0127, fillR, rng.rangeF(0, 2*math.Pi))

	// Central stainless read/write head assembly and capstans between reels and vacuum columns.
	headY := upperBaseY + upperH*0.50
	b.chrome.addBox(0, headY, bayBackZ+0.028, 0.14, 0.065, 0.042)
	for _, sx := range []float64{-1, 1} {
		b.chrome.addCylinder(mtprV(sx*0.095, headY+0.015, bayBackZ), mtprV(sx*0.095, headY+0.015, bayBackZ+0.048), 0.014, 0.014, 14)
		b.dark.addCylinder(mtprV(sx*0.095, headY-0.022, bayBackZ+0.008), mtprV(sx*0.095, headY-0.022, bayBackZ+0.042), 0.018, 0.018, 16)
	}
	// Tape ribbons linking reels to head block and vacuum columns.
	b.tape.addRibbon(mtprV(-reelX, reelY-reelR*0.65, bayBackZ+0.032), mtprV(-0.095, headY+0.015, bayBackZ+0.032), mtprV(0, 0, 1), 0.0127, 0.0016)
	b.tape.addRibbon(mtprV(-0.095, headY+0.015, bayBackZ+0.032), mtprV(0.095, headY+0.015, bayBackZ+0.032), mtprV(0, 0, 1), 0.0127, 0.0016)
	b.tape.addRibbon(mtprV(0.095, headY+0.015, bayBackZ+0.032), mtprV(reelX, reelY-reelR*0.65, bayBackZ+0.032), mtprV(0, 0, 1), 0.0127, 0.0016)

	// Upper Cold-War control header strip with status indicator blocks and blinking lamps.
	headerY := upperBaseY + upperH - 0.08
	b.dark.addBox(0, headerY, frontZ+0.002, cabW*0.86, 0.095, 0.014)
	for i := 0; i < 8; i++ {
		lx := -0.26 + float64(i)*0.074
		if i%3 == 0 {
			b.lamp.addFrameBox(f, lx, headerY+0.012, frontZ+0.012, 0.038, 0.022, 0.010)
		} else {
			b.amber.addFrameBox(f, lx, headerY+0.012, frontZ+0.012, 0.038, 0.022, 0.010)
		}
		b.aluminum.addFrameBox(f, lx, headerY-0.022, frontZ+0.014, 0.026, 0.016, 0.012)
	}

	// Hinged smoked glass cabinet door + brushed aluminum frame & vertical pull handle.
	doorY := upperBaseY + upperH*0.44
	doorH := upperH * 0.78
	doorW := cabW * 0.86
	doorZ := frontZ + 0.004
	b.glass.addBox(0, doorY, doorZ, doorW-0.028, doorH-0.028, 0.007)
	// Door perimeter trim.
	b.aluminum.addBox(0, doorY+doorH*0.5-0.008, doorZ, doorW, 0.016, 0.014)
	b.aluminum.addBox(0, doorY-doorH*0.5+0.008, doorZ, doorW, 0.016, 0.014)
	b.aluminum.addBox(-doorW*0.5+0.008, doorY, doorZ, 0.016, doorH, 0.014)
	b.aluminum.addBox(doorW*0.5-0.008, doorY, doorZ, 0.016, doorH, 0.014)
	// Chrome vertical door handle on right edge.
	b.chrome.addCylinder(mtprV(doorW*0.45, doorY-0.09, doorZ+0.028), mtprV(doorW*0.45, doorY+0.09, doorZ+0.028), 0.008, 0.008, 12)
	b.chrome.addBox(doorW*0.45, doorY-0.08, doorZ+0.014, 0.012, 0.012, 0.026)
	b.chrome.addBox(doorW*0.45, doorY+0.08, doorZ+0.014, 0.012, 0.012, 0.026)
}

// mtprBuildWiretap builds a compact spy-thriller portable silver Nagra field tape recorder with strap, headphones, and mic.
func mtprBuildWiretap(b *mtprBuckets, rng *mtprRNG, stand bool) {
	bodyW := 0.33
	bodyH := 0.105
	bodyD := 0.24

	baseY := 0.012
	if stand {
		// Fitted field leather/metal carrying cradle base.
		b.dark.addBox(0, 0.018, 0, bodyW+0.024, 0.036, bodyD+0.022)
		b.chrome.addBox(0, 0.034, bodyD*0.5+0.012, 0.06, 0.018, 0.010)
		baseY = 0.036
	} else {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addCylinder(mtprV(sx*(bodyW*0.42), 0, sz*(bodyD*0.40)), mtprV(sx*(bodyW*0.42), baseY, sz*(bodyD*0.40)), 0.012, 0.012, 10)
			}
		}
	}

	// Compact brushed silver Nagra aluminum body & dark bottom/side trim.
	b.cabinet.addBox(0, baseY+bodyH*0.5-0.001, 0, bodyW, bodyH-0.002, bodyD)
	b.aluminum.addBox(0, baseY+bodyH-0.006, 0, bodyW-0.010, 0.012, bodyD-0.010)
	b.aluminum.addBox(0, baseY+bodyH*0.45, bodyD*0.5+0.002, bodyW-0.012, bodyH*0.82, 0.008)

	// Twin 5-inch (0.066m radius) 3-spoke reels mounted flat on the top deck (axis = +Y).
	topY := baseY + bodyH
	reelR := 0.066
	reelX := 0.078
	reelZ := -0.022
	fillL := rng.rangeF(0.58, 0.82)
	fillR := 1.0 - fillL + 0.16
	mtprAddReelAssembly(b, mtprV(-reelX, topY+0.014, reelZ), mtprV(0, 1, 0), reelR, 0.0065, fillL, rng.rangeF(0, 2*math.Pi))
	mtprAddReelAssembly(b, mtprV(reelX, topY+0.014, reelZ), mtprV(0, 1, 0), reelR, 0.0065, fillR, rng.rangeF(0, 2*math.Pi))

	// Top deck tape head block, stainless capstan, pinch roller, and tape ribbon.
	headZ := 0.068
	b.chrome.addBox(0, topY+0.012, headZ, 0.088, 0.024, 0.026)
	b.chrome.addCylinder(mtprV(0.056, topY, headZ+0.006), mtprV(0.056, topY+0.026, headZ+0.006), 0.004, 0.004, 10)
	b.dark.addCylinder(mtprV(0.062, topY+0.004, headZ+0.020), mtprV(0.062, topY+0.022, headZ+0.020), 0.011, 0.011, 14)
	// Tension rollers + tape ribbon along top deck.
	for _, sx := range []float64{-1, 1} {
		b.chrome.addCylinder(mtprV(sx*0.095, topY, headZ-0.004), mtprV(sx*0.095, topY+0.026, headZ-0.004), 0.008, 0.008, 12)
	}
	b.tape.addRibbon(mtprV(-reelX-reelR*0.65, topY+0.014, reelZ+reelR*0.2), mtprV(-0.095, topY+0.014, headZ-0.004), mtprV(0, 1, 0), 0.0065, 0.0012)
	b.tape.addRibbon(mtprV(-0.095, topY+0.014, headZ-0.004), mtprV(0.095, topY+0.014, headZ-0.004), mtprV(0, 1, 0), 0.0065, 0.0012)
	b.tape.addRibbon(mtprV(0.095, topY+0.014, headZ-0.004), mtprV(reelX+reelR*0.65, topY+0.014, reelZ+reelR*0.2), mtprV(0, 1, 0), 0.0065, 0.0012)

	// Clear hinged Nagra dust lid lip along back edge.
	b.glass.addBox(0, topY+0.032, -0.012, bodyW-0.014, 0.005, bodyD*0.72)

	// Front control fascia: amber modulometer (VU meter), rotary knobs, selector switches, status lamp.
	f := mtprIdentityFrame()
	frontZ := bodyD * 0.5
	mtprAddVUMeter(b, f, -0.085, baseY+bodyH*0.50, frontZ+0.004, 0.068, 0.048, 0.012, rng.rangeF(-0.35, 0.45))
	mtprAddKnob(b, f, 0.010, baseY+bodyH*0.52, frontZ+0.005, 0.015, 0.020)
	mtprAddKnob(b, f, 0.062, baseY+bodyH*0.52, frontZ+0.005, 0.015, 0.020)
	mtprAddKnob(b, f, 0.114, baseY+bodyH*0.52, frontZ+0.005, 0.012, 0.018)
	b.lamp.addFrameBox(f, -0.135, baseY+bodyH*0.62, frontZ+0.008, 0.010, 0.010, 0.008)
	b.chrome.addCylinder(mtprV(-0.135, baseY+bodyH*0.36, frontZ+0.004), mtprV(-0.135, baseY+bodyH*0.36, frontZ+0.024), 0.003, 0.0025, 8)

	// Side leather shoulder strap lugs and draped strap arch.
	for _, sx := range []float64{-1, 1} {
		b.chrome.addCylinder(mtprV(sx*(bodyW*0.5), baseY+bodyH*0.68, 0), mtprV(sx*(bodyW*0.5+0.014), baseY+bodyH*0.68, 0), 0.008, 0.008, 10)
	}
	strapSegs := 14
	for i := 0; i < strapSegs; i++ {
		t0 := float64(i) / float64(strapSegs)
		t1 := float64(i+1) / float64(strapSegs)
		a0 := math.Pi * t0
		a1 := math.Pi * t1
		p0 := mtprV(-(bodyW*0.5+0.012)*math.Cos(a0), baseY+bodyH*0.68-0.025*math.Sin(a0), -bodyD*0.55-0.095*math.Sin(a0))
		p1 := mtprV(-(bodyW*0.5+0.012)*math.Cos(a1), baseY+bodyH*0.68-0.025*math.Sin(a1), -bodyD*0.55-0.095*math.Sin(a1))
		b.dark.addRibbon(p0, p1, mtprV(0, 1, 0), 0.022, 0.004)
	}

	// Over-ear monitoring headphones resting beside the right side of the recorder.
	hpX := bodyW*0.5 + 0.115
	hpZ := 0.02
	for _, dz := range []float64{-0.052, 0.052} {
		// Earcup shell + padded cushion ring.
		b.dark.addCylinder(mtprV(hpX, 0.036, hpZ+dz), mtprV(hpX, 0.036, hpZ+dz*1.45), 0.036, 0.026, 16)
		b.dark.addRing(mtprV(hpX, 0.036, hpZ+dz*0.88), mtprV(0, 0, 1), 0.018, 0.036, 0.014, 16)
		b.chrome.addCylinder(mtprV(hpX, 0.036, hpZ+dz*1.45), mtprV(hpX, 0.036, hpZ+dz*1.52), 0.018, 0.016, 12)
	}
	// Curved headband arch linking the two earcups.
	for i := 0; i < 10; i++ {
		a0 := -math.Pi*0.48 + math.Pi*0.96*float64(i)/10.0
		a1 := -math.Pi*0.48 + math.Pi*0.96*float64(i+1)/10.0
		p0 := mtprV(hpX+0.085*math.Cos(a0), 0.036, hpZ+0.068*math.Sin(a0))
		p1 := mtprV(hpX+0.085*math.Cos(a1), 0.036, hpZ+0.068*math.Sin(a1))
		b.dark.addRibbon(p0, p1, mtprV(0, 1, 0), 0.018, 0.006)
	}
	// Coiled headphone cord connecting Nagra side jack to headphones.
	for i := 0; i < 12; i++ {
		t0 := float64(i) / 12.0
		t1 := float64(i+1) / 12.0
		p0 := mtprV(bodyW*0.5+t0*(hpX-bodyW*0.5), 0.010+0.006*math.Sin(t0*6*math.Pi), 0.06+0.016*math.Cos(t0*6*math.Pi))
		p1 := mtprV(bodyW*0.5+t1*(hpX-bodyW*0.5), 0.010+0.006*math.Sin(t1*6*math.Pi), 0.06+0.016*math.Cos(t1*6*math.Pi))
		b.dark.addCylinder(p0, p1, 0.0032, 0.0032, 8)
	}

	// Handheld dynamic surveillance microphone resting in front of the recorder.
	micP0 := mtprV(-0.11, 0.016, bodyD*0.5+0.075)
	micP1 := mtprV(0.02, 0.018, bodyD*0.5+0.095)
	micDir := micP1.sub(micP0).norm()
	b.dark.addCylinder(micP0, micP1, 0.011, 0.015, 14)
	b.chrome.addCylinder(micP1, micP1.add(micDir.mul(0.036)), 0.021, 0.019, 16)
	b.chrome.addCylinder(micP1.add(micDir.mul(0.036)), micP1.add(micDir.mul(0.048)), 0.019, 0.010, 14)
}

// mtprBuildMastering builds a wide horizontal 2-inch 24-track analog mastering console deck with tall overhead meter bridge.
func mtprBuildMastering(b *mtprBuckets, rng *mtprRNG, stand bool) {
	deckW := 1.12
	deckD := 0.74
	deckH := 0.22

	deckBaseY := 0.025
	if stand {
		wheelR := 0.035
		pedH := 0.62
		// 4 heavy studio casters + rolling console cabinet base.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mtprAddCaster(b, sx*(deckW*0.44), sz*(deckD*0.40), wheelR)
			}
		}
		pedBaseY := wheelR * 2.4
		b.dark.addBox(0, pedBaseY+pedH*0.5, 0, deckW-0.06, pedH, deckD-0.06)
		// Walnut side panels extending down the rolling console pedestal.
		for _, sx := range []float64{-1, 1} {
			b.cabinet.addBox(sx*(deckW*0.5-0.018), pedBaseY+pedH*0.5, 0, 0.036, pedH, deckD)
		}
		// Front electronics rack panels & ventilation slats.
		for i := 0; i < 3; i++ {
			ry := pedBaseY + 0.14 + float64(i)*0.18
			b.aluminum.addBox(0, ry, deckD*0.5-0.022, deckW*0.86, 0.13, 0.016)
			for _, sx := range []float64{-1, 1} {
				b.chrome.addCylinder(mtprV(sx*0.42, ry-0.035, deckD*0.5-0.002), mtprV(sx*0.42, ry+0.035, deckD*0.5-0.002), 0.006, 0.006, 10)
			}
		}
		deckBaseY = pedBaseY + pedH
	} else {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addCylinder(mtprV(sx*(deckW*0.44), 0, sz*(deckD*0.40)), mtprV(sx*(deckW*0.44), deckBaseY, sz*(deckD*0.40)), 0.022, 0.022, 12)
			}
		}
	}

	// Horizontal mastering deck body with oiled walnut cheeks and wide brushed aluminum top plate.
	deckTopY := deckBaseY + deckH
	b.aluminum.addBox(0, deckBaseY+deckH*0.5, 0, deckW-0.064, deckH, deckD-0.02)
	for _, sx := range []float64{-1, 1} {
		b.cabinet.addBox(sx*(deckW*0.5-0.018), deckBaseY+deckH*0.5, 0, 0.036, deckH+0.02, deckD+0.02)
	}
	// Padded front wrist-bolster bar along the operator edge.
	b.dark.addBox(0, deckTopY+0.012, deckD*0.5-0.03, deckW-0.064, 0.036, 0.062)

	// Twin massive 14-inch (0.178m radius) 3-spoke reels flat on the horizontal deck (axis = +Y).
	reelR := 0.178
	reelX := 0.255
	reelZ := -0.065
	tapeW := 0.0508 // 2-inch mastering tape
	fillL := rng.rangeF(0.60, 0.85)
	fillR := 1.0 - fillL + 0.18
	mtprAddReelAssembly(b, mtprV(-reelX, deckTopY+0.036, reelZ), mtprV(0, 1, 0), reelR, tapeW, fillL, rng.rangeF(0, 2*math.Pi))
	mtprAddReelAssembly(b, mtprV(reelX, deckTopY+0.036, reelZ), mtprV(0, 1, 0), reelR, tapeW, fillR, rng.rangeF(0, 2*math.Pi))

	// Heavy stainless 2-inch tape guide rollers, 24-track headblock, capstan, and wide tape path.
	headZ := 0.175
	b.chrome.addBox(0, deckTopY+0.036, headZ, 0.22, 0.072, 0.068)
	b.aluminum.addBox(0, deckTopY+0.074, headZ, 0.23, 0.010, 0.072)
	for _, sx := range []float64{-1, 1} {
		b.chrome.addCylinder(mtprV(sx*0.23, deckTopY, headZ-0.015), mtprV(sx*0.23, deckTopY+0.076, headZ-0.015), 0.022, 0.022, 16)
	}
	b.chrome.addCylinder(mtprV(0.155, deckTopY, headZ+0.010), mtprV(0.155, deckTopY+0.076, headZ+0.010), 0.010, 0.010, 14)
	b.dark.addCylinder(mtprV(0.160, deckTopY+0.008, headZ+0.042), mtprV(0.160, deckTopY+0.068, headZ+0.042), 0.024, 0.024, 18)

	b.tape.addRibbon(mtprV(-reelX-reelR*0.65, deckTopY+0.036, reelZ+reelR*0.3), mtprV(-0.23, deckTopY+0.036, headZ-0.015), mtprV(0, 1, 0), tapeW, 0.0018)
	b.tape.addRibbon(mtprV(-0.23, deckTopY+0.036, headZ-0.015), mtprV(0.23, deckTopY+0.036, headZ-0.015), mtprV(0, 1, 0), tapeW, 0.0018)
	b.tape.addRibbon(mtprV(0.23, deckTopY+0.036, headZ-0.015), mtprV(reelX+reelR*0.65, deckTopY+0.036, reelZ+reelR*0.3), mtprV(0, 1, 0), tapeW, 0.0018)

	// Operator transport control pad on right front deck.
	for i := 0; i < 5; i++ {
		bx := 0.28 + float64(i)*0.042
		b.aluminum.addBox(bx, deckTopY+0.012, 0.25, 0.032, 0.018, 0.032)
		if i == 2 || i == 4 {
			b.lamp.addBox(bx, deckTopY+0.022, 0.25, 0.022, 0.005, 0.022)
		}
	}

	// Tall overhead meter bridge supported by dual chrome stanchions at the rear of the deck.
	bridgeY := deckTopY + 0.36
	bridgeZ := -deckD*0.5 + 0.11
	bridgeW := deckW * 0.92
	bridgeH := 0.24
	bridgeD := 0.20
	for _, sx := range []float64{-1, 1} {
		b.chrome.addCylinder(mtprV(sx*(bridgeW*0.42), deckTopY, bridgeZ), mtprV(sx*(bridgeW*0.42), bridgeY-bridgeH*0.42, bridgeZ), 0.020, 0.020, 14)
	}
	bf := mtprTiltedXFrame(mtprV(0, bridgeY, bridgeZ), -0.14) // tilted slightly down toward engineer
	b.dark.addFrameBox(bf, 0, 0, 0, bridgeW-0.04, bridgeH, bridgeD)
	for _, sx := range []float64{-1, 1} {
		b.cabinet.addFrameBox(bf, sx*(bridgeW*0.5-0.014), 0, 0, 0.028, bridgeH+0.01, bridgeD+0.01)
	}
	// Bank of 8 backlit amber VU meters + peak LED lamps across the overhead bridge.
	for i := 0; i < 8; i++ {
		mx := -bridgeW*0.40 + float64(i)*(bridgeW*0.80/7.0)
		mtprAddVUMeter(b, bf, mx, 0.022, bridgeD*0.5, 0.095, 0.068, 0.014, rng.rangeF(-0.45, 0.45))
		b.lamp.addFrameBox(bf, mx, -0.055, bridgeD*0.5+0.006, 0.012, 0.010, 0.008)
		mtprAddKnob(b, bf, mx, -0.085, bridgeD*0.5+0.004, 0.012, 0.016)
	}
}

// mtprBuildDesktop builds an upright consumer 1970s hi-fi reel-to-reel tape recorder with clear acrylic dust cover.
func mtprBuildDesktop(b *mtprBuckets, rng *mtprRNG, stand bool) {
	bodyW := 0.46
	bodyH := 0.48
	bodyD := 0.22

	baseY := 0.018
	if stand {
		// Sleek 1970s walnut hi-fi credenza pedestal stand.
		standH := 0.54
		standW := bodyW + 0.14
		standD := bodyD + 0.10
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.cabinet.addCylinder(mtprV(sx*(standW*0.42), 0, sz*(standD*0.38)), mtprV(sx*(standW*0.40), 0.14, sz*(standD*0.36)), 0.014, 0.020, 12)
			}
		}
		b.cabinet.addBox(0, 0.14+(standH-0.14)*0.5, 0, standW, standH-0.14, standD)
		b.dark.addBox(0, 0.14+(standH-0.14)*0.5, standD*0.5-0.01, standW-0.06, standH-0.22, 0.025)
		baseY = standH
	} else {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addCylinder(mtprV(sx*(bodyW*0.42), 0, sz*(bodyD*0.38)), mtprV(sx*(bodyW*0.42), baseY, sz*(bodyD*0.38)), 0.016, 0.014, 12)
			}
		}
	}

	f := mtprIdentityFrame()
	centerY := baseY + bodyH*0.5
	frontZ := bodyD * 0.5

	// Oiled walnut wood enclosure + brushed aluminum upper fascia + lower preamp panel.
	b.cabinet.addBox(0, centerY, -0.005, bodyW, bodyH, bodyD)
	b.aluminum.addBox(0, centerY+0.05, frontZ, bodyW-0.036, bodyH*0.64, 0.010)
	b.dark.addBox(0, baseY+bodyH*0.18, frontZ+0.002, bodyW-0.036, bodyH*0.30, 0.012)

	// Twin 7-inch (0.095m radius) 3-spoke metallic reels.
	reelR := 0.095
	reelX := 0.112
	reelY := baseY + bodyH*0.72
	fillL := rng.rangeF(0.58, 0.84)
	fillR := 1.0 - fillL + 0.16
	mtprAddReelAssembly(b, mtprV(-reelX, reelY, frontZ+0.022), mtprV(0, 0, 1), reelR, 0.0065, fillL, rng.rangeF(0, 2*math.Pi))
	mtprAddReelAssembly(b, mtprV(reelX, reelY, frontZ+0.022), mtprV(0, 0, 1), reelR, 0.0065, fillR, rng.rangeF(0, 2*math.Pi))

	// Tape head bridge, capstan, pinch roller, and continuous magnetic tape ribbon.
	mtprAddHeadAndTransport(b, f, reelX, reelY, frontZ+0.005, reelR, 0.0065, fillL, fillR)

	// Twin backlit warm amber VU meters + rotary level knobs + silver toggle switches.
	mtprAddVUMeter(b, f, -0.072, baseY+0.115, frontZ+0.008, 0.082, 0.052, 0.014, rng.rangeF(-0.42, 0.40))
	mtprAddVUMeter(b, f, 0.072, baseY+0.115, frontZ+0.008, 0.082, 0.052, 0.014, rng.rangeF(-0.38, 0.44))
	for i := 0; i < 4; i++ {
		kx := -0.135 + float64(i)*0.090
		mtprAddKnob(b, f, kx, baseY+0.048, frontZ+0.008, 0.016, 0.022)
	}
	b.lamp.addFrameBox(f, 0, baseY+0.115, frontZ+0.010, 0.014, 0.014, 0.008)

	// Clear acrylic hinged dust cover hood enclosing the upper reel section.
	coverW := bodyW - 0.012
	coverH := bodyH * 0.56
	coverD := 0.068
	coverY := baseY + bodyH - coverH*0.5 + 0.012
	coverZ := frontZ + coverD*0.5 + 0.002
	// Front, top, left, right transparent acrylic panels.
	b.glass.addBox(0, coverY, frontZ+coverD+0.002, coverW, coverH, 0.004)
	b.glass.addBox(0, coverY+coverH*0.5, coverZ, coverW, 0.004, coverD)
	b.glass.addBox(-coverW*0.5, coverY, coverZ, 0.004, coverH, coverD)
	b.glass.addBox(coverW*0.5, coverY, coverZ, 0.004, coverH, coverD)
}

// mtprBuildSciFi builds a retro-futuristic cassette-futurism bunker data-tape bank with glowing amber CRT telemetry bar.
func mtprBuildSciFi(b *mtprBuckets, rng *mtprRNG, stand bool) {
	bankW := 0.86
	bankD := 0.56
	baseY := 0.02

	if stand {
		// Heavy angled industrial bunker pedestal base with ribbed bumper & leveling pads.
		pedH := 0.58
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addBox(sx*(bankW*0.42), 0.02, sz*(bankD*0.40), 0.08, 0.04, 0.08)
			}
		}
		b.dark.addBox(0, 0.04+pedH*0.5, 0, bankW*0.92, pedH, bankD*0.92)
		b.cabinet.addBox(0, 0.04+pedH*0.5, 0.02, bankW, pedH*0.86, bankD*0.82)
		// Industrial bunker intake louvers.
		for i := 0; i < 4; i++ {
			b.dark.addBox(0, 0.16+float64(i)*0.085, bankD*0.46, bankW*0.76, 0.028, 0.022)
		}
		baseY = 0.04 + pedH
	} else {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.dark.addBox(sx*(bankW*0.42), 0.01, sz*(bankD*0.40), 0.06, 0.02, 0.06)
			}
		}
	}

	upperH := 0.92
	frontZ := bankD * 0.5

	// Main cassette-futurism steel chassis with chunky side bumpers & recessed upper bay.
	b.cabinet.addBox(0, baseY+upperH*0.5, -0.04, bankW, upperH, bankD-0.08)
	for _, sx := range []float64{-1, 1} {
		b.dark.addBox(sx*(bankW*0.5+0.018), baseY+upperH*0.5, 0, 0.036, upperH*0.92, bankD*0.94)
		b.cabinet.addBox(sx*(bankW*0.46), baseY+upperH*0.5, frontZ-0.035, bankW*0.08, upperH, 0.07)
	}
	b.cabinet.addBox(0, baseY+upperH-0.045, frontZ-0.035, bankW, 0.09, 0.07)
	b.cabinet.addBox(0, baseY+0.035, frontZ-0.035, bankW, 0.07, 0.07)

	// Recessed brushed aluminum upper tape bay with twin large 3-spoke reels.
	bayBackZ := frontZ - 0.075
	bayY := baseY + upperH*0.66
	b.aluminum.addBox(0, bayY, bayBackZ, bankW*0.84, upperH*0.48, 0.012)

	f := mtprIdentityFrame()
	reelR := 0.140
	reelX := 0.185
	reelY := bayY + 0.04
	fillL := rng.rangeF(0.55, 0.85)
	fillR := 1.0 - fillL + 0.18
	mtprAddReelAssembly(b, mtprV(-reelX, reelY, bayBackZ+0.032), mtprV(0, 0, 1), reelR, 0.016, fillL, rng.rangeF(0, 2*math.Pi))
	mtprAddReelAssembly(b, mtprV(reelX, reelY, bayBackZ+0.032), mtprV(0, 0, 1), reelR, 0.016, fillR, rng.rangeF(0, 2*math.Pi))
	mtprAddHeadAndTransport(b, f, reelX, reelY, bayBackZ+0.008, reelR, 0.016, fillL, fillR)

	// Armored smoked glass visor across the upper tape bay.
	b.glass.addBox(0, bayY, frontZ+0.002, bankW*0.84, upperH*0.48, 0.008)
	b.aluminum.addBox(0, bayY+upperH*0.24, frontZ+0.004, bankW*0.86, 0.016, 0.014)
	b.aluminum.addBox(0, bayY-upperH*0.24, frontZ+0.004, bankW*0.86, 0.016, 0.014)

	// Wide glowing amber CRT telemetry bar across the mid-console with segmented bargraph blocks.
	crtY := baseY + upperH*0.30
	b.dark.addBox(0, crtY, frontZ-0.012, bankW*0.84, 0.135, 0.042)
	b.amber.addBox(0, crtY, frontZ+0.010, bankW*0.76, 0.088, 0.010)
	// Telemetry waveform/spectrum bars overlaid on the CRT face.
	for i := 0; i < 12; i++ {
		tx := -bankW*0.33 + float64(i)*(bankW*0.66/11.0)
		barH := 0.018 + 0.052*rng.float64()
		b.dark.addBox(tx, crtY-0.035+barH*0.5, frontZ+0.017, 0.022, barH, 0.004)
	}
	b.glass.addBox(0, crtY, frontZ+0.022, bankW*0.78, 0.098, 0.004)

	// Lower bunker console strip: chunky illuminated status lamps, rotary selector dials, and toggle array.
	ctrlY := baseY + upperH*0.12
	b.dark.addBox(0, ctrlY, frontZ-0.010, bankW*0.84, 0.13, 0.032)
	for i := 0; i < 6; i++ {
		lx := -0.28 + float64(i)*0.068
		if i%2 == 0 {
			b.lamp.addBox(lx, ctrlY+0.024, frontZ+0.012, 0.032, 0.020, 0.012)
		} else {
			b.amber.addBox(lx, ctrlY+0.024, frontZ+0.012, 0.032, 0.020, 0.012)
		}
		b.aluminum.addBox(lx, ctrlY-0.024, frontZ+0.014, 0.028, 0.024, 0.014)
	}
	mtprAddKnob(b, f, 0.18, ctrlY, frontZ+0.008, 0.024, 0.026)
	mtprAddKnob(b, f, 0.27, ctrlY, frontZ+0.008, 0.024, 0.026)
}

// ============================================================================
// Material Assembly, Grounding, and GLB Export
// ============================================================================

func mtprReelMaterial(finish string) scenemodel.Material {
	switch finish {
	case "gold":
		return scenemodel.Material{
			Name:      "tapereel_reel",
			BaseColor: math3d.Vec4{X: 0.85, Y: 0.68, Z: 0.28, W: 1.0},
			Metallic:  0.90,
			Roughness: 0.24,
		}
	case "black":
		return scenemodel.Material{
			Name:      "tapereel_reel",
			BaseColor: math3d.Vec4{X: 0.07, Y: 0.07, Z: 0.08, W: 1.0},
			Metallic:  0.82,
			Roughness: 0.30,
		}
	case "red":
		return scenemodel.Material{
			Name:      "tapereel_reel",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.09, Z: 0.08, W: 1.0},
			Metallic:  0.80,
			Roughness: 0.26,
		}
	default: // silver
		return scenemodel.Material{
			Name:      "tapereel_reel",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
			Metallic:  0.90,
			Roughness: 0.22,
		}
	}
}

func mtprCabinetMaterial(preset string) scenemodel.Material {
	switch preset {
	case "computer":
		// Cold-War IBM slate-blue enameled steel.
		return scenemodel.Material{
			Name:      "tapereel_cabinet",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.31, W: 1.0},
			Metallic:  0.28,
			Roughness: 0.42,
		}
	case "wiretap":
		// Brushed gunmetal field casing.
		return scenemodel.Material{
			Name:      "tapereel_cabinet",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.40, W: 1.0},
			Metallic:  0.76,
			Roughness: 0.34,
		}
	case "scifi":
		// Cassette-futurism olive-cream bunker steel.
		return scenemodel.Material{
			Name:      "tapereel_cabinet",
			BaseColor: math3d.Vec4{X: 0.44, Y: 0.43, Z: 0.36, W: 1.0},
			Metallic:  0.30,
			Roughness: 0.46,
		}
	default:
		// Oiled walnut wood (studio, mastering, desktop).
		return scenemodel.Material{
			Name:      "tapereel_cabinet",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.11, Z: 0.055, W: 1.0},
			Metallic:  0.0,
			Roughness: 0.46,
			Clearcoat: 0.25,
		}
	}
}

func mtprBuildScene(opts mtprOptions) (*scenemodel.Built, mtprReport, error) {
	rng := mtprNewRNG(opts.Seed)
	b := mtprNewBuckets()

	switch opts.Preset {
	case "studio":
		mtprBuildStudio(b, rng, opts.Stand)
	case "computer":
		mtprBuildComputer(b, rng, opts.Stand)
	case "wiretap":
		mtprBuildWiretap(b, rng, opts.Stand)
	case "mastering":
		mtprBuildMastering(b, rng, opts.Stand)
	case "desktop":
		mtprBuildDesktop(b, rng, opts.Stand)
	case "scifi":
		mtprBuildSciFi(b, rng, opts.Stand)
	default:
		return nil, mtprReport{}, fmt.Errorf("gen mesh tapereel: unsupported style %q", opts.Preset)
	}

	// Scale uniformly and ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, m := range b.all() {
		for i := range m.positions {
			m.positions[i].X *= float32(opts.Scale)
			m.positions[i].Y *= float32(opts.Scale)
			m.positions[i].Z *= float32(opts.Scale)
			if float64(m.positions[i].Y) < minY {
				minY = float64(m.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, m := range b.all() {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	amberEmissive := math3d.Vec3{}
	lampEmissive := math3d.Vec3{}
	if opts.Lit {
		amberEmissive = math3d.Vec3{X: 2.2, Y: 1.25, Z: 0.22}
		lampEmissive = math3d.Vec3{X: 2.6, Y: 0.22, Z: 0.14}
	}

	glassColor := math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.24, W: 0.34}
	if opts.Preset == "desktop" || opts.Preset == "wiretap" {
		glassColor = math3d.Vec4{X: 0.78, Y: 0.84, Z: 0.88, W: 0.24}
	}

	entries := []struct {
		sub *mtprMesh
		mat scenemodel.Material
	}{
		{
			sub: b.aluminum,
			mat: scenemodel.Material{
				Name:      "tapereel_aluminum",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1.0},
				Metallic:  0.86,
				Roughness: 0.28,
			},
		},
		{
			sub: b.reel,
			mat: mtprReelMaterial(opts.Reels),
		},
		{
			sub: b.tape,
			mat: scenemodel.Material{
				Name:      "tapereel_tape",
				BaseColor: math3d.Vec4{X: 0.055, Y: 0.036, Z: 0.028, W: 1.0},
				Metallic:  0.08,
				Roughness: 0.34,
			},
		},
		{
			sub: b.cabinet,
			mat: mtprCabinetMaterial(opts.Preset),
		},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:      "tapereel_chrome",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0},
				Metallic:  0.94,
				Roughness: 0.18,
			},
		},
		{
			sub: b.dark,
			mat: scenemodel.Material{
				Name:      "tapereel_dark",
				BaseColor: math3d.Vec4{X: 0.06, Y: 0.06, Z: 0.065, W: 1.0},
				Metallic:  0.05,
				Roughness: 0.68,
			},
		},
		{
			sub: b.amber,
			mat: scenemodel.Material{
				Name:      "tapereel_amber",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.56, Z: 0.18, W: 1.0},
				Metallic:  0.0,
				Roughness: 0.22,
				Emissive:  amberEmissive,
			},
		},
		{
			sub: b.lamp,
			mat: scenemodel.Material{
				Name:      "tapereel_lamp",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.10, Z: 0.08, W: 1.0},
				Metallic:  0.0,
				Roughness: 0.20,
				Emissive:  lampEmissive,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:        "tapereel_glass",
				BaseColor:   glassColor,
				Metallic:    0.05,
				Roughness:   0.08,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("tapereel")
	if err := root.AddChild(node); err != nil {
		return nil, mtprReport{}, fmt.Errorf("gen mesh tapereel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tapereel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tapereel",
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

	rep := mtprReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Stand:     opts.Stand,
		Reels:     opts.Reels,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtprCleanVec3(bMin),
		BoundsMax: mtprCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtprCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mtprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtapereel-*.tmp")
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

func mtprWriteGLB(outPath string, opts mtprOptions) (mtprReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtprReport{}, errors.New("gen mesh tapereel: output path is required")
	}
	built, rep, err := mtprBuildScene(opts)
	if err != nil {
		return mtprReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtprReport{}, fmt.Errorf("gen mesh tapereel: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtprReport{}, fmt.Errorf("gen mesh tapereel: mkdir: %w", err)
	}
	if err := mtprWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtprReport{}, fmt.Errorf("gen mesh tapereel: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
