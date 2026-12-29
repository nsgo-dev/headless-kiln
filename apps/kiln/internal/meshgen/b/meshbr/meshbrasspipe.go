package meshbr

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
	mbppDefaultStyle    = "manifold"
	mbppDefaultWidth    = 2.4
	mbppDefaultDepth    = 0.75
	mbppDefaultHeight   = 2.2
	mbppDefaultPipes    = 3
	mbppDefaultValves   = true
	mbppDefaultGauges   = true
	mbppDefaultSegments = 18
	mbppDefaultSeed     = int64(1)

	mbppMinPipes    = 2
	mbppMaxPipes    = 6
	mbppMinSegments = 8
	mbppMaxSegments = 48
)

var MeshbrasspipeCommand = &clikit.Command{
	Name:    "meshbrasspipe",
	Summary: "Generate procedural steampunk brass steam manifold, boiler pipework, and pneumatic tube station GLBs (manifold, boiler, pneumatic)",
	Define:  mbppDefine,
}

type mbppOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Pipes    int
	Valves   bool
	Gauges   bool
	Segments int
	Seed     int64
}

type mbppReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pipes     int        `json:"pipes"`
	Valves    bool       `json:"valves"`
	Gauges    bool       `json:"gauges"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbppResult struct {
	clikit.Result
	mbppReport
}

func mbppDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		pipes    int
		valves   bool
		gauges   bool
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbppDefaultStyle, "pipework `style`: manifold, boiler, or pneumatic")
	fs.Float64Var(&width, "width", mbppDefaultWidth, "overall assembly `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mbppDefaultDepth, "overall assembly `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mbppDefaultHeight, "overall assembly `height` in meters (> 0)")
	fs.IntVar(&pipes, "pipes", mbppDefaultPipes, "number of primary pipe runs or tube bays (2..6)")
	fs.BoolVar(&valves, "valves", mbppDefaultValves, "include crimson spoked shutoff valve handwheels")
	fs.BoolVar(&gauges, "gauges", mbppDefaultGauges, "include circular dial pressure gauges")
	fs.IntVar(&segments, "segments", mbppDefaultSegments, "radial pipe `segments` (8..48)")
	fs.Int64Var(&seed, "seed", mbppDefaultSeed, "deterministic PRNG `seed` for gauge needles, valve rotations, and bolt detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh brasspipe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh brasspipe needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mbppValidStyle(styleNorm) {
			return clikit.Usagef("-style must be manifold, boiler, or pneumatic, got %q", style)
		}
		if !mbppIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mbppIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mbppIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if pipes < mbppMinPipes || pipes > mbppMaxPipes {
			return clikit.Usagef("-pipes must be in [%d, %d], got %d", mbppMinPipes, mbppMaxPipes, pipes)
		}
		if segments < mbppMinSegments || segments > mbppMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mbppMinSegments, mbppMaxSegments, segments)
		}

		opts := mbppOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Pipes:    pipes,
			Valves:   valves,
			Gauges:   gauges,
			Segments: segments,
			Seed:     seed,
		}

		rep, err := mbppWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbppResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbrasspipe"},
			mbppReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, pipes=%d, valves=%t, gauges=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Pipes, rep.Valves, rep.Gauges, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbppValidStyle(s string) bool {
	switch s {
	case "manifold", "boiler", "pneumatic":
		return true
	default:
		return false
	}
}

func mbppIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

type mbppVec3 struct {
	x, y, z float64
}

func mbppAdd(a, b mbppVec3) mbppVec3           { return mbppVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mbppSub(a, b mbppVec3) mbppVec3           { return mbppVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mbppScale(a mbppVec3, s float64) mbppVec3 { return mbppVec3{a.x * s, a.y * s, a.z * s} }
func mbppDot(a, b mbppVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }
func mbppCross(a, b mbppVec3) mbppVec3 {
	return mbppVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mbppLen(a mbppVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func mbppNorm(a mbppVec3) mbppVec3 {
	l := mbppLen(a)
	if l <= 1e-12 {
		return mbppVec3{0, 1, 0}
	}
	return mbppVec3{a.x / l, a.y / l, a.z / l}
}

func mbppBasisFromAxis(axis mbppVec3) (mbppVec3, mbppVec3, mbppVec3) {
	w := mbppNorm(axis)
	ref := mbppVec3{0, 1, 0}
	if math.Abs(mbppDot(w, ref)) > 0.92 {
		ref = mbppVec3{1, 0, 0}
	}
	u := mbppNorm(mbppCross(ref, w))
	v := mbppCross(w, u)
	return u, v, w
}

// mbppRNG is a deterministic SplitMix64 PRNG.
type mbppRNG struct {
	state uint64
}

func mbppNewRNG(seed int64) *mbppRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbppRNG{state: s}
}

func (r *mbppRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbppRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mbppRNG) rangeFloat(minV, maxV float64) float64 {
	return minV + (maxV-minV)*r.float64()
}

// mbppSubmesh accumulates indexed triangles with unit normals and UVs.
type mbppSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mbppSubmesh) addVertex(p, n mbppVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	nn := mbppNorm(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mbppSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mbppSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mbppSubmesh) translate(dx, dy, dz float64) {
	for i := range s.positions {
		s.positions[i].X += float32(dx)
		s.positions[i].Y += float32(dy)
		s.positions[i].Z += float32(dz)
	}
}

type mbppMaterials struct {
	brass  *mbppSubmesh
	copper *mbppSubmesh
	iron   *mbppSubmesh
	enamel *mbppSubmesh
	dial   *mbppSubmesh
	glass  *mbppSubmesh
}

func mbppNewMaterials() *mbppMaterials {
	return &mbppMaterials{
		brass:  &mbppSubmesh{},
		copper: &mbppSubmesh{},
		iron:   &mbppSubmesh{},
		enamel: &mbppSubmesh{},
		dial:   &mbppSubmesh{},
		glass:  &mbppSubmesh{},
	}
}

func (m *mbppMaterials) all() []*mbppSubmesh {
	return []*mbppSubmesh{m.brass, m.copper, m.iron, m.enamel, m.dial, m.glass}
}

func mbppHexColor(r, g, b uint8, a float32) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(r) / 255.0,
		Y: float32(g) / 255.0,
		Z: float32(b) / 255.0,
		W: a,
	}
}

// mbppAddBox emits an axis-aligned box with flat outward normals and UVs.
func mbppAddBox(sub *mbppSubmesh, minX, minY, minZ, maxX, maxY, maxZ float64) {
	if maxX <= minX || maxY <= minY || maxZ <= minZ {
		return
	}
	sx := maxX - minX
	sy := maxY - minY
	sz := maxZ - minZ

	faces := []struct {
		n mbppVec3
		v [4]mbppVec3
		u [4][2]float64
	}{
		// +Z front
		{
			n: mbppVec3{0, 0, 1},
			v: [4]mbppVec3{{minX, minY, maxZ}, {maxX, minY, maxZ}, {maxX, maxY, maxZ}, {minX, maxY, maxZ}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}},
		},
		// -Z back
		{
			n: mbppVec3{0, 0, -1},
			v: [4]mbppVec3{{maxX, minY, minZ}, {minX, minY, minZ}, {minX, maxY, minZ}, {maxX, maxY, minZ}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sy}, {0, sy}},
		},
		// +X right
		{
			n: mbppVec3{1, 0, 0},
			v: [4]mbppVec3{{maxX, minY, maxZ}, {maxX, minY, minZ}, {maxX, maxY, minZ}, {maxX, maxY, maxZ}},
			u: [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}},
		},
		// -X left
		{
			n: mbppVec3{-1, 0, 0},
			v: [4]mbppVec3{{minX, minY, minZ}, {minX, minY, maxZ}, {minX, maxY, maxZ}, {minX, maxY, minZ}},
			u: [4][2]float64{{0, 0}, {sz, 0}, {sz, sy}, {0, sy}},
		},
		// +Y top
		{
			n: mbppVec3{0, 1, 0},
			v: [4]mbppVec3{{minX, maxY, maxZ}, {maxX, maxY, maxZ}, {maxX, maxY, minZ}, {minX, maxY, minZ}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}},
		},
		// -Y bottom
		{
			n: mbppVec3{0, -1, 0},
			v: [4]mbppVec3{{minX, minY, minZ}, {maxX, minY, minZ}, {maxX, minY, maxZ}, {minX, minY, maxZ}},
			u: [4][2]float64{{0, 0}, {sx, 0}, {sx, sz}, {0, sz}},
		},
	}

	for _, f := range faces {
		i0 := sub.addVertex(f.v[0], f.n, f.u[0][0], f.u[0][1])
		i1 := sub.addVertex(f.v[1], f.n, f.u[1][0], f.u[1][1])
		i2 := sub.addVertex(f.v[2], f.n, f.u[2][0], f.u[2][1])
		i3 := sub.addVertex(f.v[3], f.n, f.u[3][0], f.u[3][1])
		sub.addQuad(i0, i1, i2, i3)
	}
}

// mbppAddCylinder emits a smooth-sided cylinder or frustum between a and b.
func mbppAddCylinder(sub *mbppSubmesh, a, b mbppVec3, r0, r1 float64, segs int, capA, capB bool) {
	axis := mbppSub(b, a)
	length := mbppLen(axis)
	if length <= 1e-7 || segs < 3 {
		return
	}
	u, v, w := mbppBasisFromAxis(axis)
	slope := (r0 - r1) / length

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mbppAdd(mbppScale(u, ca), mbppScale(v, sa))
		n := mbppNorm(mbppAdd(rad, mbppScale(w, slope)))
		pA := mbppAdd(a, mbppScale(rad, r0))
		pB := mbppAdd(b, mbppScale(rad, r1))
		ringA[i] = sub.addVertex(pA, n, t, 0)
		ringB[i] = sub.addVertex(pB, n, t, length)
	}
	for i := 0; i < segs; i++ {
		sub.addQuad(ringA[i], ringA[i+1], ringB[i+1], ringB[i])
	}

	if capA && r0 > 1e-6 {
		nA := mbppScale(w, -1)
		cIdx := sub.addVertex(a, nA, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbppAdd(mbppScale(u, ca), mbppScale(v, sa))
			p := mbppAdd(a, mbppScale(rad, r0))
			capRing[i] = sub.addVertex(p, nA, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	if capB && r1 > 1e-6 {
		nB := w
		cIdx := sub.addVertex(b, nB, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbppAdd(mbppScale(u, ca), mbppScale(v, sa))
			p := mbppAdd(b, mbppScale(rad, r1))
			capRing[i] = sub.addVertex(p, nB, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mbppAddTubePath sweeps a circular cross-section along a 3D polyline using parallel-transport frames.
func mbppAddTubePath(sub *mbppSubmesh, pts []mbppVec3, radius float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || radius <= 1e-6 || segs < 3 {
		return
	}
	nPts := len(pts)
	tangents := make([]mbppVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = mbppNorm(mbppSub(pts[1], pts[0]))
		case i == nPts-1:
			tangents[i] = mbppNorm(mbppSub(pts[nPts-1], pts[nPts-2]))
		default:
			tPrev := mbppNorm(mbppSub(pts[i], pts[i-1]))
			tNext := mbppNorm(mbppSub(pts[i+1], pts[i]))
			sum := mbppAdd(tPrev, tNext)
			if mbppLen(sum) < 1e-6 {
				tangents[i] = tPrev
			} else {
				tangents[i] = mbppNorm(sum)
			}
		}
	}

	uFrames := make([]mbppVec3, nPts)
	vFrames := make([]mbppVec3, nPts)
	u0, v0, _ := mbppBasisFromAxis(tangents[0])
	uFrames[0] = u0
	vFrames[0] = v0

	for i := 1; i < nPts; i++ {
		// Parallel transport previous normal onto plane perpendicular to tangents[i].
		proj := mbppSub(uFrames[i-1], mbppScale(tangents[i], mbppDot(uFrames[i-1], tangents[i])))
		if mbppLen(proj) < 1e-6 {
			uFrames[i], vFrames[i], _ = mbppBasisFromAxis(tangents[i])
		} else {
			uFrames[i] = mbppNorm(proj)
			vFrames[i] = mbppCross(tangents[i], uFrames[i])
		}
	}

	rings := make([][]uint32, nPts)
	arcLen := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			arcLen += mbppLen(mbppSub(pts[i], pts[i-1]))
		}
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			t := float64(j) / float64(segs)
			ang := t * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mbppNorm(mbppAdd(mbppScale(uFrames[i], ca), mbppScale(vFrames[i], sa)))
			p := mbppAdd(pts[i], mbppScale(n, radius))
			ring[j] = sub.addVertex(p, n, t, arcLen)
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			sub.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart {
		nS := mbppScale(tangents[0], -1)
		cIdx := sub.addVertex(pts[0], nS, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbppAdd(mbppScale(uFrames[0], ca), mbppScale(vFrames[0], sa))
			p := mbppAdd(pts[0], mbppScale(rad, radius))
			capRing[j] = sub.addVertex(p, nS, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sub.addTri(cIdx, capRing[j+1], capRing[j])
		}
	}

	if capEnd {
		last := nPts - 1
		nE := tangents[last]
		cIdx := sub.addVertex(pts[last], nE, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mbppAdd(mbppScale(uFrames[last], ca), mbppScale(vFrames[last], sa))
			p := mbppAdd(pts[last], mbppScale(rad, radius))
			capRing[j] = sub.addVertex(p, nE, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			sub.addTri(cIdx, capRing[j], capRing[j+1])
		}
	}
}

// mbppArcPoints samples points along a circular arc in the plane spanned by u and v.
func mbppArcPoints(center, u, v mbppVec3, radius, startAng, endAng float64, steps int) []mbppVec3 {
	pts := make([]mbppVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := startAng + (endAng-startAng)*t
		offset := mbppAdd(mbppScale(u, math.Cos(ang)*radius), mbppScale(v, math.Sin(ang)*radius))
		pts[i] = mbppAdd(center, offset)
	}
	return pts
}

// mbppAddTorus emits a smooth torus centered at center with symmetry axis normal.
func mbppAddTorus(sub *mbppSubmesh, center, normal mbppVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	u, v, w := mbppBasisFromAxis(normal)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mbppAdd(mbppScale(u, ct), mbppScale(v, st))
		ringCenter := mbppAdd(center, mbppScale(radDir, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mbppNorm(mbppAdd(mbppScale(radDir, cp), mbppScale(w, sp)))
			p := mbppAdd(ringCenter, mbppScale(n, minorR))
			row[j] = sub.addVertex(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mbppAddDome emits a dome/hemisphere oriented along axis starting at baseCenter.
func mbppAddDome(sub *mbppSubmesh, baseCenter, axis mbppVec3, radius, height float64, latSegs, lonSegs int, capBase bool) {
	if radius <= 1e-6 || height <= 1e-6 || latSegs < 2 || lonSegs < 4 {
		return
	}
	u, v, w := mbppBasisFromAxis(axis)
	rings := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		tv := float64(i) / float64(latSegs)
		phi := tv * 0.5 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		r := radius * cp
		h := height * sp
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			tu := float64(j) / float64(lonSegs)
			theta := tu * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			radDir := mbppAdd(mbppScale(u, ct), mbppScale(v, st))
			p := mbppAdd(baseCenter, mbppAdd(mbppScale(radDir, r), mbppScale(w, h)))
			n := mbppNorm(mbppAdd(mbppScale(radDir, cp/radius), mbppScale(w, sp/height)))
			row[j] = sub.addVertex(p, n, tu, tv)
		}
		rings[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			sub.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
	if capBase {
		nB := mbppScale(w, -1)
		cIdx := sub.addVertex(baseCenter, nB, 0.5, 0.5)
		capRing := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			theta := float64(j) / float64(lonSegs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			radDir := mbppAdd(mbppScale(u, ct), mbppScale(v, st))
			p := mbppAdd(baseCenter, mbppScale(radDir, radius))
			capRing[j] = sub.addVertex(p, nB, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for j := 0; j < lonSegs; j++ {
			sub.addTri(cIdx, capRing[j+1], capRing[j])
		}
	}
}

// mbppAddBoltedFlange emits a heavy cast-iron bolted pipe flange with brass inner collar and hex bolts.
func mbppAddBoltedFlange(mats *mbppMaterials, center, axis mbppVec3, pipeR, flangeR, thickness float64, bolts, segs int, rng *mbppRNG) {
	u, v, w := mbppBasisFromAxis(axis)
	halfT := thickness * 0.5
	a := mbppAdd(center, mbppScale(w, -halfT))
	b := mbppAdd(center, mbppScale(w, halfT))
	// Twin mating flange plates with a slim brass gasket groove between them.
	gap := thickness * 0.14
	mbppAddCylinder(mats.iron, a, mbppAdd(center, mbppScale(w, -gap*0.5)), flangeR, flangeR, segs, true, true)
	mbppAddCylinder(mats.iron, mbppAdd(center, mbppScale(w, gap*0.5)), b, flangeR, flangeR, segs, true, true)
	mbppAddCylinder(mats.brass, mbppAdd(center, mbppScale(w, -gap*0.6)), mbppAdd(center, mbppScale(w, gap*0.6)), flangeR*0.95, flangeR*0.95, segs, false, false)
	// Tapered brass reinforcing collars on each side.
	collarLen := thickness * 0.42
	mbppAddCylinder(mats.brass, mbppAdd(a, mbppScale(w, -collarLen)), a, pipeR*1.12, pipeR*1.26, segs, true, false)
	mbppAddCylinder(mats.brass, b, mbppAdd(b, mbppScale(w, collarLen)), pipeR*1.26, pipeR*1.12, segs, false, true)

	// Ring of hex bolts around flange perimeter.
	boltRingR := pipeR + (flangeR-pipeR)*0.60
	boltR := math.Max(0.006, (flangeR-pipeR)*0.18)
	boltExt := thickness * 0.78
	angOff := rng.rangeFloat(0, 2*math.Pi/float64(bolts))
	for i := 0; i < bolts; i++ {
		ang := angOff + float64(i)/float64(bolts)*2.0*math.Pi
		rad := mbppAdd(mbppScale(u, math.Cos(ang)*boltRingR), mbppScale(v, math.Sin(ang)*boltRingR))
		bc := mbppAdd(center, rad)
		ba := mbppAdd(bc, mbppScale(w, -boltExt))
		bb := mbppAdd(bc, mbppScale(w, boltExt))
		mbppAddCylinder(mats.iron, ba, bb, boltR, boltR, 6, true, true)
	}
}

// mbppAddValveWheel emits a steampunk shutoff valve bonnet and crimson spoked handwheel.
func mbppAddValveWheel(mats *mbppMaterials, mountCenter, stemAxis mbppVec3, wheelR float64, spokes int, rotAngle float64, segs int) {
	u, v, w := mbppBasisFromAxis(stemAxis)
	stemLen := wheelR * 1.15
	// Cast-iron valve bonnet base and brass packing gland.
	mbppAddCylinder(mats.iron, mountCenter, mbppAdd(mountCenter, mbppScale(w, stemLen*0.42)), wheelR*0.42, wheelR*0.30, segs, true, true)
	mbppAddCylinder(mats.brass, mbppAdd(mountCenter, mbppScale(w, stemLen*0.40)), mbppAdd(mountCenter, mbppScale(w, stemLen*0.64)), wheelR*0.24, wheelR*0.24, 6, true, true)
	// Steel/iron threaded stem shaft.
	mbppAddCylinder(mats.iron, mbppAdd(mountCenter, mbppScale(w, stemLen*0.60)), mbppAdd(mountCenter, mbppScale(w, stemLen)), wheelR*0.11, wheelR*0.11, 10, false, true)

	wheelCenter := mbppAdd(mountCenter, mbppScale(w, stemLen*0.92))
	rimMinor := wheelR * 0.13
	mbppAddTorus(mats.enamel, wheelCenter, w, wheelR, rimMinor, segs, 10)
	// Central hub + brass retaining cap nut.
	mbppAddCylinder(mats.enamel, mbppAdd(wheelCenter, mbppScale(w, -rimMinor*0.9)), mbppAdd(wheelCenter, mbppScale(w, rimMinor*0.9)), wheelR*0.24, wheelR*0.22, 12, true, true)
	mbppAddCylinder(mats.brass, mbppAdd(wheelCenter, mbppScale(w, rimMinor*0.85)), mbppAdd(wheelCenter, mbppScale(w, rimMinor*1.65)), wheelR*0.14, wheelR*0.12, 6, true, true)

	// Crimson enamel spokes.
	spokeR := rimMinor * 0.65
	for i := 0; i < spokes; i++ {
		ang := rotAngle + float64(i)/float64(spokes)*2.0*math.Pi
		dir := mbppAdd(mbppScale(u, math.Cos(ang)), mbppScale(v, math.Sin(ang)))
		s0 := mbppAdd(wheelCenter, mbppScale(dir, wheelR*0.18))
		s1 := mbppAdd(wheelCenter, mbppScale(dir, wheelR*0.98))
		mbppAddCylinder(mats.enamel, s0, s1, spokeR, spokeR*0.88, 8, false, false)
	}
}

// mbppAddPressureGauge emits a Victorian brass circular dial pressure gauge with glass lens and siphon stem.
func mbppAddPressureGauge(mats *mbppMaterials, center, faceDir, upDir mbppVec3, radius, needleAngle float64, segs int) {
	f := mbppNorm(faceDir)
	right := mbppNorm(mbppCross(upDir, f))
	up := mbppCross(f, right)

	depth := radius * 0.46
	back := mbppAdd(center, mbppScale(f, -depth*0.5))
	front := mbppAdd(center, mbppScale(f, depth*0.5))

	// Brass casing barrel and rear boss.
	mbppAddCylinder(mats.brass, back, front, radius, radius, segs, true, true)
	// Stepped front brass bezel torus.
	mbppAddTorus(mats.brass, front, f, radius*0.96, radius*0.11, segs, 10)

	// White enamel dial face slightly inset behind bezel.
	dialPos := mbppAdd(center, mbppScale(f, depth*0.48))
	mbppAddCylinder(mats.dial, mbppAdd(dialPos, mbppScale(f, -radius*0.04)), dialPos, radius*0.86, radius*0.86, segs, false, true)

	// Dark cast-iron tick marks around upper 240-degree sweep.
	for i := 0; i <= 8; i++ {
		ang := -math.Pi*0.75 + float64(i)/8.0*(1.5*math.Pi)
		dir := mbppAdd(mbppScale(right, math.Sin(ang)), mbppScale(up, math.Cos(ang)))
		t0 := mbppAdd(dialPos, mbppAdd(mbppScale(dir, radius*0.64), mbppScale(f, radius*0.015)))
		t1 := mbppAdd(dialPos, mbppAdd(mbppScale(dir, radius*0.78), mbppScale(f, radius*0.015)))
		mbppAddCylinder(mats.iron, t0, t1, radius*0.022, radius*0.022, 6, true, true)
	}

	// Pointer needle and central pivot cap.
	nDir := mbppAdd(mbppScale(right, math.Sin(needleAngle)), mbppScale(up, math.Cos(needleAngle)))
	nTail := mbppAdd(dialPos, mbppAdd(mbppScale(nDir, -radius*0.18), mbppScale(f, radius*0.035)))
	nTip := mbppAdd(dialPos, mbppAdd(mbppScale(nDir, radius*0.68), mbppScale(f, radius*0.035)))
	mbppAddCylinder(mats.enamel, nTail, nTip, radius*0.032, radius*0.012, 6, true, true)
	mbppAddCylinder(mats.brass, dialPos, mbppAdd(dialPos, mbppScale(f, radius*0.065)), radius*0.08, radius*0.06, 10, false, true)

	// Translucent glass lens disc.
	lensBack := mbppAdd(front, mbppScale(f, radius*0.02))
	lensFront := mbppAdd(front, mbppScale(f, radius*0.055))
	mbppAddCylinder(mats.glass, lensBack, lensFront, radius*0.88, radius*0.88, segs, false, true)

	// Bottom brass threaded stem and hex nut.
	stemTop := mbppAdd(center, mbppScale(up, -radius*0.92))
	stemBot := mbppAdd(center, mbppScale(up, -radius*1.85))
	mbppAddCylinder(mats.brass, stemTop, stemBot, radius*0.14, radius*0.14, 10, true, true)
	mbppAddCylinder(mats.brass, mbppAdd(center, mbppScale(up, -radius*1.08)), mbppAdd(center, mbppScale(up, -radius*1.32)), radius*0.24, radius*0.24, 6, true, true)
}

// mbppAddSightTube emits a vertical translucent glass sight-tube with brass end-fittings and guard rods.
func mbppAddSightTube(mats *mbppMaterials, bottom, top mbppVec3, glassR float64, segs int) {
	axis := mbppSub(top, bottom)
	length := mbppLen(axis)
	if length <= 1e-5 {
		return
	}
	u, v, w := mbppBasisFromAxis(axis)
	fitH := math.Min(length*0.16, glassR*2.4)
	gBot := mbppAdd(bottom, mbppScale(w, fitH))
	gTop := mbppAdd(top, mbppScale(w, -fitH))

	// Top and bottom brass packing nuts and collars.
	mbppAddCylinder(mats.brass, bottom, gBot, glassR*1.55, glassR*1.35, 8, true, true)
	mbppAddCylinder(mats.brass, gTop, top, glassR*1.35, glassR*1.55, 8, true, true)
	// Translucent sight glass tube.
	mbppAddCylinder(mats.glass, gBot, gTop, glassR, glassR, segs, false, false)
	// Internal condensate liquid column (copper-tinted indicator core inside lower 60%).
	mid := mbppAdd(gBot, mbppScale(w, mbppLen(mbppSub(gTop, gBot))*0.58))
	mbppAddCylinder(mats.copper, mbppAdd(gBot, mbppScale(w, 0.005)), mid, glassR*0.62, glassR*0.62, segs, true, true)

	// Three protective brass guard rods around the glass.
	rodOrbit := glassR * 1.38
	rodR := math.Max(0.004, glassR*0.16)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		off := mbppAdd(mbppScale(u, math.Cos(ang)*rodOrbit), mbppScale(v, math.Sin(ang)*rodOrbit))
		mbppAddCylinder(mats.brass, mbppAdd(bottom, off), mbppAdd(top, off), rodR, rodR, 6, true, true)
	}
}

// mbppAddPipeClamp emits a cast-iron saddle clamp strapping a horizontal X-pipe to a rear stanchion at backZ.
func mbppAddPipeClamp(mats *mbppMaterials, x, y, pipeZ, pipeR, backZ float64, segs int) {
	c := mbppVec3{x, y, pipeZ}
	w := pipeR * 0.55
	mbppAddCylinder(mats.iron, mbppVec3{x - w, y, pipeZ}, mbppVec3{x + w, y, pipeZ}, pipeR*1.20, pipeR*1.20, segs, true, true)
	if backZ < pipeZ-pipeR*0.5 {
		mbppAddBox(mats.iron, x-w*0.75, y-pipeR*0.42, backZ, x+w*0.75, y+pipeR*0.42, pipeZ-pipeR*0.7)
	}
	// Clamp bolt ears above and below pipe.
	mbppAddBox(mats.iron, x-w*0.6, y+pipeR*1.05, pipeZ-pipeR*0.45, x+w*0.6, y+pipeR*1.45, pipeZ+pipeR*0.45)
	mbppAddCylinder(mats.brass, mbppVec3{c.x - w*0.85, c.y + pipeR*1.25, c.z}, mbppVec3{c.x + w*0.85, c.y + pipeR*1.25, c.z}, pipeR*0.16, pipeR*0.16, 6, true, true)
}

// mbppBuildManifold constructs a Victorian industrial brass & copper steam distribution manifold rack.
func mbppBuildManifold(mats *mbppMaterials, opts mbppOptions, rng *mbppRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	segs := opts.Segments
	nPipes := opts.Pipes

	stanchionX := W * 0.36
	stanchionZ := -D * 0.22
	postHalf := math.Max(0.035, math.Min(W, D)*0.055)
	baseHalfX := postHalf * 2.6
	baseHalfZ := math.Min(D*0.44, postHalf*3.8)
	baseH := math.Max(0.04, H*0.025)

	// Left and right cast-iron floor stanchions with flanged baseplates, anchor bolts, and gussets.
	for _, side := range []float64{-1, 1} {
		px := side * stanchionX
		// Heavy floor baseplate.
		mbppAddBox(mats.iron, px-baseHalfX, 0, stanchionZ-baseHalfZ, px+baseHalfX, baseH, stanchionZ+baseHalfZ)
		// Four brass anchor bolts per baseplate.
		for _, bx := range []float64{-0.72, 0.72} {
			for _, bz := range []float64{-0.72, 0.72} {
				ax := px + bx*baseHalfX
				az := stanchionZ + bz*baseHalfZ
				mbppAddCylinder(mats.brass, mbppVec3{ax, baseH, az}, mbppVec3{ax, baseH + postHalf*0.65, az}, postHalf*0.26, postHalf*0.24, 6, false, true)
			}
		}
		// Vertical flanged I-post column.
		mbppAddBox(mats.iron, px-postHalf, baseH, stanchionZ-postHalf, px+postHalf, H*0.92, stanchionZ+postHalf)
		// Decorative brass column finial cap.
		mbppAddCylinder(mats.brass, mbppVec3{px, H * 0.92, stanchionZ}, mbppVec3{px, H * 0.955, stanchionZ}, postHalf*1.3, postHalf*0.95, 12, true, true)
		mbppAddDome(mats.brass, mbppVec3{px, H * 0.955, stanchionZ}, mbppVec3{0, 1, 0}, postHalf*0.92, postHalf*0.85, 6, 12, false)
		// Base gusset strut toward front.
		mbppAddCylinder(mats.iron, mbppVec3{px, baseH, stanchionZ + baseHalfZ*0.75}, mbppVec3{px, baseH + H*0.14, stanchionZ + postHalf*0.5}, postHalf*0.42, postHalf*0.36, 8, true, true)
	}

	// Horizontal cast-iron cross-beams tying the stanchions together.
	for _, frac := range []float64{0.18, 0.54, 0.86} {
		by := H * frac
		mbppAddBox(mats.iron, -stanchionX, by-postHalf*0.55, stanchionZ-postHalf*0.55, stanchionX, by+postHalf*0.55, stanchionZ+postHalf*0.55)
	}

	// Compute pipe radius and vertical layout for stacked horizontal manifold headers.
	usableH := H * 0.60
	basePipeY := H * 0.24
	spacing := usableH / float64(nPipes)
	pipeR := math.Min(spacing*0.28, math.Min(D*0.14, W*0.042))
	pipeR = math.Max(0.032, pipeR)
	pipeZ := stanchionZ + postHalf + pipeR*1.85

	leftX := -W * 0.44
	rightX := W * 0.44
	elbowR := math.Min(spacing*0.45, math.Max(pipeR*2.1, W*0.055))

	for i := 0; i < nPipes; i++ {
		py := basePipeY + (float64(i)+0.5)*spacing
		pipeMat := mats.brass
		if i%2 == 1 {
			pipeMat = mats.copper
		}

		// Main horizontal header run with 90-degree swept elbows turning down into floor risers at both ends.
		pts := make([]mbppVec3, 0, 24)
		// Left vertical floor riser up to elbow start.
		riserLeftX := leftX
		// Left risers stand side by side; a header the row has no room for ends in a flange stub instead, as the inner headers do on the right, so it never runs down through another riser.
		shiftX := float64(i) * pipeR * 2.35
		stubLeft := shiftX >= W*0.18
		if py > elbowR+baseH*2 && !stubLeft {
			pts = append(pts, mbppVec3{riserLeftX, baseH, pipeZ})
			pts = append(pts, mbppVec3{riserLeftX, py - elbowR, pipeZ})
			arcL := mbppArcPoints(
				mbppVec3{riserLeftX + elbowR, py - elbowR, pipeZ},
				mbppVec3{-1, 0, 0},
				mbppVec3{0, 1, 0},
				elbowR, 0, math.Pi*0.5, 8,
			)
			pts = append(pts, arcL[1:]...)
		} else {
			pts = append(pts, mbppVec3{riserLeftX, py, pipeZ})
		}

		// Right 90-degree swept elbow turning down to floor collector on alternating headers,
		// or extending to a capped flange stub on inner headers to avoid overlapping risers.
		if i == 0 || i == nPipes-1 {
			riserRightX := rightX
			if i == nPipes-1 {
				riserRightX = rightX - pipeR*2.6
			}
			arcR := mbppArcPoints(
				mbppVec3{riserRightX - elbowR, py - elbowR, pipeZ},
				mbppVec3{0, 1, 0},
				mbppVec3{1, 0, 0},
				elbowR, 0, math.Pi*0.5, 8,
			)
			pts = append(pts, arcR...)
			pts = append(pts, mbppVec3{riserRightX, baseH, pipeZ})
			// Floor flange on right riser.
			mbppAddBoltedFlange(mats, mbppVec3{riserRightX, baseH + pipeR*0.45, pipeZ}, mbppVec3{0, 1, 0}, pipeR, pipeR*1.65, pipeR*0.65, 6, segs, rng)
		} else {
			endX := rightX - pipeR*3.4
			pts = append(pts, mbppVec3{endX, py, pipeZ})
			mbppAddBoltedFlange(mats, mbppVec3{endX, py, pipeZ}, mbppVec3{1, 0, 0}, pipeR, pipeR*1.60, pipeR*0.65, 6, segs, rng)
		}

		// Stagger left riser X slightly per pipe so risers sit cleanly side by side.
		if i > 0 && !stubLeft {
			for k := range pts {
				if pts[k].x < leftX+elbowR*1.1 {
					pts[k].x += shiftX
				}
			}
		}

		mbppAddTubePath(pipeMat, pts, pipeR, segs, true, true)
		// Floor flange at left riser base.
		if len(pts) > 0 && pts[0].y <= baseH+0.01 {
			mbppAddBoltedFlange(mats, mbppVec3{pts[0].x, baseH + pipeR*0.45, pipeZ}, mbppVec3{0, 1, 0}, pipeR, pipeR*1.65, pipeR*0.65, 6, segs, rng)
		} else if stubLeft {
			mbppAddBoltedFlange(mats, mbppVec3{riserLeftX, py, pipeZ}, mbppVec3{1, 0, 0}, pipeR, pipeR*1.60, pipeR*0.65, 6, segs, rng)
		}

		// Cast-iron saddle clamps at left and right stanchions.
		mbppAddPipeClamp(mats, -stanchionX, py, pipeZ, pipeR, stanchionZ+postHalf, segs)
		mbppAddPipeClamp(mats, stanchionX, py, pipeZ, pipeR, stanchionZ+postHalf, segs)

		// Bolted flange joints along the horizontal span.
		mbppAddBoltedFlange(mats, mbppVec3{-W * 0.16, py, pipeZ}, mbppVec3{1, 0, 0}, pipeR, pipeR*1.58, pipeR*0.62, 6, segs, rng)
		mbppAddBoltedFlange(mats, mbppVec3{W * 0.16, py, pipeZ}, mbppVec3{1, 0, 0}, pipeR, pipeR*1.58, pipeR*0.62, 6, segs, rng)

		// Crimson spoked shutoff valve handwheels on forward-facing bonnets.
		if opts.Valves {
			vx := 0.0
			if i%2 == 1 {
				vx = -W * 0.06
			} else if nPipes > 2 {
				vx = W * 0.06
			}
			wheelR := math.Min(spacing*0.36, pipeR*2.45)
			rot := rng.rangeFloat(0, 2*math.Pi)
			mbppAddValveWheel(mats, mbppVec3{vx, py, pipeZ + pipeR*0.85}, mbppVec3{0, 0, 1}, wheelR, 5, rot, segs)
		}
	}

	// Vertical crossover jumper pipes between lowest and highest headers.
	topY := basePipeY + (float64(nPipes)-0.5)*spacing
	botY := basePipeY + 0.5*spacing
	if nPipes >= 2 {
		for _, cx := range []float64{-W * 0.24, W * 0.24} {
			mbppAddCylinder(mats.copper, mbppVec3{cx, botY, pipeZ}, mbppVec3{cx, topY, pipeZ}, pipeR*0.68, pipeR*0.68, segs, true, true)
			mbppAddBoltedFlange(mats, mbppVec3{cx, (botY + topY) * 0.5, pipeZ}, mbppVec3{0, 1, 0}, pipeR*0.68, pipeR*1.15, pipeR*0.48, 6, segs, rng)
		}
	}

	// Twin circular dial pressure gauges mounted atop the upper manifold header.
	if opts.Gauges {
		gaugeR := math.Min(W*0.058, math.Max(0.075, pipeR*1.95))
		for idx, gx := range []float64{-W * 0.11, W * 0.11} {
			gy := topY + pipeR + gaugeR*1.75
			needle := rng.rangeFloat(-math.Pi*0.55, math.Pi*0.55)
			if idx == 1 {
				needle = rng.rangeFloat(-math.Pi*0.15, math.Pi*0.62)
			}
			mbppAddPressureGauge(mats, mbppVec3{gx, gy, pipeZ + pipeR*0.25}, mbppVec3{0, 0, 1}, mbppVec3{0, 1, 0}, gaugeR, needle, segs)
		}
	}

	// Brass steam whistle mounted on the upper-right manifold branch.
	wx := W * 0.28
	wy := topY + pipeR
	whistleR := math.Max(0.028, pipeR*0.82)
	whistleH := math.Min(H*0.20, whistleR*7.2)
	mbppAddCylinder(mats.brass, mbppVec3{wx, wy, pipeZ}, mbppVec3{wx, wy + whistleH*0.25, pipeZ}, whistleR*0.55, whistleR*0.55, 10, true, true)
	mbppAddCylinder(mats.brass, mbppVec3{wx, wy + whistleH*0.25, pipeZ}, mbppVec3{wx, wy + whistleH*0.92, pipeZ}, whistleR, whistleR, segs, true, true)
	mbppAddDome(mats.brass, mbppVec3{wx, wy + whistleH*0.92, pipeZ}, mbppVec3{0, 1, 0}, whistleR, whistleR*0.85, 6, segs, false)
	// Crimson steam whistle pull lever arm.
	mbppAddCylinder(mats.enamel, mbppVec3{wx, wy + whistleH*0.22, pipeZ}, mbppVec3{wx + whistleR*3.2, wy + whistleH*0.36, pipeZ + whistleR*0.5}, whistleR*0.18, whistleR*0.15, 6, true, true)

	// Condensate sight glass on left vertical crossover.
	sightX := -W * 0.28
	mbppAddSightTube(mats, mbppVec3{sightX, botY, pipeZ + pipeR*0.95}, mbppVec3{sightX, topY, pipeZ + pipeR*0.95}, math.Max(0.018, pipeR*0.42), segs)
	// Connecting brass elbows for sight glass.
	mbppAddCylinder(mats.brass, mbppVec3{sightX, botY, pipeZ}, mbppVec3{sightX, botY, pipeZ + pipeR*0.95}, pipeR*0.35, pipeR*0.35, 8, true, true)
	mbppAddCylinder(mats.brass, mbppVec3{sightX, topY, pipeZ}, mbppVec3{sightX, topY, pipeZ + pipeR*0.95}, pipeR*0.35, pipeR*0.35, 8, true, true)
}

// mbppBuildBoiler constructs a heavy riveted copper condenser pipe loop with finned coils,
// brass safety relief dome, glass sight-tube, and cast-iron floor mounts.
func mbppBuildBoiler(mats *mbppMaterials, opts mbppOptions, rng *mbppRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	segs := opts.Segments
	nCoils := opts.Pipes

	drumR := math.Min(D*0.34, H*0.22)
	drumR = math.Max(0.16, drumR)
	drumHalfL := W * 0.34
	drumY := drumR + H*0.14
	baseH := math.Max(0.045, H*0.028)

	// Heavy cast-iron floor skids and arched saddle cradles.
	cradleZ := drumR * 1.15
	for _, side := range []float64{-1, 1} {
		cx := side * drumHalfL * 0.58
		cradleW := math.Max(0.06, W*0.042)
		// Floor skid foot.
		mbppAddBox(mats.iron, cx-cradleW*1.4, 0, -cradleZ, cx+cradleW*1.4, baseH, cradleZ)
		// Anchor bolts.
		for _, bz := range []float64{-0.76, 0.76} {
			mbppAddCylinder(mats.brass, mbppVec3{cx, baseH, bz * cradleZ}, mbppVec3{cx, baseH + 0.035, bz * cradleZ}, 0.014, 0.014, 6, false, true)
		}
		// Cradle pedestal rising up to drum belly.
		mbppAddBox(mats.iron, cx-cradleW, baseH, -drumR*0.85, cx+cradleW, drumY-drumR*0.35, drumR*0.85)
		// Side cheek supports hugging the drum.
		for _, zs := range []float64{-1, 1} {
			mbppAddBox(mats.iron, cx-cradleW*0.9, drumY-drumR*0.55, zs*drumR*0.68-cradleW*0.4, cx+cradleW*0.9, drumY-drumR*0.05, zs*drumR*0.68+cradleW*0.4)
		}
	}

	// Horizontal riveted copper condenser drum with domed brass end-caps.
	mbppAddCylinder(mats.copper, mbppVec3{-drumHalfL, drumY, 0}, mbppVec3{drumHalfL, drumY, 0}, drumR, drumR, segs, false, false)
	mbppAddDome(mats.brass, mbppVec3{-drumHalfL, drumY, 0}, mbppVec3{-1, 0, 0}, drumR, drumR*0.46, 7, segs, true)
	mbppAddDome(mats.brass, mbppVec3{drumHalfL, drumY, 0}, mbppVec3{1, 0, 0}, drumR, drumR*0.46, 7, segs, true)

	// Circumferential cast-iron reinforcing straps with brass rivet rings.
	for _, frac := range []float64{-0.82, -0.28, 0.28, 0.82} {
		bx := frac * drumHalfL
		bandHalf := math.Max(0.018, W*0.012)
		mbppAddCylinder(mats.iron, mbppVec3{bx - bandHalf, drumY, 0}, mbppVec3{bx + bandHalf, drumY, 0}, drumR*1.035, drumR*1.035, segs, true, true)
		rivetCount := 14
		for r := 0; r < rivetCount; r++ {
			ang := float64(r) / float64(rivetCount) * 2.0 * math.Pi
			p0 := mbppVec3{bx, drumY + math.Sin(ang)*drumR*1.02, math.Cos(ang) * drumR * 1.02}
			p1 := mbppVec3{bx, drumY + math.Sin(ang)*drumR*1.08, math.Cos(ang) * drumR * 1.08}
			mbppAddCylinder(mats.brass, p0, p1, 0.009, 0.006, 6, false, true)
		}
	}

	// Finned heat-exchanger serpentine pipe coils stacked above the condenser drum.
	coilBotY := drumY + drumR + H*0.08
	coilTopY := H * 0.86
	coilStepY := (coilTopY - coilBotY) / float64(nCoils)
	coilR := math.Min(coilStepY*0.26, math.Min(drumR*0.26, 0.06))
	coilR = math.Max(0.026, coilR)
	coilHalfX := drumHalfL * 0.88

	// Vertical riser columns feeding the heat-exchanger stack from the drum.
	for _, side := range []float64{-1, 1} {
		rx := side * coilHalfX
		mbppAddCylinder(mats.brass, mbppVec3{rx, drumY + drumR*0.85, 0}, mbppVec3{rx, coilTopY, 0}, coilR*1.15, coilR*1.15, segs, true, true)
		mbppAddBoltedFlange(mats, mbppVec3{rx, drumY + drumR*1.08, 0}, mbppVec3{0, 1, 0}, coilR*1.15, coilR*1.95, coilR*0.72, 6, segs, rng)
	}

	// Horizontal serpentine copper & brass tubes with radiator heat-exchanger fins.
	finR := coilR * 2.15
	finThick := math.Max(0.005, coilR*0.18)
	finCount := int(math.Max(8, math.Min(20, (coilHalfX*2.0)/(coilR*2.6))))
	for i := 0; i < nCoils; i++ {
		cy := coilBotY + (float64(i)+0.5)*coilStepY
		tubeMat := mats.copper
		finMat := mats.brass
		if i%2 == 1 {
			tubeMat = mats.brass
			finMat = mats.copper
		}
		mbppAddCylinder(tubeMat, mbppVec3{-coilHalfX, cy, 0}, mbppVec3{coilHalfX, cy, 0}, coilR, coilR, segs, true, true)
		mbppAddBoltedFlange(mats, mbppVec3{-coilHalfX * 0.86, cy, 0}, mbppVec3{1, 0, 0}, coilR, coilR*1.65, coilR*0.60, 6, segs, rng)
		mbppAddBoltedFlange(mats, mbppVec3{coilHalfX * 0.86, cy, 0}, mbppVec3{1, 0, 0}, coilR, coilR*1.65, coilR*0.60, 6, segs, rng)

		// Circular radiator heat-exchanger fins along central span.
		spanStart := -coilHalfX * 0.68
		spanEnd := coilHalfX * 0.68
		for f := 0; f < finCount; f++ {
			fx := spanStart + float64(f)/float64(finCount-1)*(spanEnd-spanStart)
			mbppAddCylinder(finMat, mbppVec3{fx - finThick*0.5, cy, 0}, mbppVec3{fx + finThick*0.5, cy, 0}, finR, finR, segs, true, true)
		}

		// U-bend return elbow on alternating ends to form a continuous condenser loop.
		if i < nCoils-1 {
			side := 1.0
			if i%2 == 1 {
				side = -1.0
			}
			uCenter := mbppVec3{side * coilHalfX, cy + coilStepY*0.5, 0}
			arcPts := mbppArcPoints(uCenter, mbppVec3{side, 0, 0}, mbppVec3{0, 1, 0}, coilStepY*0.5, -math.Pi*0.5, math.Pi*0.5, 10)
			mbppAddTubePath(tubeMat, arcPts, coilR, segs, false, false)
		}
	}

	// Brass safety relief dome turret atop the highest collector header.
	domeBaseY := coilTopY - coilStepY*0.5 + coilR*0.5
	domeR := math.Min(drumR*0.48, W*0.10)
	domeH := math.Max(0.14, H*0.11)
	mbppAddCylinder(mats.brass, mbppVec3{0, domeBaseY, 0}, mbppVec3{0, domeBaseY + domeH*0.55, 0}, domeR, domeR, segs, true, true)
	mbppAddDome(mats.brass, mbppVec3{0, domeBaseY + domeH*0.55, 0}, mbppVec3{0, 1, 0}, domeR, domeH*0.65, 7, segs, false)
	mbppAddBoltedFlange(mats, mbppVec3{0, domeBaseY + domeH*0.10, 0}, mbppVec3{0, 1, 0}, domeR, domeR*1.28, domeR*0.26, 8, segs, rng)
	// Spring-loaded relief valve stack + weighted iron lever arm.
	ventTop := domeBaseY + domeH*1.55
	mbppAddCylinder(mats.brass, mbppVec3{0, domeBaseY + domeH*1.12, 0}, mbppVec3{0, ventTop, 0}, domeR*0.24, domeR*0.20, 12, true, true)
	mbppAddCylinder(mats.iron, mbppVec3{-domeR * 0.4, ventTop - domeR*0.15, 0}, mbppVec3{domeR * 1.45, ventTop - domeR*0.02, 0}, domeR*0.08, domeR*0.07, 8, true, true)
	mbppAddCylinder(mats.iron, mbppVec3{domeR * 1.35, ventTop - domeR*0.22, 0}, mbppVec3{domeR * 1.35, ventTop + domeR*0.18, 0}, domeR*0.22, domeR*0.22, 10, true, true)

	// Prominent vertical glass sight-tube mounted in front of the condenser drum.
	sightZ := drumR + coilR*1.45
	sightBot := mbppVec3{-drumHalfL * 0.36, drumY - drumR*0.68, sightZ}
	sightTop := mbppVec3{-drumHalfL * 0.36, drumY + drumR*0.68, sightZ}
	mbppAddSightTube(mats, sightBot, sightTop, math.Max(0.022, drumR*0.11), segs)
	// Top and bottom brass cock connections into the drum.
	mbppAddCylinder(mats.brass, mbppVec3{sightBot.x, sightBot.y, drumR * 0.65}, sightBot, coilR*0.42, coilR*0.42, 8, true, true)
	mbppAddCylinder(mats.brass, mbppVec3{sightTop.x, sightTop.y, drumR * 0.65}, sightTop, coilR*0.42, coilR*0.42, 8, true, true)

	// Crimson spoked shutoff valves on the drum front inlet/drain and side risers.
	if opts.Valves {
		wheelR := math.Min(drumR*0.48, 0.14)
		mbppAddValveWheel(mats, mbppVec3{drumHalfL * 0.36, drumY, drumR * 0.96}, mbppVec3{0, 0, 1}, wheelR, 5, rng.rangeFloat(0, 2*math.Pi), segs)
		mbppAddValveWheel(mats, mbppVec3{-coilHalfX, drumY + drumR*1.08, coilR * 0.9}, mbppVec3{0, 0, 1}, wheelR*0.82, 5, rng.rangeFloat(0, 2*math.Pi), segs)
		mbppAddValveWheel(mats, mbppVec3{coilHalfX, drumY + drumR*1.08, coilR * 0.9}, mbppVec3{0, 0, 1}, wheelR*0.82, 5, rng.rangeFloat(0, 2*math.Pi), segs)
	}

	// Master boiler pressure gauge + secondary dial facing +Z.
	if opts.Gauges {
		gaugeR := math.Min(drumR*0.44, 0.13)
		mbppAddPressureGauge(mats, mbppVec3{0, drumY + drumR*0.22, drumR + gaugeR*0.95}, mbppVec3{0, 0, 1}, mbppVec3{0, 1, 0}, gaugeR, rng.rangeFloat(-math.Pi*0.4, math.Pi*0.55), segs)
		mbppAddPressureGauge(mats, mbppVec3{drumHalfL * 0.45, coilBotY + coilStepY*0.3, coilR * 2.2}, mbppVec3{0, 0, 1}, mbppVec3{0, 1, 0}, gaugeR*0.72, rng.rangeFloat(-math.Pi*0.55, math.Pi*0.35), segs)
	}
}

// mbppBuildPneumatic constructs a retro-steampunk brass pneumatic dispatch tube terminal kiosk
// with curved copper vacuum tubes, hinged brass canister hatches, message capsules, and call bell.
func mbppBuildPneumatic(mats *mbppMaterials, opts mbppOptions, rng *mbppRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	segs := opts.Segments
	nBays := opts.Pipes

	kioskHalfW := W * 0.42
	kioskHalfD := D * 0.42
	plinthH := H * 0.08
	deskY := H * 0.40
	backPanelH := H * 0.72

	// Stepped cast-iron plinth grounded at Y=0.
	mbppAddBox(mats.iron, -kioskHalfW*1.06, 0, -kioskHalfD*1.06, kioskHalfW*1.06, plinthH*0.55, kioskHalfD*1.06)
	mbppAddBox(mats.iron, -kioskHalfW, plinthH*0.55, -kioskHalfD, kioskHalfW, plinthH, kioskHalfD)

	// Main lower cast-iron cabinet pedestal with recessed brass trim moldings.
	mbppAddBox(mats.iron, -kioskHalfW*0.92, plinthH, -kioskHalfD*0.88, kioskHalfW*0.92, deskY-0.04, kioskHalfD*0.62)
	// Brass horizontal trim strips and corner pilasters.
	mbppAddBox(mats.brass, -kioskHalfW*0.96, plinthH, -kioskHalfD*0.92, kioskHalfW*0.96, plinthH+0.035, kioskHalfD*0.66)
	mbppAddBox(mats.brass, -kioskHalfW*0.98, deskY-0.045, -kioskHalfD*0.94, kioskHalfW*0.98, deskY, kioskHalfD*0.98)

	// Four fluted brass corner pilasters on the lower cabinet.
	pilR := math.Max(0.022, math.Min(W, D)*0.035)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * kioskHalfW * 0.90
			pz := -kioskHalfD * 0.84
			if sz > 0 {
				pz = kioskHalfD * 0.58
			}
			mbppAddCylinder(mats.brass, mbppVec3{px, plinthH, pz}, mbppVec3{px, deskY - 0.04, pz}, pilR, pilR, 10, true, true)
		}
	}

	// Rear vertical iron/brass terminal backboard rising behind the sorting shelf.
	backZ0 := -kioskHalfD * 0.86
	backZ1 := -kioskHalfD * 0.34
	mbppAddBox(mats.iron, -kioskHalfW*0.94, deskY, backZ0, kioskHalfW*0.94, backPanelH, backZ1)
	// Overhead brass crown cornice and white enamel station nameplate.
	mbppAddBox(mats.brass, -kioskHalfW*1.02, backPanelH, backZ0-0.03, kioskHalfW*1.02, backPanelH+H*0.05, backZ1+0.08)
	mbppAddBox(mats.dial, -kioskHalfW*0.58, backPanelH-H*0.065, backZ1, kioskHalfW*0.58, backPanelH-H*0.015, backZ1+0.018)

	// Curved copper vacuum dispatch tubes with hinged brass canister hatches per bay.
	baySpan := kioskHalfW * 1.56
	bayStep := baySpan / float64(nBays)
	tubeR := math.Min(bayStep*0.24, math.Min(D*0.13, 0.068))
	tubeR = math.Max(0.028, tubeR)
	tubeZ := backZ1 + tubeR*1.65
	hatchY := deskY + H*0.13
	overheadY := H * 0.93
	elbowR := math.Min(H*0.11, math.Max(tubeR*2.0, D*0.18))

	// Overhead horizontal brass vacuum collector manifold.
	collZ := backZ0 + (backZ1-backZ0)*0.45
	mbppAddCylinder(mats.brass, mbppVec3{-kioskHalfW * 0.98, overheadY, collZ}, mbppVec3{kioskHalfW * 0.98, overheadY, collZ}, tubeR*1.28, tubeR*1.28, segs, true, true)
	mbppAddBoltedFlange(mats, mbppVec3{-kioskHalfW * 0.95, overheadY, collZ}, mbppVec3{1, 0, 0}, tubeR*1.28, tubeR*2.0, tubeR*0.65, 6, segs, rng)
	mbppAddBoltedFlange(mats, mbppVec3{kioskHalfW * 0.95, overheadY, collZ}, mbppVec3{1, 0, 0}, tubeR*1.28, tubeR*2.0, tubeR*0.65, 6, segs, rng)

	for i := 0; i < nBays; i++ {
		bx := -baySpan*0.5 + (float64(i)+0.5)*bayStep

		// Cast-iron receiver pedestal cup sitting on the brass sorting shelf.
		mbppAddCylinder(mats.iron, mbppVec3{bx, deskY, tubeZ}, mbppVec3{bx, hatchY - tubeR*1.1, tubeZ}, tubeR*1.42, tubeR*1.32, segs, true, true)

		// Hinged brass canister loading hatch housing with translucent viewing glass window.
		hatchTopY := hatchY + tubeR*2.2
		mbppAddCylinder(mats.brass, mbppVec3{bx, hatchY - tubeR*1.1, tubeZ}, mbppVec3{bx, hatchTopY, tubeZ}, tubeR*1.36, tubeR*1.36, segs, true, true)
		// Front translucent viewing glass port on hatch.
		mbppAddCylinder(mats.glass, mbppVec3{bx, hatchY + tubeR*0.45, tubeZ + tubeR*1.22}, mbppVec3{bx, hatchY + tubeR*0.45, tubeZ + tubeR*1.44}, tubeR*0.62, tubeR*0.62, segs, false, true)
		mbppAddTorus(mats.brass, mbppVec3{bx, hatchY + tubeR*0.45, tubeZ + tubeR*1.38}, mbppVec3{0, 0, 1}, tubeR*0.64, tubeR*0.12, segs, 8)
		// Side brass hinge pin and crimson enamel latch handle.
		mbppAddCylinder(mats.iron, mbppVec3{bx - tubeR*1.36, hatchY - tubeR*0.5, tubeZ + tubeR*0.35}, mbppVec3{bx - tubeR*1.36, hatchY + tubeR*1.4, tubeZ + tubeR*0.35}, tubeR*0.18, tubeR*0.18, 8, true, true)
		mbppAddCylinder(mats.enamel, mbppVec3{bx + tubeR*1.28, hatchY + tubeR*0.45, tubeZ + tubeR*0.45}, mbppVec3{bx + tubeR*1.85, hatchY + tubeR*0.45, tubeZ + tubeR*0.75}, tubeR*0.18, tubeR*0.16, 8, true, true)

		// Curved copper vacuum tube sweeping up from hatch and backward into the overhead manifold.
		pts := make([]mbppVec3, 0, 20)
		pts = append(pts, mbppVec3{bx, hatchTopY, tubeZ})
		pts = append(pts, mbppVec3{bx, overheadY - elbowR, tubeZ})
		arc := mbppArcPoints(
			mbppVec3{bx, overheadY - elbowR, tubeZ - elbowR},
			mbppVec3{0, 0, 1},
			mbppVec3{0, 1, 0},
			elbowR, 0, math.Pi*0.5, 8,
		)
		pts = append(pts, arc[1:]...)
		pts = append(pts, mbppVec3{bx, overheadY, collZ})
		mbppAddTubePath(mats.copper, pts, tubeR, segs, false, true)

		// Bolted cast-iron flange collar where copper tube meets hatch and upper bracket.
		mbppAddBoltedFlange(mats, mbppVec3{bx, hatchTopY + tubeR*0.4, tubeZ}, mbppVec3{0, 1, 0}, tubeR, tubeR*1.62, tubeR*0.58, 6, segs, rng)
		mbppAddCylinder(mats.brass, mbppVec3{bx, backPanelH + H*0.02, tubeZ}, mbppVec3{bx, backPanelH + H*0.06, tubeZ}, tubeR*1.26, tubeR*1.26, segs, true, true)
	}

	// Message capsule cylinders resting on the brass sorting shelf.
	capR := math.Max(0.022, tubeR*0.72)
	capL := capR * 3.8
	shelfZ := kioskHalfD * 0.62
	// Upright brass/copper capsule on left side of shelf.
	capX1 := -kioskHalfW * 0.68
	mbppAddCylinder(mats.copper, mbppVec3{capX1, deskY, shelfZ}, mbppVec3{capX1, deskY + capL, shelfZ}, capR, capR, segs, true, true)
	mbppAddCylinder(mats.enamel, mbppVec3{capX1, deskY + capL*0.08, shelfZ}, mbppVec3{capX1, deskY + capL*0.22, shelfZ}, capR*1.12, capR*1.12, segs, true, true)
	mbppAddCylinder(mats.enamel, mbppVec3{capX1, deskY + capL*0.78, shelfZ}, mbppVec3{capX1, deskY + capL*0.92, shelfZ}, capR*1.12, capR*1.12, segs, true, true)
	mbppAddDome(mats.brass, mbppVec3{capX1, deskY + capL, shelfZ}, mbppVec3{0, 1, 0}, capR*0.96, capR*0.55, 5, segs, false)

	// Horizontal resting capsule near center-left of shelf.
	capX2 := -kioskHalfW * 0.22
	mbppAddCylinder(mats.brass, mbppVec3{capX2 - capL*0.5, deskY + capR*1.1, shelfZ + capR*0.4}, mbppVec3{capX2 + capL*0.5, deskY + capR*1.1, shelfZ + capR*0.4}, capR, capR, segs, true, true)
	mbppAddCylinder(mats.enamel, mbppVec3{capX2 - capL*0.42, deskY + capR*1.1, shelfZ + capR*0.4}, mbppVec3{capX2 - capL*0.28, deskY + capR*1.1, shelfZ + capR*0.4}, capR*1.12, capR*1.12, segs, true, true)
	mbppAddCylinder(mats.enamel, mbppVec3{capX2 + capL*0.28, deskY + capR*1.1, shelfZ + capR*0.4}, mbppVec3{capX2 + capL*0.42, deskY + capR*1.1, shelfZ + capR*0.4}, capR*1.12, capR*1.12, segs, true, true)

	// Victorian brass service call bell on the right side of the sorting shelf.
	bellX := kioskHalfW * 0.66
	bellZ := shelfZ + capR*0.2
	bellR := math.Max(0.048, math.Min(W*0.045, 0.085))
	mbppAddCylinder(mats.iron, mbppVec3{bellX, deskY, bellZ}, mbppVec3{bellX, deskY + bellR*0.26, bellZ}, bellR*1.08, bellR*0.98, segs, true, true)
	mbppAddDome(mats.brass, mbppVec3{bellX, deskY + bellR*0.26, bellZ}, mbppVec3{0, 1, 0}, bellR*0.94, bellR*0.72, 7, segs, false)
	mbppAddCylinder(mats.brass, mbppVec3{bellX, deskY + bellR*0.95, bellZ}, mbppVec3{bellX, deskY + bellR*1.22, bellZ}, bellR*0.18, bellR*0.24, 10, true, true)

	// Vacuum pressure dial gauges on upper brass fascia.
	if opts.Gauges {
		gaugeR := math.Min(W*0.055, 0.105)
		gy := backPanelH + H*0.08 + gaugeR*0.6
		for _, sx := range []float64{-1, 1} {
			gx := sx * kioskHalfW * 0.56
			mbppAddPressureGauge(mats, mbppVec3{gx, gy, backZ1 + gaugeR*0.65}, mbppVec3{0, 0, 1}, mbppVec3{0, 1, 0}, gaugeR, rng.rangeFloat(-math.Pi*0.6, math.Pi*0.6), segs)
		}
	}

	// Side vacuum-diverter crimson spoked valve handwheels.
	if opts.Valves {
		wheelR := math.Min(D*0.22, 0.13)
		wy := deskY + H*0.18
		mbppAddValveWheel(mats, mbppVec3{-kioskHalfW * 0.94, wy, backZ0 + (backZ1-backZ0)*0.5}, mbppVec3{-1, 0, 0}, wheelR, 5, rng.rangeFloat(0, 2*math.Pi), segs)
		mbppAddValveWheel(mats, mbppVec3{kioskHalfW * 0.94, wy, backZ0 + (backZ1-backZ0)*0.5}, mbppVec3{1, 0, 0}, wheelR, 5, rng.rangeFloat(0, 2*math.Pi), segs)
	}
}

func mbppBuild(opts mbppOptions) (*scenemodel.Built, mbppReport, error) {
	if !mbppValidStyle(opts.Style) {
		return nil, mbppReport{}, fmt.Errorf("gen mesh brasspipe: unknown style %q", opts.Style)
	}

	rng := mbppNewRNG(opts.Seed)
	mats := mbppNewMaterials()

	switch opts.Style {
	case "manifold":
		mbppBuildManifold(mats, opts, rng)
	case "boiler":
		mbppBuildBoiler(mats, opts, rng)
	case "pneumatic":
		mbppBuildPneumatic(mats, opts, rng)
	}

	// Ground geometry precisely at Y=0.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		for _, sub := range mats.all() {
			sub.translate(0, -minY, 0)
		}
	}

	matDefs := []struct {
		sub *mbppSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "brasspipe_brass",
				BaseColor: mbppHexColor(0xc8, 0x9b, 0x3c, 1.0),
				Metallic:  0.90,
				Roughness: 0.28,
			},
		},
		{
			sub: mats.copper,
			mat: scenemodel.Material{
				Name:      "brasspipe_copper",
				BaseColor: mbppHexColor(0xb8, 0x63, 0x3d, 1.0),
				Metallic:  0.86,
				Roughness: 0.36,
			},
		},
		{
			sub: mats.iron,
			mat: scenemodel.Material{
				Name:      "brasspipe_iron",
				BaseColor: mbppHexColor(0x31, 0x35, 0x3a, 1.0),
				Metallic:  0.72,
				Roughness: 0.58,
			},
		},
		{
			sub: mats.enamel,
			mat: scenemodel.Material{
				Name:      "brasspipe_enamel",
				BaseColor: mbppHexColor(0xa8, 0x1f, 0x24, 1.0),
				Metallic:  0.18,
				Roughness: 0.30,
			},
		},
		{
			sub: mats.dial,
			mat: scenemodel.Material{
				Name:      "brasspipe_dial",
				BaseColor: mbppHexColor(0xf2, 0xeb, 0xd9, 1.0),
				Metallic:  0.02,
				Roughness: 0.55,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        "brasspipe_glass",
				BaseColor:   mbppHexColor(0xbc, 0xe3, 0xea, 0.40),
				Metallic:    0.06,
				Roughness:   0.08,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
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
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("brasspipe")
	if err := root.AddChild(node); err != nil {
		return nil, mbppReport{}, fmt.Errorf("gen mesh brasspipe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"brasspipe": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "brasspipe",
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

	rep := mbppReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Pipes:     opts.Pipes,
		Valves:    opts.Valves,
		Gauges:    opts.Gauges,
		Segments:  opts.Segments,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbppCleanVec3(bMin),
		BoundsMax: mbppCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbppWriteGLB(outPath string, opts mbppOptions) (mbppReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbppReport{}, errors.New("gen mesh brasspipe: output path is required")
	}
	built, rep, err := mbppBuild(opts)
	if err != nil {
		return mbppReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbppReport{}, fmt.Errorf("gen mesh brasspipe: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbppReport{}, fmt.Errorf("gen mesh brasspipe: mkdir: %w", err)
	}
	if err := mbppWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbppReport{}, fmt.Errorf("gen mesh brasspipe: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbppCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbppCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbppCleanZero(v[0]), mbppCleanZero(v[1]), mbppCleanZero(v[2])}
}

func mbppWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbrasspipe-*.tmp")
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
