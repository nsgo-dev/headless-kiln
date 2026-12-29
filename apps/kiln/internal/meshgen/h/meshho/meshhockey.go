package meshho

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
	mhckDefaultPreset     = "goal"
	mhckDefaultWidth      = 1.83
	mhckDefaultGoalHeight = 1.22
	mhckDefaultDepth      = 1.12
	mhckDefaultNet        = true
	mhckDefaultSticks     = 2
	mhckDefaultPucks      = 3
	mhckDefaultGlass      = true
	mhckDefaultSeed       = int64(1)
	mhckMaxSticks         = 12
	mhckMaxPucks          = 24
)

var MeshhockeyCommand = &clikit.Command{
	Name:    "meshhockey",
	Summary: "Generate procedural ice and street hockey goal, dasher boards, penalty box, pond, street, and crease prop GLBs",
	Define:  mhckDefine,
}

type mhckOptions struct {
	preset     string
	width      float64
	goalHeight float64
	depth      float64
	net        bool
	sticks     int
	pucks      int
	glass      bool
	seed       int64
}

type mhckReport struct {
	Output     string     `json:"output"`
	Preset     string     `json:"preset"`
	Width      float64    `json:"width"`
	GoalHeight float64    `json:"goalHeight"`
	Depth      float64    `json:"depth"`
	Net        bool       `json:"net"`
	Sticks     int        `json:"sticks"`
	Pucks      int        `json:"pucks"`
	Glass      bool       `json:"glass"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  int        `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mhckResult struct {
	clikit.Result
	mhckReport
}

func mhckDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		width      float64
		goalHeight float64
		depth      float64
		net        bool
		sticks     int
		pucks      int
		glass      bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhckDefaultPreset, "hockey `style`: goal, boards, penaltybox, pond, street, or crease")
	fs.Float64Var(&width, "width", mhckDefaultWidth, "goal, board section, or booth `width` in meters (> 0)")
	fs.Float64Var(&goalHeight, "goal-height", mhckDefaultGoalHeight, "goal cage or dasher board `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mhckDefaultDepth, "goal cage or booth `depth` in meters (> 0)")
	fs.BoolVar(&net, "net", mhckDefaultNet, "include woven nylon goal net mesh")
	fs.IntVar(&sticks, "sticks", mhckDefaultSticks, "number of hockey `sticks` to place (0..12)")
	fs.IntVar(&pucks, "pucks", mhckDefaultPucks, "number of vulcanized rubber `pucks` to scatter (0..24)")
	fs.BoolVar(&glass, "glass", mhckDefaultGlass, "include clear plexiglass shielding for boards and penaltybox")
	fs.Int64Var(&seed, "seed", mhckDefaultSeed, "deterministic PRNG `seed` for prop placement and snow variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hockey takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hockey needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "goal", "boards", "penaltybox", "pond", "street", "crease":
		default:
			return clikit.Usagef("-style must be goal, boards, penaltybox, pond, street, or crease, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(goalHeight) || math.IsInf(goalHeight, 0) || goalHeight <= 0 {
			return clikit.Usagef("-goal-height must be finite and > 0, got %v", goalHeight)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if sticks < 0 || sticks > mhckMaxSticks {
			return clikit.Usagef("-sticks must be in [0, %d], got %d", mhckMaxSticks, sticks)
		}
		if pucks < 0 || pucks > mhckMaxPucks {
			return clikit.Usagef("-pucks must be in [0, %d], got %d", mhckMaxPucks, pucks)
		}

		opts := mhckOptions{
			preset:     preset,
			width:      width,
			goalHeight: goalHeight,
			depth:      depth,
			net:        net,
			sticks:     sticks,
			pucks:      pucks,
			glass:      glass,
			seed:       seed,
		}

		rep, err := mhckWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhckResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhockey"},
			mhckReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, w=%.2f, h=%.2f, d=%.2f, net=%t, glass=%t, sticks=%d, pucks=%d, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.GoalHeight, rep.Depth, rep.Net, rep.Glass,
				rep.Sticks, rep.Pucks, rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mhckVec3 struct {
	x, y, z float64
}

func mhckAdd(a, b mhckVec3) mhckVec3           { return mhckVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mhckSub(a, b mhckVec3) mhckVec3           { return mhckVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mhckScale(a mhckVec3, s float64) mhckVec3 { return mhckVec3{a.x * s, a.y * s, a.z * s} }
func mhckLerp(a, b mhckVec3, t float64) mhckVec3 {
	return mhckVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mhckCross(a, b mhckVec3) mhckVec3 {
	return mhckVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhckDot(a, b mhckVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mhckLen(a mhckVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mhckNormalize(a mhckVec3) mhckVec3 {
	l := mhckLen(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return mhckVec3{0, 1, 0}
	}
	return mhckVec3{a.x / l, a.y / l, a.z / l}
}

func mhckRotateY(v mhckVec3, angle float64) mhckVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mhckVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

type mhckRNG struct {
	state uint64
}

func mhckNewRNG(seed int64) *mhckRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhckRNG{state: s}
}

func (r *mhckRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhckRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mhckRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mhckSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhckSubmesh) addVertex(p, n mhckVec3, u, v float64) uint32 {
	un := mhckNormalize(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(un.x), Y: float32(un.y), Z: float32(un.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhckSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhckSubmesh) addQuad(a, b, c, d, n mhckVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

type mhckMaterials struct {
	frameRed     *mhckSubmesh
	netWhite     *mhckSubmesh
	iceBlue      *mhckSubmesh
	boardsWhite  *mhckSubmesh
	kickYellow   *mhckSubmesh
	glassClear   *mhckSubmesh
	woodStick    *mhckSubmesh
	rubberPuck   *mhckSubmesh
	lightRed     *mhckSubmesh
	steelDark    *mhckSubmesh
	streetOrange *mhckSubmesh
}

func mhckNewMaterials() *mhckMaterials {
	return &mhckMaterials{
		frameRed:     &mhckSubmesh{},
		netWhite:     &mhckSubmesh{},
		iceBlue:      &mhckSubmesh{},
		boardsWhite:  &mhckSubmesh{},
		kickYellow:   &mhckSubmesh{},
		glassClear:   &mhckSubmesh{},
		woodStick:    &mhckSubmesh{},
		rubberPuck:   &mhckSubmesh{},
		lightRed:     &mhckSubmesh{},
		steelDark:    &mhckSubmesh{},
		streetOrange: &mhckSubmesh{},
	}
}

func (m *mhckMaterials) all() []*mhckSubmesh {
	return []*mhckSubmesh{
		m.frameRed,
		m.netWhite,
		m.iceBlue,
		m.boardsWhite,
		m.kickYellow,
		m.glassClear,
		m.woodStick,
		m.rubberPuck,
		m.lightRed,
		m.steelDark,
		m.streetOrange,
	}
}

func mhckAddBox(sub *mhckSubmesh, center, size mhckVec3) {
	mhckAddRotatedBox(sub, center, size, 0)
}

func mhckAddRotatedBox(sub *mhckSubmesh, center, size mhckVec3, yaw float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xf := func(lx, ly, lz float64) mhckVec3 {
		return mhckAdd(center, mhckRotateY(mhckVec3{lx, ly, lz}, yaw))
	}
	nf := func(nx, ny, nz float64) mhckVec3 {
		return mhckNormalize(mhckRotateY(mhckVec3{nx, ny, nz}, yaw))
	}
	// +Z front
	sub.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), 0, 0, 1, 1)
	// -Z back
	sub.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), 0, 0, 1, 1)
	// +X right
	sub.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), 0, 0, 1, 1)
	// -X left
	sub.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), 0, 0, 1, 1)
	// +Y top
	sub.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), 0, 0, 1, 1)
	// -Y bottom
	sub.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), 0, 0, 1, 1)
}

func mhckBasis(dir mhckVec3) (mhckVec3, mhckVec3, mhckVec3) {
	fwd := mhckNormalize(dir)
	ref := mhckVec3{0, 1, 0}
	if math.Abs(mhckDot(fwd, ref)) > 0.95 {
		ref = mhckVec3{1, 0, 0}
	}
	right := mhckNormalize(mhckCross(ref, fwd))
	up := mhckNormalize(mhckCross(fwd, right))
	return right, up, fwd
}

func mhckAddOrientedBox(sub *mhckSubmesh, p0, p1 mhckVec3, width, height float64) {
	seg := mhckSub(p1, p0)
	length := mhckLen(seg)
	if length <= 1e-6 || width <= 1e-6 || height <= 1e-6 {
		return
	}
	right, up, fwd := mhckBasis(seg)
	hw, hh := width*0.5, height*0.5
	pt := func(base mhckVec3, sx, sy float64) mhckVec3 {
		return mhckAdd(base, mhckAdd(mhckScale(right, sx), mhckScale(up, sy)))
	}
	a0 := pt(p0, -hw, -hh)
	b0 := pt(p0, hw, -hh)
	c0 := pt(p0, hw, hh)
	d0 := pt(p0, -hw, hh)

	a1 := pt(p1, -hw, -hh)
	b1 := pt(p1, hw, -hh)
	c1 := pt(p1, hw, hh)
	d1 := pt(p1, -hw, hh)

	sub.addQuad(b0, b1, c1, c0, right, 0, 0, 1, 1)
	sub.addQuad(a1, a0, d0, d1, mhckScale(right, -1), 0, 0, 1, 1)
	sub.addQuad(c0, d0, d1, c1, up, 1, 0, 0, 1)
	sub.addQuad(a1, b1, b0, a0, mhckScale(up, -1), 0, 0, 1, 1)
	sub.addQuad(b0, a0, d0, c0, mhckScale(fwd, -1), 0, 0, 1, 1)
	sub.addQuad(a1, b1, c1, d1, fwd, 0, 0, 1, 1)
}

func mhckAddTube(sub *mhckSubmesh, p0, p1 mhckVec3, radius float64, segs int, cap0, cap1 bool) {
	seg := mhckSub(p1, p0)
	length := mhckLen(seg)
	if length <= 1e-6 || radius <= 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	right, up, fwd := mhckBasis(seg)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mhckAdd(mhckScale(right, ca), mhckScale(up, sa))
		off := mhckScale(n, radius)
		ring0[i] = sub.addVertex(mhckAdd(p0, off), n, t, 0)
		ring1[i] = sub.addVertex(mhckAdd(p1, off), n, t, length)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ring0[i], ring0[i+1], ring1[i+1])
		sub.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 {
		n0 := mhckScale(fwd, -1)
		center := sub.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mhckScale(mhckAdd(mhckScale(right, ca), mhckScale(up, sa)), radius)
			capRing[i] = sub.addVertex(mhckAdd(p0, off), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(center, capRing[(i+1)%segs], capRing[i])
		}
	}
	if cap1 {
		n1 := fwd
		center := sub.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			off := mhckScale(mhckAdd(mhckScale(right, ca), mhckScale(up, sa)), radius)
			capRing[i] = sub.addVertex(mhckAdd(p1, off), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(center, capRing[i], capRing[(i+1)%segs])
		}
	}
}

func mhckAddCurveTube(sub *mhckSubmesh, pts []mhckVec3, radius float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mhckAddTube(sub, pts[i], pts[i+1], radius, segs, i == 0, i == len(pts)-2)
		if i > 0 {
			mhckAddSphere(sub, pts[i], radius*1.02, 4, segs)
		}
	}
}

func mhckAddSphere(sub *mhckSubmesh, center mhckVec3, radius float64, latSegs, lonSegs int) {
	if radius <= 1e-6 {
		return
	}
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			n := mhckVec3{sp * math.Cos(theta), cp, sp * math.Sin(theta)}
			p := mhckAdd(center, mhckScale(n, radius))
			row[lon] = sub.addVertex(p, n, u, v)
		}
		grid[lat] = row
	}
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			a := grid[lat][lon]
			b := grid[lat+1][lon]
			c := grid[lat+1][lon+1]
			d := grid[lat][lon+1]
			if lat > 0 {
				sub.addTri(a, d, b)
			}
			if lat < latSegs-1 {
				sub.addTri(b, d, c)
			}
		}
	}
}

func mhckAddHalfDisc(sub *mhckSubmesh, center mhckVec3, radius, thickness float64, segs int) {
	if radius <= 1e-6 || thickness <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	y0 := center.y
	y1 := center.y + thickness
	// Semi-circle spanning angle [0..Pi] in +Z half-plane (x = cos, z = sin).
	topCenter := sub.addVertex(mhckVec3{center.x, y1, center.z}, mhckVec3{0, 1, 0}, 0.5, 0.5)
	botCenter := sub.addVertex(mhckVec3{center.x, y0, center.z}, mhckVec3{0, -1, 0}, 0.5, 0.5)

	topArc := make([]uint32, segs+1)
	botArc := make([]uint32, segs+1)
	pts := make([]mhckVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * math.Pi
		px := center.x + math.Cos(ang)*radius
		pz := center.z + math.Sin(ang)*radius
		pts[i] = mhckVec3{px, y0, pz}
		topArc[i] = sub.addVertex(mhckVec3{px, y1, pz}, mhckVec3{0, 1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		botArc[i] = sub.addVertex(mhckVec3{px, y0, pz}, mhckVec3{0, -1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < segs; i++ {
		sub.addTri(topCenter, topArc[i+1], topArc[i])
		sub.addTri(botCenter, botArc[i], botArc[i+1])
		// Outer rim
		p0 := pts[i]
		p1 := pts[i+1]
		angMid := (float64(i) + 0.5) / float64(segs) * math.Pi
		n := mhckVec3{math.Cos(angMid), 0, math.Sin(angMid)}
		sub.addQuad(
			mhckVec3{p1.x, y0, p1.z},
			mhckVec3{p0.x, y0, p0.z},
			mhckVec3{p0.x, y1, p0.z},
			mhckVec3{p1.x, y1, p1.z},
			n, 1, 0, 0, 1,
		)
	}
	// Back straight edge at z = center.z
	sub.addQuad(
		mhckVec3{center.x + radius, y0, center.z},
		mhckVec3{center.x - radius, y0, center.z},
		mhckVec3{center.x - radius, y1, center.z},
		mhckVec3{center.x + radius, y1, center.z},
		mhckVec3{0, 0, -1}, 1, 0, 0, 1,
	)
}

func mhckAddNetPanel(sub *mhckSubmesh, p00, p10, p11, p01 mhckVec3, cols, rows int, cordR float64) {
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	eval := func(u, v float64) mhckVec3 {
		bot := mhckLerp(p00, p10, u)
		top := mhckLerp(p01, p11, u)
		return mhckLerp(bot, top, v)
	}
	for c := 0; c <= cols; c++ {
		u := float64(c) / float64(cols)
		mhckAddOrientedBox(sub, eval(u, 0), eval(u, 1), cordR*2, cordR*2)
	}
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows)
		mhckAddOrientedBox(sub, eval(0, v), eval(1, v), cordR*2, cordR*2)
	}
}

func mhckAddHockeyStick(mats *mhckMaterials, heel mhckVec3, yaw, tilt, scale float64, leftHanded bool) {
	shaftLen := 1.48 * scale
	shaftW := 0.022 * scale
	shaftT := 0.030 * scale
	bladeLen := 0.27 * scale
	bladeH := 0.064 * scale
	bladeT := 0.011 * scale
	dirSign := 1.0
	if leftHanded {
		dirSign = -1.0
	}

	// Lie angle around 55 degrees from horizontal ice surface.
	lie := 54.0 * math.Pi / 180.0
	local := func(x, y, z float64) mhckVec3 {
		// Apply slight side tilt around X, then yaw around Y.
		ct, st := math.Cos(tilt), math.Sin(tilt)
		ty := y*ct - z*st
		tz := y*st + z*ct
		return mhckAdd(heel, mhckRotateY(mhckVec3{x, ty, tz}, yaw))
	}

	// Blade sits along local +X or -X from heel.
	bladeStart := local(0, bladeH*0.5, 0)
	bladeMid := local(dirSign*bladeLen*0.55, bladeH*0.5, 0.012*scale)
	bladeTip := local(dirSign*bladeLen, bladeH*0.52, 0.028*scale)
	mhckAddOrientedBox(mats.woodStick, bladeStart, bladeMid, bladeT, bladeH)
	mhckAddOrientedBox(mats.rubberPuck, bladeMid, bladeTip, bladeT*1.12, bladeH*0.98)

	// Shaft rises from heel at lie angle in opposite X direction.
	shaftBot := local(0, bladeH*0.45, 0)
	sx := -dirSign * math.Cos(lie) * shaftLen
	sy := bladeH*0.45 + math.Sin(lie)*shaftLen
	shaftTop := local(sx, sy, 0)
	gripStart := mhckLerp(shaftBot, shaftTop, 0.84)

	mhckAddOrientedBox(mats.woodStick, shaftBot, gripStart, shaftW, shaftT)
	mhckAddOrientedBox(mats.rubberPuck, gripStart, shaftTop, shaftW*1.12, shaftT*1.12)
}

func mhckAddPuck(mats *mhckMaterials, center mhckVec3) {
	// Standard vulcanized rubber hockey puck: 76.2mm diameter, 25.4mm thick.
	const r = 0.0381
	const h = 0.0254
	mhckAddTube(mats.rubberPuck,
		mhckVec3{center.x, center.y, center.z},
		mhckVec3{center.x, center.y + h, center.z},
		r, 12, true, true,
	)
}

func mhckAddGoalCage(mats *mhckMaterials, w, h, d float64, includeNet, includeBeacon bool) {
	tubeR := math.Max(0.024, math.Min(w, h)*0.024)
	hw := w * 0.5
	segs := 10

	// Front left & right vertical posts and top crossbar.
	mhckAddTube(mats.frameRed, mhckVec3{-hw, 0, 0}, mhckVec3{-hw, h, 0}, tubeR, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{hw, 0, 0}, mhckVec3{hw, h, 0}, tubeR, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{-hw, h, 0}, mhckVec3{hw, h, 0}, tubeR, segs, true, true)
	mhckAddSphere(mats.frameRed, mhckVec3{-hw, h, 0}, tubeR*1.06, 4, segs)
	mhckAddSphere(mats.frameRed, mhckVec3{hw, h, 0}, tubeR*1.06, 4, segs)

	// Curved bottom rear skirt (U-shaped NHL profile) and curved top rear frame.
	arcSteps := 12
	botCurve := make([]mhckVec3, arcSteps+1)
	topCurve := make([]mhckVec3, arcSteps+1)
	topDepth := d * 0.56
	for i := 0; i <= arcSteps; i++ {
		t := float64(i) / float64(arcSteps)
		ang := math.Pi * t // 0 at +X, Pi at -X
		cx := math.Cos(ang) * hw
		czBot := -math.Sin(ang) * d
		czTop := -math.Sin(ang) * topDepth
		// Flatten sides slightly near front posts for authentic NHL bell-shaped base.
		sideBlend := math.Pow(math.Sin(ang), 0.72)
		botCurve[i] = mhckVec3{cx, tubeR, -sideBlend * d}
		topCurve[i] = mhckVec3{cx, h, -sideBlend * topDepth}
		_ = czBot
		_ = czTop
	}
	mhckAddCurveTube(mats.frameRed, botCurve, tubeR*0.92, 8)
	mhckAddCurveTube(mats.frameRed, topCurve, tubeR*0.86, 8)

	// Rear center vertical spine + bottom white foam padding skirt.
	rearBot := botCurve[arcSteps/2]
	rearTop := topCurve[arcSteps/2]
	mhckAddTube(mats.frameRed, rearBot, rearTop, tubeR*0.82, 8, true, true)

	// White protective bottom skirt padding wrapped around the lower rear tubing.
	padCurve := make([]mhckVec3, len(botCurve))
	for i, p := range botCurve {
		padCurve[i] = mhckVec3{p.x * 0.985, p.y + tubeR*0.45, p.z * 0.985}
	}
	mhckAddCurveTube(mats.boardsWhite, padCurve, tubeR*1.35, 6)

	// Woven white nylon netting across top roof and curved rear/side walls.
	if includeNet {
		cordR := math.Max(0.0035, tubeR*0.16)
		// Rear & side wall vertical ribs + horizontal rings connecting botCurve to topCurve.
		netRows := 8
		for i := 0; i <= arcSteps; i++ {
			mhckAddOrientedBox(mats.netWhite, botCurve[i], topCurve[i], cordR*2, cordR*2)
		}
		for r := 1; r < netRows; r++ {
			v := float64(r) / float64(netRows)
			for i := 0; i < arcSteps; i++ {
				p0 := mhckLerp(botCurve[i], topCurve[i], v)
				p1 := mhckLerp(botCurve[i+1], topCurve[i+1], v)
				mhckAddOrientedBox(mats.netWhite, p0, p1, cordR*2, cordR*2)
			}
		}
		// Top roof net from crossbar to topCurve.
		roofRows := 5
		for i := 0; i <= arcSteps; i++ {
			frontPt := mhckVec3{topCurve[i].x, h, 0}
			mhckAddOrientedBox(mats.netWhite, frontPt, topCurve[i], cordR*2, cordR*2)
		}
		for r := 1; r < roofRows; r++ {
			v := float64(r) / float64(roofRows)
			for i := 0; i < arcSteps; i++ {
				f0 := mhckVec3{topCurve[i].x, h, 0}
				f1 := mhckVec3{topCurve[i+1].x, h, 0}
				p0 := mhckLerp(f0, topCurve[i], v)
				p1 := mhckLerp(f1, topCurve[i+1], v)
				mhckAddOrientedBox(mats.netWhite, p0, p1, cordR*2, cordR*2)
			}
		}
	}

	// Goal light beacon mounted behind rear center spine.
	if includeBeacon {
		beaconBase := mhckVec3{0, h * 0.72, rearBot.z - 0.14}
		mhckAddTube(mats.steelDark, mhckVec3{0, 0, beaconBase.z}, beaconBase, 0.022, 8, true, true)
		mhckAddBox(mats.rubberPuck, mhckVec3{0, 0.02, beaconBase.z}, mhckVec3{0.18, 0.04, 0.18})
		mhckAddTube(mats.rubberPuck, beaconBase, mhckAdd(beaconBase, mhckVec3{0, 0.07, 0}), 0.075, 10, true, true)
		mhckAddSphere(mats.lightRed, mhckAdd(beaconBase, mhckVec3{0, 0.11, 0}), 0.068, 6, 12)
	}
}

func mhckScatterSticksAndPucks(mats *mhckMaterials, rng *mhckRNG, sticks, pucks int, w, d float64, frontZ float64) {
	hw := w * 0.5
	for i := 0; i < sticks; i++ {
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		x := side*(hw+0.28+float64(i/2)*0.22) + rng.rangeF(-0.08, 0.08)
		z := frontZ + rng.rangeF(-0.15, 0.45)
		yaw := rng.rangeF(-0.6, 0.6)
		if side < 0 {
			yaw += math.Pi
		}
		// Slight lean so stick rests near ground cleanly.
		mhckAddHockeyStick(mats, mhckVec3{x, 0.005, z}, yaw, rng.rangeF(-0.06, 0.06), 1.0, i%2 == 0)
	}
	for i := 0; i < pucks; i++ {
		px := rng.rangeF(-hw*0.95, hw*0.95)
		pz := rng.rangeF(-d*0.55, frontZ+0.85)
		mhckAddPuck(mats, mhckVec3{px, 0, pz})
	}
}

func mhckBuildGoal(mats *mhckMaterials, opts mhckOptions, rng *mhckRNG) {
	mhckAddGoalCage(mats, opts.width, opts.goalHeight, opts.depth, opts.net, true)
	mhckScatterSticksAndPucks(mats, rng, opts.sticks, opts.pucks, opts.width, opts.depth, 0.35)
}

func mhckBuildCrease(mats *mhckMaterials, opts mhckOptions, rng *mhckRNG) {
	mhckAddGoalCage(mats, opts.width, opts.goalHeight, opts.depth, opts.net, true)

	// Blue semi-circular NHL ice crease pad extending in +Z from goal line.
	creaseR := math.Max(opts.width*0.95, 1.83)
	padH := 0.014
	mhckAddHalfDisc(mats.iceBlue, mhckVec3{0, 0, 0}, creaseR, padH, 24)

	// Red goal line across the front of the crease and red crease border arc.
	lineW := creaseR * 2.35
	mhckAddBox(mats.frameRed, mhckVec3{0, padH + 0.003, 0}, mhckVec3{lineW, 0.006, 0.05})
	borderPts := make([]mhckVec3, 19)
	for i := 0; i <= 18; i++ {
		ang := float64(i) / 18.0 * math.Pi
		borderPts[i] = mhckVec3{math.Cos(ang) * creaseR, padH + 0.004, math.Sin(ang) * creaseR}
	}
	mhckAddCurveTube(mats.frameRed, borderPts, 0.012, 6)

	// Scatter pucks across the crease and inside the cage, plus sticks beside the crease.
	mhckScatterSticksAndPucks(mats, rng, opts.sticks, opts.pucks, opts.width, opts.depth, creaseR*0.55)
}

func mhckBuildBoards(mats *mhckMaterials, opts mhckOptions, rng *mhckRNG) {
	// Curved rink corner dasher board section.
	arcLen := math.Max(opts.width*1.8, 2.8)
	boardH := opts.goalHeight
	boardT := math.Max(0.11, math.Min(opts.depth*0.14, 0.22))
	sweep := math.Pi / 3.0 // 60-degree corner curve
	radius := arcLen / sweep

	kickH := boardH * 0.18
	capH := math.Max(0.055, boardH*0.065)
	panelH := math.Max(0.1, boardH-kickH-capH)
	glassH := boardH * 1.15

	segs := 14
	addArcWall := func(sub *mhckSubmesh, y0, y1, rInner, rOuter float64) {
		for i := 0; i < segs; i++ {
			a0 := -sweep*0.5 + sweep*float64(i)/float64(segs)
			a1 := -sweep*0.5 + sweep*float64(i+1)/float64(segs)
			am := 0.5 * (a0 + a1)

			// Center curve around (0, 0, -radius) so front face passes through z=0 at center.
			pt := func(r, a, y float64) mhckVec3 {
				return mhckVec3{math.Sin(a) * r, y, math.Cos(a)*r - radius}
			}
			in0b, in1b := pt(rInner, a0, y0), pt(rInner, a1, y0)
			in0t, in1t := pt(rInner, a0, y1), pt(rInner, a1, y1)
			out0b, out1b := pt(rOuter, a0, y0), pt(rOuter, a1, y0)
			out0t, out1t := pt(rOuter, a0, y1), pt(rOuter, a1, y1)

			nOut := mhckVec3{math.Sin(am), 0, math.Cos(am)}
			nIn := mhckScale(nOut, -1)

			sub.addQuad(out0b, out1b, out1t, out0t, nOut, 0, 0, 1, 1)
			sub.addQuad(in1b, in0b, in0t, in1t, nIn, 0, 0, 1, 1)
			sub.addQuad(in0t, out0t, out1t, in1t, mhckVec3{0, 1, 0}, 0, 0, 1, 1)
			sub.addQuad(out0b, in0b, in1b, out1b, mhckVec3{0, -1, 0}, 0, 0, 1, 1)
			if i == 0 {
				sub.addQuad(in0b, out0b, out0t, in0t, mhckVec3{-math.Cos(a0), 0, math.Sin(a0)}, 0, 0, 1, 1)
			}
			if i == segs-1 {
				sub.addQuad(out1b, in1b, in1t, out1t, mhckVec3{math.Cos(a1), 0, -math.Sin(a1)}, 0, 0, 1, 1)
			}
		}
	}

	rFront := radius
	rBack := radius - boardT

	// Yellow kickplate, white dasher panel, red cap rail.
	addArcWall(mats.kickYellow, 0, kickH, rBack, rFront)
	addArcWall(mats.boardsWhite, kickH, kickH+panelH, rBack, rFront)
	addArcWall(mats.frameRed, boardH-capH, boardH, rBack-0.015, rFront+0.015)

	// Rear structural backing ribs.
	ribCount := 5
	for i := 0; i < ribCount; i++ {
		a := -sweep*0.46 + sweep*0.92*float64(i)/float64(ribCount-1)
		rx := math.Sin(a) * (rBack - 0.06)
		rz := math.Cos(a)*(rBack-0.06) - radius
		mhckAddRotatedBox(mats.steelDark, mhckVec3{rx, boardH * 0.5, rz}, mhckVec3{0.06, boardH, 0.12}, a)
	}

	// Optional clear plexiglass shielding and stanchions.
	if opts.glass {
		addArcWall(mats.glassClear, boardH, boardH+glassH, rFront-0.055, rFront-0.032)
		stanchions := 5
		for i := 0; i < stanchions; i++ {
			a := -sweep*0.48 + sweep*0.96*float64(i)/float64(stanchions-1)
			sx := math.Sin(a) * (rFront - 0.044)
			sz := math.Cos(a)*(rFront-0.044) - radius
			mhckAddRotatedBox(mats.steelDark, mhckVec3{sx, boardH + glassH*0.5, sz}, mhckVec3{0.042, glassH + 0.04, 0.055}, a)
		}
	}

	// Optional sticks leaning against boards and pucks near kickplate.
	for i := 0; i < opts.sticks; i++ {
		a := rng.rangeF(-sweep*0.35, sweep*0.35)
		sx := math.Sin(a) * (rFront + 0.16)
		sz := math.Cos(a)*(rFront+0.16) - radius
		mhckAddHockeyStick(mats, mhckVec3{sx, 0.005, sz}, a+rng.rangeF(-0.2, 0.2), -0.14, 1.0, i%2 == 0)
	}
	for i := 0; i < opts.pucks; i++ {
		a := rng.rangeF(-sweep*0.42, sweep*0.42)
		dist := rng.rangeF(0.12, 0.65)
		px := math.Sin(a) * (rFront + dist)
		pz := math.Cos(a)*(rFront+dist) - radius
		mhckAddPuck(mats, mhckVec3{px, 0, pz})
	}
}

func mhckBuildPenaltyBox(mats *mhckMaterials, opts mhckOptions, rng *mhckRNG) {
	w := math.Max(opts.width, 1.6)
	h := opts.goalHeight
	d := math.Max(opts.depth, 1.1)
	hw := w * 0.5
	wallT := 0.10
	floorH := 0.06
	kickH := h * 0.18
	capH := 0.06
	glassH := h * 1.05

	// Rubberized floor deck grounded on y=0.
	mhckAddBox(mats.rubberPuck, mhckVec3{0, floorH * 0.5, -d * 0.5}, mhckVec3{w, floorH, d})

	// Front dasher wall split into main section (left 70%) + hinged gate (right 30%).
	gateW := w * 0.30
	mainW := w - gateW
	mainCX := -hw + mainW*0.5
	gateCX := hw - gateW*0.5

	// Main front wall.
	mhckAddBox(mats.kickYellow, mhckVec3{mainCX, kickH * 0.5, -wallT * 0.5}, mhckVec3{mainW - 0.02, kickH, wallT})
	mhckAddBox(mats.boardsWhite, mhckVec3{mainCX, kickH + (h-kickH-capH)*0.5, -wallT * 0.5}, mhckVec3{mainW - 0.02, h - kickH - capH, wallT})
	mhckAddBox(mats.frameRed, mhckVec3{mainCX, h - capH*0.5, -wallT * 0.5}, mhckVec3{mainW, capH, wallT + 0.02})

	// Entry gate slightly ajar with dark steel hinges and latch.
	gateYaw := 0.16
	mhckAddRotatedBox(mats.kickYellow, mhckVec3{gateCX, kickH * 0.5, -wallT*0.5 + 0.03}, mhckVec3{gateW - 0.04, kickH, wallT * 0.85}, gateYaw)
	mhckAddRotatedBox(mats.boardsWhite, mhckVec3{gateCX, kickH + (h-kickH-capH)*0.5, -wallT*0.5 + 0.03}, mhckVec3{gateW - 0.04, h - kickH - capH, wallT * 0.85}, gateYaw)
	mhckAddRotatedBox(mats.frameRed, mhckVec3{gateCX, h - capH*0.5, -wallT*0.5 + 0.03}, mhckVec3{gateW - 0.03, capH, wallT}, gateYaw)
	// Hinges and latch.
	mhckAddBox(mats.steelDark, mhckVec3{hw - 0.03, h * 0.32, -wallT * 0.5}, mhckVec3{0.05, 0.10, 0.13})
	mhckAddBox(mats.steelDark, mhckVec3{hw - 0.03, h * 0.72, -wallT * 0.5}, mhckVec3{0.05, 0.10, 0.13})
	mhckAddBox(mats.steelDark, mhckVec3{hw - gateW + 0.03, h * 0.80, 0.03}, mhckVec3{0.08, 0.05, 0.06})

	// Left, right, and rear enclosure walls.
	mhckAddBox(mats.boardsWhite, mhckVec3{-hw + wallT*0.5, h * 0.5, -d * 0.5}, mhckVec3{wallT, h, d})
	mhckAddBox(mats.frameRed, mhckVec3{-hw + wallT*0.5, h + capH*0.3, -d * 0.5}, mhckVec3{wallT + 0.02, capH * 0.8, d})
	mhckAddBox(mats.boardsWhite, mhckVec3{hw - wallT*0.5, h * 0.5, -d * 0.5}, mhckVec3{wallT, h, d})
	mhckAddBox(mats.frameRed, mhckVec3{hw - wallT*0.5, h + capH*0.3, -d * 0.5}, mhckVec3{wallT + 0.02, capH * 0.8, d})
	mhckAddBox(mats.boardsWhite, mhckVec3{0, h * 0.5, -d + wallT*0.5}, mhckVec3{w, h, wallT})
	mhckAddBox(mats.frameRed, mhckVec3{0, h + capH*0.3, -d + wallT*0.5}, mhckVec3{w, capH * 0.8, wallT + 0.02})

	// Interior wooden player bench with dark steel legs.
	benchW := w - wallT*2 - 0.12
	benchD := math.Min(0.38, d*0.34)
	benchY := 0.48
	benchZ := -d + wallT + benchD*0.5 + 0.06
	mhckAddBox(mats.woodStick, mhckVec3{0, benchY, benchZ}, mhckVec3{benchW, 0.05, benchD})
	for _, lx := range []float64{-benchW * 0.42, 0, benchW * 0.42} {
		mhckAddBox(mats.steelDark, mhckVec3{lx, floorH + (benchY-floorH)*0.5, benchZ}, mhckVec3{0.05, benchY - floorH, benchD * 0.8})
	}

	// Optional plexiglass front and side shielding with stanchions.
	if opts.glass {
		glassY := h + glassH*0.5
		mhckAddBox(mats.glassClear, mhckVec3{mainCX, glassY, -wallT * 0.5}, mhckVec3{mainW - 0.04, glassH, 0.022})
		mhckAddBox(mats.glassClear, mhckVec3{-hw + wallT*0.5, glassY, -d * 0.5}, mhckVec3{0.022, glassH, d - 0.06})
		mhckAddBox(mats.glassClear, mhckVec3{hw - wallT*0.5, glassY, -d * 0.5}, mhckVec3{0.022, glassH, d - 0.06})
		for _, sx := range []float64{-hw + wallT*0.5, mainCX + mainW*0.5 - 0.02, hw - wallT*0.5} {
			mhckAddBox(mats.steelDark, mhckVec3{sx, glassY, -wallT * 0.5}, mhckVec3{0.045, glassH + 0.04, 0.055})
		}
		mhckAddBox(mats.steelDark, mhckVec3{-hw + wallT*0.5, glassY, -d + wallT*0.5}, mhckVec3{0.05, glassH + 0.04, 0.05})
		mhckAddBox(mats.steelDark, mhckVec3{hw - wallT*0.5, glassY, -d + wallT*0.5}, mhckVec3{0.05, glassH + 0.04, 0.05})
	}

	// Optional sticks resting inside the penalty box and pucks on bench/floor.
	for i := 0; i < opts.sticks; i++ {
		sx := -hw + wallT + 0.14 + float64(i%4)*0.12
		sz := -d + wallT + 0.18 + float64(i/4)*0.10
		mhckAddHockeyStick(mats, mhckVec3{sx, floorH, sz}, rng.rangeF(-0.3, 0.3), -0.05, 0.95, i%2 == 0)
	}
	for i := 0; i < opts.pucks; i++ {
		px := rng.rangeF(-benchW*0.42, benchW*0.42)
		if i%2 == 0 {
			mhckAddPuck(mats, mhckVec3{px, benchY + 0.025, benchZ + rng.rangeF(-0.08, 0.08)})
		} else {
			mhckAddPuck(mats, mhckVec3{px, floorH, rng.rangeF(-d*0.45, -wallT-0.12)})
		}
	}
}

func mhckBuildPond(mats *mhckMaterials, opts mhckOptions, rng *mhckRNG) {
	w, h, d := opts.width, opts.goalHeight, opts.depth
	hw := w * 0.5
	postT := math.Max(0.065, math.Min(w, h)*0.06)

	// Rustic timber posts, crossbar, wooden base skids, and rear framing.
	mhckAddBox(mats.woodStick, mhckVec3{-hw, h * 0.5, 0}, mhckVec3{postT, h, postT})
	mhckAddBox(mats.woodStick, mhckVec3{hw, h * 0.5, 0}, mhckVec3{postT, h, postT})
	mhckAddBox(mats.woodStick, mhckVec3{0, h, 0}, mhckVec3{w + postT, postT, postT})
	// Base skids and rear timber beam.
	mhckAddBox(mats.woodStick, mhckVec3{-hw, postT * 0.4, -d * 0.5}, mhckVec3{postT * 0.9, postT * 0.8, d})
	mhckAddBox(mats.woodStick, mhckVec3{hw, postT * 0.4, -d * 0.5}, mhckVec3{postT * 0.9, postT * 0.8, d})
	mhckAddBox(mats.woodStick, mhckVec3{0, postT * 0.4, -d}, mhckVec3{w + postT*0.8, postT * 0.8, postT * 0.9})
	// Angled rear support struts.
	mhckAddOrientedBox(mats.woodStick, mhckVec3{-hw, h, 0}, mhckVec3{-hw, postT * 0.5, -d}, postT*0.75, postT*0.75)
	mhckAddOrientedBox(mats.woodStick, mhckVec3{hw, h, 0}, mhckVec3{hw, postT * 0.5, -d}, postT*0.75, postT*0.75)

	// Red painted steel corner brackets.
	mhckAddBox(mats.frameRed, mhckVec3{-hw, h, 0}, mhckVec3{postT * 1.25, postT * 1.25, postT * 1.25})
	mhckAddBox(mats.frameRed, mhckVec3{hw, h, 0}, mhckVec3{postT * 1.25, postT * 1.25, postT * 1.25})

	// Optional netting draped over the triangular pond frame.
	if opts.net {
		cordR := 0.004
		// Sloped back panel.
		mhckAddNetPanel(mats.netWhite,
			mhckVec3{-hw, postT * 0.5, -d}, mhckVec3{hw, postT * 0.5, -d},
			mhckVec3{hw, h, 0}, mhckVec3{-hw, h, 0}, 10, 7, cordR)
		// Left and right triangular side nets.
		for _, sx := range []float64{-hw, hw} {
			mhckAddNetPanel(mats.netWhite,
				mhckVec3{sx, postT * 0.5, -d}, mhckVec3{sx, postT * 0.5, 0},
				mhckVec3{sx, h, 0}, mhckVec3{sx, h * 0.5, -d * 0.5}, 5, 5, cordR)
		}
	}

	// Snow-bank trim sculpted around rear and sides of the pond goal.
	drifts := 9
	for i := 0; i < drifts; i++ {
		t := float64(i) / float64(drifts-1)
		ang := math.Pi * t
		sx := math.Cos(ang) * (hw + 0.28 + rng.rangeF(-0.08, 0.14))
		sz := -math.Sin(ang)*(d+0.32) + rng.rangeF(-0.10, 0.08)
		bw := 0.42 + rng.rangeF(0, 0.25)
		bh := 0.18 + rng.rangeF(0.05, 0.22)
		bd := 0.36 + rng.rangeF(0, 0.20)
		mhckAddRotatedBox(mats.boardsWhite, mhckVec3{sx, bh * 0.5, sz}, mhckVec3{bw, bh, bd}, rng.rangeF(-0.4, 0.4))
	}

	// Crossed sticks on the ice in front/side (up to opts.sticks).
	for i := 0; i < opts.sticks; i++ {
		if i < 2 {
			// Prominent crossed pair in front-right of pond goal.
			cx := hw*0.45 + 0.35
			cz := 0.55
			yaw := 0.55
			if i == 1 {
				yaw = -0.55
			}
			mhckAddHockeyStick(mats, mhckVec3{cx, 0.005, cz}, yaw, 0, 1.0, i == 0)
		} else {
			sx := rng.rangeF(-hw-0.4, hw+0.4)
			sz := rng.rangeF(0.35, 1.05)
			mhckAddHockeyStick(mats, mhckVec3{sx, 0.005, sz}, rng.rangeF(0, 2*math.Pi), 0, 1.0, i%2 == 0)
		}
	}
	for i := 0; i < opts.pucks; i++ {
		mhckAddPuck(mats, mhckVec3{rng.rangeF(-hw, hw), 0, rng.rangeF(-d*0.4, 0.95)})
	}
}

func mhckBuildStreet(mats *mhckMaterials, opts mhckOptions, rng *mhckRNG) {
	w, h, d := opts.width, opts.goalHeight, opts.depth
	hw := w * 0.5
	tubeR := math.Max(0.018, math.Min(w, h)*0.018)
	topD := d * 0.45
	segs := 8

	// Lightweight tubular portable street hockey net.
	mhckAddTube(mats.frameRed, mhckVec3{-hw, 0, 0}, mhckVec3{-hw, h, 0}, tubeR, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{hw, 0, 0}, mhckVec3{hw, h, 0}, tubeR, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{-hw, h, 0}, mhckVec3{hw, h, 0}, tubeR, segs, true, true)

	// Flat folding ground base bars and rear A-frame struts.
	mhckAddTube(mats.frameRed, mhckVec3{-hw, tubeR, 0}, mhckVec3{-hw, tubeR, -d}, tubeR, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{hw, tubeR, 0}, mhckVec3{hw, tubeR, -d}, tubeR, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{-hw, tubeR, -d}, mhckVec3{hw, tubeR, -d}, tubeR, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{-hw, h, 0}, mhckVec3{-hw, h, -topD}, tubeR*0.9, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{hw, h, 0}, mhckVec3{hw, h, -topD}, tubeR*0.9, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{-hw, h, -topD}, mhckVec3{hw, h, -topD}, tubeR*0.9, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{-hw, h, -topD}, mhckVec3{-hw, tubeR, -d}, tubeR*0.9, segs, true, true)
	mhckAddTube(mats.frameRed, mhckVec3{hw, h, -topD}, mhckVec3{hw, tubeR, -d}, tubeR*0.9, segs, true, true)

	// Dark steel folding corner brackets.
	for _, sx := range []float64{-hw, hw} {
		mhckAddBox(mats.steelDark, mhckVec3{sx, h, 0}, mhckVec3{tubeR * 2.6, tubeR * 2.6, tubeR * 2.6})
		mhckAddBox(mats.steelDark, mhckVec3{sx, tubeR, -d}, mhckVec3{tubeR * 2.6, tubeR * 2.6, tubeR * 2.6})
	}

	if opts.net {
		cordR := 0.0032
		mhckAddNetPanel(mats.netWhite,
			mhckVec3{-hw, tubeR, -d}, mhckVec3{hw, tubeR, -d},
			mhckVec3{hw, h, -topD}, mhckVec3{-hw, h, -topD}, 10, 7, cordR)
		mhckAddNetPanel(mats.netWhite,
			mhckVec3{-hw, h, -topD}, mhckVec3{hw, h, -topD},
			mhckVec3{hw, h, 0}, mhckVec3{-hw, h, 0}, 10, 4, cordR)
		mhckAddNetPanel(mats.netWhite,
			mhckVec3{-hw, tubeR, -d}, mhckVec3{-hw, tubeR, 0},
			mhckVec3{-hw, h, 0}, mhckVec3{-hw, h, -topD}, 5, 7, cordR)
		mhckAddNetPanel(mats.netWhite,
			mhckVec3{hw, tubeR, 0}, mhckVec3{hw, tubeR, -d},
			mhckVec3{hw, h, -topD}, mhckVec3{hw, h, 0}, 5, 7, cordR)
	}

	// Bright orange street hockey ball (66mm diameter) in front of the net.
	ballR := 0.033
	mhckAddSphere(mats.streetOrange, mhckVec3{rng.rangeF(-0.25, 0.25), ballR, 0.58}, ballR, 8, 14)

	// Side stick rack beside the net holding upright sticks.
	rackX := hw + 0.58
	rackZ := -d * 0.35
	rackW := 0.54
	rackH := 0.88
	rackD := 0.32
	mhckAddBox(mats.woodStick, mhckVec3{rackX, 0.025, rackZ}, mhckVec3{rackW, 0.05, rackD})
	mhckAddBox(mats.steelDark, mhckVec3{rackX - rackW*0.44, rackH * 0.5, rackZ}, mhckVec3{0.035, rackH, 0.035})
	mhckAddBox(mats.steelDark, mhckVec3{rackX + rackW*0.44, rackH * 0.5, rackZ}, mhckVec3{0.035, rackH, 0.035})
	mhckAddBox(mats.woodStick, mhckVec3{rackX, rackH, rackZ}, mhckVec3{rackW, 0.045, 0.06})
	mhckAddBox(mats.woodStick, mhckVec3{rackX, rackH * 0.52, rackZ}, mhckVec3{rackW, 0.035, 0.045})

	for i := 0; i < opts.sticks; i++ {
		t := 0.5
		if opts.sticks > 1 {
			t = float64(i) / float64(opts.sticks-1)
		}
		sx := rackX - rackW*0.36 + rackW*0.72*t
		mhckAddHockeyStick(mats, mhckVec3{sx, 0.05, rackZ + 0.06}, 0.08*float64(i%3-1), 0, 0.96, i%2 == 0)
	}
	for i := 0; i < opts.pucks; i++ {
		mhckAddPuck(mats, mhckVec3{rng.rangeF(-hw*0.9, hw*0.9), 0, rng.rangeF(-d*0.3, 0.9)})
	}
}

func mhckBuildScene(opts mhckOptions) (*scenemodel.Built, mhckReport, error) {
	mats := mhckNewMaterials()
	rng := mhckNewRNG(opts.seed)

	switch opts.preset {
	case "goal":
		mhckBuildGoal(mats, opts, rng)
	case "boards":
		mhckBuildBoards(mats, opts, rng)
	case "penaltybox":
		mhckBuildPenaltyBox(mats, opts, rng)
	case "pond":
		mhckBuildPond(mats, opts, rng)
	case "street":
		mhckBuildStreet(mats, opts, rng)
	case "crease":
		mhckBuildCrease(mats, opts, rng)
	default:
		return nil, mhckReport{}, fmt.Errorf("gen mesh hockey: unknown style %q", opts.preset)
	}

	// Ground entire asset cleanly onto y=0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sub := range mats.all() {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	type mhckMatDef struct {
		sub *mhckSubmesh
		mat scenemodel.Material
	}
	matDefs := []mhckMatDef{
		{
			sub: mats.frameRed,
			mat: scenemodel.Material{
				Name:      "hockey_frame_red",
				BaseColor: math3d.Vec4{X: 0.80, Y: 0.11, Z: 0.13, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.45,
			},
		},
		{
			sub: mats.netWhite,
			mat: scenemodel.Material{
				Name:      "hockey_net_white",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.94, W: 1.0},
				Roughness: 0.85,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.iceBlue,
			mat: scenemodel.Material{
				Name:      "hockey_ice_blue",
				BaseColor: math3d.Vec4{X: 0.23, Y: 0.53, Z: 0.77, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.boardsWhite,
			mat: scenemodel.Material{
				Name:      "hockey_boards_white",
				BaseColor: math3d.Vec4{X: 0.91, Y: 0.93, Z: 0.95, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.kickYellow,
			mat: scenemodel.Material{
				Name:      "hockey_kickplate_yellow",
				BaseColor: math3d.Vec4{X: 0.91, Y: 0.72, Z: 0.13, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.glassClear,
			mat: scenemodel.Material{
				Name:        "hockey_glass_clear",
				BaseColor:   math3d.Vec4{X: 0.81, Y: 0.91, Z: 0.96, W: 0.28},
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.woodStick,
			mat: scenemodel.Material{
				Name:      "hockey_wood_stick",
				BaseColor: math3d.Vec4{X: 0.71, Y: 0.51, Z: 0.31, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.rubberPuck,
			mat: scenemodel.Material{
				Name:      "hockey_rubber_puck",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.lightRed,
			mat: scenemodel.Material{
				Name:      "hockey_light_red",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.13, Z: 0.10, W: 1.0},
				Emissive:  math3d.Vec3{X: 2.2, Y: 0.25, Z: 0.15},
				Roughness: 0.15,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.steelDark,
			mat: scenemodel.Material{
				Name:      "hockey_steel_dark",
				BaseColor: math3d.Vec4{X: 0.35, Y: 0.38, Z: 0.42, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.82,
			},
		},
		{
			sub: mats.streetOrange,
			mat: scenemodel.Material{
				Name:      "hockey_street_orange",
				BaseColor: math3d.Vec4{X: 0.95, Y: 0.38, Z: 0.10, W: 1.0},
				Roughness: 0.55,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hockey_" + opts.preset)
	if err := root.AddChild(node); err != nil {
		return nil, mhckReport{}, fmt.Errorf("gen mesh hockey: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hockey_" + opts.preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hockey_" + opts.preset,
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

	rep := mhckReport{
		Preset:     opts.preset,
		Width:      opts.width,
		GoalHeight: opts.goalHeight,
		Depth:      opts.depth,
		Net:        opts.net,
		Sticks:     opts.sticks,
		Pucks:      opts.pucks,
		Glass:      opts.glass,
		Seed:       opts.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  len(parts),
		BoundsMin:  mhckCleanVec3(bMin),
		BoundsMax:  mhckCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhckCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func mhckWriteGLB(outPath string, opts mhckOptions) (mhckReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhckReport{}, errors.New("gen mesh hockey: output path is required")
	}

	built, rep, err := mhckBuildScene(opts)
	if err != nil {
		return mhckReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhckReport{}, fmt.Errorf("gen mesh hockey: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhckReport{}, fmt.Errorf("gen mesh hockey: mkdir: %w", err)
	}
	if err := mhckWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhckReport{}, fmt.Errorf("gen mesh hockey: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhckWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshhockey-*.tmp")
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
