package meshbas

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
	mbsbDefaultPreset      = "backstop"
	mbsbDefaultWidth       = 6.0
	mbsbDefaultFenceHeight = 4.0
	mbsbDefaultDepth       = 3.5
	mbsbDefaultBats        = 6
	mbsbDefaultBalls       = 12
	mbsbDefaultBench       = true
	mbsbDefaultSeed        = int64(1)

	mbsbMinBats  = 0
	mbsbMaxBats  = 24
	mbsbMinBalls = 0
	mbsbMaxBalls = 64
)

var MeshbaseballCommand = &clikit.Command{
	Name:    "meshbaseball",
	Summary: "Generate procedural baseball backstop, dugout, batting cage, mound, bat rack, stadium backstop, and chain-link park softball dugout GLBs",
	Define:  mbsbDefine,
}

type mbsbOptions struct {
	preset      string
	width       float64
	fenceHeight float64
	depth       float64
	bats        int
	balls       int
	bench       bool
	seed        int64
}

type mbsbReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	FenceHeight float64    `json:"fenceHeight"`
	Depth       float64    `json:"depth"`
	Bats        int        `json:"bats"`
	Balls       int        `json:"balls"`
	Bench       bool       `json:"bench"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbsbResult struct {
	clikit.Result
	mbsbReport
}

func mbsbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		preset      string
		width       float64
		fenceHeight float64
		depth       float64
		bats        int
		balls       int
		bench       bool
		gear        bool
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbsbDefaultPreset, "baseball prop `style`: backstop, dugout, battingcage, mound, batrack, stadium, or "+mbsbParkPreset+", the galvanized chain-link community park softball dugout with a corrugated roof; kiln gen mesh dugout is the full version of dugout")
	fs.Float64Var(&width, "width", mbsbDefaultWidth, "overall prop `width` in meters (> 0; 2.4..18, default 6, with -style "+mbsbParkPreset+")")
	fs.Float64Var(&fenceHeight, "fence-height", mbsbDefaultFenceHeight, "backstop, cage, dugout, or netting `height` in meters (> 0; overall roof height 1.8..4.5, default 2.5, with -style "+mbsbParkPreset+")")
	fs.Float64Var(&depth, "depth", mbsbDefaultDepth, "overall prop `depth` in meters (> 0; 1.2..5, default 2.2, with -style "+mbsbParkPreset+")")
	fs.IntVar(&bats, "bats", mbsbDefaultBats, "number of ash wood `bats` to place (0..24)")
	fs.IntVar(&balls, "balls", mbsbDefaultBalls, "number of stitched leather `balls` to place (0..64)")
	fs.BoolVar(&bench, "bench", mbsbDefaultBench, "include a wooden team dugout bench")
	fs.BoolVar(&gear, "gear", mdgotDefaultGear, "include team gear (duffel bag, hanging bats, water jug, softballs) with -style "+mbsbParkPreset)
	fs.Int64Var(&seed, "seed", mbsbDefaultSeed, "deterministic PRNG `seed` for bat, ball, and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh baseball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh baseball needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if preset == mbsbParkPreset {
			return mbsbRunPark(a, set, mbsbParkArgs{width: width, depth: depth, fenceHeight: fenceHeight, gear: gear, seed: seed, out: outPath, asJSON: asJSON})
		}
		if set["gear"] {
			return clikit.Usagef("-gear applies only to -style %s", mbsbParkPreset)
		}
		switch preset {
		case "backstop", "dugout", "battingcage", "mound", "batrack", "stadium":
		default:
			return clikit.Usagef("-style must be backstop, dugout, battingcage, mound, batrack, stadium, or %s, got %q", mbsbParkPreset, preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(fenceHeight) || math.IsInf(fenceHeight, 0) || fenceHeight <= 0 {
			return clikit.Usagef("-fence-height must be finite and > 0, got %v", fenceHeight)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if bats < mbsbMinBats || bats > mbsbMaxBats {
			return clikit.Usagef("-bats must be in [%d, %d], got %d", mbsbMinBats, mbsbMaxBats, bats)
		}
		if balls < mbsbMinBalls || balls > mbsbMaxBalls {
			return clikit.Usagef("-balls must be in [%d, %d], got %d", mbsbMinBalls, mbsbMaxBalls, balls)
		}

		opts := mbsbOptions{
			preset:      preset,
			width:       width,
			fenceHeight: fenceHeight,
			depth:       depth,
			bats:        bats,
			balls:       balls,
			bench:       bench,
			seed:        seed,
		}

		rep, err := mbsbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbsbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbaseball"},
			mbsbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, fenceHeight=%.2f, depth=%.2f, bats=%d, balls=%d, bench=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.FenceHeight, rep.Depth, rep.Bats, rep.Balls, rep.Bench, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mbsbRNG is a deterministic SplitMix64 PRNG.
type mbsbRNG struct {
	state uint64
}

func mbsbNewRNG(seed int64) *mbsbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbsbRNG{state: s}
}

func (r *mbsbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbsbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mbsbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mbsbVec3 struct {
	x, y, z float64
}

func mbsbAdd(a, b mbsbVec3) mbsbVec3           { return mbsbVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbsbSub(a, b mbsbVec3) mbsbVec3           { return mbsbVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbsbScale(a mbsbVec3, s float64) mbsbVec3 { return mbsbVec3{a.x * s, a.y * s, a.z * s} }

func mbsbDot(a, b mbsbVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mbsbCross(a, b mbsbVec3) mbsbVec3 {
	return mbsbVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mbsbLen(a mbsbVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mbsbNormalize(a mbsbVec3) mbsbVec3 {
	l := mbsbLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mbsbVec3{0, 1, 0}
	}
	return mbsbVec3{a.x / l, a.y / l, a.z / l}
}

func mbsbOrthoBasis(axis mbsbVec3) (mbsbVec3, mbsbVec3) {
	u := mbsbNormalize(axis)
	ref := mbsbVec3{0, 1, 0}
	if math.Abs(mbsbDot(u, ref)) > 0.92 {
		ref = mbsbVec3{1, 0, 0}
	}
	t := mbsbNormalize(mbsbCross(ref, u))
	b := mbsbNormalize(mbsbCross(u, t))
	return t, b
}

// mbsbSubmesh accumulates indexed triangles with unit normals and UVs.
type mbsbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbsbSubmesh) addVertex(p, n mbsbVec3, u, v float64) uint32 {
	n = mbsbNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbsbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbsbSubmesh) addQuad(a, b, c, d, n mbsbVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mbsbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		mbsbVec3{cx, cy, cz},
		mbsbVec3{1, 0, 0},
		mbsbVec3{0, 1, 0},
		mbsbVec3{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *mbsbSubmesh) addOrientedBox(center, right, up, fwd mbsbVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	rx := mbsbScale(mbsbNormalize(right), sx*0.5)
	uy := mbsbScale(mbsbNormalize(up), sy*0.5)
	fz := mbsbScale(mbsbNormalize(fwd), sz*0.5)
	nr := mbsbNormalize(right)
	nu := mbsbNormalize(up)
	nf := mbsbNormalize(fwd)

	p := func(sr, su, sf float64) mbsbVec3 {
		return mbsbAdd(center, mbsbAdd(mbsbScale(rx, sr), mbsbAdd(mbsbScale(uy, su), mbsbScale(fz, sf))))
	}

	// +Z (front)
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), nf, 0, 0, sx, sy)
	// -Z (back)
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), mbsbScale(nf, -1), 0, 0, sx, sy)
	// +X (right)
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), nr, 0, 0, sz, sy)
	// -X (left)
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), mbsbScale(nr, -1), 0, 0, sz, sy)
	// +Y (top)
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), nu, 0, 0, sx, sz)
	// -Y (bottom)
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), mbsbScale(nu, -1), 0, 0, sx, sz)
}

func (m *mbsbSubmesh) addCylinder(p0, p1 mbsbVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	axis := mbsbSub(p1, p0)
	length := mbsbLen(axis)
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 5 {
		segs = 5
	}
	uAxis := mbsbScale(axis, 1.0/length)
	tAxis, bAxis := mbsbOrthoBasis(uAxis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbsbAdd(mbsbScale(tAxis, ca), mbsbScale(bAxis, sa))
		n := mbsbNormalize(mbsbAdd(radial, mbsbScale(uAxis, slope)))
		v0 := mbsbAdd(p0, mbsbScale(radial, r0))
		v1 := mbsbAdd(p1, mbsbScale(radial, r1))
		ring0[i] = m.addVertex(v0, n, frac, 0)
		ring1[i] = m.addVertex(v1, n, frac, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capStart && r0 > 1e-6 {
		nDown := mbsbScale(uAxis, -1)
		cIdx := m.addVertex(p0, nDown, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbsbAdd(mbsbScale(tAxis, ca), mbsbScale(bAxis, sa))
			capRing[i] = m.addVertex(mbsbAdd(p0, mbsbScale(radial, r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if capEnd && r1 > 1e-6 {
		cIdx := m.addVertex(p1, uAxis, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbsbAdd(mbsbScale(tAxis, ca), mbsbScale(bAxis, sa))
			capRing[i] = m.addVertex(mbsbAdd(p1, mbsbScale(radial, r1)), uAxis, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (m *mbsbSubmesh) addSphere(cx, cy, cz, r float64, stacks, slices int) {
	if r <= 0 {
		return
	}
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	rowLen := slices + 1
	verts := make([]uint32, (stacks+1)*rowLen)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			p := mbsbVec3{cx + r*nx, cy + r*ny, cz + r*nz}
			verts[i*rowLen+j] = m.addVertex(p, mbsbVec3{nx, ny, nz}, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := verts[i*rowLen+j]
			b := verts[(i+1)*rowLen+j]
			c := verts[(i+1)*rowLen+j+1]
			d := verts[i*rowLen+j+1]
			if i > 0 {
				m.addTri(a, d, b)
			}
			if i < stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// addChainLinkPanel builds a 3D woven wire grid spanning quad (p00, p10, p11, p01).
func (m *mbsbSubmesh) addChainLinkPanel(p00, p10, p11, p01 mbsbVec3, cols, rows int, wireR float64) {
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	if wireR <= 0 {
		wireR = 0.012
	}
	lerp := func(a, b mbsbVec3, t float64) mbsbVec3 {
		return mbsbAdd(mbsbScale(a, 1-t), mbsbScale(b, t))
	}
	for i := 1; i < cols; i++ {
		t := float64(i) / float64(cols)
		a := lerp(p00, p10, t)
		b := lerp(p01, p11, t)
		m.addCylinder(a, b, wireR, wireR, 5, false, false)
	}
	for j := 1; j < rows; j++ {
		t := float64(j) / float64(rows)
		a := lerp(p00, p01, t)
		b := lerp(p10, p11, t)
		m.addCylinder(a, b, wireR, wireR, 5, false, false)
	}
}

// addHomePlate builds a 5-sided regulation-proportioned home plate extruded vertically.
func (m *mbsbSubmesh) addHomePlate(cx, yBase, cz, scale float64) {
	hw := 0.216 * scale
	frontZ := 0.216 * scale
	midZ := 0.0 * scale
	rearZ := -0.216 * scale
	h := 0.024 * scale

	pts := []mbsbVec3{
		{cx - hw, yBase, cz + frontZ},
		{cx + hw, yBase, cz + frontZ},
		{cx + hw, yBase, cz + midZ},
		{cx, yBase, cz + rearZ},
		{cx - hw, yBase, cz + midZ},
	}
	topPts := make([]mbsbVec3, len(pts))
	for i, p := range pts {
		topPts[i] = mbsbVec3{p.x, yBase + h, p.z}
	}

	// Top face fan
	cTop := m.addVertex(mbsbVec3{cx, yBase + h, cz + 0.02*scale}, mbsbVec3{0, 1, 0}, 0.5, 0.5)
	topIdx := make([]uint32, len(topPts))
	for i, p := range topPts {
		topIdx[i] = m.addVertex(p, mbsbVec3{0, 1, 0}, (p.x-cx)/(2*hw)+0.5, (p.z-cz)/(2*frontZ)+0.5)
	}
	for i := 0; i < len(topPts); i++ {
		ni := (i + 1) % len(topPts)
		m.addTri(cTop, topIdx[i], topIdx[ni])
	}

	// Bottom face fan
	cBot := m.addVertex(mbsbVec3{cx, yBase, cz + 0.02*scale}, mbsbVec3{0, -1, 0}, 0.5, 0.5)
	botIdx := make([]uint32, len(pts))
	for i, p := range pts {
		botIdx[i] = m.addVertex(p, mbsbVec3{0, -1, 0}, (p.x-cx)/(2*hw)+0.5, (p.z-cz)/(2*frontZ)+0.5)
	}
	for i := 0; i < len(pts); i++ {
		ni := (i + 1) % len(pts)
		m.addTri(cBot, botIdx[ni], botIdx[i])
	}

	// Sides
	for i := 0; i < len(pts); i++ {
		ni := (i + 1) % len(pts)
		edge := mbsbSub(pts[ni], pts[i])
		n := mbsbNormalize(mbsbCross(mbsbVec3{0, 1, 0}, edge))
		m.addQuad(pts[ni], pts[i], topPts[i], topPts[ni], n, mbsbLen(edge), 0, 0, h)
	}
}

type mbsbMats struct {
	steel   *mbsbSubmesh
	netting *mbsbSubmesh
	clay    *mbsbSubmesh
	rubber  *mbsbSubmesh
	wood    *mbsbSubmesh
	leather *mbsbSubmesh
	trim    *mbsbSubmesh
}

func mbsbNewMats() *mbsbMats {
	return &mbsbMats{
		steel:   &mbsbSubmesh{},
		netting: &mbsbSubmesh{},
		clay:    &mbsbSubmesh{},
		rubber:  &mbsbSubmesh{},
		wood:    &mbsbSubmesh{},
		leather: &mbsbSubmesh{},
		trim:    &mbsbSubmesh{},
	}
}

// mbsbAddBat places a turned ash wood baseball bat with a team-colored handle grip.
func mbsbAddBat(mats *mbsbMats, basePos, dir mbsbVec3, length float64) {
	u := mbsbNormalize(dir)
	p := func(t float64) mbsbVec3 {
		return mbsbAdd(basePos, mbsbScale(u, t*length))
	}
	// Knob
	mats.wood.addCylinder(p(0.0), p(0.045), 0.025, 0.024, 8, true, true)
	// Handle grip wrap
	mats.trim.addCylinder(p(0.045), p(0.28), 0.0155, 0.0165, 8, false, false)
	// Taper from handle to barrel
	mats.wood.addCylinder(p(0.28), p(0.62), 0.015, 0.032, 8, false, false)
	// Barrel
	mats.wood.addCylinder(p(0.62), p(0.95), 0.032, 0.033, 8, false, false)
	// Rounded barrel tip
	mats.wood.addCylinder(p(0.95), p(1.0), 0.033, 0.018, 8, false, true)
}

// mbsbAddBaseball places a stitched leather baseball with red seam accent rings.
func mbsbAddBaseball(mats *mbsbMats, cx, cy, cz, r float64, rng *mbsbRNG) {
	mats.leather.addSphere(cx, cy, cz, r, 6, 10)
	yaw := rng.rangeFloat(0, math.Pi)
	tilt := rng.rangeFloat(-0.4, 0.4)
	dir := mbsbNormalize(mbsbVec3{math.Cos(yaw), tilt, math.Sin(yaw)})
	off := mbsbScale(dir, r*0.25)
	mats.trim.addCylinder(
		mbsbAdd(mbsbVec3{cx, cy, cz}, mbsbScale(off, -1)),
		mbsbAdd(mbsbVec3{cx, cy, cz}, off),
		r*0.97, r*0.97, 8, false, false,
	)
}

// mbsbAddHelmet places a batting helmet with brim and ear flap.
func mbsbAddHelmet(mats *mbsbMats, cx, yBase, cz, r, yaw float64) {
	cy := yBase + r*0.72
	mats.trim.addSphere(cx, cy, cz, r, 6, 10)
	fwd := mbsbVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	right := mbsbVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	// Visor brim
	brimCenter := mbsbAdd(mbsbVec3{cx, yBase + r*0.42, cz}, mbsbScale(fwd, r*0.92))
	mats.trim.addOrientedBox(brimCenter, right, mbsbVec3{0, 1, 0}, fwd, r*1.25, r*0.16, r*0.65)
	// Ear flap
	earCenter := mbsbAdd(mbsbVec3{cx, yBase + r*0.32, cz}, mbsbScale(right, r*0.88))
	mats.trim.addOrientedBox(earCenter, right, mbsbVec3{0, 1, 0}, fwd, r*0.18, r*0.58, r*0.52)
}

// mbsbAddBench places a team dugout bench grounded at yBase.
func mbsbAddBench(mats *mbsbMats, cx, yBase, cz, length, depth float64, yaw float64) {
	if length < 0.8 {
		length = 0.8
	}
	if depth < 0.35 {
		depth = 0.35
	}
	right := mbsbVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	fwd := mbsbVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	up := mbsbVec3{0, 1, 0}

	seatY := yBase + 0.45
	seatThick := 0.055
	// Two wooden seat planks
	for _, off := range []float64{-depth * 0.24, depth * 0.24} {
		pc := mbsbAdd(mbsbVec3{cx, seatY, cz}, mbsbScale(fwd, off))
		mats.wood.addOrientedBox(pc, right, up, fwd, length, seatThick, depth*0.44)
	}
	// Backrest plank
	backC := mbsbAdd(mbsbVec3{cx, yBase + 0.80, cz}, mbsbScale(fwd, -depth*0.44))
	mats.wood.addOrientedBox(backC, right, up, fwd, length, 0.16, 0.045)

	// Galvanized steel legs
	legCount := int(math.Max(2, math.Round(length/1.5)+1))
	for i := 0; i < legCount; i++ {
		t := -0.44 + 0.88*float64(i)/float64(legCount-1)
		lx := t * length
		baseC := mbsbAdd(mbsbVec3{cx, yBase, cz}, mbsbScale(right, lx))
		frontFoot := mbsbAdd(baseC, mbsbScale(fwd, depth*0.38))
		backFoot := mbsbAdd(baseC, mbsbScale(fwd, -depth*0.38))
		frontTop := mbsbVec3{frontFoot.x, seatY - seatThick*0.5, frontFoot.z}
		backTop := mbsbVec3{backFoot.x, yBase + 0.84, backFoot.z}
		mats.steel.addCylinder(frontFoot, frontTop, 0.026, 0.026, 6, true, true)
		mats.steel.addCylinder(backFoot, backTop, 0.026, 0.026, 6, true, true)
		// Horizontal crossbar under seat
		mats.steel.addCylinder(
			mbsbVec3{frontFoot.x, seatY - 0.05, frontFoot.z},
			mbsbVec3{backFoot.x, seatY - 0.05, backFoot.z},
			0.022, 0.022, 6, true, true,
		)
		// Foot pad
		mats.steel.addOrientedBox(mbsbVec3{baseC.x, yBase + 0.015, baseC.z}, right, up, fwd, 0.08, 0.03, depth*0.86)
	}
}

// mbsbAddBallBucket places a 5-gallon ballpark ball bucket filled with baseballs.
func mbsbAddBallBucket(mats *mbsbMats, cx, yBase, cz float64, balls int, rng *mbsbRNG) {
	rBot, rTop, h := 0.145, 0.175, 0.38
	mats.trim.addCylinder(mbsbVec3{cx, yBase, cz}, mbsbVec3{cx, yBase + h, cz}, rBot, rTop, 12, true, false)
	// Rim collar
	mats.rubber.addCylinder(mbsbVec3{cx, yBase + h - 0.03, cz}, mbsbVec3{cx, yBase + h + 0.008, cz}, rTop+0.008, rTop+0.01, 12, false, true)
	// Steel wire handle resting along side
	mats.steel.addCylinder(mbsbVec3{cx - rTop, yBase + h - 0.04, cz}, mbsbVec3{cx - rTop - 0.02, yBase + h*0.52, cz + rTop*0.85}, 0.007, 0.007, 5, true, true)
	mats.steel.addCylinder(mbsbVec3{cx + rTop, yBase + h - 0.04, cz}, mbsbVec3{cx + rTop + 0.02, yBase + h*0.52, cz + rTop*0.85}, 0.007, 0.007, 5, true, true)
	mats.steel.addCylinder(mbsbVec3{cx - rTop - 0.02, yBase + h*0.52, cz + rTop*0.85}, mbsbVec3{cx + rTop + 0.02, yBase + h*0.52, cz + rTop*0.85}, 0.009, 0.009, 5, true, true)

	// Place baseballs inside top of bucket (up to 16) and scatter overflow nearby.
	ballR := 0.037
	inBucket := balls
	if inBucket > 16 {
		inBucket = 16
	}
	for i := 0; i < inBucket; i++ {
		layer := i / 7
		idx := i % 7
		var bx, bz float64
		if idx == 0 {
			bx, bz = cx, cz
		} else {
			ang := float64(idx-1)/6.0*2.0*math.Pi + float64(layer)*0.45 + rng.rangeFloat(-0.12, 0.12)
			rad := rTop * (0.52 - float64(layer)*0.12)
			bx = cx + math.Cos(ang)*rad
			bz = cz + math.Sin(ang)*rad
		}
		by := yBase + h - 0.03 + float64(layer)*ballR*1.45
		mbsbAddBaseball(mats, bx, by, bz, ballR, rng)
	}
	for i := inBucket; i < balls; i++ {
		ang := rng.rangeFloat(0, 2.0*math.Pi)
		dist := rng.rangeFloat(rTop+0.12, rTop+0.72)
		bx := cx + math.Cos(ang)*dist
		bz := cz + math.Sin(ang)*dist
		mbsbAddBaseball(mats, bx, yBase+ballR, bz, ballR, rng)
	}
}

func mbsbBuildBackstop(mats *mbsbMats, opts mbsbOptions, rng *mbsbRNG) {
	w := opts.width
	h := opts.fenceHeight
	d := opts.depth
	padH := 0.04

	// Infield clay apron
	mats.clay.addBox(0, padH*0.5, 0, w*1.05, padH, d*1.05)

	// 3-panel angled backstop: left wing, center panel, right wing
	centerHalf := w * 0.28
	wingLen := w * 0.28
	wingAngle := 35.0 * math.Pi / 180.0
	rearZ := -d * 0.42

	pLOut := mbsbVec3{-centerHalf - wingLen*math.Cos(wingAngle), padH, rearZ + wingLen*math.Sin(wingAngle)}
	pLIn := mbsbVec3{-centerHalf, padH, rearZ}
	pRIn := mbsbVec3{centerHalf, padH, rearZ}
	pROut := mbsbVec3{centerHalf + wingLen*math.Cos(wingAngle), padH, rearZ + wingLen*math.Sin(wingAngle)}

	postPts := []mbsbVec3{pLOut, pLIn, pRIn, pROut}
	postR := 0.055
	for _, bp := range postPts {
		top := mbsbVec3{bp.x, padH + h, bp.z}
		mats.steel.addCylinder(bp, top, postR, postR, 8, true, true)
		// Base flange
		mats.steel.addCylinder(mbsbVec3{bp.x, 0, bp.z}, mbsbVec3{bp.x, padH + 0.04, bp.z}, postR*1.8, postR*1.6, 8, true, true)
	}
	// Intermediate center post
	midRear := mbsbVec3{0, padH, rearZ}
	mats.steel.addCylinder(midRear, mbsbVec3{0, padH + h, rearZ}, postR*0.9, postR*0.9, 8, true, true)

	// Horizontal rails, kickboard trim, and chain-link panels for each segment
	segs := [][2]mbsbVec3{{pLOut, pLIn}, {pLIn, pRIn}, {pRIn, pROut}}
	kickH := math.Min(0.45, h*0.18)
	for _, s := range segs {
		a, b := s[0], s[1]
		for _, frac := range []float64{0.02, 0.5, 1.0} {
			ry := padH + h*frac
			mats.steel.addCylinder(mbsbVec3{a.x, ry, a.z}, mbsbVec3{b.x, ry, b.z}, 0.036, 0.036, 6, true, true)
		}
		// Team-colored bottom kickboard
		edge := mbsbSub(b, a)
		segLen := mbsbLen(edge)
		right := mbsbNormalize(edge)
		up := mbsbVec3{0, 1, 0}
		fwd := mbsbNormalize(mbsbCross(up, right))
		mid := mbsbScale(mbsbAdd(a, b), 0.5)
		mats.trim.addOrientedBox(mbsbVec3{mid.x, padH + kickH*0.5, mid.z}, right, up, fwd, segLen, kickH, 0.05)

		// Chain-link mesh panel
		cols := int(math.Max(4, math.Min(9, math.Round(segLen*2.2))))
		rows := int(math.Max(4, math.Min(8, math.Round((h-kickH)*1.8))))
		mats.netting.addChainLinkPanel(
			mbsbVec3{a.x, padH + kickH, a.z},
			mbsbVec3{b.x, padH + kickH, b.z},
			mbsbVec3{b.x, padH + h, b.z},
			mbsbVec3{a.x, padH + h, a.z},
			cols, rows, 0.011,
		)
	}

	// Cantilevered roof overhang projecting forward
	overhangDepth := math.Min(d*0.42, 1.6)
	overhangRise := math.Min(h*0.18, 0.75)
	roofPts := make([]mbsbVec3, len(postPts))
	for i, bp := range postPts {
		top := mbsbVec3{bp.x, padH + h, bp.z}
		tip := mbsbVec3{bp.x, padH + h + overhangRise, bp.z + overhangDepth}
		roofPts[i] = tip
		mats.steel.addCylinder(top, tip, 0.042, 0.038, 6, true, true)
		// Diagonal knee brace
		braceStart := mbsbVec3{bp.x, padH + h - overhangRise*0.9, bp.z}
		braceEnd := mbsbVec3{bp.x, padH + h + overhangRise*0.45, bp.z + overhangDepth*0.45}
		mats.steel.addCylinder(braceStart, braceEnd, 0.026, 0.026, 6, true, true)
	}
	for i := 0; i < len(roofPts)-1; i++ {
		t0 := mbsbVec3{postPts[i].x, padH + h, postPts[i].z}
		t1 := mbsbVec3{postPts[i+1].x, padH + h, postPts[i+1].z}
		r0, r1 := roofPts[i], roofPts[i+1]
		mats.steel.addCylinder(r0, r1, 0.036, 0.036, 6, true, true)
		mats.netting.addChainLinkPanel(t0, t1, r1, r0, 5, 4, 0.01)
	}

	// Home plate and batter's box chalk lines
	plateZ := d * 0.14
	mats.rubber.addHomePlate(0, padH, plateZ, 1.0)
	lineH := 0.008
	lineW := 0.05
	boxW := 0.95
	boxD := 1.45
	for _, side := range []float64{-1, 1} {
		bx := side * (0.28 + boxW*0.5)
		// Four chalk sides of batter's box
		mats.rubber.addBox(bx, padH+lineH*0.5, plateZ+boxD*0.5, boxW, lineH, lineW)
		mats.rubber.addBox(bx, padH+lineH*0.5, plateZ-boxD*0.5, boxW, lineH, lineW)
		mats.rubber.addBox(bx-boxW*0.5, padH+lineH*0.5, plateZ, lineW, lineH, boxD)
		mats.rubber.addBox(bx+boxW*0.5, padH+lineH*0.5, plateZ, lineW, lineH, boxD)
	}

	// Optional bench along right wing exterior
	if opts.bench {
		benchLen := math.Min(w*0.36, 2.4)
		mbsbAddBench(mats, w*0.32, padH, d*0.26, benchLen, 0.45, -0.35)
	}

	// Bats leaning against center backstop kickboard
	for i := 0; i < opts.bats; i++ {
		frac := 0.5
		if opts.bats > 1 {
			frac = float64(i) / float64(opts.bats-1)
		}
		bx := (-centerHalf * 0.75) + frac*(centerHalf*1.5) + rng.rangeFloat(-0.04, 0.04)
		bz := rearZ + 0.24 + rng.rangeFloat(-0.03, 0.03)
		dir := mbsbVec3{rng.rangeFloat(-0.08, 0.08), 1.0, -0.22}
		mbsbAddBat(mats, mbsbVec3{bx, padH, bz}, dir, 0.84+rng.rangeFloat(-0.03, 0.03))
	}

	// Baseballs scattered near home plate and backstop
	ballR := 0.037
	for i := 0; i < opts.balls; i++ {
		bx := rng.rangeFloat(-w*0.36, w*0.36)
		bz := rng.rangeFloat(rearZ+0.35, d*0.42)
		mbsbAddBaseball(mats, bx, padH+ballR, bz, ballR, rng)
	}
}

func mbsbBuildDugout(mats *mbsbMats, opts mbsbOptions, rng *mbsbRNG) {
	w := opts.width
	h := math.Min(opts.fenceHeight, 3.6)
	if h < 2.2 {
		h = opts.fenceHeight
	}
	d := opts.depth
	slabH := 0.06

	// Floor slab
	mats.clay.addBox(0, slabH*0.5, 0, w, slabH, d)

	wallThick := 0.16
	backZ := -d*0.5 + wallThick*0.5
	// Back wall and two side walls
	mats.trim.addBox(0, slabH+h*0.48, backZ, w, h*0.96, wallThick)
	mats.trim.addBox(-w*0.5+wallThick*0.5, slabH+h*0.48, 0, wallThick, h*0.96, d)
	mats.trim.addBox(w*0.5-wallThick*0.5, slabH+h*0.48, 0, wallThick, h*0.96, d)

	// Corner and front structural steel posts
	frontZ := d*0.5 - 0.08
	postR := 0.055
	postXs := []float64{-w * 0.48, -w * 0.18, w * 0.18, w * 0.48}
	for _, px := range postXs {
		mats.steel.addCylinder(mbsbVec3{px, slabH, frontZ}, mbsbVec3{px, slabH + h, frontZ}, postR, postR, 8, true, true)
	}

	// Sloped shed roof with steel purlins and team trim fascia
	roofSlope := 0.25
	roofCenterY := slabH + h + roofSlope*0.5
	roofFwd := mbsbNormalize(mbsbVec3{0, -roofSlope, d})
	roofUp := mbsbNormalize(mbsbCross(roofFwd, mbsbVec3{1, 0, 0}))
	if roofUp.y < 0 {
		roofUp = mbsbScale(roofUp, -1)
	}
	roofSpanD := math.Sqrt(d*d+roofSlope*roofSlope) + 0.45
	mats.steel.addOrientedBox(mbsbVec3{0, roofCenterY, 0.08}, mbsbVec3{1, 0, 0}, roofUp, roofFwd, w+0.36, 0.08, roofSpanD)
	// Front fascia trim
	mats.trim.addBox(0, slabH+h-0.02, frontZ+0.26, w+0.38, 0.18, 0.06)

	// Protective front railing + chain-link fence (middle span, leaving side openings)
	railH := math.Min(1.25, h*0.52)
	railL, railR := -w*0.36, w*0.36
	mats.steel.addCylinder(mbsbVec3{railL, slabH, frontZ}, mbsbVec3{railL, slabH + railH, frontZ}, 0.038, 0.038, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{railR, slabH, frontZ}, mbsbVec3{railR, slabH + railH, frontZ}, 0.038, 0.038, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{railL, slabH + railH, frontZ}, mbsbVec3{railR, slabH + railH, frontZ}, 0.038, 0.038, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{railL, slabH + 0.12, frontZ}, mbsbVec3{railR, slabH + 0.12, frontZ}, 0.032, 0.032, 6, true, true)
	mats.netting.addChainLinkPanel(
		mbsbVec3{railL, slabH + 0.12, frontZ},
		mbsbVec3{railR, slabH + 0.12, frontZ},
		mbsbVec3{railR, slabH + railH, frontZ},
		mbsbVec3{railL, slabH + railH, frontZ},
		8, 4, 0.011,
	)

	// Wooden dugout bench along back wall
	if opts.bench {
		mbsbAddBench(mats, 0, slabH, backZ+0.56, w*0.76, 0.46, 0)
	}

	// Interior bat rack + helmet shelf on back wall
	rackW := math.Min(w*0.62, 3.2)
	rackZ := backZ + 0.22
	mats.wood.addBox(0, slabH+0.78, rackZ, rackW, 0.05, 0.18)
	mats.wood.addBox(0, slabH+1.45, rackZ, rackW, 0.05, 0.28)
	for i := 0; i < opts.bats; i++ {
		frac := 0.5
		if opts.bats > 1 {
			frac = float64(i) / float64(opts.bats-1)
		}
		bx := -rackW*0.44 + frac*(rackW*0.88)
		mbsbAddBat(mats, mbsbVec3{bx, slabH, rackZ + 0.04}, mbsbVec3{0, 1, -0.04}, 0.85)
	}
	// Helmets on top shelf
	helmetCount := 4
	if rackW < 1.8 {
		helmetCount = 2
	}
	for i := 0; i < helmetCount; i++ {
		frac := 0.5
		if helmetCount > 1 {
			frac = float64(i) / float64(helmetCount-1)
		}
		hx := -rackW*0.36 + frac*(rackW*0.72)
		mbsbAddHelmet(mats, hx, slabH+1.475, rackZ+0.02, 0.12, rng.rangeFloat(-0.3, 0.3))
	}

	// Ball bucket near right entrance
	if opts.balls > 0 {
		mbsbAddBallBucket(mats, w*0.34, slabH, frontZ-0.45, opts.balls, rng)
	}
}

func mbsbBuildBattingCage(mats *mbsbMats, opts mbsbOptions, rng *mbsbRNG) {
	w := opts.width
	h := opts.fenceHeight
	d := math.Max(opts.depth, 4.0)
	if opts.depth < 4.0 {
		d = opts.depth
	}
	padH := 0.04

	// Turf/clay lane pad
	mats.clay.addBox(0, padH*0.5, 0, w*1.06, padH, d*1.04)

	// Tubular steel cage arches along Z
	bays := int(math.Max(2, math.Min(6, math.Round(d/2.2))))
	pipeR := 0.042
	halfW := w * 0.5
	halfD := d * 0.5

	archZ := make([]float64, bays+1)
	for i := 0; i <= bays; i++ {
		z := -halfD + d*float64(i)/float64(bays)
		archZ[i] = z
		// Left & right vertical posts
		mats.steel.addCylinder(mbsbVec3{-halfW, padH, z}, mbsbVec3{-halfW, padH + h, z}, pipeR, pipeR, 8, true, true)
		mats.steel.addCylinder(mbsbVec3{halfW, padH, z}, mbsbVec3{halfW, padH + h, z}, pipeR, pipeR, 8, true, true)
		// Top crossbeam
		mats.steel.addCylinder(mbsbVec3{-halfW, padH + h, z}, mbsbVec3{halfW, padH + h, z}, pipeR, pipeR, 8, true, true)
	}
	// Longitudinal steel rails (top & bottom on both sides)
	for _, sx := range []float64{-halfW, halfW} {
		mats.steel.addCylinder(mbsbVec3{sx, padH + h, -halfD}, mbsbVec3{sx, padH + h, halfD}, pipeR, pipeR, 8, true, true)
		mats.steel.addCylinder(mbsbVec3{sx, padH + 0.05, -halfD}, mbsbVec3{sx, padH + 0.05, halfD}, pipeR*0.85, pipeR*0.85, 6, true, true)
	}
	// Back top and bottom rails
	mats.steel.addCylinder(mbsbVec3{-halfW, padH + 0.05, -halfD}, mbsbVec3{halfW, padH + 0.05, -halfD}, pipeR*0.85, pipeR*0.85, 6, true, true)

	// Side & roof netting panels per bay
	for i := 0; i < bays; i++ {
		z0, z1 := archZ[i], archZ[i+1]
		// Left wall
		mats.netting.addChainLinkPanel(
			mbsbVec3{-halfW, padH + 0.05, z0},
			mbsbVec3{-halfW, padH + 0.05, z1},
			mbsbVec3{-halfW, padH + h, z1},
			mbsbVec3{-halfW, padH + h, z0},
			4, 5, 0.009,
		)
		// Right wall
		mats.netting.addChainLinkPanel(
			mbsbVec3{halfW, padH + 0.05, z0},
			mbsbVec3{halfW, padH + 0.05, z1},
			mbsbVec3{halfW, padH + h, z1},
			mbsbVec3{halfW, padH + h, z0},
			4, 5, 0.009,
		)
		// Roof panel
		mats.netting.addChainLinkPanel(
			mbsbVec3{-halfW, padH + h, z0},
			mbsbVec3{halfW, padH + h, z0},
			mbsbVec3{halfW, padH + h, z1},
			mbsbVec3{-halfW, padH + h, z1},
			5, 4, 0.009,
		)
	}
	// Back netting wall
	mats.netting.addChainLinkPanel(
		mbsbVec3{-halfW, padH + 0.05, -halfD},
		mbsbVec3{halfW, padH + 0.05, -halfD},
		mbsbVec3{halfW, padH + h, -halfD},
		mbsbVec3{-halfW, padH + h, -halfD},
		6, 5, 0.01,
	)

	// L-screen pitcher shield near rear (-Z)
	lW := math.Min(w*0.42, 1.8)
	lH := math.Min(h*0.58, 2.0)
	lZ := -halfD + d*0.24
	lX0, lX1 := -lW*0.5, lW*0.5
	lMidX := 0.0
	lCutY := padH + lH*0.52
	// Steel L-frame
	mats.steel.addCylinder(mbsbVec3{lX0, padH + 0.04, lZ}, mbsbVec3{lX1, padH + 0.04, lZ}, 0.025, 0.025, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{lX0, padH + 0.04, lZ}, mbsbVec3{lX0, padH + lH, lZ}, 0.025, 0.025, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{lX0, padH + lH, lZ}, mbsbVec3{lMidX, padH + lH, lZ}, 0.025, 0.025, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{lMidX, padH + lH, lZ}, mbsbVec3{lMidX, lCutY, lZ}, 0.025, 0.025, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{lMidX, lCutY, lZ}, mbsbVec3{lX1, lCutY, lZ}, 0.025, 0.025, 6, true, true)
	mats.steel.addCylinder(mbsbVec3{lX1, lCutY, lZ}, mbsbVec3{lX1, padH + 0.04, lZ}, 0.025, 0.025, 6, true, true)
	// L-screen feet
	for _, fx := range []float64{lX0, lX1} {
		mats.steel.addCylinder(mbsbVec3{fx, padH + 0.025, lZ - 0.35}, mbsbVec3{fx, padH + 0.025, lZ + 0.35}, 0.022, 0.022, 6, true, true)
	}
	// L-screen netting (tall left + low right)
	mats.netting.addChainLinkPanel(
		mbsbVec3{lX0, padH + 0.04, lZ},
		mbsbVec3{lMidX, padH + 0.04, lZ},
		mbsbVec3{lMidX, padH + lH, lZ},
		mbsbVec3{lX0, padH + lH, lZ},
		3, 5, 0.008,
	)
	mats.netting.addChainLinkPanel(
		mbsbVec3{lMidX, padH + 0.04, lZ},
		mbsbVec3{lX1, padH + 0.04, lZ},
		mbsbVec3{lX1, lCutY, lZ},
		mbsbVec3{lMidX, lCutY, lZ},
		3, 3, 0.008,
	)

	// Home plate + batting tee near front (+Z)
	plateZ := halfD - d*0.22
	mats.rubber.addHomePlate(0, padH, plateZ, 1.0)
	teeX, teeZ := 0.0, plateZ+0.12
	teeH := 0.82
	mats.rubber.addBox(teeX, padH+0.02, teeZ, 0.42, 0.04, 0.42)
	mats.steel.addCylinder(mbsbVec3{teeX, padH + 0.04, teeZ}, mbsbVec3{teeX, padH + teeH - 0.08, teeZ}, 0.018, 0.014, 8, true, true)
	mats.rubber.addCylinder(mbsbVec3{teeX, padH + teeH - 0.08, teeZ}, mbsbVec3{teeX, padH + teeH, teeZ}, 0.016, 0.032, 8, true, true)
	if opts.balls > 0 {
		mbsbAddBaseball(mats, teeX, padH+teeH+0.032, teeZ, 0.037, rng)
	}

	// Optional bench outside right side of cage
	if opts.bench {
		mbsbAddBench(mats, halfW+0.55, 0, 0, math.Min(d*0.55, 2.2), 0.44, -math.Pi*0.5)
	}

	// Bats leaning near front left post
	for i := 0; i < opts.bats; i++ {
		bz := plateZ - 0.4 + float64(i)*0.11
		if bz > halfD-0.12 {
			bz = halfD - 0.12 - float64(i%4)*0.09
		}
		mbsbAddBat(mats, mbsbVec3{-halfW + 0.18, padH, bz}, mbsbVec3{-0.18, 1.0, rng.rangeFloat(-0.05, 0.05)}, 0.84)
	}

	// Remaining balls in bucket near batting tee
	if opts.balls > 1 {
		mbsbAddBallBucket(mats, halfW-0.38, padH, plateZ, opts.balls-1, rng)
	}
}

func mbsbBuildMound(mats *mbsbMats, opts mbsbOptions, rng *mbsbRNG) {
	w := opts.width
	d := opts.depth
	moundH := math.Min(opts.fenceHeight*0.12, 0.45)
	if moundH < 0.18 {
		moundH = 0.18
	}
	padH := 0.03

	// Infield clay apron
	mats.clay.addBox(0, padH*0.5, 0, w, padH, d)

	// Elevated circular stepped pitcher's mound centered toward -Z
	moundZ := -d * 0.12
	moundR := math.Min(w, d) * 0.34
	mats.clay.addCylinder(mbsbVec3{0, padH, moundZ}, mbsbVec3{0, padH + moundH*0.6, moundZ}, moundR, moundR*0.62, 16, true, true)
	mats.clay.addCylinder(mbsbVec3{0, padH + moundH*0.6, moundZ}, mbsbVec3{0, padH + moundH, moundZ}, moundR*0.62, moundR*0.36, 16, false, true)

	// White rubber pitcher's slab on mound crest
	slabW := math.Min(0.61, moundR*0.58)
	mats.rubber.addBox(0, padH+moundH+0.02, moundZ, slabW, 0.04, 0.15)

	// Home plate in front (+Z)
	plateZ := d * 0.34
	mats.rubber.addHomePlate(0, padH, plateZ, 1.0)

	// First & third base bags at left/right corners
	baseZ := -d * 0.05
	baseX := w * 0.36
	for _, sx := range []float64{-baseX, baseX} {
		mats.rubber.addBox(sx, padH+0.03, baseZ, 0.38, 0.06, 0.38)
		// Chalk baseline connecting home plate to base
		p0 := mbsbVec3{0, padH + 0.005, plateZ}
		p1 := mbsbVec3{sx, padH + 0.005, baseZ}
		diff := mbsbSub(p1, p0)
		blen := mbsbLen(diff)
		fwd := mbsbNormalize(diff)
		right := mbsbNormalize(mbsbCross(mbsbVec3{0, 1, 0}, fwd))
		mid := mbsbScale(mbsbAdd(p0, p1), 0.5)
		mats.rubber.addOrientedBox(mid, right, mbsbVec3{0, 1, 0}, fwd, 0.06, 0.01, blen)
	}

	// Foul pole stubs at rear corners
	poleH := math.Min(opts.fenceHeight*0.65, 2.8)
	for _, sx := range []float64{-w * 0.45, w * 0.45} {
		mats.steel.addCylinder(mbsbVec3{sx, padH, -d * 0.44}, mbsbVec3{sx, padH + poleH, -d * 0.44}, 0.04, 0.036, 8, true, true)
		mats.trim.addBox(sx, padH+poleH*0.55, -d*0.44, 0.04, poleH*0.5, 0.18)
	}

	// Optional bench along right edge
	if opts.bench {
		mbsbAddBench(mats, w*0.34, padH, d*0.26, math.Min(w*0.28, 1.8), 0.42, -0.5)
	}

	// Bats resting near home plate
	for i := 0; i < opts.bats; i++ {
		bx := -w*0.28 + float64(i)*0.12
		if bx > -0.35 {
			bx = -0.35 - float64(i%4)*0.10
		}
		mbsbAddBat(mats, mbsbVec3{bx, padH + 0.032, plateZ - 0.15}, mbsbVec3{0.2, 0.04, 1.0}, 0.84)
	}

	// Baseballs: one on mound crest, rest in bucket or scattered
	if opts.balls > 0 {
		mbsbAddBaseball(mats, 0.18, padH+moundH+0.037, moundZ+0.12, 0.037, rng)
	}
	if opts.balls > 1 {
		mbsbAddBallBucket(mats, -w*0.32, padH, d*0.26, opts.balls-1, rng)
	}
}

func mbsbBuildBatRack(mats *mbsbMats, opts mbsbOptions, rng *mbsbRNG) {
	rackW := math.Min(opts.width, 3.2)
	if rackW < 1.2 {
		rackW = opts.width
	}
	rackH := math.Min(opts.fenceHeight*0.45, 1.65)
	if rackH < 1.1 {
		rackH = 1.1
	}
	rackD := math.Min(opts.depth*0.35, 0.95)
	if rackD < 0.48 {
		rackD = 0.48
	}
	padH := 0.025

	// Grounded clay mat under rack
	mats.clay.addBox(0, padH*0.5, 0, rackW+1.2, padH, rackD+1.0)

	// Freestanding tubular steel A-frame uprights
	halfW := rackW * 0.46
	halfD := rackD * 0.42
	for _, sx := range []float64{-halfW, halfW} {
		// Front and back legs converging slightly at top
		mats.steel.addCylinder(mbsbVec3{sx, padH, halfD}, mbsbVec3{sx, padH + rackH, 0.06}, 0.028, 0.026, 8, true, true)
		mats.steel.addCylinder(mbsbVec3{sx, padH, -halfD}, mbsbVec3{sx, padH + rackH, -0.06}, 0.028, 0.026, 8, true, true)
		// Base foot rail
		mats.steel.addCylinder(mbsbVec3{sx, padH + 0.02, -halfD}, mbsbVec3{sx, padH + 0.02, halfD}, 0.026, 0.026, 6, true, true)
		// Mid tie bar
		mats.steel.addCylinder(mbsbVec3{sx, padH + rackH*0.52, -halfD * 0.55}, mbsbVec3{sx, padH + rackH*0.52, halfD * 0.55}, 0.022, 0.022, 6, true, true)
	}

	// Wooden base tray, middle slotted bat rail, and upper helmet shelf
	mats.wood.addBox(0, padH+0.09, 0, rackW, 0.045, rackD*0.52)
	mats.wood.addBox(0, padH+0.72, -0.05, rackW, 0.045, 0.16)
	mats.wood.addBox(0, padH+rackH-0.22, 0, rackW, 0.045, 0.30)
	// Team nameplate header at top
	mats.trim.addBox(0, padH+rackH-0.02, 0, rackW*0.92, 0.16, 0.06)

	// Bats loaded vertically into the rack
	for i := 0; i < opts.bats; i++ {
		frac := 0.5
		if opts.bats > 1 {
			frac = float64(i) / float64(opts.bats-1)
		}
		bx := -rackW*0.42 + frac*(rackW*0.84)
		leanZ := -0.08 + rng.rangeFloat(-0.02, 0.02)
		mbsbAddBat(mats, mbsbVec3{bx, padH + 0.112, 0.08}, mbsbVec3{rng.rangeFloat(-0.02, 0.02), 1.0, leanZ}, 0.85+rng.rangeFloat(-0.02, 0.02))
	}

	// Batting helmets on top shelf
	helmetCount := int(math.Max(2, math.Min(6, math.Round(rackW/0.45))))
	for i := 0; i < helmetCount; i++ {
		frac := 0.5
		if helmetCount > 1 {
			frac = float64(i) / float64(helmetCount-1)
		}
		hx := -rackW*0.38 + frac*(rackW*0.76)
		mbsbAddHelmet(mats, hx, padH+rackH-0.197, 0.02, 0.12, rng.rangeFloat(-0.35, 0.35))
	}

	// Ball bucket beside rack
	if opts.balls > 0 {
		mbsbAddBallBucket(mats, rackW*0.5+0.34, padH, 0.12, opts.balls, rng)
	}

	// Optional bench behind/beside rack
	if opts.bench {
		mbsbAddBench(mats, -rackW*0.5-0.95, 0, 0, 1.4, 0.42, 0.25)
	}
}

func mbsbBuildStadium(mats *mbsbMats, opts mbsbOptions, rng *mbsbRNG) {
	w := opts.width
	h := opts.fenceHeight
	d := opts.depth
	padH := 0.04

	// Infield clay apron
	mats.clay.addBox(0, padH*0.5, 0, w*1.08, padH, d*1.06)

	// 3-segment curved stadium backstop wall (brick core + team-colored padded front cushions)
	wallH := math.Min(h*0.34, 1.35)
	if wallH < 0.75 {
		wallH = h * 0.34
	}
	centerHalf := w * 0.26
	wingLen := w * 0.27
	wingAng := 24.0 * math.Pi / 180.0
	rearZ := -d * 0.40

	p0 := mbsbVec3{-centerHalf - wingLen*math.Cos(wingAng), padH, rearZ + wingLen*math.Sin(wingAng)}
	p1 := mbsbVec3{-centerHalf, padH, rearZ}
	p2 := mbsbVec3{centerHalf, padH, rearZ}
	p3 := mbsbVec3{centerHalf + wingLen*math.Cos(wingAng), padH, rearZ + wingLen*math.Sin(wingAng)}

	segs := [][2]mbsbVec3{{p0, p1}, {p1, p2}, {p2, p3}}
	for _, s := range segs {
		a, b := s[0], s[1]
		edge := mbsbSub(b, a)
		segLen := mbsbLen(edge)
		right := mbsbNormalize(edge)
		up := mbsbVec3{0, 1, 0}
		fwd := mbsbNormalize(mbsbCross(up, right))
		mid := mbsbScale(mbsbAdd(a, b), 0.5)

		// Brick/concrete wall core
		mats.clay.addOrientedBox(mbsbVec3{mid.x, padH + wallH*0.5, mid.z}, right, up, fwd, segLen, wallH, 0.28)
		// White concrete coping cap on top of wall
		mats.rubber.addOrientedBox(mbsbVec3{mid.x, padH + wallH + 0.035, mid.z}, right, up, fwd, segLen+0.04, 0.07, 0.34)

		// Segmented vertical stadium padding panels on front face
		pads := int(math.Max(2, math.Round(segLen/0.65)))
		padW := (segLen - 0.06*float64(pads)) / float64(pads)
		for i := 0; i < pads; i++ {
			t := -0.5 + (float64(i)+0.5)/float64(pads)
			pc := mbsbAdd(mbsbAdd(mbsbVec3{mid.x, padH + wallH*0.5, mid.z}, mbsbScale(right, t*segLen)), mbsbScale(fwd, 0.18))
			mats.trim.addOrientedBox(pc, right, up, fwd, padW, wallH*0.92, 0.09)
		}

		// Upper protective netting above wall
		cols := int(math.Max(4, math.Min(8, math.Round(segLen*2.0))))
		rows := int(math.Max(4, math.Min(7, math.Round((h-wallH)*1.6))))
		mats.netting.addChainLinkPanel(
			mbsbVec3{a.x, padH + wallH + 0.07, a.z},
			mbsbVec3{b.x, padH + wallH + 0.07, b.z},
			mbsbVec3{b.x, padH + h, b.z},
			mbsbVec3{a.x, padH + h, a.z},
			cols, rows, 0.009,
		)
		// Top tension cable bar
		mats.steel.addCylinder(mbsbVec3{a.x, padH + h, a.z}, mbsbVec3{b.x, padH + h, b.z}, 0.03, 0.03, 6, true, true)
	}

	// Tall steel netting support posts behind wall joints
	for _, bp := range []mbsbVec3{p0, p1, p2, p3} {
		mats.steel.addCylinder(mbsbVec3{bp.x, padH, bp.z - 0.10}, mbsbVec3{bp.x, padH + h + 0.15, bp.z - 0.10}, 0.06, 0.052, 8, true, true)
	}

	// Home plate + batter's boxes
	plateZ := d * 0.14
	mats.rubber.addHomePlate(0, padH, plateZ, 1.0)

	// On-deck circle (team trim outer disk + white inner disk)
	odX, odZ := -w*0.32, d*0.24
	odR := math.Min(0.75, math.Min(w, d)*0.18)
	mats.trim.addCylinder(mbsbVec3{odX, padH, odZ}, mbsbVec3{odX, padH + 0.014, odZ}, odR, odR, 18, true, true)
	mats.rubber.addCylinder(mbsbVec3{odX, padH + 0.014, odZ}, mbsbVec3{odX, padH + 0.020, odZ}, odR*0.68, odR*0.68, 16, false, true)

	// Optional bullpen/field bench on right side
	if opts.bench {
		mbsbAddBench(mats, w*0.30, padH, d*0.24, math.Min(w*0.32, 2.2), 0.45, -0.35)
	}

	// Bats near the on-deck circle
	for i := 0; i < opts.bats; i++ {
		ang := float64(i) * 0.45
		bx := odX + math.Cos(ang)*odR*0.55
		bz := odZ + math.Sin(ang)*odR*0.55
		mbsbAddBat(mats, mbsbVec3{bx, padH + 0.02, bz}, mbsbVec3{rng.rangeFloat(-0.15, 0.15), 1.0, rng.rangeFloat(-0.15, 0.15)}, 0.85)
	}

	// Ball bucket near right wall wing
	if opts.balls > 0 {
		mbsbAddBallBucket(mats, w*0.26, padH, rearZ+0.55, opts.balls, rng)
	}
}

func mbsbBuildScene(opts mbsbOptions) (*scenemodel.Built, mbsbReport, error) {
	mats := mbsbNewMats()
	rng := mbsbNewRNG(opts.seed)

	switch opts.preset {
	case "backstop":
		mbsbBuildBackstop(mats, opts, rng)
	case "dugout":
		mbsbBuildDugout(mats, opts, rng)
	case "battingcage":
		mbsbBuildBattingCage(mats, opts, rng)
	case "mound":
		mbsbBuildMound(mats, opts, rng)
	case "batrack":
		mbsbBuildBatRack(mats, opts, rng)
	case "stadium":
		mbsbBuildStadium(mats, opts, rng)
	default:
		return nil, mbsbReport{}, fmt.Errorf("gen mesh baseball: unsupported style %q", opts.preset)
	}

	matDefs := []struct {
		sub *mbsbSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "baseball_steel",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.69, Z: 0.72, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.netting,
			mat: scenemodel.Material{
				Name:      "baseball_netting",
				BaseColor: math3d.Vec4{X: 0.30, Y: 0.33, Z: 0.36, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.45,
			},
		},
		{
			sub: mats.clay,
			mat: scenemodel.Material{
				Name:      "baseball_clay",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.43, Z: 0.28, W: 1.0},
				Roughness: 0.92,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "baseball_rubber",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.93, Z: 0.90, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name:      "baseball_wood",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.64, Z: 0.45, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.leather,
			mat: scenemodel.Material{
				Name:      "baseball_leather",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.91, Z: 0.85, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "baseball_trim",
				BaseColor: math3d.Vec4{X: 0.66, Y: 0.15, Z: 0.16, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.08,
			},
		},
	}

	// Ground entire mesh on y=0 if any numerical drift occurred.
	minY := math.Inf(1)
	for _, def := range matDefs {
		for _, v := range def.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, def := range matDefs {
			for i := range def.sub.positions {
				def.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("baseball_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, mbsbReport{}, fmt.Errorf("gen mesh baseball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"baseball_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "baseball_" + opts.preset,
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

	rep := mbsbReport{
		Preset:      opts.preset,
		Width:       opts.width,
		FenceHeight: opts.fenceHeight,
		Depth:       opts.depth,
		Bats:        opts.bats,
		Balls:       opts.balls,
		Bench:       opts.bench,
		Seed:        opts.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mbsbCleanVec3(bMin),
		BoundsMax:   mbsbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbsbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mbsbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbaseball-*.tmp")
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

func mbsbWriteGLB(outPath string, opts mbsbOptions) (mbsbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbsbReport{}, errors.New("gen mesh baseball: output path is required")
	}
	built, rep, err := mbsbBuildScene(opts)
	if err != nil {
		return mbsbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbsbReport{}, fmt.Errorf("gen mesh baseball: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbsbReport{}, fmt.Errorf("gen mesh baseball: mkdir: %w", err)
	}
	if err := mbsbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbsbReport{}, fmt.Errorf("gen mesh baseball: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
