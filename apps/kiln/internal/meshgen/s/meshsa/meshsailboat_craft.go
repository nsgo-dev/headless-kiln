package meshsa

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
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
	mslbcDefaultStyle  = "sloop"
	mslbcDefaultWidth  = 2.8
	mslbcDefaultDepth  = 8.5
	mslbcDefaultHeight = 9.6
	mslbcDefaultSail   = 0.75
	mslbcDefaultSeed   = int64(1)

	mslbcMinWidth  = 0.8
	mslbcMaxWidth  = 25.0
	mslbcMinDepth  = 2.0
	mslbcMaxDepth  = 60.0
	mslbcMinHeight = 2.0
	mslbcMaxHeight = 60.0
	mslbcMinSail   = 0.0
	mslbcMaxSail   = 1.0
)

type mslbcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sail   float64
	Seed   int64
}

type mslbcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sail      float64    `json:"sail"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mslbcResult struct {
	clikit.Result
	mslbcReport
}

// mslbcStyles are the -style values of gen mesh sailboat that build the sailing craft kiln gen mesh sailboatcraft built before it was merged into sailboat, each naming the sailboatcraft style it builds.
var mslbcStyles = map[string]string{
	"coastal-sloop":  "sloop",
	"tanbark-cutter": "cutter",
	"outrigger":      "outrigger",
}

// mslbcStyleNames lists mslbcStyles in help order.
var mslbcStyleNames = []string{"coastal-sloop", "tanbark-cutter", "outrigger"}

// mslbcOnly are the flags that only the sailboatcraft styles read.
var mslbcOnly = []string{"sail"}

// mslbcFlags are the sailboatcraft styles' own flags.
type mslbcFlags struct {
	sail float64
}

func (f *mslbcFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.sail, "sail", mslbcDefaultSail, "with "+strings.Join(mslbcStyleNames, ", ")+", sail wind-billow/fill `factor` (0..1)")
}

// mslbcArgs are the sailboat flags the sailboatcraft styles read.
type mslbcArgs struct {
	style                string
	width, depth, height float64
	seed                 int64
	out                  string
	asJSON               bool
	own                  mslbcFlags
}

// mslbcRun builds a sailboatcraft style with its own builder: -width, -depth, -height and -seed keep their names, each taking sailboatcraft's default when unset and its range when set.
func mslbcRun(a *clikit.IO, set map[string]bool, v mslbcArgs) error {
	for _, name := range []string{"sails", "lit"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	pickFloat := func(name string, flagValue, rDefault float64) float64 {
		if set[name] {
			return flagValue
		}
		return rDefault
	}
	width := pickFloat("width", v.width, mslbcDefaultWidth)
	depth := pickFloat("depth", v.depth, mslbcDefaultDepth)
	height := pickFloat("height", v.height, mslbcDefaultHeight)
	sail := v.own.sail
	seed := mslbcDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width < mslbcMinWidth || width > mslbcMaxWidth {
		return clikit.Usagef("-width must be finite and in [%v, %v] with -style %s, got %v", mslbcMinWidth, mslbcMaxWidth, v.style, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mslbcMinDepth || depth > mslbcMaxDepth {
		return clikit.Usagef("-depth must be finite and in [%v, %v] with -style %s, got %v", mslbcMinDepth, mslbcMaxDepth, v.style, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mslbcMinHeight || height > mslbcMaxHeight {
		return clikit.Usagef("-height must be finite and in [%v, %v] with -style %s, got %v", mslbcMinHeight, mslbcMaxHeight, v.style, height)
	}
	if math.IsNaN(sail) || math.IsInf(sail, 0) || sail < mslbcMinSail || sail > mslbcMaxSail {
		return clikit.Usagef("-sail must be finite and in [%v, %v], got %v", mslbcMinSail, mslbcMaxSail, sail)
	}

	opts := mslbcOptions{
		Style:  mslbcStyles[v.style],
		Width:  width,
		Depth:  depth,
		Height: height,
		Sail:   sail,
		Seed:   seed,
	}

	rep, err := mslbcWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mslbcResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsailboat"},
		mslbcReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, sail=%.2f, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, v.style, rep.Width, rep.Depth, rep.Height, rep.Sail, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

type mslbcMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

type mslbcSlot struct {
	spec    mslbcMatSpec
	builder *mslbcMeshBuilder
}

type mslbcMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mslbcMeshBuilder) empty() bool {
	return len(b.pos) == 0 || len(b.idx) == 0
}

func (b *mslbcMeshBuilder) addVertex(p, n math3d.Vec3, u, v float64) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mslbcNormalize(n))
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mslbcMeshBuilder) addTriFlat(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := mslbcSub(p1, p0)
	e2 := mslbcSub(p2, p0)
	n := mslbcCross(e1, e2)
	if mslbcLen(n) < 1e-9 {
		return
	}
	n = mslbcNormalize(n)
	i0 := uint32(len(b.pos))
	b.pos = append(b.pos, p0, p1, p2)
	b.nrm = append(b.nrm, n, n, n)
	b.uv = append(b.uv, uv0, uv1, uv2)
	b.idx = append(b.idx, i0, i0+1, i0+2)
}

func (b *mslbcMeshBuilder) addQuadFlat(p0, p1, p2, p3 math3d.Vec3, uScale, vScale float64) {
	e1 := mslbcSub(p1, p0)
	e2 := mslbcSub(p3, p0)
	n := mslbcCross(e1, e2)
	if mslbcLen(n) < 1e-9 {
		n = mslbcCross(mslbcSub(p2, p0), e2)
		if mslbcLen(n) < 1e-9 {
			return
		}
	}
	n = mslbcNormalize(n)
	w := mslbcLen(e1) * uScale
	h := mslbcLen(e2) * vScale
	i0 := uint32(len(b.pos))
	b.pos = append(b.pos, p0, p1, p2, p3)
	b.nrm = append(b.nrm, n, n, n, n)
	b.uv = append(b.uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(w), Y: 0},
		math3d.Vec2{X: float32(w), Y: float32(h)},
		math3d.Vec2{X: 0, Y: float32(h)},
	)
	b.idx = append(b.idx, i0, i0+1, i0+2, i0, i0+2, i0+3)
}

func (b *mslbcMeshBuilder) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	p000 := mslbcVec(x0, y0, z0)
	p100 := mslbcVec(x1, y0, z0)
	p110 := mslbcVec(x1, y1, z0)
	p010 := mslbcVec(x0, y1, z0)
	p001 := mslbcVec(x0, y0, z1)
	p101 := mslbcVec(x1, y0, z1)
	p111 := mslbcVec(x1, y1, z1)
	p011 := mslbcVec(x0, y1, z1)

	const uv = 0.5
	b.addQuadFlat(p001, p101, p111, p011, uv, uv)
	b.addQuadFlat(p100, p000, p010, p110, uv, uv)
	b.addQuadFlat(p101, p100, p110, p111, uv, uv)
	b.addQuadFlat(p000, p001, p011, p010, uv, uv)
	b.addQuadFlat(p011, p111, p110, p010, uv, uv)
	b.addQuadFlat(p000, p100, p101, p001, uv, uv)
}

func (b *mslbcMeshBuilder) addCenteredBox(cx, cy, cz, sx, sy, sz float64) {
	b.addBox(cx-sx*0.5, cy-sy*0.5, cz-sz*0.5, cx+sx*0.5, cy+sy*0.5, cz+sz*0.5)
}

func (b *mslbcMeshBuilder) addCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
	if y1 <= y0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(ny), Z: float32(sa * nr)}
		ring0[i] = b.addVertex(mslbcVec(cx+ca*r0, y0, cz+sa*r0), n, t*2.0*math.Pi*math.Max(r0, r1)*0.5, 0)
		ring1[i] = b.addVertex(mslbcVec(cx+ca*r1, y1, cz+sa*r1), n, t*2.0*math.Pi*math.Max(r0, r1)*0.5, dy*0.5)
	}
	for i := range segs {
		a0, a1 := ring0[i], ring0[i+1]
		b0, b1 := ring1[i], ring1[i+1]
		b.idx = append(b.idx, a0, b0, b1, a0, b1, a1)
	}

	if r1 > 1e-6 {
		cTop := b.addVertex(mslbcVec(cx, y1, cz), math3d.Vec3{Y: 1}, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVertex(mslbcVec(cx+ca*r1, y1, cz+sa*r1), math3d.Vec3{Y: 1}, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, cTop, capRing[j], capRing[i])
		}
	}
	if r0 > 1e-6 {
		cBot := b.addVertex(mslbcVec(cx, y0, cz), math3d.Vec3{Y: -1}, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = b.addVertex(mslbcVec(cx+ca*r0, y0, cz+sa*r0), math3d.Vec3{Y: -1}, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, cBot, capRing[i], capRing[j])
		}
	}
}

func (b *mslbcMeshBuilder) addTubeSegment(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	axis := mslbcSub(p1, p0)
	length := mslbcLen(axis)
	if length < 1e-6 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	fwd := mslbcNormalize(axis)
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(mslbcDot(fwd, ref))) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	right := mslbcNormalize(mslbcCross(fwd, ref))
	up := mslbcNormalize(mslbcCross(right, fwd))

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radDir := mslbcAdd(mslbcScale(right, ca), mslbcScale(up, sa))
		v0 := mslbcAdd(p0, mslbcScale(radDir, float32(r0)))
		v1 := mslbcAdd(p1, mslbcScale(radDir, float32(r1)))
		ring0[i] = b.addVertex(v0, radDir, t*2.0, 0)
		ring1[i] = b.addVertex(v1, radDir, t*2.0, length)
	}
	for i := range segs {
		a0, a1 := ring0[i], ring0[i+1]
		b0, b1 := ring1[i], ring1[i+1]
		b.idx = append(b.idx, a0, a1, b1, a0, b1, b0)
	}

	if r0 > 1e-6 {
		negFwd := mslbcScale(fwd, -1)
		c0 := b.addVertex(p0, negFwd, 0.5, 0.5)
		cap0 := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mslbcAdd(mslbcScale(right, ca), mslbcScale(up, sa))
			cap0[i] = b.addVertex(mslbcAdd(p0, mslbcScale(radDir, float32(r0))), negFwd, 0.5+float64(ca)*0.5, 0.5+float64(sa)*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, c0, cap0[i], cap0[j])
		}
	}
	if r1 > 1e-6 {
		c1 := b.addVertex(p1, fwd, 0.5, 0.5)
		cap1 := make([]uint32, segs)
		for i := range segs {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			radDir := mslbcAdd(mslbcScale(right, ca), mslbcScale(up, sa))
			cap1[i] = b.addVertex(mslbcAdd(p1, mslbcScale(radDir, float32(r1))), fwd, 0.5+float64(ca)*0.5, 0.5+float64(sa)*0.5)
		}
		for i := range segs {
			j := (i + 1) % segs
			b.idx = append(b.idx, c1, cap1[j], cap1[i])
		}
	}
}

func (b *mslbcMeshBuilder) addSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 2 || segs < 3 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mslbcVec(cx+nx*rx, cy+ny*ry, cz+nz*rz)
			n := mslbcNormalize(mslbcVec(nx/rx, ny/ry, nz/rz))
			row[s] = b.addVertex(p, n, u*2.0, v)
		}
		grid[r] = row
	}
	for r := range rings {
		for s := range segs {
			a := grid[r][s]
			c := grid[r][s+1]
			d := grid[r+1][s]
			e := grid[r+1][s+1]
			if r > 0 {
				b.idx = append(b.idx, a, c, d)
			}
			if r < rings-1 {
				b.idx = append(b.idx, c, e, d)
			}
		}
	}
}

// addTorusZ appends a torus ring lying in the XY plane around (cx, cy, cz).
func (b *mslbcMeshBuilder) addTorusZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			n := mslbcNormalize(mslbcVec(cp*ct, cp*st, sp))
			row[j] = b.addVertex(mslbcVec(px, py, pz), n, u*2.0, v)
		}
		grid[i] = row
	}
	for i := range majorSegs {
		for j := range minorSegs {
			a := grid[i][j]
			c := grid[i+1][j]
			d := grid[i][j+1]
			e := grid[i+1][j+1]
			b.idx = append(b.idx, a, c, e, a, e, d)
		}
	}
}

// addHelmWheel builds a spoked ship's helm wheel facing along Z.
func (b *mslbcMeshBuilder) addHelmWheel(cx, cy, cz, radius float64, spokes int) {
	if radius < 0.05 || spokes < 4 {
		return
	}
	rimR := math.Max(radius*0.065, 0.012)
	b.addTorusZ(cx, cy, cz, radius, rimR, 20, 8)
	b.addSphere(cx, cy, cz, radius*0.16, radius*0.16, rimR*1.8, 6, 10)
	for i := range spokes {
		ang := float64(i) / float64(spokes) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mslbcVec(cx+ca*radius*0.10, cy+sa*radius*0.10, cz)
		p1 := mslbcVec(cx+ca*(radius*1.12), cy+sa*(radius*1.12), cz)
		b.addTubeSegment(p0, p1, rimR*0.65, rimR*0.5, 6)
	}
}

// addFoilBlade appends a tapered symmetric hydrofoil fin/keel/rudder blade in the YZ plane.
// topZ0..topZ1 is root chord at yTop; botZ0..botZ1 is tip chord at yBot; halfThick is max half-thickness along X.
func (b *mslbcMeshBuilder) addFoilBlade(cx, yBot, yTop, topZ0, topZ1, botZ0, botZ1, halfThick float64) {
	if yTop <= yBot || halfThick <= 0 {
		return
	}
	const nChord = 8
	const nSpan = 5
	// Foil cross-section loop: leading edge (+Z) -> starboard (+X) -> trailing edge (-Z) -> port (-X) -> leading edge.
	nLoop := nChord * 2
	rings := make([][]math3d.Vec3, nSpan+1)
	for s := 0; s <= nSpan; s++ {
		v := float64(s) / float64(nSpan)
		y := yBot + (yTop-yBot)*v
		zAft := botZ0 + (topZ0-botZ0)*v
		zFwd := botZ1 + (topZ1-botZ1)*v
		tScale := 0.72 + 0.28*v
		ring := make([]math3d.Vec3, nLoop)
		for k := range nLoop {
			var u, side float64
			if k < nChord {
				u = float64(k) / float64(nChord) // 0 at fwd -> 1 at aft
				side = 1.0
			} else {
				u = float64(nLoop-k) / float64(nChord) // 1 at aft -> 0 at fwd
				side = -1.0
			}
			z := zFwd + (zAft-zFwd)*u
			// Classic NACA-like thickness envelope: thickest at u ~ 0.3.
			thick := halfThick * tScale * math.Pow(math.Max(0, 1.0-u), 0.75) * math.Sqrt(math.Max(0, u)) * 2.15
			if thick > halfThick*tScale {
				thick = halfThick * tScale
			}
			ring[k] = mslbcVec(cx+side*thick, y, z)
		}
		rings[s] = ring
	}
	for s := range nSpan {
		for k := range nLoop {
			kn := (k + 1) % nLoop
			p00 := rings[s][k]
			p01 := rings[s][kn]
			p11 := rings[s+1][kn]
			p10 := rings[s+1][k]
			b.addQuadFlat(p00, p01, p11, p10, 0.5, 0.5)
		}
	}
	// Bottom cap (-Y) and top cap (+Y)
	botCenter := mslbcVec(cx, yBot, 0.5*(botZ0+botZ1))
	topCenter := mslbcVec(cx, yTop, 0.5*(topZ0+topZ1))
	for k := range nLoop {
		kn := (k + 1) % nLoop
		b.addTriFlat(botCenter, rings[0][kn], rings[0][k], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		b.addTriFlat(topCenter, rings[nSpan][k], rings[nSpan][kn], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1})
	}
}

// mslbcHullStation describes one transverse hull cross-section at longitudinal coordinate Z.
type mslbcHullStation struct {
	z         float64
	yKeel     float64
	ySheer    float64
	halfBeam  float64
	bilgePow  float64 // 0.35 = rounded yacht, 0.55 = fuller wooden hull, 0.7 = V-canoe
	flareFrac float64 // outward sheer flare fraction
}

// mslbcAddLoftedHull lofts a parametric sailing hull centered at cx across the provided stations (ordered stern-to-bow).
// It emits the outer hull shell, transom closure (if stern has positive beam), and gunwale trim.
func mslbcAddLoftedHull(hullB, deckB *mslbcMeshBuilder, cx float64, stations []mslbcHullStation, cockpitZ0, cockpitZ1, cockpitHalfW, cockpitDepth float64) {
	nSt := len(stations)
	if nSt < 3 {
		return
	}
	const nProf = 8 // keel to sheer per side

	// Compute starboard (+X) and port (-X) profile points for each station.
	stbd := make([][]math3d.Vec3, nSt)
	port := make([][]math3d.Vec3, nSt)
	for i, st := range stations {
		sRow := make([]math3d.Vec3, nProf+1)
		pRow := make([]math3d.Vec3, nProf+1)
		for j := 0; j <= nProf; j++ {
			v := float64(j) / float64(nProf) // 0 at keel, 1 at sheer
			y := st.yKeel + (st.ySheer-st.yKeel)*math.Pow(v, 0.92)
			xFrac := math.Pow(math.Sin(v*math.Pi*0.5), st.bilgePow)
			if st.flareFrac > 0 {
				xFrac = xFrac*(1.0-st.flareFrac*0.25) + v*v*st.flareFrac*0.25
			}
			x := st.halfBeam * xFrac
			sRow[j] = mslbcVec(cx+x, y, st.z)
			pRow[j] = mslbcVec(cx-x, y, st.z)
		}
		stbd[i] = sRow
		port[i] = pRow
	}

	// Stitch outer hull shell on starboard and port sides with outward normals.
	for i := range nSt - 1 {
		for j := range nProf {
			// Starboard (+X outward): (i,j) -> (i,j+1) -> (i+1,j+1) -> (i+1,j)
			hullB.addQuadFlat(stbd[i][j], stbd[i][j+1], stbd[i+1][j+1], stbd[i+1][j], 0.4, 0.4)
			// Port (-X outward): (i,j) -> (i+1,j) -> (i+1,j+1) -> (i,j+1)
			hullB.addQuadFlat(port[i][j], port[i+1][j], port[i+1][j+1], port[i][j+1], 0.4, 0.4)
		}
	}

	// Close stern transom (-Z) if stern station has non-trivial beam.
	if stations[0].halfBeam > 0.02 {
		for j := range nProf {
			hullB.addQuadFlat(port[0][j], port[0][j+1], stbd[0][j+1], stbd[0][j], 0.5, 0.5)
		}
	}
	// Close bow stem (+Z) if bow station has non-trivial beam.
	last := nSt - 1
	if stations[last].halfBeam > 0.02 {
		for j := range nProf {
			hullB.addQuadFlat(stbd[last][j], stbd[last][j+1], port[last][j+1], port[last][j], 0.5, 0.5)
		}
	}

	// Deck surface with recessed cockpit well between cockpitZ0 and cockpitZ1.
	if deckB == nil {
		return
	}
	hasCockpit := cockpitZ1 > cockpitZ0 && cockpitHalfW > 0.04 && cockpitDepth > 0.04
	for i := range nSt - 1 {
		s0, s1 := stations[i], stations[i+1]
		zMid := 0.5 * (s0.z + s1.z)
		pL0, pR0 := port[i][nProf], stbd[i][nProf]
		pL1, pR1 := port[i+1][nProf], stbd[i+1][nProf]

		inCockpit := hasCockpit && zMid >= cockpitZ0 && zMid <= cockpitZ1 &&
			s0.halfBeam > cockpitHalfW*1.12 && s1.halfBeam > cockpitHalfW*1.12
		if !inCockpit {
			// Full crowned deck panel
			crown0 := math.Min(s0.halfBeam*0.07, 0.09)
			crown1 := math.Min(s1.halfBeam*0.07, 0.09)
			c0 := mslbcVec(cx, s0.ySheer+crown0, s0.z)
			c1 := mslbcVec(cx, s1.ySheer+crown1, s1.z)
			deckB.addQuadFlat(pL0, pL1, c1, c0, 0.5, 0.5)
			deckB.addQuadFlat(c0, c1, pR1, pR0, 0.5, 0.5)
			continue
		}

		// Side decks + cockpit interior walls + recessed cockpit sole
		cw0 := math.Min(cockpitHalfW, s0.halfBeam*0.72)
		cw1 := math.Min(cockpitHalfW, s1.halfBeam*0.72)
		inL0 := mslbcVec(cx-cw0, s0.ySheer, s0.z)
		inL1 := mslbcVec(cx-cw1, s1.ySheer, s1.z)
		inR0 := mslbcVec(cx+cw0, s0.ySheer, s0.z)
		inR1 := mslbcVec(cx+cw1, s1.ySheer, s1.z)

		soleY0 := math.Max(s0.yKeel+0.08, s0.ySheer-cockpitDepth)
		soleY1 := math.Max(s1.yKeel+0.08, s1.ySheer-cockpitDepth)
		botL0 := mslbcVec(cx-cw0*0.88, soleY0, s0.z)
		botL1 := mslbcVec(cx-cw1*0.88, soleY1, s1.z)
		botR0 := mslbcVec(cx+cw0*0.88, soleY0, s0.z)
		botR1 := mslbcVec(cx+cw1*0.88, soleY1, s1.z)

		// Port & starboard side decks (+Y)
		deckB.addQuadFlat(pL0, pL1, inL1, inL0, 0.5, 0.5)
		deckB.addQuadFlat(inR0, inR1, pR1, pR0, 0.5, 0.5)
		// Cockpit inner walls
		hullB.addQuadFlat(inL0, inL1, botL1, botL0, 0.5, 0.5)
		hullB.addQuadFlat(botR0, botR1, inR1, inR0, 0.5, 0.5)
		// Cockpit sole (+Y)
		deckB.addQuadFlat(botL0, botL1, botR1, botR0, 0.5, 0.5)
	}

	// Close fore and aft cockpit bulkheads so the well is sealed.
	if hasCockpit {
		// Find first and last station indices inside cockpit.
		firstIn, lastIn := -1, -1
		for i := range nSt - 1 {
			s0, s1 := stations[i], stations[i+1]
			zMid := 0.5 * (s0.z + s1.z)
			if zMid >= cockpitZ0 && zMid <= cockpitZ1 &&
				s0.halfBeam > cockpitHalfW*1.12 && s1.halfBeam > cockpitHalfW*1.12 {
				if firstIn < 0 {
					firstIn = i
				}
				lastIn = i + 1
			}
		}
		if firstIn >= 0 && lastIn > firstIn {
			sf := stations[firstIn]
			cw := math.Min(cockpitHalfW, sf.halfBeam*0.72)
			soleY := math.Max(sf.yKeel+0.08, sf.ySheer-cockpitDepth)
			hullB.addQuadFlat(
				mslbcVec(cx-cw, sf.ySheer, sf.z),
				mslbcVec(cx-cw*0.88, soleY, sf.z),
				mslbcVec(cx+cw*0.88, soleY, sf.z),
				mslbcVec(cx+cw, sf.ySheer, sf.z),
				0.5, 0.5,
			)
			sl := stations[lastIn]
			cw = math.Min(cockpitHalfW, sl.halfBeam*0.72)
			soleY = math.Max(sl.yKeel+0.08, sl.ySheer-cockpitDepth)
			hullB.addQuadFlat(
				mslbcVec(cx+cw, sl.ySheer, sl.z),
				mslbcVec(cx+cw*0.88, soleY, sl.z),
				mslbcVec(cx-cw*0.88, soleY, sl.z),
				mslbcVec(cx-cw, sl.ySheer, sl.z),
				0.5, 0.5,
			)
		}
	}
}

// mslbcAddBillowedSail builds a double-sided wind-filled curved cloth sail defined by 4 corners:
// tack (bottom-luff), clew (bottom-leech), peak (top-leech), throat (top-luff).
// For triangular sails, pass peak == throat (or nearly coincident).
// billowDir is the lateral wind-fill vector (typically +X or -X scaled by sail billow depth).
func mslbcAddBillowedSail(b *mslbcMeshBuilder, tack, clew, peak, throat math3d.Vec3, billowDepth, windSign, rippleAmp, ripplePhase float64, nu, nv int) {
	if nu < 2 || nv < 2 {
		return
	}
	grid := make([][]math3d.Vec3, nv+1)
	for j := 0; j <= nv; j++ {
		v := float64(j) / float64(nv) // 0 along foot, 1 along head
		row := make([]math3d.Vec3, nu+1)
		for i := 0; i <= nu; i++ {
			u := float64(i) / float64(nu) // 0 along luff, 1 along leech
			// Bilinear interpolation of corners.
			bot := mslbcLerp(tack, clew, u)
			top := mslbcLerp(throat, peak, u)
			p := mslbcLerp(bot, top, v)

			// Aerodynamic camber envelope: max draft near u = 0.38, smooth zero at edges.
			uShape := math.Sin(math.Pi * math.Pow(u, 0.82))
			vShape := math.Sin(math.Pi * v)
			camber := billowDepth * uShape * (0.28 + 0.72*vShape)
			ripple := rippleAmp * math.Sin(v*math.Pi*4.0+ripplePhase) * uShape * vShape
			p.X += float32(windSign * (camber + ripple))
			row[i] = p
		}
		grid[j] = row
	}

	// Compute smooth vertex normals for the sail surface.
	nrms := make([][]math3d.Vec3, nv+1)
	for j := 0; j <= nv; j++ {
		nRow := make([]math3d.Vec3, nu+1)
		for i := 0; i <= nu; i++ {
			i0 := max(0, i-1)
			i1 := min(nu, i+1)
			j0 := max(0, j-1)
			j1 := min(nv, j+1)
			du := mslbcSub(grid[j][i1], grid[j][i0])
			dv := mslbcSub(grid[j1][i], grid[j0][i])
			n := mslbcCross(du, dv)
			if mslbcLen(n) < 1e-7 {
				n = math3d.Vec3{X: float32(windSign)}
			}
			nRow[i] = mslbcNormalize(n)
		}
		nrms[j] = nRow
	}

	// Emit front and back faces slightly separated by cloth thickness for clean two-sided shading.
	const halfThick = float32(0.009)
	frontID := make([][]uint32, nv+1)
	backID := make([][]uint32, nv+1)
	for j := 0; j <= nv; j++ {
		v := float64(j) / float64(nv)
		fRow := make([]uint32, nu+1)
		bRow := make([]uint32, nu+1)
		for i := 0; i <= nu; i++ {
			u := float64(i) / float64(nu)
			p := grid[j][i]
			n := nrms[j][i]
			negN := mslbcScale(n, -1)
			fRow[i] = b.addVertex(mslbcAdd(p, mslbcScale(n, halfThick)), n, u, v)
			bRow[i] = b.addVertex(mslbcAdd(p, mslbcScale(negN, halfThick)), negN, u, v)
		}
		frontID[j] = fRow
		backID[j] = bRow
	}

	for j := range nv {
		for i := range nu {
			fa, fb, fc, fd := frontID[j][i], frontID[j][i+1], frontID[j+1][i+1], frontID[j+1][i]
			b.idx = append(b.idx, fa, fb, fc, fa, fc, fd)
			ba, bb, bc, bd := backID[j][i], backID[j][i+1], backID[j+1][i+1], backID[j+1][i]
			b.idx = append(b.idx, ba, bc, bb, ba, bd, bc)
		}
	}
}

func mslbcBuild(opts mslbcOptions) (*scenemodel.Built, mslbcReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	var slots []mslbcSlot

	switch opts.Style {
	case "sloop":
		slots = mslbcBuildSloop(opts, rng)
	case "cutter":
		slots = mslbcBuildCutter(opts, rng)
	case "outrigger":
		slots = mslbcBuildOutrigger(opts, rng)
	default:
		return nil, mslbcReport{}, fmt.Errorf("gen mesh sailboatcraft: unsupported style %q", opts.Style)
	}

	// Ensure exact grounding at y = 0 across all submeshes.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.pos {
				sl.builder.pos[i].Y += shift
			}
		}
	}

	var (
		parts      []scenemodel.Part
		matNames   []string
		totalVerts int
		totalTris  int
	)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if sl.builder.empty() {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}

		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:        sl.spec.name,
				DoubleSided: sl.spec.name == "dacron_sail" || sl.spec.name == "fiberglass_hull" || sl.spec.name == "tanbark_canvas", // seen from both sides
				BaseColor:   sl.spec.color,
				Roughness:   float32(sl.spec.roughness),
				Metallic:    float32(sl.spec.metallic),
				Emissive:    sl.spec.emissive,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mslbcCleanZero(bMin[axis])
		bMax[axis] = mslbcCleanZero(bMax[axis])
	}

	nodeName := "sailboat_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mslbcReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mslbcReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Sail:      opts.Sail,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// mslbcBuildSloop builds a modern coastal sloop yacht: sleek white fiberglass hull,
// navy bootstripe & deep fin keel with ballast bulb, spade rudder, teak deck & cockpit well,
// cabin coachroof with tinted ports, stainless bow pulpit/stanchions/helm wheel,
// stepped mast with double spreaders, and wind-billowed Bermudan mainsail & genoa jib.
func mslbcBuildSloop(opts mslbcOptions, rng *rand.Rand) []mslbcSlot {
	hull := &mslbcMeshBuilder{}
	navy := &mslbcMeshBuilder{}
	teak := &mslbcMeshBuilder{}
	steel := &mslbcMeshBuilder{}
	glass := &mslbcMeshBuilder{}
	sail := &mslbcMeshBuilder{}

	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5
	halfD := D * 0.5

	// Vertical budget: keel at y=0, hull bottom around 0.12*H..0.16*H, deck sheer ~0.24*H, masthead at H.
	keelDepth := math.Min(H*0.14, D*0.16)
	hullDepth := math.Min(H*0.12, math.Max(W*0.36, 0.55))
	deckBaseY := keelDepth + hullDepth

	// 1. Lofted modern yacht hull (15 stations, stern -halfD to bow +halfD).
	const nSt = 15
	stations := make([]mslbcHullStation, nSt)
	for i := range nSt {
		t := float64(i) / float64(nSt-1) // 0=stern, 1=bow
		z := -halfD + D*t
		// Sleek yacht beam profile: wide aft quarter, full midship, fine entry at bow.
		var beamFrac float64
		if t < 0.45 {
			u := t / 0.45
			beamFrac = 0.62 + 0.38*math.Sin(u*math.Pi*0.5)
		} else {
			u := (t - 0.45) / 0.55
			beamFrac = math.Pow(math.Cos(u*math.Pi*0.5), 0.78)
		}
		if i == nSt-1 {
			beamFrac = 0.015
		}
		// Subtle sheer line rising gently toward bow.
		sheerRise := hullDepth * (0.14*math.Pow(t, 2.2) + 0.05*math.Pow(1.0-t, 2.0))
		// Rocker keel curve lifting at bow and stern.
		rocker := hullDepth * (0.34*math.Pow(math.Max(0, 0.25-t)/0.25, 1.8) + 0.58*math.Pow(math.Max(0, t-0.68)/0.32, 2.0))
		stations[i] = mslbcHullStation{
			z:         z,
			yKeel:     keelDepth + rocker,
			ySheer:    deckBaseY + sheerRise,
			halfBeam:  halfW * beamFrac,
			bilgePow:  0.42,
			flareFrac: 0.22 * t,
		}
	}

	cockpitZ0 := -halfD * 0.86
	cockpitZ1 := -halfD * 0.22
	cockpitHalfW := halfW * 0.54
	cockpitDepth := hullDepth * 0.46
	mslbcAddLoftedHull(hull, teak, 0, stations, cockpitZ0, cockpitZ1, cockpitHalfW, cockpitDepth)

	// 2. Deep fin keel with torpedo ballast bulb grounded at y = 0, plus spade rudder aft.
	keelThick := math.Max(W*0.045, 0.05)
	bulbR := math.Max(keelThick*1.65, 0.075)
	navy.addFoilBlade(0, bulbR*0.9, keelDepth+hullDepth*0.25, -D*0.08, D*0.14, -D*0.04, D*0.10, keelThick)
	// Torpedo ballast bulb along Z at bottom of keel (bottom at y = 0).
	navy.addSphere(0, bulbR, D*0.03, bulbR*1.05, bulbR, D*0.11, 8, 12)

	// Balanced spade rudder aft.
	rudderZ0 := -halfD * 0.84
	rudderZ1 := -halfD * 0.66
	navy.addFoilBlade(0, keelDepth*0.22, keelDepth+hullDepth*0.42, rudderZ0, rudderZ1, rudderZ0+D*0.02, rudderZ1-D*0.02, keelThick*0.65)

	// Navy waterline bootstripe and sheer accent stripe along both sides.
	stripeR := math.Max(W*0.012, 0.014)
	for _, side := range []float64{-1, 1} {
		for i := range nSt - 1 {
			s0, s1 := stations[i], stations[i+1]
			p0 := mslbcVec(side*(s0.halfBeam*0.995+stripeR*0.3), s0.ySheer-hullDepth*0.12, s0.z)
			p1 := mslbcVec(side*(s1.halfBeam*0.995+stripeR*0.3), s1.ySheer-hullDepth*0.12, s1.z)
			navy.addTubeSegment(p0, p1, stripeR, stripeR, 6)
		}
	}

	// 3. Raised fiberglass cabin coachroof with tinted wraparound side ports & deck hatch.
	cabinZ0 := -halfD * 0.16
	cabinZ1 := halfD * 0.44
	cabinW := halfW * 0.62
	cabinH := math.Min(hullDepth*0.58, H*0.065)
	cabinBaseY := deckBaseY + hullDepth*0.04
	hull.addBox(-cabinW, cabinBaseY, cabinZ0, cabinW, cabinBaseY+cabinH*0.75, cabinZ1)
	hull.addBox(-cabinW*0.86, cabinBaseY+cabinH*0.75, cabinZ0+D*0.03, cabinW*0.86, cabinBaseY+cabinH, cabinZ1-D*0.04)

	// Tinted acrylic side ports (port & starboard) and forward translucent hatch.
	portH := cabinH * 0.42
	portY0 := cabinBaseY + cabinH*0.22
	for _, side := range []float64{-1, 1} {
		x0 := side * cabinW
		x1 := side * (cabinW + 0.02)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		glass.addBox(x0, portY0, cabinZ0+D*0.05, x1, portY0+portH, cabinZ1-D*0.07)
	}
	// Forward tinted deck hatch and companionway sliding hatch.
	hatchJitter := (rng.Float64() - 0.5) * 0.03
	glass.addBox(-cabinW*0.36, cabinBaseY+cabinH, cabinZ1-D*0.16+hatchJitter, cabinW*0.36, cabinBaseY+cabinH+0.05, cabinZ1-D*0.05+hatchJitter)
	glass.addBox(-cabinW*0.32, cabinBaseY+cabinH*0.45, cabinZ0-0.02, cabinW*0.32, cabinBaseY+cabinH*0.96, cabinZ0+D*0.08)

	// 4. Cockpit teak benches, helm pedestal, spoked stainless helm wheel & winches.
	soleY := deckBaseY - cockpitDepth
	benchH := cockpitDepth * 0.48
	benchW := cockpitHalfW * 0.34
	for _, side := range []float64{-1, 1} {
		bx0 := side * (cockpitHalfW*0.86 - benchW)
		bx1 := side * (cockpitHalfW * 0.86)
		if bx0 > bx1 {
			bx0, bx1 = bx1, bx0
		}
		teak.addBox(bx0, soleY+benchH-0.05, cockpitZ0+D*0.05, bx1, soleY+benchH, cockpitZ1-D*0.03)
		// Cockpit sheet winch on coaming
		wx := side * (cockpitHalfW + (halfW*0.86-cockpitHalfW)*0.45)
		steel.addCylinderY(wx, cockpitZ0+D*0.18, deckBaseY, deckBaseY+0.13, 0.065, 0.058, 10)
	}
	// Helm pedestal & spoked wheel
	helmZ := cockpitZ0 + D*0.11
	pedH := cockpitDepth*0.85 + 0.24
	steel.addCylinderY(0, helmZ, soleY, soleY+pedH, 0.075, 0.065, 10)
	wheelR := math.Min(cockpitHalfW*0.62, 0.44)
	steel.addHelmWheel(0, soleY+pedH, helmZ-0.09, wheelR, 6)

	// 5. Stainless bow pulpit, stern pushpit, stanchions & lifelines.
	railH := math.Min(hullDepth*0.68, 0.56)
	railR := math.Max(W*0.008, 0.011)
	// Bow pulpit V-rails
	bowZ := halfD * 0.96
	bowY := stations[nSt-1].ySheer
	pulpitTop := mslbcVec(0, bowY+railH, bowZ+D*0.025)
	for _, side := range []float64{-1, 1} {
		stIdx := nSt - 3
		s := stations[stIdx]
		baseP := mslbcVec(side*s.halfBeam*0.88, s.ySheer, s.z)
		topP := mslbcVec(side*s.halfBeam*0.86, s.ySheer+railH, s.z)
		steel.addTubeSegment(baseP, topP, railR, railR, 6)
		steel.addTubeSegment(topP, pulpitTop, railR, railR, 6)
		// Forward stem post
		steel.addTubeSegment(mslbcVec(0, bowY, bowZ-D*0.02), pulpitTop, railR, railR, 6)

		// Side stanchions & upper lifeline back to stern pushpit.
		prevTop := topP
		for _, idx := range []int{nSt - 5, nSt - 8, nSt - 11, 1} {
			st := stations[idx]
			bPt := mslbcVec(side*st.halfBeam*0.92, st.ySheer, st.z)
			tPt := mslbcVec(side*st.halfBeam*0.90, st.ySheer+railH*0.92, st.z)
			steel.addTubeSegment(bPt, tPt, railR*0.9, railR*0.85, 6)
			steel.addTubeSegment(prevTop, tPt, railR*0.55, railR*0.55, 5)
			prevTop = tPt
		}
		// Stern pushpit corner return
		st0 := stations[0]
		sternTop := mslbcVec(side*st0.halfBeam*0.72, st0.ySheer+railH*0.92, st0.z)
		steel.addTubeSegment(mslbcVec(side*st0.halfBeam*0.72, st0.ySheer, st0.z), sternTop, railR, railR, 6)
		steel.addTubeSegment(prevTop, sternTop, railR, railR, 6)
	}

	// 6. Tapered mast stepped on coachroof, double swept spreaders, boom, standing shrouds & stays.
	mastZ := D * 0.07
	mastBaseY := cabinBaseY + cabinH*0.95
	mastTopY := H
	mastR0 := math.Max(W*0.032, 0.05)
	mastR1 := mastR0 * 0.52
	steel.addCylinderY(0, mastZ, mastBaseY, mastTopY, mastR0, mastR1, 12)
	// Masthead cap & wind vane
	steel.addSphere(0, mastTopY, mastZ, mastR1*1.35, mastR1*1.35, mastR1*1.35, 6, 8)

	// Boom extending aft from gooseneck
	boomY := mastBaseY + (mastTopY-mastBaseY)*0.09
	boomEndZ := -halfD * 0.72
	boomR := mastR0 * 0.72
	steel.addTubeSegment(mslbcVec(0, boomY, mastZ), mslbcVec(0, boomY+0.04, boomEndZ), boomR, boomR*0.75, 10)
	// Boom vang diagonal strut
	steel.addTubeSegment(mslbcVec(0, mastBaseY+0.05, mastZ-mastR0), mslbcVec(0, boomY, mastZ-D*0.14), boomR*0.42, boomR*0.38, 6)

	// Two pairs of swept spreaders + standing shrouds.
	shroudR := math.Max(W*0.0045, 0.007)
	spreaderFrac := []float64{0.38, 0.68}
	spreaderSpan := []float64{halfW * 0.56, halfW * 0.38}
	chainZ := mastZ - D*0.02
	chainY := deckBaseY + hullDepth*0.06
	for _, side := range []float64{-1, 1} {
		chainPt := mslbcVec(side*halfW*0.90, chainY, chainZ)
		sp0 := mslbcVec(side*spreaderSpan[0], mastBaseY+(mastTopY-mastBaseY)*spreaderFrac[0], mastZ-D*0.025)
		sp1 := mslbcVec(side*spreaderSpan[1], mastBaseY+(mastTopY-mastBaseY)*spreaderFrac[1], mastZ-D*0.025)
		mastPt0 := mslbcVec(0, float64(sp0.Y), mastZ)
		mastPt1 := mslbcVec(0, float64(sp1.Y), mastZ)
		steel.addTubeSegment(mastPt0, sp0, mastR0*0.35, mastR0*0.22, 6)
		steel.addTubeSegment(mastPt1, sp1, mastR0*0.30, mastR0*0.18, 6)
		// Cap shroud chainplate -> spreader0 -> spreader1 -> masthead
		steel.addTubeSegment(chainPt, sp0, shroudR, shroudR, 5)
		steel.addTubeSegment(sp0, sp1, shroudR, shroudR, 5)
		steel.addTubeSegment(sp1, mslbcVec(0, mastTopY-0.08, mastZ), shroudR, shroudR, 5)
		// Lower shroud
		steel.addTubeSegment(mslbcVec(side*halfW*0.86, chainY, chainZ+D*0.04), mastPt0, shroudR*0.9, shroudR*0.9, 5)
	}
	// Forestay (masthead -> bow stem) & backstay (masthead -> stern)
	bowStayPt := mslbcVec(0, bowY+0.04, bowZ-D*0.02)
	sternStayPt := mslbcVec(0, stations[0].ySheer+0.04, -halfD+D*0.02)
	steel.addTubeSegment(mslbcVec(0, mastTopY-0.06, mastZ+mastR1), bowStayPt, shroudR, shroudR, 5)
	steel.addTubeSegment(mslbcVec(0, mastTopY-0.06, mastZ-mastR1), sternStayPt, shroudR, shroudR, 5)

	// 7. Wind-billowed Bermudan mainsail & genoa jib foresail modulated by opts.Sail.
	windSign := 1.0
	if rng.Intn(2) == 1 {
		windSign = -1.0
	}
	ripplePhase := rng.Float64() * 2.0 * math.Pi
	mainChord := mastZ - boomEndZ
	mainBillow := mainChord * (0.015 + 0.19*opts.Sail)
	rippleAmp := mainChord * (0.004 + 0.012*opts.Sail)

	mainTack := mslbcVec(0, boomY+boomR*0.8, mastZ-mastR0*1.1)
	mainClew := mslbcVec(0, boomY+0.06, boomEndZ+0.05)
	mainHead := mslbcVec(0, mastTopY-0.12, mastZ-mastR1*1.1)
	mainHeadAft := mslbcVec(0, mastTopY-0.14, mastZ-mastR1*1.1-mainChord*0.05)
	mslbcAddBillowedSail(sail, mainTack, mainClew, mainHeadAft, mainHead, mainBillow, windSign, rippleAmp, ripplePhase, 12, 16)

	// Genoa jib foresail along forestay
	jibChord := (bowZ - mastZ) * 1.12
	jibBillow := jibChord * (0.018 + 0.21*opts.Sail)
	jibTack := mslbcVec(0, bowY+0.12, bowZ-D*0.04)
	jibClew := mslbcVec(windSign*halfW*0.32*(0.3+0.7*opts.Sail), deckBaseY+hullDepth*0.32, mastZ-D*0.08)
	jibHead := mslbcVec(0, mastTopY-0.16, mastZ+mastR1*1.1)
	jibHeadBack := mslbcVec(0, mastTopY-0.20, mastZ+mastR1*1.1-jibChord*0.03)
	mslbcAddBillowedSail(sail, jibTack, jibClew, jibHeadBack, jibHead, jibBillow, windSign, rippleAmp*0.9, ripplePhase+1.4, 10, 14)

	return []mslbcSlot{
		{
			spec: mslbcMatSpec{
				name:      "fiberglass_hull",
				color:     math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.96, W: 1},
				roughness: 0.18,
				metallic:  0.02,
			},
			builder: hull,
		},
		{
			spec: mslbcMatSpec{
				name:      "bootstripe_navy",
				color:     math3d.Vec4{X: 0.08, Y: 0.16, Z: 0.30, W: 1},
				roughness: 0.24,
				metallic:  0.05,
			},
			builder: navy,
		},
		{
			spec: mslbcMatSpec{
				name:      "teak_deck",
				color:     math3d.Vec4{X: 0.56, Y: 0.37, Z: 0.20, W: 1},
				roughness: 0.62,
				metallic:  0.0,
			},
			builder: teak,
		},
		{
			spec: mslbcMatSpec{
				name:      "stainless_rigging",
				color:     math3d.Vec4{X: 0.82, Y: 0.85, Z: 0.88, W: 1},
				roughness: 0.22,
				metallic:  0.90,
			},
			builder: steel,
		},
		{
			spec: mslbcMatSpec{
				name:      "tinted_glass",
				color:     math3d.Vec4{X: 0.06, Y: 0.12, Z: 0.18, W: 1},
				roughness: 0.08,
				metallic:  0.15,
			},
			builder: glass,
		},
		{
			spec: mslbcMatSpec{
				name:      "dacron_sail",
				color:     math3d.Vec4{X: 0.96, Y: 0.95, Z: 0.91, W: 1},
				roughness: 0.72,
				metallic:  0.0,
			},
			builder: sail,
		},
	}
}

// mslbcBuildCutter builds a classic gaff-rigged wooden cutter: varnished timber hull
// with copper-red full-length long keel & keel-hung rudder, weathered teak deck,
// wooden cabin trunk with brass portholes, cockpit well with curved tiller,
// long projecting bowsprit, spruce mast & angled gaff spar, and tanbark canvas sails.
func mslbcBuildCutter(opts mslbcOptions, rng *rand.Rand) []mslbcSlot {
	timber := &mslbcMeshBuilder{}
	teak := &mslbcMeshBuilder{}
	copper := &mslbcMeshBuilder{}
	spruce := &mslbcMeshBuilder{}
	brass := &mslbcMeshBuilder{}
	canvas := &mslbcMeshBuilder{}

	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfW := W * 0.5
	// Reserve 18% of D forward for the projecting bowsprit so overall Z fits nicely near D.
	hullLen := D * 0.82
	hullSternZ := -D * 0.5
	hullBowZ := hullSternZ + hullLen
	bowspritTipZ := D * 0.5

	keelDepth := math.Min(H*0.13, hullLen*0.17)
	hullDepth := math.Min(H*0.13, math.Max(W*0.38, 0.58))
	deckBaseY := keelDepth + hullDepth

	// 1. Full-bodied classic wooden hull (15 stations).
	const nSt = 15
	stations := make([]mslbcHullStation, nSt)
	for i := range nSt {
		t := float64(i) / float64(nSt-1)
		z := hullSternZ + hullLen*t
		// Classic cutter hull: fuller amidships, graceful wineglass taper aft, plumb-ish bow.
		var beamFrac float64
		if t < 0.48 {
			u := t / 0.48
			beamFrac = 0.52 + 0.48*math.Sin(u*math.Pi*0.5)
		} else {
			u := (t - 0.48) / 0.52
			beamFrac = math.Pow(math.Cos(u*math.Pi*0.5), 0.72)
		}
		if i == nSt-1 {
			beamFrac = 0.02
		}
		// Pronounced classic sheer curve (higher bow and slightly lifted stern).
		sheerRise := hullDepth * (0.24*math.Pow(t, 2.0) + 0.12*math.Pow(1.0-t, 2.2))
		rocker := hullDepth * (0.22*math.Pow(math.Max(0, 0.22-t)/0.22, 1.6) + 0.45*math.Pow(math.Max(0, t-0.74)/0.26, 2.0))
		stations[i] = mslbcHullStation{
			z:         z,
			yKeel:     keelDepth + rocker,
			ySheer:    deckBaseY + sheerRise,
			halfBeam:  halfW * beamFrac,
			bilgePow:  0.54,
			flareFrac: 0.16 * t,
		}
	}

	cockpitZ0 := hullSternZ + hullLen*0.09
	cockpitZ1 := hullSternZ + hullLen*0.36
	cockpitHalfW := halfW * 0.48
	cockpitDepth := hullDepth * 0.48
	mslbcAddLoftedHull(timber, teak, 0, stations, cockpitZ0, cockpitZ1, cockpitHalfW, cockpitDepth)

	// Raised wooden bulwark rail & heavy rub-strake along gunwales.
	bulwarkR := math.Max(W*0.022, 0.032)
	for _, side := range []float64{-1, 1} {
		for i := range nSt - 1 {
			s0, s1 := stations[i], stations[i+1]
			// Bulwark caprail
			timber.addTubeSegment(
				mslbcVec(side*s0.halfBeam*0.97, s0.ySheer+bulwarkR*1.6, s0.z),
				mslbcVec(side*s1.halfBeam*0.97, s1.ySheer+bulwarkR*1.6, s1.z),
				bulwarkR, bulwarkR, 6,
			)
			// Exterior rub-strake
			teak.addTubeSegment(
				mslbcVec(side*(s0.halfBeam+bulwarkR*0.4), s0.ySheer-hullDepth*0.14, s0.z),
				mslbcVec(side*(s1.halfBeam+bulwarkR*0.4), s1.ySheer-hullDepth*0.14, s1.z),
				bulwarkR*0.65, bulwarkR*0.65, 6,
			)
		}
	}

	// 2. Full-length traditional copper-red long keel grounded at y = 0 + keel-hung rudder blade.
	keelHalfT := math.Max(W*0.06, 0.065)
	copper.addFoilBlade(0, 0, keelDepth+hullDepth*0.30, hullSternZ+hullLen*0.24, hullSternZ+hullLen*0.80, hullSternZ+hullLen*0.26, hullSternZ+hullLen*0.72, keelHalfT)
	// Keel-hung rudder blade behind sternpost
	copper.addFoilBlade(0, keelDepth*0.08, keelDepth+hullDepth*0.52, hullSternZ+hullLen*0.06, hullSternZ+hullLen*0.23, hullSternZ+hullLen*0.08, hullSternZ+hullLen*0.23, keelHalfT*0.72)

	// 3. Classic wooden cabin trunk with brass-rimmed portholes & skylight hatch.
	cabinZ0 := hullSternZ + hullLen*0.38
	cabinZ1 := hullSternZ + hullLen*0.70
	cabinW := halfW * 0.56
	cabinH := math.Min(hullDepth*0.54, H*0.062)
	cabinBaseY := deckBaseY + hullDepth*0.04
	timber.addBox(-cabinW, cabinBaseY, cabinZ0, cabinW, cabinBaseY+cabinH*0.82, cabinZ1)
	teak.addBox(-cabinW*1.04, cabinBaseY+cabinH*0.82, cabinZ0-0.03, cabinW*1.04, cabinBaseY+cabinH, cabinZ1+0.03)
	// Skylight hatch on cabin roof
	teak.addBox(-cabinW*0.38, cabinBaseY+cabinH, cabinZ0+hullLen*0.10, cabinW*0.38, cabinBaseY+cabinH+0.11, cabinZ1-hullLen*0.08)

	// Round brass portholes along cabin sides (3 per side).
	portR := math.Min(cabinH*0.24, 0.09)
	for _, side := range []float64{-1, 1} {
		for k := range 3 {
			pz := cabinZ0 + (cabinZ1-cabinZ0)*(0.22+0.28*float64(k))
			py := cabinBaseY + cabinH*0.44
			brass.addSphere(side*(cabinW+0.01), py, pz, 0.025, portR, portR, 6, 10)
		}
	}

	// 4. Cockpit benches & carved wooden tiller arm connected to rudder post.
	soleY := deckBaseY - cockpitDepth
	benchH := cockpitDepth * 0.48
	benchW := cockpitHalfW * 0.34
	for _, side := range []float64{-1, 1} {
		bx0 := side * (cockpitHalfW*0.86 - benchW)
		bx1 := side * (cockpitHalfW * 0.86)
		if bx0 > bx1 {
			bx0, bx1 = bx1, bx0
		}
		teak.addBox(bx0, soleY+benchH-0.05, cockpitZ0+hullLen*0.04, bx1, soleY+benchH, cockpitZ1-hullLen*0.03)
	}
	// Rudder post & curved tiller
	rudPostZ := cockpitZ0 + hullLen*0.03
	teak.addCylinderY(0, rudPostZ, soleY, deckBaseY+0.18, 0.055, 0.05, 8)
	tillerYaw := (rng.Float64() - 0.5) * 0.14
	teak.addTubeSegment(
		mslbcVec(0, deckBaseY+0.14, rudPostZ),
		mslbcVec(tillerYaw, deckBaseY+0.22, cockpitZ0+hullLen*0.19),
		0.036, 0.024, 8,
	)

	// 5. Long projecting wooden bowsprit with dolphin striker & bobstay.
	bowSheerY := stations[nSt-1].ySheer
	spritBase := mslbcVec(0, bowSheerY+0.06, hullBowZ-hullLen*0.12)
	spritTip := mslbcVec(0, bowSheerY+0.26, bowspritTipZ)
	spritR := math.Max(W*0.032, 0.046)
	spruce.addTubeSegment(spritBase, spritTip, spritR, spritR*0.62, 10)
	// Bobstay under bowsprit to lower stem
	stemLow := mslbcVec(0, keelDepth+hullDepth*0.35, hullBowZ-hullLen*0.05)
	brass.addTubeSegment(spritTip, stemLow, 0.011, 0.011, 5)
	// Bowsprit whiskers to port & starboard bow cheeks
	for _, side := range []float64{-1, 1} {
		cheek := mslbcVec(side*stations[nSt-3].halfBeam*0.92, stations[nSt-3].ySheer, stations[nSt-3].z)
		brass.addTubeSegment(spritTip, cheek, 0.009, 0.009, 5)
	}

	// 6. Heavy stepped spruce mast, crosstrees, wooden hoops, boom & angled gaff spar.
	mastZ := hullSternZ + hullLen*0.62
	mastBaseY := cabinBaseY + cabinH*0.92
	mastTopY := H
	mastR0 := math.Max(W*0.040, 0.060)
	mastR1 := mastR0 * 0.56
	spruce.addCylinderY(0, mastZ, mastBaseY, mastTopY, mastR0, mastR1, 12)
	// Brass masthead truck finial
	brass.addSphere(0, mastTopY, mastZ, mastR1*1.45, mastR1*1.1, mastR1*1.45, 6, 10)

	// Boom & angled gaff spar
	boomY := mastBaseY + (mastTopY-mastBaseY)*0.11
	boomEndZ := hullSternZ + hullLen*0.04
	boomR := mastR0 * 0.74
	spruce.addTubeSegment(mslbcVec(0, boomY, mastZ), mslbcVec(0, boomY+0.08, boomEndZ), boomR, boomR*0.72, 10)

	gaffThroatY := mastBaseY + (mastTopY-mastBaseY)*0.56
	gaffPeakY := mastBaseY + (mastTopY-mastBaseY)*0.86
	gaffPeakZ := boomEndZ + (mastZ-boomEndZ)*0.24
	spruce.addTubeSegment(mslbcVec(0, gaffThroatY, mastZ-mastR0*0.6), mslbcVec(0, gaffPeakY, gaffPeakZ), boomR*0.68, boomR*0.48, 8)

	// Brass/wood mast hoops along luff
	for k := range 6 {
		hy := boomY + (gaffThroatY-boomY)*(float64(k)+0.5)/6.0
		brass.addCylinderY(0, mastZ, hy-0.018, hy+0.018, mastR0*1.14, mastR0*1.14, 10)
	}

	// Single wooden crosstrees + standing shrouds & stays.
	shroudR := math.Max(W*0.0055, 0.008)
	crossY := mastBaseY + (mastTopY-mastBaseY)*0.66
	for _, side := range []float64{-1, 1} {
		crossTip := mslbcVec(side*halfW*0.50, crossY, mastZ)
		spruce.addTubeSegment(mslbcVec(0, crossY, mastZ), crossTip, mastR0*0.32, mastR0*0.22, 6)
		// Twin shrouds to wooden chainplates
		for _, dz := range []float64{-hullLen * 0.03, hullLen * 0.03} {
			cp := mslbcVec(side*halfW*0.93, deckBaseY+hullDepth*0.05, mastZ+dz)
			brass.addTubeSegment(cp, crossTip, shroudR, shroudR, 5)
		}
		brass.addTubeSegment(crossTip, mslbcVec(0, mastTopY-0.12, mastZ), shroudR, shroudR, 5)
	}
	// Inner forestay (stem -> crosstrees), outer jibstay (bowsprit tip -> masthead), peak halyard & backstay.
	stemTop := mslbcVec(0, bowSheerY+0.05, hullBowZ-hullLen*0.03)
	brass.addTubeSegment(stemTop, mslbcVec(0, crossY+0.15, mastZ+mastR0*0.8), shroudR, shroudR, 5)
	brass.addTubeSegment(spritTip, mslbcVec(0, mastTopY-0.08, mastZ+mastR1), shroudR, shroudR, 5)
	brass.addTubeSegment(mslbcVec(0, mastTopY-0.08, mastZ-mastR1), mslbcVec(0, gaffPeakY, gaffPeakZ), shroudR*0.85, shroudR*0.85, 5)
	brass.addTubeSegment(mslbcVec(0, mastTopY-0.08, mastZ-mastR1), mslbcVec(0, stations[0].ySheer+0.08, hullSternZ+hullLen*0.03), shroudR, shroudR, 5)

	// 7. Three tanbark canvas sails: four-sided gaff mainsail, inner staysail, and outer jib.
	windSign := 1.0
	if rng.Intn(2) == 1 {
		windSign = -1.0
	}
	ripplePhase := rng.Float64() * 2.0 * math.Pi
	mainChord := mastZ - boomEndZ
	mainBillow := mainChord * (0.016 + 0.20*opts.Sail)
	rippleAmp := mainChord * (0.005 + 0.014*opts.Sail)

	// Quadrilateral gaff mainsail
	mslbcAddBillowedSail(
		canvas,
		mslbcVec(0, boomY+boomR*0.8, mastZ-mastR0*1.15),
		mslbcVec(0, boomY+0.10, boomEndZ+0.08),
		mslbcVec(0, gaffPeakY-0.05, gaffPeakZ+0.06),
		mslbcVec(0, gaffThroatY-0.05, mastZ-mastR0*1.15),
		mainBillow, windSign, rippleAmp, ripplePhase, 12, 14,
	)

	// Inner staysail
	stayChord := (hullBowZ - mastZ) * 0.95
	stayBillow := stayChord * (0.015 + 0.18*opts.Sail)
	mslbcAddBillowedSail(
		canvas,
		mslbcVec(0, bowSheerY+0.16, hullBowZ-hullLen*0.05),
		mslbcVec(windSign*halfW*0.26*(0.3+0.7*opts.Sail), deckBaseY+hullDepth*0.36, mastZ+hullLen*0.03),
		mslbcVec(0, crossY+0.06, mastZ+mastR0*0.95-stayChord*0.03),
		mslbcVec(0, crossY+0.10, mastZ+mastR0*0.95),
		stayBillow, windSign, rippleAmp*0.8, ripplePhase+0.9, 9, 12,
	)

	// Outer jib flying to bowsprit tip
	jibChord := (bowspritTipZ - mastZ) * 0.96
	jibBillow := jibChord * (0.018 + 0.21*opts.Sail)
	mslbcAddBillowedSail(
		canvas,
		mslbcVec(0, bowSheerY+0.30, bowspritTipZ-0.08),
		mslbcVec(windSign*halfW*0.34*(0.3+0.7*opts.Sail), deckBaseY+hullDepth*0.52, hullBowZ-hullLen*0.18),
		mslbcVec(0, mastTopY-0.18, mastZ+mastR1*1.1-jibChord*0.03),
		mslbcVec(0, mastTopY-0.14, mastZ+mastR1*1.1),
		jibBillow, windSign, rippleAmp*0.85, ripplePhase+2.1, 9, 13,
	)

	return []mslbcSlot{
		{
			spec: mslbcMatSpec{
				name:      "varnished_timber",
				color:     math3d.Vec4{X: 0.42, Y: 0.21, Z: 0.10, W: 1},
				roughness: 0.36,
				metallic:  0.0,
			},
			builder: timber,
		},
		{
			spec: mslbcMatSpec{
				name:      "weathered_teak",
				color:     math3d.Vec4{X: 0.52, Y: 0.40, Z: 0.26, W: 1},
				roughness: 0.74,
				metallic:  0.0,
			},
			builder: teak,
		},
		{
			spec: mslbcMatSpec{
				name:      "copper_antifouling",
				color:     math3d.Vec4{X: 0.45, Y: 0.16, Z: 0.12, W: 1},
				roughness: 0.58,
				metallic:  0.18,
			},
			builder: copper,
		},
		{
			spec: mslbcMatSpec{
				name:      "spruce_spars",
				color:     math3d.Vec4{X: 0.68, Y: 0.48, Z: 0.24, W: 1},
				roughness: 0.48,
				metallic:  0.0,
			},
			builder: spruce,
		},
		{
			spec: mslbcMatSpec{
				name:      "brass_rigging",
				color:     math3d.Vec4{X: 0.68, Y: 0.54, Z: 0.26, W: 1},
				roughness: 0.34,
				metallic:  0.72,
			},
			builder: brass,
		},
		{
			spec: mslbcMatSpec{
				name:      "tanbark_canvas",
				color:     math3d.Vec4{X: 0.62, Y: 0.28, Z: 0.14, W: 1},
				roughness: 0.86,
				metallic:  0.0,
			},
			builder: canvas,
		},
	}
}

// mslbcBuildOutrigger builds a tropical island outrigger proa sailboat:
// narrow double-ended carved hardwood canoe hull (vaka), swept upturned prow/stern,
// parallel streamlined ama float on starboard, arched bamboo cross-beams (iako)
// with coir lashings & slatted windward platform, steering paddle, and sweeping
// woven pandanus lateen crab-claw sail.
func mslbcBuildOutrigger(opts mslbcOptions, rng *rand.Rand) []mslbcSlot {
	koa := &mslbcMeshBuilder{}
	bamboo := &mslbcMeshBuilder{}
	coir := &mslbcMeshBuilder{}
	pandanus := &mslbcMeshBuilder{}
	ochre := &mslbcMeshBuilder{}

	W := opts.Width
	D := opts.Depth
	H := opts.Height
	halfD := D * 0.5

	// Horizontal layout within overall width W:
	// Main canoe hull centered on port side, ama float on starboard side.
	vakaHalfW := math.Min(W*0.18, D*0.075)
	if vakaHalfW < 0.16 {
		vakaHalfW = 0.16
	}
	amaHalfW := vakaHalfW * 0.42
	vakaCX := -W*0.5 + vakaHalfW
	amaCX := W*0.5 - amaHalfW

	hullDepth := math.Min(H*0.10, math.Max(vakaHalfW*1.65, 0.36))
	keelBaseY := 0.0
	deckBaseY := keelBaseY + hullDepth

	// 1. Narrow double-ended carved dugout canoe main hull (vaka) grounded at y = 0.
	const nSt = 17
	vakaStations := make([]mslbcHullStation, nSt)
	for i := range nSt {
		t := float64(i) / float64(nSt-1)
		z := -halfD + D*t
		// Symmetric double-ended spindle shape
		beamFrac := math.Pow(math.Sin(t*math.Pi), 0.72)
		if i == 0 || i == nSt-1 {
			beamFrac = 0.015
		}
		// Swept upturned prow and stern ends
		endLift := math.Pow(math.Abs(2.0*t-1.0), 3.0)
		rocker := hullDepth * 0.72 * endLift
		sheerRise := hullDepth * 0.65 * endLift
		vakaStations[i] = mslbcHullStation{
			z:         z,
			yKeel:     keelBaseY + rocker,
			ySheer:    deckBaseY + sheerRise,
			halfBeam:  vakaHalfW * beamFrac,
			bilgePow:  0.68,
			flareFrac: 0.10,
		}
	}

	cockpitZ0 := -halfD * 0.58
	cockpitZ1 := halfD * 0.58
	mslbcAddLoftedHull(koa, bamboo, vakaCX, vakaStations, cockpitZ0, cockpitZ1, vakaHalfW*0.72, hullDepth*0.62)

	// Carved ochre prow & stern decorative crests and sheer stripes along vaka.
	crestR := math.Max(vakaHalfW*0.12, 0.025)
	for _, endIdx := range []int{0, nSt - 1} {
		st := vakaStations[endIdx]
		zDir := 1.0
		if endIdx == 0 {
			zDir = -1.0
		}
		p0 := mslbcVec(vakaCX, st.ySheer-0.02, st.z)
		p1 := mslbcVec(vakaCX, st.ySheer+hullDepth*0.65, st.z+zDir*D*0.035)
		ochre.addTubeSegment(p0, p1, crestR, crestR*0.45, 7)
		ochre.addSphere(float64(p1.X), float64(p1.Y), float64(p1.Z), crestR*0.9, crestR*0.9, crestR*0.9, 5, 8)
	}
	for _, side := range []float64{-1, 1} {
		for i := 1; i < nSt-2; i++ {
			s0, s1 := vakaStations[i], vakaStations[i+1]
			ochre.addTubeSegment(
				mslbcVec(vakaCX+side*(s0.halfBeam*0.98+0.01), s0.ySheer-hullDepth*0.16, s0.z),
				mslbcVec(vakaCX+side*(s1.halfBeam*0.98+0.01), s1.ySheer-hullDepth*0.16, s1.z),
				crestR*0.45, crestR*0.45, 5,
			)
		}
	}

	// Interior bamboo thwart seats inside main canoe cockpit
	for _, tz := range []float64{-halfD * 0.34, 0, halfD * 0.34} {
		bamboo.addCenteredBox(vakaCX, deckBaseY-hullDepth*0.22, tz, vakaHalfW*1.45, 0.04, 0.22)
	}

	// Aft steering paddle / rudder blade mounted on port stern quarter
	paddleTop := mslbcVec(vakaCX-vakaHalfW*0.68, deckBaseY+hullDepth*0.45, -halfD*0.52)
	paddleBot := mslbcVec(vakaCX-vakaHalfW*0.72, 0.04, -halfD*0.76)
	koa.addTubeSegment(paddleTop, paddleBot, 0.024, 0.020, 7)
	koa.addFoilBlade(vakaCX-vakaHalfW*0.72, 0.02, deckBaseY*0.65, -halfD*0.80, -halfD*0.68, -halfD*0.82, -halfD*0.70, 0.022)

	// 2. Parallel slender outrigger float (ama) on starboard (+X).
	amaLen := D * 0.68
	amaHalfD := amaLen * 0.5
	amaDepth := hullDepth * 0.52
	const nAma = 13
	amaStations := make([]mslbcHullStation, nAma)
	for i := range nAma {
		t := float64(i) / float64(nAma-1)
		z := -amaHalfD + amaLen*t
		beamFrac := math.Pow(math.Sin(t*math.Pi), 0.78)
		if i == 0 || i == nAma-1 {
			beamFrac = 0.02
		}
		endLift := math.Pow(math.Abs(2.0*t-1.0), 2.8)
		amaStations[i] = mslbcHullStation{
			z:         z,
			yKeel:     keelBaseY + 0.04 + amaDepth*0.55*endLift,
			ySheer:    keelBaseY + 0.04 + amaDepth + amaDepth*0.45*endLift,
			halfBeam:  amaHalfW * beamFrac,
			bilgePow:  0.55,
			flareFrac: 0.0,
		}
	}
	mslbcAddLoftedHull(koa, koa, amaCX, amaStations, 0, 0, 0, 0)
	// Ochre stripe along ama float
	for i := 1; i < nAma-2; i++ {
		s0, s1 := amaStations[i], amaStations[i+1]
		ochre.addTubeSegment(
			mslbcVec(amaCX, s0.ySheer+0.015, s0.z),
			mslbcVec(amaCX, s1.ySheer+0.015, s1.z),
			crestR*0.42, crestR*0.42, 5,
		)
	}

	// 3. Arched bamboo cross-beams (iako), lashed stanchions (kiato), and woven deck platform.
	beamR := math.Max(vakaHalfW*0.095, 0.026)
	iakoZs := []float64{-amaHalfD * 0.56, 0, amaHalfD * 0.56}
	archPeakY := deckBaseY + hullDepth*0.36
	amaTopY := keelBaseY + 0.04 + amaDepth
	for _, iz := range iakoZs {
		const nArc = 8
		prev := mslbcVec(vakaCX-vakaHalfW*0.85, deckBaseY+beamR, iz)
		for s := 1; s <= nArc; s++ {
			u := float64(s) / float64(nArc)
			x := (vakaCX - vakaHalfW*0.85) + (amaCX-(vakaCX-vakaHalfW*0.85))*u
			y := deckBaseY + beamR + (archPeakY-deckBaseY)*math.Sin(u*math.Pi) - (deckBaseY-amaTopY-0.16)*math.Pow(u, 2.2)
			cur := mslbcVec(x, y, iz)
			bamboo.addTubeSegment(prev, cur, beamR, beamR*0.96, 7)
			prev = cur
		}
		// Twin angled stanchion pegs (kiato) connecting iako tip down into ama float
		for _, dz := range []float64{-0.09, 0.09} {
			bamboo.addTubeSegment(
				mslbcVec(amaCX, float64(prev.Y), iz),
				mslbcVec(amaCX, amaTopY-0.02, iz+dz),
				beamR*0.58, beamR*0.52, 6,
			)
		}
		// Coir rope lashings at hull gunwales and ama joint
		coir.addSphere(vakaCX+vakaHalfW*0.78, deckBaseY+beamR, iz, beamR*1.5, beamR*1.4, beamR*1.5, 5, 8)
		coir.addSphere(vakaCX-vakaHalfW*0.78, deckBaseY+beamR, iz, beamR*1.5, beamR*1.4, beamR*1.5, 5, 8)
		coir.addSphere(amaCX, float64(prev.Y), iz, beamR*1.4, beamR*1.4, beamR*1.4, 5, 8)
	}

	// Slatted bamboo windward deck platform spanning between vaka and mid-iako.
	platX0 := vakaCX + vakaHalfW*0.95
	platX1 := vakaCX + (amaCX-vakaCX)*0.58
	if platX1 > platX0+0.12 {
		nSlats := 7
		slatStep := (platX1 - platX0) / float64(nSlats)
		for k := range nSlats {
			sx := platX0 + (float64(k)+0.5)*slatStep
			u := (sx - (vakaCX - vakaHalfW*0.85)) / (amaCX - (vakaCX - vakaHalfW*0.85))
			sy := deckBaseY + beamR*2.0 + (archPeakY-deckBaseY)*math.Sin(u*math.Pi) - (deckBaseY-amaTopY-0.16)*math.Pow(u, 2.2)
			bamboo.addTubeSegment(
				mslbcVec(sx, sy, iakoZs[0]-0.10),
				mslbcVec(sx, sy, iakoZs[2]+0.10),
				beamR*0.48, beamR*0.48, 6,
			)
		}
	}

	// 4. Stepped bamboo mast, coir rigging, and curved crab-claw lateen sail spars.
	mastZ := D * 0.04
	mastBaseY := deckBaseY - hullDepth*0.35
	mastTopY := H * 0.72
	mastR0 := math.Max(vakaHalfW*0.13, 0.036)
	mastR1 := mastR0 * 0.60
	// Slight rake forward/starboard typical of proa rigs
	mastTop := mslbcVec(vakaCX+(amaCX-vakaCX)*0.08, mastTopY, mastZ+D*0.03)
	bamboo.addTubeSegment(mslbcVec(vakaCX, mastBaseY, mastZ), mastTop, mastR0, mastR1, 10)

	// Coir standing shrouds (to windward ama beam and port gunwale) & fore/aft stays.
	ropeR := math.Max(vakaHalfW*0.022, 0.008)
	coir.addTubeSegment(mastTop, mslbcVec(amaCX, amaTopY+0.16, 0), ropeR, ropeR, 5)
	coir.addTubeSegment(mastTop, mslbcVec(vakaCX-vakaHalfW*0.85, deckBaseY+0.04, mastZ), ropeR, ropeR, 5)
	coir.addTubeSegment(mastTop, mslbcVec(vakaCX, vakaStations[nSt-2].ySheer+0.04, vakaStations[nSt-2].z), ropeR, ropeR, 5)
	coir.addTubeSegment(mastTop, mslbcVec(vakaCX, vakaStations[1].ySheer+0.04, vakaStations[1].z), ropeR, ropeR, 5)

	// 5. Oceanic crab-claw / lateen sail with curved upper yard and lower boom spars.
	tackPt := mslbcVec(vakaCX, deckBaseY+hullDepth*0.42, halfD*0.64)
	upperPeak := mslbcVec(vakaCX+W*0.08, H, -halfD*0.34)
	lowerPeak := mslbcVec(vakaCX+W*0.14*(0.4+0.6*opts.Sail), deckBaseY+H*0.26, -halfD*0.66)

	// Curved upper yard spar & lower boom spar meeting at the forward tack.
	const nSpar = 10
	sparR := mastR0 * 0.56
	prevUp := tackPt
	prevLo := tackPt
	for s := 1; s <= nSpar; s++ {
		u := float64(s) / float64(nSpar)
		// Outward crab-claw bow curvature on both spars
		upPt := mslbcLerp(tackPt, upperPeak, u)
		upPt.Y += float32(H * 0.055 * math.Sin(u*math.Pi))
		loPt := mslbcLerp(tackPt, lowerPeak, u)
		loPt.Y -= float32(H * 0.040 * math.Sin(u*math.Pi))
		bamboo.addTubeSegment(prevUp, upPt, sparR*(1.0-0.35*u), sparR*(1.0-0.38*u), 7)
		bamboo.addTubeSegment(prevLo, loPt, sparR*(1.0-0.35*u), sparR*(1.0-0.38*u), 7)
		prevUp = upPt
		prevLo = loPt
	}
	// Coir halyard suspending upper yard from masthead
	yardMid := mslbcLerp(tackPt, upperPeak, 0.45)
	yardMid.Y += float32(H * 0.055)
	coir.addTubeSegment(mastTop, yardMid, ropeR*1.1, ropeR*1.1, 5)

	// Woven pandanus crab-claw sail surface modulated by opts.Sail.
	windSign := 1.0
	if rng.Intn(2) == 1 {
		windSign = -1.0
	}
	ripplePhase := rng.Float64() * 2.0 * math.Pi
	sailChord := D * 0.85
	billow := sailChord * (0.018 + 0.22*opts.Sail)
	rippleAmp := sailChord * (0.005 + 0.014*opts.Sail)

	// Crescent-notched crab-claw leech: build custom parametric grid between curved upper yard and lower boom.
	const nu = 12
	const nv = 14
	grid := make([][]math3d.Vec3, nv+1)
	for j := 0; j <= nv; j++ {
		v := float64(j) / float64(nv) // 0=lower boom, 1=upper yard
		row := make([]math3d.Vec3, nu+1)
		for i := 0; i <= nu; i++ {
			u := float64(i) / float64(nu) // 0=forward tack, 1=curved aft leech
			loPt := mslbcLerp(tackPt, lowerPeak, u)
			loPt.Y -= float32(H * 0.040 * math.Sin(u*math.Pi))
			upPt := mslbcLerp(tackPt, upperPeak, u)
			upPt.Y += float32(H * 0.055 * math.Sin(u*math.Pi))

			p := mslbcLerp(loPt, upPt, v)
			// Classic concave crescent scallop along the trailing leech (u -> 1)
			leechCut := math.Sin(v*math.Pi) * math.Pow(u, 2.0) * D * 0.14
			p.Z += float32(leechCut)

			// Wind billow camber + seeded ripple
			uShape := math.Sin(math.Pi * math.Pow(u, 0.78))
			vShape := math.Sin(math.Pi * v)
			camber := billow * uShape * vShape
			ripple := rippleAmp * math.Sin(u*math.Pi*4.0+ripplePhase) * uShape * vShape
			p.X += float32(windSign * (camber + ripple))
			row[i] = p
		}
		grid[j] = row
	}
	mslbcEmitDoubleSidedGrid(pandanus, grid, windSign)

	// Coiled coir rope on the bamboo platform (seeded position).
	coilZ := (rng.Float64() - 0.5) * amaHalfD * 0.6
	coir.addTorusZ(platX0+0.14, deckBaseY+beamR*3.0, coilZ, 0.10, 0.025, 12, 6)

	return []mslbcSlot{
		{
			spec: mslbcMatSpec{
				name:      "carved_koa",
				color:     math3d.Vec4{X: 0.36, Y: 0.20, Z: 0.11, W: 1},
				roughness: 0.54,
				metallic:  0.0,
			},
			builder: koa,
		},
		{
			spec: mslbcMatSpec{
				name:      "bamboo_spars",
				color:     math3d.Vec4{X: 0.74, Y: 0.62, Z: 0.36, W: 1},
				roughness: 0.58,
				metallic:  0.0,
			},
			builder: bamboo,
		},
		{
			spec: mslbcMatSpec{
				name:      "coir_lashing",
				color:     math3d.Vec4{X: 0.48, Y: 0.36, Z: 0.22, W: 1},
				roughness: 0.90,
				metallic:  0.0,
			},
			builder: coir,
		},
		{
			spec: mslbcMatSpec{
				name:      "woven_pandanus",
				color:     math3d.Vec4{X: 0.86, Y: 0.77, Z: 0.58, W: 1},
				roughness: 0.88,
				metallic:  0.0,
			},
			builder: pandanus,
		},
		{
			spec: mslbcMatSpec{
				name:      "painted_ochre",
				color:     math3d.Vec4{X: 0.68, Y: 0.22, Z: 0.14, W: 1},
				roughness: 0.68,
				metallic:  0.0,
			},
			builder: ochre,
		},
	}
}

// mslbcEmitDoubleSidedGrid emits a smooth two-sided thin cloth shell from a (nv+1)x(nu+1) vertex grid.
func mslbcEmitDoubleSidedGrid(b *mslbcMeshBuilder, grid [][]math3d.Vec3, fallbackSign float64) {
	nv := len(grid) - 1
	if nv < 1 {
		return
	}
	nu := len(grid[0]) - 1
	if nu < 1 {
		return
	}
	nrms := make([][]math3d.Vec3, nv+1)
	for j := 0; j <= nv; j++ {
		nRow := make([]math3d.Vec3, nu+1)
		for i := 0; i <= nu; i++ {
			i0 := max(0, i-1)
			i1 := min(nu, i+1)
			j0 := max(0, j-1)
			j1 := min(nv, j+1)
			du := mslbcSub(grid[j][i1], grid[j][i0])
			dv := mslbcSub(grid[j1][i], grid[j0][i])
			n := mslbcCross(du, dv)
			if mslbcLen(n) < 1e-7 {
				n = math3d.Vec3{X: float32(fallbackSign)}
			}
			nRow[i] = mslbcNormalize(n)
		}
		nrms[j] = nRow
	}

	const halfThick = float32(0.009)
	frontID := make([][]uint32, nv+1)
	backID := make([][]uint32, nv+1)
	for j := 0; j <= nv; j++ {
		v := float64(j) / float64(nv)
		fRow := make([]uint32, nu+1)
		bRow := make([]uint32, nu+1)
		for i := 0; i <= nu; i++ {
			u := float64(i) / float64(nu)
			p := grid[j][i]
			n := nrms[j][i]
			negN := mslbcScale(n, -1)
			fRow[i] = b.addVertex(mslbcAdd(p, mslbcScale(n, halfThick)), n, u, v)
			bRow[i] = b.addVertex(mslbcAdd(p, mslbcScale(negN, halfThick)), negN, u, v)
		}
		frontID[j] = fRow
		backID[j] = bRow
	}
	for j := range nv {
		for i := range nu {
			fa, fb, fc, fd := frontID[j][i], frontID[j][i+1], frontID[j+1][i+1], frontID[j+1][i]
			b.idx = append(b.idx, fa, fb, fc, fa, fc, fd)
			ba, bb, bc, bd := backID[j][i], backID[j][i+1], backID[j+1][i+1], backID[j+1][i]
			b.idx = append(b.idx, ba, bc, bb, ba, bd, bc)
		}
	}
}

func mslbcWriteGLB(outPath string, opts mslbcOptions) (mslbcReport, error) {
	built, rep, err := mslbcBuild(opts)
	if err != nil {
		return mslbcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslbcReport{}, fmt.Errorf("gen mesh sailboatcraft: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslbcReport{}, err
	}
	if err := mslbcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslbcReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mslbcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsailboatcraft-*.tmp")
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

func mslbcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mslbcVec(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mslbcAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mslbcSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mslbcScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mslbcLerp(a, b math3d.Vec3, t float64) math3d.Vec3 {
	ft := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*ft,
		Y: a.Y + (b.Y-a.Y)*ft,
		Z: a.Z + (b.Z-a.Z)*ft,
	}
}

func mslbcDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mslbcCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mslbcLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mslbcNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mslbcLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
