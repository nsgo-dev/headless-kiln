package meshbi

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
	mbdcgStyleVictorian = "victorian"
	mbdcgStyleBamboo    = "bamboo"
	mbdcgStyleAviary    = "aviary"

	mbdcgDefaultStyle = mbdcgStyleVictorian
	mbdcgDefaultSeed  = int64(1)

	mbdcgMinRadius = 0.08
	mbdcgMaxRadius = 4.0
	mbdcgMinHeight = 0.25
	mbdcgMaxHeight = 10.0
	mbdcgMinBars   = 6
	mbdcgMaxBars   = 96
)

var MeshbirdcageCommand = &clikit.Command{
	Name:    "meshbirdcage",
	Summary: "Generate procedural birdcage and aviary prop GLBs (victorian, bamboo, aviary)",
	Define:  mbdcgDefine,
}

type mbdcgOptions struct {
	Style  string
	Radius float64
	Height float64
	Bars   int
	Open   bool
	Seed   int64
}

type mbdcgReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Height    float64    `json:"height"`
	Bars      int        `json:"bars"`
	Open      bool       `json:"open"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbdcgResult struct {
	clikit.Result
	mbdcgReport
}

func mbdcgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		radius  float64
		height  float64
		bars    int
		open    bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbdcgDefaultStyle, "birdcage `style`: victorian, bamboo, or aviary")
	fs.Float64Var(&radius, "radius", 0, "cage `radius` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "total `height` in meters (0 uses style default)")
	fs.IntVar(&bars, "bars", 0, "vertical cage `bars` count (0 uses style default)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: open the cage door or raise the sliding gate")
	fs.Int64Var(&seed, "seed", mbdcgDefaultSeed, "deterministic PRNG `seed` for subtle procedural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh birdcage takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh birdcage needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbdcgValidStyle(style) {
			return clikit.Usagef("-style must be victorian, bamboo, or aviary, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 || (radius > 0 && (radius < mbdcgMinRadius || radius > mbdcgMaxRadius)) {
			return clikit.Usagef("-radius must be 0 or in [%.2f, %.2f], got %v", mbdcgMinRadius, mbdcgMaxRadius, radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < mbdcgMinHeight || height > mbdcgMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.2f, %.2f], got %v", mbdcgMinHeight, mbdcgMaxHeight, height)
		}
		if bars < 0 || (bars > 0 && (bars < mbdcgMinBars || bars > mbdcgMaxBars)) {
			return clikit.Usagef("-bars must be 0 or in [%d, %d], got %d", mbdcgMinBars, mbdcgMaxBars, bars)
		}

		opts := mbdcgOptions{
			Style:  style,
			Radius: radius,
			Height: height,
			Bars:   bars,
			Open:   open,
			Seed:   seed,
		}

		rep, err := mbdcgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbdcgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshbirdcage"},
			mbdcgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.2f, height=%.2f, bars=%d, open=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Height, rep.Bars, rep.Open, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbdcgValidStyle(s string) bool {
	switch s {
	case mbdcgStyleVictorian, mbdcgStyleBamboo, mbdcgStyleAviary:
		return true
	default:
		return false
	}
}

func mbdcgResolveDefaults(opts mbdcgOptions) mbdcgOptions {
	if opts.Style == "" {
		opts.Style = mbdcgDefaultStyle
	}
	switch opts.Style {
	case mbdcgStyleVictorian:
		if opts.Radius <= 0 {
			opts.Radius = 0.24
		}
		if opts.Height <= 0 {
			opts.Height = 1.68
		}
		if opts.Bars <= 0 {
			opts.Bars = 24
		}
	case mbdcgStyleBamboo:
		if opts.Radius <= 0 {
			opts.Radius = 0.22
		}
		if opts.Height <= 0 {
			opts.Height = 0.72
		}
		if opts.Bars <= 0 {
			opts.Bars = 36
		}
	case mbdcgStyleAviary:
		if opts.Radius <= 0 {
			opts.Radius = 0.58
		}
		if opts.Height <= 0 {
			opts.Height = 2.25
		}
		if opts.Bars <= 0 {
			opts.Bars = 36
		}
	}
	return opts
}

// -----------------------------------------------------------------------------
// Deterministic PRNG
// -----------------------------------------------------------------------------

type mbdcgRNG struct {
	state uint64
}

func mbdcgNewRNG(seed int64) *mbdcgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mbdcgRNG{state: s}
}

func (r *mbdcgRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbdcgRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mbdcgRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Vector helpers & geometry accumulator
// -----------------------------------------------------------------------------

func mbdcgAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbdcgSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbdcgScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbdcgDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbdcgCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbdcgLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbdcgNorm3(v [3]float64) [3]float64 {
	l := mbdcgLen3(v)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mbdcgRotY(p [3]float64, pivot [3]float64, angle float64) [3]float64 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	c := math.Cos(angle)
	s := math.Sin(angle)
	dx := p[0] - pivot[0]
	dz := p[2] - pivot[2]
	return [3]float64{
		pivot[0] + dx*c + dz*s,
		p[1],
		pivot[2] - dx*s + dz*c,
	}
}

func mbdcgRotDirY(v [3]float64, angle float64) [3]float64 {
	if math.Abs(angle) < 1e-12 {
		return v
	}
	c := math.Cos(angle)
	s := math.Sin(angle)
	return [3]float64{
		v[0]*c + v[2]*s,
		v[1],
		-v[0]*s + v[2]*c,
	}
}

func mbdcgBasisFromDir(dir [3]float64) (u, v [3]float64) {
	t := mbdcgNorm3(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(mbdcgDot3(t, up)) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	u = mbdcgNorm3(mbdcgCross3(up, t))
	v = mbdcgNorm3(mbdcgCross3(t, u))
	return u, v
}

type mbdcgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbdcgBuilders struct {
	brass         *mbdcgSubmesh
	bamboo        *mbdcgSubmesh
	ivory         *mbdcgSubmesh
	iron          *mbdcgSubmesh
	wood          *mbdcgSubmesh
	ceramic       *mbdcgSubmesh
	ceramicAccent *mbdcgSubmesh
	sand          *mbdcgSubmesh
}

func mbdcgNewBuilders() *mbdcgBuilders {
	return &mbdcgBuilders{
		brass:         &mbdcgSubmesh{},
		bamboo:        &mbdcgSubmesh{},
		ivory:         &mbdcgSubmesh{},
		iron:          &mbdcgSubmesh{},
		wood:          &mbdcgSubmesh{},
		ceramic:       &mbdcgSubmesh{},
		ceramicAccent: &mbdcgSubmesh{},
		sand:          &mbdcgSubmesh{},
	}
}

func (b *mbdcgBuilders) all() []*mbdcgSubmesh {
	return []*mbdcgSubmesh{
		b.brass, b.bamboo, b.ivory, b.iron, b.wood,
		b.ceramic, b.ceramicAccent, b.sand,
	}
}

func (s *mbdcgSubmesh) addVert(p [3]float64, n [3]float64, uv [2]float64) uint32 {
	nn := mbdcgNorm3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (s *mbdcgSubmesh) addQuad(a, b, c, d [3]float64, n [3]float64, uvA, uvB, uvC, uvD [2]float64) {
	ia := s.addVert(a, n, uvA)
	ib := s.addVert(b, n, uvB)
	ic := s.addVert(c, n, uvC)
	id := s.addVert(d, n, uvD)
	s.indices = append(s.indices, ia, ib, ic, ia, ic, id)
}

func (s *mbdcgSubmesh) addTri(a, b, c [3]float64, n [3]float64, uvA, uvB, uvC [2]float64) {
	ia := s.addVert(a, n, uvA)
	ib := s.addVert(b, n, uvB)
	ic := s.addVert(c, n, uvC)
	s.indices = append(s.indices, ia, ib, ic)
}

// addBoxPivotY emits an oriented box rotated around pivot by yaw radians around +Y.
func (s *mbdcgSubmesh) addBoxPivotY(center, size, pivot [3]float64, yaw float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	cx, cy, cz := center[0], center[1], center[2]
	corners := [8][3]float64{
		{cx - hx, cy - hy, cz - hz},
		{cx + hx, cy - hy, cz - hz},
		{cx + hx, cy + hy, cz - hz},
		{cx - hx, cy + hy, cz - hz},
		{cx - hx, cy - hy, cz + hz},
		{cx + hx, cy - hy, cz + hz},
		{cx + hx, cy + hy, cz + hz},
		{cx - hx, cy + hy, cz + hz},
	}
	for i := range corners {
		corners[i] = mbdcgRotY(corners[i], pivot, yaw)
	}
	faces := [6]struct {
		idx [4]int
		n   [3]float64
	}{
		{[4]int{4, 5, 6, 7}, [3]float64{0, 0, 1}},
		{[4]int{1, 0, 3, 2}, [3]float64{0, 0, -1}},
		{[4]int{5, 1, 2, 6}, [3]float64{1, 0, 0}},
		{[4]int{0, 4, 7, 3}, [3]float64{-1, 0, 0}},
		{[4]int{7, 6, 2, 3}, [3]float64{0, 1, 0}},
		{[4]int{0, 1, 5, 4}, [3]float64{0, -1, 0}},
	}
	uv0 := [2]float64{0, 0}
	uv1 := [2]float64{1, 0}
	uv2 := [2]float64{1, 1}
	uv3 := [2]float64{0, 1}
	for _, f := range faces {
		rn := mbdcgRotDirY(f.n, yaw)
		s.addQuad(corners[f.idx[0]], corners[f.idx[1]], corners[f.idx[2]], corners[f.idx[3]], rn, uv0, uv1, uv2, uv3)
	}
}

func (s *mbdcgSubmesh) addBox(center, size [3]float64) {
	s.addBoxPivotY(center, size, center, 0)
}

// addCylinder emits a tapered cylinder between p0 and p1 with smooth radial normals.
func (s *mbdcgSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mbdcgSub3(p1, p0)
	length := mbdcgLen3(axis)
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	t := mbdcgScale3(axis, 1.0/length)
	u, v := mbdcgBasisFromDir(t)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbdcgAdd3(mbdcgScale3(u, ca), mbdcgScale3(v, sa))
		n := mbdcgNorm3(mbdcgAdd3(radial, mbdcgScale3(t, slope)))

		q0 := mbdcgAdd3(p0, mbdcgScale3(radial, r0))
		q1 := mbdcgAdd3(p1, mbdcgScale3(radial, r1))
		ring0[i] = s.addVert(q0, n, [2]float64{frac, 0})
		ring1[i] = s.addVert(q1, n, [2]float64{frac, 1})
	}
	for i := 0; i < segs; i++ {
		a, b := ring0[i], ring0[i+1]
		c, d := ring1[i+1], ring1[i]
		// Ensure outward CCW winding relative to radial direction.
		s.indices = append(s.indices, a, c, d, a, b, c)
	}

	if cap0 && r0 > 1e-6 {
		nCap := mbdcgScale3(t, -1)
		cIdx := s.addVert(p0, nCap, [2]float64{0.5, 0.5})
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbdcgAdd3(mbdcgScale3(u, ca), mbdcgScale3(v, sa))
			q := mbdcgAdd3(p0, mbdcgScale3(radial, r0))
			capRing[i] = s.addVert(q, nCap, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i+1], capRing[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		nCap := t
		cIdx := s.addVert(p1, nCap, [2]float64{0.5, 0.5})
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbdcgAdd3(mbdcgScale3(u, ca), mbdcgScale3(v, sa))
			q := mbdcgAdd3(p1, mbdcgScale3(radial, r1))
			capRing[i] = s.addVert(q, nCap, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
}

// addTubePath sweeps a circular cross-section along pts with parallel-transport frames.
func (s *mbdcgSubmesh) addTubePath(pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts || segs < 3 {
		return
	}

	// Filter near-duplicate consecutive points.
	cleanPts := make([][3]float64, 0, nPts)
	cleanRad := make([]float64, 0, nPts)
	cleanPts = append(cleanPts, pts[0])
	cleanRad = append(cleanRad, radii[0])
	for i := 1; i < nPts; i++ {
		if mbdcgLen3(mbdcgSub3(pts[i], cleanPts[len(cleanPts)-1])) > 1e-6 {
			cleanPts = append(cleanPts, pts[i])
			cleanRad = append(cleanRad, radii[i])
		}
	}
	nPts = len(cleanPts)
	if nPts < 2 {
		return
	}

	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		switch i {
		case 0:
			tangents[i] = mbdcgNorm3(mbdcgSub3(cleanPts[1], cleanPts[0]))
		case nPts - 1:
			tangents[i] = mbdcgNorm3(mbdcgSub3(cleanPts[nPts-1], cleanPts[nPts-2]))
		default:
			t0 := mbdcgNorm3(mbdcgSub3(cleanPts[i], cleanPts[i-1]))
			t1 := mbdcgNorm3(mbdcgSub3(cleanPts[i+1], cleanPts[i]))
			sum := mbdcgAdd3(t0, t1)
			if mbdcgLen3(sum) < 1e-6 {
				tangents[i] = t1
			} else {
				tangents[i] = mbdcgNorm3(sum)
			}
		}
	}

	uFrames := make([][3]float64, nPts)
	vFrames := make([][3]float64, nPts)
	uFrames[0], vFrames[0] = mbdcgBasisFromDir(tangents[0])
	for i := 1; i < nPts; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		rotAxis := mbdcgCross3(tPrev, tCur)
		sinA := mbdcgLen3(rotAxis)
		if sinA < 1e-6 {
			uFrames[i] = uFrames[i-1]
		} else {
			axis := mbdcgScale3(rotAxis, 1.0/sinA)
			cosA := mbdcgDot3(tPrev, tCur)
			if cosA > 1 {
				cosA = 1
			} else if cosA < -1 {
				cosA = -1
			}
			// Rodrigues rotation of uFrames[i-1] around axis.
			uPrev := uFrames[i-1]
			term1 := mbdcgScale3(uPrev, cosA)
			term2 := mbdcgScale3(mbdcgCross3(axis, uPrev), sinA)
			term3 := mbdcgScale3(axis, mbdcgDot3(axis, uPrev)*(1.0-cosA))
			uFrames[i] = mbdcgNorm3(mbdcgAdd3(mbdcgAdd3(term1, term2), term3))
		}
		// Re-orthogonalize against tCur.
		uFrames[i] = mbdcgNorm3(mbdcgSub3(uFrames[i], mbdcgScale3(tCur, mbdcgDot3(uFrames[i], tCur))))
		vFrames[i] = mbdcgNorm3(mbdcgCross3(tCur, uFrames[i]))
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		ring := make([]uint32, segs+1)
		r := cleanRad[i]
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbdcgAdd3(mbdcgScale3(uFrames[i], ca), mbdcgScale3(vFrames[i], sa))
			pos := mbdcgAdd3(cleanPts[i], mbdcgScale3(radial, r))
			ring[j] = s.addVert(pos, radial, [2]float64{uCoord, vCoord})
		}
		rings[i] = ring
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			s.indices = append(s.indices, a, c, d, a, b, c)
		}
	}

	if capStart && cleanRad[0] > 1e-6 {
		nCap := mbdcgScale3(tangents[0], -1)
		cIdx := s.addVert(cleanPts[0], nCap, [2]float64{0.5, 0.5})
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbdcgAdd3(mbdcgScale3(uFrames[0], ca), mbdcgScale3(vFrames[0], sa))
			pos := mbdcgAdd3(cleanPts[0], mbdcgScale3(radial, cleanRad[0]))
			capRing[j] = s.addVert(pos, nCap, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, capRing[j+1], capRing[j])
		}
	}

	if capEnd && cleanRad[nPts-1] > 1e-6 {
		last := nPts - 1
		nCap := tangents[last]
		cIdx := s.addVert(cleanPts[last], nCap, [2]float64{0.5, 0.5})
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mbdcgAdd3(mbdcgScale3(uFrames[last], ca), mbdcgScale3(vFrames[last], sa))
			pos := mbdcgAdd3(cleanPts[last], mbdcgScale3(radial, cleanRad[last]))
			capRing[j] = s.addVert(pos, nCap, [2]float64{0.5 + 0.5*ca, 0.5 + 0.5*sa})
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, capRing[j], capRing[j+1])
		}
	}
}

// addLathe revolves a 2D profile (radius, y) around (cx, cz) on the Y axis.
// Profile should go from bottom to top; outward normals are derived from profile tangents.
func (s *mbdcgSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int, rotOffset float64) {
	nProf := len(profile)
	if nProf < 2 || segs < 3 {
		return
	}

	profNormals := make([][2]float64, nProf)
	for i := 0; i < nProf; i++ {
		var dr, dy float64
		switch i {
		case 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case nProf - 1:
			dr = profile[nProf-1][0] - profile[nProf-2][0]
			dy = profile[nProf-1][1] - profile[nProf-2][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for ascending profile is (+dy, -dr).
		l := math.Hypot(dy, dr)
		if l < 1e-9 {
			profNormals[i] = [2]float64{1, 0}
		} else {
			profNormals[i] = [2]float64{dy / l, -dr / l}
		}
	}

	rings := make([][]uint32, nProf)
	for i := 0; i < nProf; i++ {
		r := profile[i][0]
		y := profile[i][1]
		nr := profNormals[i][0]
		ny := profNormals[i][1]
		vCoord := float64(i) / float64(nProf-1)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := rotOffset + uCoord*2.0*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := [3]float64{cx + r*ca, y, cz + r*sa}
			norm := [3]float64{nr * ca, ny, nr * sa}
			ring[j] = s.addVert(pos, norm, [2]float64{uCoord, vCoord})
		}
		rings[i] = ring
	}

	for i := 0; i < nProf-1; i++ {
		if profile[i][0] < 1e-6 && profile[i+1][0] < 1e-6 {
			continue
		}
		for j := 0; j < segs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			s.indices = append(s.indices, a, d, c, a, c, b)
		}
	}
}

// addTorus adds a ring lying in the XZ plane (axis='y'), YZ plane (axis='x'), or XY plane (axis='z').
func (s *mbdcgSubmesh) addTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ring := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			rr := majorR + minorR*cp
			var p, n [3]float64
			switch axis {
			case 'x':
				p = [3]float64{center[0] + minorR*sp, center[1] + rr*ct, center[2] + rr*st}
				n = [3]float64{sp, cp * ct, cp * st}
			case 'z':
				p = [3]float64{center[0] + rr*ct, center[1] + rr*st, center[2] + minorR*sp}
				n = [3]float64{cp * ct, cp * st, sp}
			default: // 'y'
				p = [3]float64{center[0] + rr*ct, center[1] + minorR*sp, center[2] + rr*st}
				n = [3]float64{cp * ct, sp, cp * st}
			}
			ring[j] = s.addVert(p, n, [2]float64{u, v})
		}
		rings[i] = ring
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := rings[i][j]
			b := rings[i+1][j]
			c := rings[i+1][j+1]
			d := rings[i][j+1]
			if axis == 'z' {
				s.indices = append(s.indices, a, b, c, a, c, d)
			} else {
				s.indices = append(s.indices, a, d, c, a, c, b)
			}
		}
	}
}

func (s *mbdcgSubmesh) addSphere(center [3]float64, radius float64, latSegs, lonSegs int) {
	if radius <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	prof := make([][2]float64, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		ang := -math.Pi*0.5 + float64(i)/float64(latSegs)*math.Pi
		r := radius * math.Cos(ang)
		if i == 0 || i == latSegs {
			r = 0
		}
		prof[i] = [2]float64{r, center[1] + radius*math.Sin(ang)}
	}
	s.addLathe(center[0], center[2], prof, lonSegs, 0)
}

// addPolyPrism emits a faceted N-sided frustum/prism with flat face normals.
func (s *mbdcgSubmesh) addPolyPrism(cx, cz, y0, y1, r0, r1 float64, sides int, rotOffset float64, capBottom, capTop bool) {
	if sides < 3 || y1 <= y0+1e-6 {
		return
	}
	for i := 0; i < sides; i++ {
		a0 := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
		a1 := rotOffset + float64(i+1)/float64(sides)*2.0*math.Pi
		p00 := [3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
		p10 := [3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
		p11 := [3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
		p01 := [3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}

		e1 := mbdcgSub3(p01, p00)
		e2 := mbdcgSub3(p10, p00)
		n := mbdcgNorm3(mbdcgCross3(e1, e2))
		s.addQuad(p00, p01, p11, p10, n, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
	}
	if capBottom && r0 > 1e-6 {
		n := [3]float64{0, -1, 0}
		center := [3]float64{cx, y0, cz}
		for i := 0; i < sides; i++ {
			a0 := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			a1 := rotOffset + float64(i+1)/float64(sides)*2.0*math.Pi
			p0 := [3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
			s.addTri(center, p0, p1, n, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
	if capTop && r1 > 1e-6 {
		n := [3]float64{0, 1, 0}
		center := [3]float64{cx, y1, cz}
		for i := 0; i < sides; i++ {
			a0 := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			a1 := rotOffset + float64(i+1)/float64(sides)*2.0*math.Pi
			p0 := [3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
			s.addTri(center, p1, p0, n, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
}

// -----------------------------------------------------------------------------
// Shared decorative sub-assemblies
// -----------------------------------------------------------------------------

// mbdcgAddFeederCup creates a hollow porcelain feeder bowl with optional accent rim and seed mound.
func mbdcgAddFeederCup(b *mbdcgBuilders, cx, yBase, cz, cupR, cupH float64, withBlueAccent bool) {
	prof := [][2]float64{
		{0, yBase},
		{cupR * 0.65, yBase},
		{cupR * 0.92, yBase + cupH*0.25},
		{cupR * 1.0, yBase + cupH*0.85},
		{cupR * 1.04, yBase + cupH},
		{cupR * 0.88, yBase + cupH},
		{cupR * 0.80, yBase + cupH*0.30},
		{0, yBase + cupH*0.28},
	}
	b.ceramic.addLathe(cx, cz, prof, 14, 0)

	if withBlueAccent {
		band := [][2]float64{
			{cupR * 0.99, yBase + cupH*0.62},
			{cupR * 1.03, yBase + cupH*0.65},
			{cupR * 1.04, yBase + cupH*0.84},
			{cupR * 1.01, yBase + cupH*0.87},
		}
		b.ceramicAccent.addLathe(cx, cz, band, 14, 0)
	}

	// Seed mound inside the cup.
	seedProf := [][2]float64{
		{cupR * 0.78, yBase + cupH*0.66},
		{cupR * 0.45, yBase + cupH*0.80},
		{0, yBase + cupH*0.86},
	}
	b.sand.addLathe(cx, cz, seedProf, 10, 0)
}

// mbdcgAddSandScatter adds subtle deterministic grit/seed pebbles on the tray floor.
func mbdcgAddSandScatter(b *mbdcgBuilders, yFloor, maxR float64, count int, rng *mbdcgRNG) {
	for i := 0; i < count; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rr := math.Sqrt(rng.float01()) * maxR * 0.82
		pr := rng.rangeF(0.004, 0.009)
		b.sand.addSphere([3]float64{rr * math.Cos(ang), yFloor + pr*0.35, rr * math.Sin(ang)}, pr, 4, 6)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Victorian Brass Parlor Cage on Scrolled Wrought-Iron Tripod Stand
// -----------------------------------------------------------------------------

func mbdcgBuildVictorian(b *mbdcgBuilders, opts mbdcgOptions, rng *mbdcgRNG) {
	r := opts.Radius
	h := opts.Height
	bars := opts.Bars

	// Stand geometry: shepherd's crook tripod floor stand.
	// Stand column sits behind the cage at z = -standOffsetZ so the cage hangs centered at (0, _, 0).
	standOffsetZ := r * 1.48
	footR := math.Max(r*1.55, 0.28)
	collarY := h * 0.20
	postTopY := h * 0.86
	hookPeakY := h * 0.992
	hookTipY := h * 0.935

	// 1. Tripod S-scroll wrought-iron feet resting at y = 0.
	legR := math.Max(0.0085, r*0.036)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		dirX := math.Cos(ang)
		dirZ := math.Sin(ang)
		pts := make([][3]float64, 13)
		rads := make([]float64, 13)
		for k := 0; k < 13; k++ {
			t := float64(k) / 12.0
			// S-curve descending from collarY at stand center to footR at y=legR.
			rad := footR * math.Pow(t, 0.85)
			y := collarY*(1.0-t)*(1.0-t) + legR*t + math.Sin(t*math.Pi)*collarY*0.18
			if k == 12 {
				y = legR
			}
			pts[k] = [3]float64{dirX * rad, y, -standOffsetZ + dirZ*rad}
			rads[k] = legR * (1.15 - 0.30*t)
		}
		b.iron.addTubePath(pts, rads, 8, true, true)
		// Foot pad sphere at ground contact.
		footPos := [3]float64{dirX * footR, legR, -standOffsetZ + dirZ*footR}
		b.iron.addSphere(footPos, legR*1.35, 6, 8)
		// Decorative inner volute curl near the foot.
		curlPts := make([][3]float64, 9)
		curlRads := make([]float64, 9)
		for k := 0; k < 9; k++ {
			t := float64(k) / 8.0
			a := t * 1.5 * math.Pi
			cr := r * 0.14 * (1.0 - 0.45*t)
			rad := footR*0.68 - math.Cos(a)*cr
			y := collarY*0.36 + math.Sin(a)*cr
			curlPts[k] = [3]float64{dirX * rad, y, -standOffsetZ + dirZ*rad}
			curlRads[k] = legR * 0.62
		}
		b.iron.addTubePath(curlPts, curlRads, 6, true, true)
	}

	// Lower stabilizing iron ring around tripod legs.
	b.iron.addTorus([3]float64{0, collarY * 0.55, -standOffsetZ}, footR*0.42, legR*0.65, 24, 8, 'y')

	// Turned iron pedestal hub and main vertical stand column.
	hubProf := [][2]float64{
		{0, collarY * 0.45},
		{legR * 2.8, collarY * 0.50},
		{legR * 2.0, collarY * 0.85},
		{legR * 3.1, collarY * 1.05},
		{legR * 2.2, collarY * 1.25},
		{legR * 1.45, collarY * 1.45},
	}
	b.iron.addLathe(0, -standOffsetZ, hubProf, 16, 0)
	b.iron.addCylinder([3]float64{0, collarY * 1.40, -standOffsetZ}, [3]float64{0, postTopY, -standOffsetZ}, legR*1.45, legR*1.05, 12, false, false)

	// Mid-column brass accent collar.
	b.brass.addTorus([3]float64{0, h * 0.52, -standOffsetZ}, legR*1.45, legR*0.55, 16, 8, 'y')

	// Shepherd's crook arched suspension arm curving from (0, postTopY, -standOffsetZ) to (0, hookTipY, 0).
	crookPts := make([][3]float64, 17)
	crookRads := make([]float64, 17)
	for k := 0; k < 17; k++ {
		t := float64(k) / 16.0
		// Cubic Bezier from postTop -> high behind -> high over cage -> hook tip at z=0.
		p0 := [3]float64{0, postTopY, -standOffsetZ}
		p1 := [3]float64{0, hookPeakY + r*0.18, -standOffsetZ}
		p2 := [3]float64{0, hookPeakY + r*0.14, 0}
		p3 := [3]float64{0, hookTipY, 0}
		mt := 1.0 - t
		x := 0.0
		y := mt*mt*mt*p0[1] + 3*mt*mt*t*p1[1] + 3*mt*t*t*p2[1] + t*t*t*p3[1]
		z := mt*mt*mt*p0[2] + 3*mt*mt*t*p1[2] + 3*mt*t*t*p2[2] + t*t*t*p3[2]
		crookPts[k] = [3]float64{x, y, z}
		crookRads[k] = legR * (1.05 - 0.35*t)
	}
	b.iron.addTubePath(crookPts, crookRads, 8, true, true)
	b.iron.addSphere([3]float64{0, hookTipY, 0}, legR*0.95, 6, 8)

	// Ornamental scroll bracket under the crook arch.
	brPts := make([][3]float64, 11)
	brRads := make([]float64, 11)
	for k := 0; k < 11; k++ {
		t := float64(k) / 10.0
		z := -standOffsetZ * (1.0 - 0.62*t)
		y := postTopY - r*0.32 + math.Sin(t*math.Pi*0.75)*r*0.56
		brPts[k] = [3]float64{0, y, z}
		brRads[k] = legR * 0.55
	}
	b.iron.addTubePath(brPts, brRads, 6, true, true)

	// 2. Suspended Victorian Brass Cage body.
	cageTopRingY := hookTipY - r*0.08
	cageCrownY := cageTopRingY - r*0.24
	domeBaseY := cageCrownY - r*0.72
	cageBaseY := math.Max(h*0.34, domeBaseY-r*1.55)
	trayH := r * 0.24
	barsStartY := cageBaseY + trayH
	wireR := math.Max(0.0028, r*0.013)

	// Suspension ring connecting crook tip to cage finial.
	b.brass.addTorus([3]float64{0, cageTopRingY, 0}, r*0.10, wireR*1.6, 16, 8, 'z')

	// Molded brass base pan & recessed sand tray.
	baseProf := [][2]float64{
		{0, cageBaseY},
		{r * 0.88, cageBaseY},
		{r * 1.02, cageBaseY + trayH*0.18},
		{r * 1.07, cageBaseY + trayH*0.52},
		{r * 1.03, cageBaseY + trayH*0.85},
		{r * 1.08, cageBaseY + trayH},
		{r * 0.96, cageBaseY + trayH},
		{r * 0.94, cageBaseY + trayH*0.45},
		{0, cageBaseY + trayH*0.45},
	}
	b.brass.addLathe(0, 0, baseProf, 32, 0)

	// Sand bed inside the tray.
	sandY := cageBaseY + trayH*0.47
	sandProf := [][2]float64{
		{r * 0.92, sandY},
		{r * 0.55, sandY + 0.003},
		{0, sandY + 0.005},
	}
	b.sand.addLathe(0, 0, sandProf, 24, 0)
	mbdcgAddSandScatter(b, sandY, r*0.86, 10, rng)

	// Pull-out tray handle knob on the front (+Z).
	b.brass.addCylinder([3]float64{0, cageBaseY + trayH*0.5, r * 1.04}, [3]float64{0, cageBaseY + trayH*0.5, r * 1.14}, wireR*1.6, wireR*1.6, 8, false, false)
	b.brass.addSphere([3]float64{0, cageBaseY + trayH*0.5, r * 1.16}, wireR*3.0, 6, 8)

	// Horizontal brass hoops.
	eavesR := r * 1.01
	midY := barsStartY + (domeBaseY-barsStartY)*0.48
	b.brass.addTorus([3]float64{0, barsStartY + wireR*2.0, 0}, eavesR, wireR*1.8, 32, 8, 'y')
	b.brass.addTorus([3]float64{0, midY, 0}, eavesR, wireR*1.5, 32, 8, 'y')
	b.brass.addTorus([3]float64{0, domeBaseY, 0}, eavesR*1.02, wireR*2.1, 32, 8, 'y')
	// Secondary dome collar hoop.
	domeMidY := domeBaseY + (cageCrownY-domeBaseY)*0.55
	b.brass.addTorus([3]float64{0, domeMidY, 0}, r*0.72, wireR*1.4, 28, 8, 'y')

	// Door opening parameters on the front (+Z, angle around pi/2 in XZ where x=r*cos, z=r*sin).
	doorHalfAng := 0.34
	doorBotY := barsStartY + (domeBaseY-barsStartY)*0.08
	doorTopY := barsStartY + (domeBaseY-barsStartY)*0.68

	// Vertical bars + curved ogee dome ribs.
	for i := 0; i < bars; i++ {
		ang := float64(i) / float64(bars) * 2.0 * math.Pi
		// Measure angular distance to front (+Z -> pi/2).
		diff := math.Atan2(math.Sin(ang-math.Pi*0.5), math.Cos(ang-math.Pi*0.5))
		inDoor := math.Abs(diff) < doorHalfAng*0.88

		cx := math.Cos(ang)
		sz := math.Sin(ang)

		if inDoor {
			// Short bar stub below door and above door to domeBaseY.
			b.brass.addCylinder([3]float64{cx * r, barsStartY, sz * r}, [3]float64{cx * r, doorBotY, sz * r}, wireR, wireR, 6, false, false)
			b.brass.addCylinder([3]float64{cx * r, doorTopY, sz * r}, [3]float64{cx * r, domeBaseY, sz * r}, wireR, wireR, 6, false, false)
		} else {
			b.brass.addCylinder([3]float64{cx * r, barsStartY, sz * r}, [3]float64{cx * r, domeBaseY, sz * r}, wireR, wireR, 6, false, false)
		}

		// Curved dome rib from domeBaseY up to crown collar.
		domePts := make([][3]float64, 9)
		domeRads := make([]float64, 9)
		for k := 0; k < 9; k++ {
			t := float64(k) / 8.0
			phi := t * math.Pi * 0.5
			rr := r * math.Cos(phi)
			if rr < r*0.14 {
				rr = r * 0.14
			}
			yy := domeBaseY + (cageCrownY-domeBaseY)*math.Sin(phi)
			domePts[k] = [3]float64{cx * rr, yy, sz * rr}
			domeRads[k] = wireR
		}
		b.brass.addTubePath(domePts, domeRads, 6, false, false)
	}

	// Doorway lintel & sill rails + hinged door assembly.
	hingeAng := math.Pi*0.5 + doorHalfAng
	latchAng := math.Pi*0.5 - doorHalfAng
	hingePos := [3]float64{math.Cos(hingeAng) * r, doorBotY, math.Sin(hingeAng) * r}
	latchPos := [3]float64{math.Cos(latchAng) * r, doorBotY, math.Sin(latchAng) * r}
	doorW := mbdcgLen3(mbdcgSub3(latchPos, hingePos))
	doorH := doorTopY - doorBotY

	// Frame posts at doorway edges.
	b.brass.addCylinder([3]float64{hingePos[0], barsStartY, hingePos[2]}, [3]float64{hingePos[0], domeBaseY, hingePos[2]}, wireR*1.4, wireR*1.4, 6, false, false)
	b.brass.addCylinder([3]float64{latchPos[0], barsStartY, latchPos[2]}, [3]float64{latchPos[0], domeBaseY, latchPos[2]}, wireR*1.4, wireR*1.4, 6, false, false)

	// Swing door rotated around hingePos when opts.Open is true.
	doorYaw := 0.0
	if opts.Open {
		doorYaw = -1.92 // ~110 deg outward
	}
	doorCenter := [3]float64{(hingePos[0] + latchPos[0]) * 0.5, (doorBotY + doorTopY) * 0.5, (hingePos[2]+latchPos[2])*0.5 + wireR*0.6}
	frameT := wireR * 2.4
	// Top and bottom door rails.
	b.brass.addBoxPivotY([3]float64{doorCenter[0], doorTopY - frameT*0.5, doorCenter[2]}, [3]float64{doorW, frameT, frameT}, hingePos, doorYaw)
	b.brass.addBoxPivotY([3]float64{doorCenter[0], doorBotY + frameT*0.5, doorCenter[2]}, [3]float64{doorW, frameT, frameT}, hingePos, doorYaw)
	// Left and right door stiles.
	b.brass.addBoxPivotY([3]float64{hingePos[0] + frameT*0.5, doorCenter[1], doorCenter[2]}, [3]float64{frameT, doorH, frameT}, hingePos, doorYaw)
	b.brass.addBoxPivotY([3]float64{latchPos[0] - frameT*0.5, doorCenter[1], doorCenter[2]}, [3]float64{frameT, doorH, frameT}, hingePos, doorYaw)
	// Inner vertical bars on the door.
	for k := 1; k <= 3; k++ {
		frac := float64(k) / 4.0
		bx := hingePos[0] + (latchPos[0]-hingePos[0])*frac
		b.brass.addBoxPivotY([3]float64{bx, doorCenter[1], doorCenter[2]}, [3]float64{wireR * 1.8, doorH - frameT, wireR * 1.8}, hingePos, doorYaw)
	}
	// Brass door latch knob.
	knobPos := mbdcgRotY([3]float64{latchPos[0] - frameT*1.2, doorCenter[1], doorCenter[2] + frameT*1.2}, hingePos, doorYaw)
	b.brass.addSphere(knobPos, wireR*2.8, 6, 8)

	// Turned brass dome crown & onion finial.
	crownProf := [][2]float64{
		{r * 0.16, cageCrownY - r*0.02},
		{r * 0.18, cageCrownY + r*0.02},
		{r * 0.11, cageCrownY + r*0.06},
		{r * 0.13, cageCrownY + r*0.12},
		{r * 0.05, cageCrownY + r*0.19},
		{0, cageCrownY + r*0.23},
	}
	b.brass.addLathe(0, 0, crownProf, 16, 0)

	// 3. Interior furnishings: twin wood perches, hanging swing, twin porcelain feeder bowls.
	perchR := math.Max(0.007, r*0.032)
	perch1Y := barsStartY + (domeBaseY-barsStartY)*0.34
	perch2Y := barsStartY + (domeBaseY-barsStartY)*0.66
	yaw1 := rng.rangeF(-0.14, 0.14)
	yaw2 := math.Pi*0.42 + rng.rangeF(-0.14, 0.14)
	b.wood.addCylinder(
		[3]float64{-r * 0.94 * math.Cos(yaw1), perch1Y, -r * 0.94 * math.Sin(yaw1)},
		[3]float64{r * 0.94 * math.Cos(yaw1), perch1Y, r * 0.94 * math.Sin(yaw1)},
		perchR, perchR, 10, true, true,
	)
	b.wood.addCylinder(
		[3]float64{-r * 0.88 * math.Cos(yaw2), perch2Y, -r * 0.88 * math.Sin(yaw2)},
		[3]float64{r * 0.88 * math.Cos(yaw2), perch2Y, r * 0.88 * math.Sin(yaw2)},
		perchR*0.92, perchR*0.92, 10, true, true,
	)

	// Hanging swing suspended from upper dome.
	swingTopY := cageCrownY - r*0.08
	swingBarY := domeBaseY + (cageCrownY-domeBaseY)*0.12
	swingHalfW := r * 0.28
	b.brass.addCylinder([3]float64{0, swingTopY, 0}, [3]float64{-swingHalfW, swingBarY, 0}, wireR*0.85, wireR*0.85, 6, false, false)
	b.brass.addCylinder([3]float64{0, swingTopY, 0}, [3]float64{swingHalfW, swingBarY, 0}, wireR*0.85, wireR*0.85, 6, false, false)
	b.wood.addCylinder([3]float64{-swingHalfW * 1.08, swingBarY, 0}, [3]float64{swingHalfW * 1.08, swingBarY, 0}, perchR*0.9, perchR*0.9, 8, true, true)

	// Porcelain feeder cups on left and right lower interior.
	cupR := r * 0.17
	cupH := r * 0.15
	cupY := barsStartY + (domeBaseY-barsStartY)*0.12
	mbdcgAddFeederCup(b, -r*0.72, cupY, r*0.18, cupR, cupH, false)
	mbdcgAddFeederCup(b, r*0.72, cupY, r*0.18, cupR, cupH, false)
}

// -----------------------------------------------------------------------------
// Style 2: Traditional East Asian Lacquered Bamboo Songbird Cage
// -----------------------------------------------------------------------------

func mbdcgBuildBamboo(b *mbdcgBuilders, opts mbdcgOptions, rng *mbdcgRNG) {
	r := opts.Radius
	h := opts.Height
	bars := opts.Bars

	// Proportions: low carved wooden display stand at y = 0, round bamboo cage body, carved ivory top hook.
	standH := h * 0.10
	cageBaseY := standH
	baseRingH := h * 0.085
	barsStartY := cageBaseY + baseRingH
	shoulderY := h * 0.66
	crownY := h * 0.77
	hookTopY := h * 0.99

	ribR := math.Max(0.0022, r*0.011)

	// 1. Low carved wooden display stand resting at y = 0.
	footH := standH * 0.48
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		fx := math.Cos(ang) * r * 0.88
		fz := math.Sin(ang) * r * 0.88
		b.wood.addBoxPivotY([3]float64{fx, footH * 0.5, fz}, [3]float64{r * 0.22, footH, r * 0.16}, [3]float64{fx, footH * 0.5, fz}, ang)
	}
	standProf := [][2]float64{
		{0, footH * 0.85},
		{r * 0.98, footH * 0.85},
		{r * 1.10, footH + (standH-footH)*0.35},
		{r * 1.12, standH},
		{r * 1.03, standH + baseRingH*0.16},
		{r * 0.97, standH + baseRingH*0.16},
		{r * 0.95, standH * 0.92},
		{0, standH * 0.92},
	}
	b.wood.addLathe(0, 0, standProf, 32, 0)

	// 2. Lacquered bamboo base ring and woven-rim floor pan.
	bambooBaseProf := [][2]float64{
		{0, cageBaseY},
		{r * 0.95, cageBaseY},
		{r * 1.03, cageBaseY + baseRingH*0.30},
		{r * 1.05, cageBaseY + baseRingH*0.68},
		{r * 1.01, barsStartY},
		{r * 0.93, barsStartY},
		{r * 0.91, cageBaseY + baseRingH*0.38},
		{0, cageBaseY + baseRingH*0.38},
	}
	b.bamboo.addLathe(0, 0, bambooBaseProf, 36, 0)

	// Recessed sand/mat tray floor.
	sandY := cageBaseY + baseRingH*0.40
	b.sand.addLathe(0, 0, [][2]float64{{r * 0.90, sandY}, {0, sandY + 0.003}}, 24, 0)
	mbdcgAddSandScatter(b, sandY, r*0.82, 8, rng)

	// Horizontal bamboo binding hoops with ivory pin accents.
	hoopYs := []float64{
		barsStartY + (shoulderY-barsStartY)*0.22,
		barsStartY + (shoulderY-barsStartY)*0.62,
		shoulderY,
	}
	for _, hy := range hoopYs {
		b.bamboo.addTorus([3]float64{0, hy, 0}, r*1.01, ribR*2.0, 36, 8, 'y')
	}
	// Small ivory accent beads at cardinal points on the middle hoop.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		b.ivory.addSphere([3]float64{math.Cos(ang) * r * 1.02, hoopYs[1], math.Sin(ang) * r * 1.02}, ribR*2.2, 6, 8)
	}

	// Sliding gate doorway on front (+Z, angle = pi/2).
	gateHalfAng := 0.30
	gateBotY := barsStartY + (shoulderY-barsStartY)*0.04
	gateH := (shoulderY - barsStartY) * 0.44
	gateTopY := gateBotY + gateH

	// Vertical bamboo ribs curving smoothly over the shallow dome to the crown disc.
	for i := 0; i < bars; i++ {
		ang := float64(i) / float64(bars) * 2.0 * math.Pi
		diff := math.Atan2(math.Sin(ang-math.Pi*0.5), math.Cos(ang-math.Pi*0.5))
		inGate := math.Abs(diff) < gateHalfAng*0.86

		cx := math.Cos(ang)
		sz := math.Sin(ang)

		if inGate {
			b.bamboo.addCylinder([3]float64{cx * r, barsStartY, sz * r}, [3]float64{cx * r, gateBotY, sz * r}, ribR, ribR, 6, false, false)
			b.bamboo.addCylinder([3]float64{cx * r, gateTopY, sz * r}, [3]float64{cx * r, shoulderY, sz * r}, ribR, ribR, 6, false, false)
		} else {
			b.bamboo.addCylinder([3]float64{cx * r, barsStartY, sz * r}, [3]float64{cx * r, shoulderY, sz * r}, ribR, ribR, 6, false, false)
		}

		// Shallow domed bamboo shoulder rib up to crown disc.
		domePts := make([][3]float64, 7)
		domeRads := make([]float64, 7)
		for k := 0; k < 7; k++ {
			t := float64(k) / 6.0
			phi := t * math.Pi * 0.5
			rr := r * math.Cos(phi)
			if rr < r*0.18 {
				rr = r * 0.18
			}
			yy := shoulderY + (crownY-shoulderY)*math.Sin(phi)
			domePts[k] = [3]float64{cx * rr, yy, sz * rr}
			domeRads[k] = ribR
		}
		b.bamboo.addTubePath(domePts, domeRads, 6, false, false)
	}

	// Sliding vertical gate rails + sliding gate panel.
	leftX := math.Cos(math.Pi*0.5+gateHalfAng) * r
	rightX := math.Cos(math.Pi*0.5-gateHalfAng) * r
	gateZ := math.Sin(math.Pi*0.5-gateHalfAng) * r
	gateW := rightX - leftX

	// Side guide tracks extending up to shoulderY.
	b.bamboo.addCylinder([3]float64{leftX, barsStartY, gateZ}, [3]float64{leftX, shoulderY, gateZ}, ribR*1.9, ribR*1.9, 6, false, false)
	b.bamboo.addCylinder([3]float64{rightX, barsStartY, gateZ}, [3]float64{rightX, shoulderY, gateZ}, ribR*1.9, ribR*1.9, 6, false, false)

	// Gate vertical offset: raised when opts.Open is true.
	liftY := 0.0
	if opts.Open {
		liftY = gateH * 0.78
	}
	gBot := gateBotY + liftY
	gTop := gateTopY + liftY
	gMid := (gBot + gTop) * 0.5
	barT := ribR * 2.4
	// Top and bottom bamboo gate crossbars.
	b.bamboo.addBox([3]float64{0, gTop - barT*0.5, gateZ + ribR}, [3]float64{gateW, barT, barT})
	b.bamboo.addBox([3]float64{0, gBot + barT*0.5, gateZ + ribR}, [3]float64{gateW, barT, barT})
	// Vertical bamboo slats on the sliding gate.
	for k := 0; k <= 4; k++ {
		frac := float64(k) / 4.0
		bx := leftX + gateW*frac
		b.bamboo.addCylinder([3]float64{bx, gBot, gateZ + ribR}, [3]float64{bx, gTop, gateZ + ribR}, ribR*1.15, ribR*1.15, 6, false, false)
	}
	// Carved ivory lift toggle at bottom center of sliding gate.
	b.ivory.addBox([3]float64{0, gBot + barT*0.5, gateZ + barT*1.3}, [3]float64{gateW * 0.28, barT * 1.35, barT * 1.1})

	// 3. Carved bamboo crown disc, brass swivel collar, and carved ivory S-hook.
	crownProf := [][2]float64{
		{0, crownY - r*0.03},
		{r * 0.24, crownY - r*0.03},
		{r * 0.26, crownY + r*0.03},
		{r * 0.16, crownY + r*0.06},
		{0, crownY + r*0.06},
	}
	b.bamboo.addLathe(0, 0, crownProf, 20, 0)

	// Brass swivel post & ceramic/jade bead.
	swivelTopY := crownY + (hookTopY-crownY)*0.24
	b.brass.addCylinder([3]float64{0, crownY + r*0.04, 0}, [3]float64{0, swivelTopY, 0}, ribR*3.2, ribR*2.4, 10, false, false)
	b.ceramicAccent.addSphere([3]float64{0, crownY + (swivelTopY-crownY)*0.55, 0}, ribR*5.5, 8, 12)

	// Carved ivory hanging hook curving up to hookTopY.
	hookH := hookTopY - swivelTopY
	hookPts := make([][3]float64, 15)
	hookRads := make([]float64, 15)
	for k := 0; k < 15; k++ {
		t := float64(k) / 14.0
		var hx, hy float64
		if t < 0.35 {
			u := t / 0.35
			hx = math.Sin(u*math.Pi*0.5) * r * 0.06
			hy = swivelTopY + u*hookH*0.42
		} else {
			u := (t - 0.35) / 0.65
			ang := -math.Pi*0.35 + u*math.Pi*1.35
			hr := hookH * 0.29
			hx = -hr*0.25 + math.Cos(ang)*hr
			hy = swivelTopY + hookH*0.68 + math.Sin(ang)*hr
		}
		hookPts[k] = [3]float64{hx, hy, 0}
		hookRads[k] = ribR * (3.0 - 1.1*t)
	}
	b.ivory.addTubePath(hookPts, hookRads, 8, true, true)
	b.ivory.addSphere(hookPts[len(hookPts)-1], ribR*2.3, 6, 8)

	// 4. Interior: carved central wood perch + feeding perch + blue-and-white ceramic seed cups.
	perchR := math.Max(0.0065, r*0.032)
	perchY := barsStartY + (shoulderY-barsStartY)*0.40
	pYaw := rng.rangeF(-0.12, 0.12)
	b.wood.addCylinder(
		[3]float64{-r * 0.94 * math.Cos(pYaw), perchY, -r * 0.94 * math.Sin(pYaw)},
		[3]float64{r * 0.94 * math.Cos(pYaw), perchY, r * 0.94 * math.Sin(pYaw)},
		perchR, perchR, 10, true, true,
	)
	// Secondary short feeding perch near front.
	feedPerchY := barsStartY + (shoulderY-barsStartY)*0.24
	b.wood.addCylinder(
		[3]float64{-r * 0.62, feedPerchY, r * 0.44},
		[3]float64{r * 0.62, feedPerchY, r * 0.44},
		perchR*0.85, perchR*0.85, 8, true, true,
	)

	// Pair of blue-and-white ceramic seed/water cups.
	cupR := r * 0.16
	cupH := r * 0.17
	cupY := barsStartY + (shoulderY-barsStartY)*0.14
	mbdcgAddFeederCup(b, -r*0.58, cupY, r*0.42, cupR, cupH, true)
	mbdcgAddFeederCup(b, r*0.58, cupY, r*0.42, cupR, cupH, true)
	_ = gMid
}

// -----------------------------------------------------------------------------
// Style 3: Grand Hexagonal Botanical-Garden Wrought-Iron Standing Aviary
// -----------------------------------------------------------------------------

func mbdcgBuildAviary(b *mbdcgBuilders, opts mbdcgOptions, rng *mbdcgRNG) {
	r := opts.Radius
	h := opts.Height
	bars := opts.Bars

	// Rotate hexagon by pi/6 so one flat face directly faces +Z (front doorway).
	const hexSides = 6
	const hexRot = math.Pi / 6.0

	plinthH := h * 0.055
	skirtTopY := h * 0.22
	cageTopY := h * 0.68
	eavesY := cageTopY + h*0.03
	roofPeakY := h * 0.84
	cupolaTopY := h * 0.93
	finialTopY := h * 0.995

	postR := math.Max(0.014, r*0.030)
	wireR := math.Max(0.0045, r*0.009)

	// 1. Hexagonal stepped pedestal skirt resting at y = 0.
	b.iron.addPolyPrism(0, 0, 0, plinthH*0.55, r*1.08, r*1.06, hexSides, hexRot, true, true)
	b.iron.addPolyPrism(0, 0, plinthH*0.55, plinthH, r*1.03, r*1.00, hexSides, hexRot, false, true)
	b.iron.addPolyPrism(0, 0, plinthH, skirtTopY-h*0.02, r*0.97, r*0.97, hexSides, hexRot, false, true)
	// Projecting molded sill ledge at skirtTopY.
	b.iron.addPolyPrism(0, 0, skirtTopY-h*0.02, skirtTopY, r*1.03, r*1.05, hexSides, hexRot, true, true)

	// Interior sand-and-gravel floor tray.
	sandY := skirtTopY + 0.008
	b.sand.addPolyPrism(0, 0, skirtTopY-0.004, sandY, r*0.90, r*0.90, hexSides, hexRot, false, true)
	mbdcgAddSandScatter(b, sandY, r*0.76, 16, rng)

	// Precompute the 6 hexagon corner positions at radius r.
	corners := make([][2]float64, hexSides)
	for i := 0; i < hexSides; i++ {
		ang := hexRot + float64(i)/float64(hexSides)*2.0*math.Pi
		corners[i] = [2]float64{r * math.Cos(ang), r * math.Sin(ang)}
	}

	// 2. Corner pilasters with decorative brass collars + horizontal rails.
	for i := 0; i < hexSides; i++ {
		cx, cz := corners[i][0], corners[i][1]
		b.iron.addCylinder([3]float64{cx, plinthH, cz}, [3]float64{cx, eavesY, cz}, postR, postR*0.92, 8, false, true)
		b.brass.addSphere([3]float64{cx, skirtTopY + postR*1.2, cz}, postR*1.35, 6, 8)
		b.brass.addSphere([3]float64{cx, cageTopY - postR*1.2, cz}, postR*1.35, 6, 8)
	}

	// Find which face is the front (+Z) face (highest average Z).
	frontFace := 0
	bestZ := -1e9
	for i := 0; i < hexSides; i++ {
		j := (i + 1) % hexSides
		mz := (corners[i][1] + corners[j][1]) * 0.5
		if mz > bestZ {
			bestZ = mz
			frontFace = i
		}
	}

	// Distribute vertical bars evenly across the 6 faces.
	barsPerFace := bars / hexSides
	if barsPerFace < 2 {
		barsPerFace = 2
	}
	transomY := skirtTopY + (cageTopY-skirtTopY)*0.74
	midRailY := skirtTopY + (cageTopY-skirtTopY)*0.38

	for face := 0; face < hexSides; face++ {
		c0 := corners[face]
		c1 := corners[(face+1)%hexSides]
		p0Top := [3]float64{c0[0], cageTopY, c0[1]}
		p1Top := [3]float64{c1[0], cageTopY, c1[1]}
		p0Trans := [3]float64{c0[0], transomY, c0[1]}
		p1Trans := [3]float64{c1[0], transomY, c1[1]}

		// Top eaves rail and upper transom rail on every face.
		b.iron.addCylinder(p0Top, p1Top, wireR*2.2, wireR*2.2, 6, false, false)
		b.iron.addCylinder(p0Trans, p1Trans, wireR*1.8, wireR*1.8, 6, false, false)

		if face != frontFace {
			// Mid horizontal rail + full-height vertical bars.
			b.iron.addCylinder([3]float64{c0[0], midRailY, c0[1]}, [3]float64{c1[0], midRailY, c1[1]}, wireR*1.5, wireR*1.5, 6, false, false)
			for k := 1; k <= barsPerFace; k++ {
				t := float64(k) / float64(barsPerFace+1)
				bx := c0[0] + (c1[0]-c0[0])*t
				bz := c0[1] + (c1[1]-c0[1])*t
				b.iron.addCylinder([3]float64{bx, skirtTopY, bz}, [3]float64{bx, cageTopY, bz}, wireR, wireR, 6, false, false)
			}
		} else {
			// Front face: transom bars above the doorway + hinged wrought-iron latch door below transomY.
			for k := 1; k <= barsPerFace; k++ {
				t := float64(k) / float64(barsPerFace+1)
				bx := c0[0] + (c1[0]-c0[0])*t
				bz := c0[1] + (c1[1]-c0[1])*t
				b.iron.addCylinder([3]float64{bx, transomY, bz}, [3]float64{bx, cageTopY, bz}, wireR, wireR, 6, false, false)
			}

			// Hinged door spanning 0.14..0.86 of the front face width.
			// Ensure left hinge has smaller X than right latch.
			lx, lz := c0[0], c0[1]
			rx, rz := c1[0], c1[1]
			if lx > rx {
				lx, lz, rx, rz = rx, rz, lx, lz
			}
			dBotY := skirtTopY + wireR*3.0
			dTopY := transomY - wireR*2.0
			dH := dTopY - dBotY

			hingeX := lx + (rx-lx)*0.12
			latchX := lx + (rx-lx)*0.88
			doorZ := (lz + rz) * 0.5
			doorW := latchX - hingeX
			hingePos := [3]float64{hingeX, dBotY, doorZ}

			// Side jambs from skirtTopY to transomY.
			b.iron.addCylinder([3]float64{hingeX, skirtTopY, doorZ}, [3]float64{hingeX, transomY, doorZ}, wireR*2.0, wireR*2.0, 6, false, false)
			b.iron.addCylinder([3]float64{latchX, skirtTopY, doorZ}, [3]float64{latchX, transomY, doorZ}, wireR*2.0, wireR*2.0, 6, false, false)

			doorYaw := 0.0
			if opts.Open {
				doorYaw = -1.83 // ~105 deg outward
			}
			dMidX := (hingeX + latchX) * 0.5
			dMidY := (dBotY + dTopY) * 0.5
			ft := wireR * 3.0
			// Door perimeter frame.
			b.iron.addBoxPivotY([3]float64{dMidX, dTopY - ft*0.5, doorZ}, [3]float64{doorW, ft, ft}, hingePos, doorYaw)
			b.iron.addBoxPivotY([3]float64{dMidX, dBotY + ft*0.5, doorZ}, [3]float64{doorW, ft, ft}, hingePos, doorYaw)
			b.iron.addBoxPivotY([3]float64{hingeX + ft*0.5, dMidY, doorZ}, [3]float64{ft, dH, ft}, hingePos, doorYaw)
			b.iron.addBoxPivotY([3]float64{latchX - ft*0.5, dMidY, doorZ}, [3]float64{ft, dH, ft}, hingePos, doorYaw)
			// Mid door lock rail.
			b.iron.addBoxPivotY([3]float64{dMidX, dMidY, doorZ}, [3]float64{doorW - ft, ft * 0.85, ft * 0.85}, hingePos, doorYaw)
			// Inner vertical door bars.
			doorBars := barsPerFace - 1
			if doorBars < 3 {
				doorBars = 3
			}
			for k := 1; k <= doorBars; k++ {
				frac := float64(k) / float64(doorBars+1)
				bx := hingeX + doorW*frac
				b.iron.addBoxPivotY([3]float64{bx, dMidY, doorZ}, [3]float64{wireR * 2.0, dH - ft, wireR * 2.0}, hingePos, doorYaw)
			}
			// Brass latch plate and handle knob.
			b.brass.addBoxPivotY([3]float64{latchX - ft*1.5, dMidY, doorZ + ft*0.7}, [3]float64{ft * 1.8, ft * 3.5, ft * 0.6}, hingePos, doorYaw)
			knobPos := mbdcgRotY([3]float64{latchX - ft*1.5, dMidY, doorZ + ft*1.6}, hingePos, doorYaw)
			b.brass.addSphere(knobPos, ft*0.85, 6, 8)
		}

		// Scalloped brass cornice valance arcs below eaves on each face.
		scallops := 4
		for k := 0; k < scallops; k++ {
			t0 := float64(k) / float64(scallops)
			t1 := float64(k+1) / float64(scallops)
			arcPts := make([][3]float64, 7)
			arcRads := make([]float64, 7)
			for m := 0; m < 7; m++ {
				u := float64(m) / 6.0
				t := t0 + (t1-t0)*u
				ax := c0[0] + (c1[0]-c0[0])*t
				az := c0[1] + (c1[1]-c0[1])*t
				ay := cageTopY - math.Sin(u*math.Pi)*r*0.08
				arcPts[m] = [3]float64{ax * 1.03, ay, az * 1.03}
				arcRads[m] = wireR * 1.15
			}
			b.brass.addTubePath(arcPts, arcRads, 5, false, false)
		}
	}

	// 3. Projecting hexagonal cornice, concave pagoda roof, lantern cupola, and brass finial spire.
	b.iron.addPolyPrism(0, 0, cageTopY, eavesY, r*1.04, r*1.12, hexSides, hexRot, true, true)

	// Concave hexagonal pagoda roof tiers (3 stepped smooth-curved frusta).
	cupolaR := r * 0.34
	roofTiers := [][2]float64{
		{r * 1.12, eavesY},
		{r * 0.80, eavesY + (roofPeakY-eavesY)*0.30},
		{r * 0.54, eavesY + (roofPeakY-eavesY)*0.66},
		{cupolaR * 1.08, roofPeakY},
	}
	for i := 0; i < len(roofTiers)-1; i++ {
		b.iron.addPolyPrism(0, 0, roofTiers[i][1], roofTiers[i+1][1], roofTiers[i][0], roofTiers[i+1][0], hexSides, hexRot, false, i == len(roofTiers)-2)
	}
	// Decorative curved brass roof hip ribs along the 6 pagoda corners.
	for i := 0; i < hexSides; i++ {
		ang := hexRot + float64(i)/float64(hexSides)*2.0*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		ribPts := make([][3]float64, len(roofTiers))
		ribRads := make([]float64, len(roofTiers))
		for k, rt := range roofTiers {
			ribPts[k] = [3]float64{ca * rt[0] * 1.01, rt[1] + wireR, sa * rt[0] * 1.01}
			ribRads[k] = wireR * 1.7
		}
		b.brass.addTubePath(ribPts, ribRads, 6, true, true)
	}

	// Upper hexagonal cupola lantern with mini-posts and pagoda cap.
	cupolaMidY := roofPeakY + (cupolaTopY-roofPeakY)*0.55
	for i := 0; i < hexSides; i++ {
		ang := hexRot + float64(i)/float64(hexSides)*2.0*math.Pi
		cx, cz := cupolaR*math.Cos(ang), cupolaR*math.Sin(ang)
		b.iron.addCylinder([3]float64{cx, roofPeakY, cz}, [3]float64{cx, cupolaMidY, cz}, postR*0.55, postR*0.50, 6, false, false)
	}
	b.iron.addPolyPrism(0, 0, cupolaMidY, cupolaMidY+h*0.015, cupolaR*1.12, cupolaR*1.18, hexSides, hexRot, true, true)
	b.iron.addPolyPrism(0, 0, cupolaMidY+h*0.015, cupolaTopY, cupolaR*1.14, r*0.06, hexSides, hexRot, false, true)

	// Tall burnished brass finial spire & orb.
	finialProf := [][2]float64{
		{r * 0.08, cupolaTopY - 0.005},
		{r * 0.10, cupolaTopY + (finialTopY-cupolaTopY)*0.18},
		{r * 0.04, cupolaTopY + (finialTopY-cupolaTopY)*0.36},
		{r * 0.07, cupolaTopY + (finialTopY-cupolaTopY)*0.52},
		{r * 0.025, cupolaTopY + (finialTopY-cupolaTopY)*0.75},
		{0, finialTopY},
	}
	b.brass.addLathe(0, 0, finialProf, 14, 0)

	// 4. Multi-tier branching wooden tree perch & ceramic feeder stations inside the aviary.
	trunkBase := [3]float64{0, sandY, -r * 0.08}
	trunkTopY := skirtTopY + (cageTopY-skirtTopY)*0.82
	trunkR := math.Max(0.018, r*0.042)
	trunkPts := [][3]float64{
		trunkBase,
		{r * 0.04, skirtTopY + (trunkTopY-skirtTopY)*0.33, -r * 0.04},
		{-r * 0.03, skirtTopY + (trunkTopY-skirtTopY)*0.68, r * 0.02},
		{0, trunkTopY, 0},
	}
	trunkRads := []float64{trunkR * 1.35, trunkR, trunkR * 0.82, trunkR * 0.55}
	b.wood.addTubePath(trunkPts, trunkRads, 8, false, true)

	// 4 staggered horizontal/angled perch branches.
	for i := 0; i < 4; i++ {
		frac := 0.25 + float64(i)*0.20
		by := skirtTopY + (trunkTopY-skirtTopY)*frac
		ang := float64(i)*1.65 + rng.rangeF(-0.22, 0.22)
		lenB := r * (0.62 - 0.06*float64(i))
		start := [3]float64{0, by, 0}
		mid := [3]float64{math.Cos(ang) * lenB * 0.55, by + r*0.05, math.Sin(ang) * lenB * 0.55}
		end := [3]float64{math.Cos(ang) * lenB, by + r*0.02, math.Sin(ang) * lenB}
		b.wood.addTubePath([][3]float64{start, mid, end}, []float64{trunkR * 0.58, trunkR * 0.44, trunkR * 0.30}, 7, false, true)
	}

	// Upper hanging brass perch ring.
	b.brass.addTorus([3]float64{0, cageTopY - r*0.26, 0}, r*0.22, wireR*1.8, 20, 8, 'z')
	b.brass.addCylinder([3]float64{0, cageTopY, 0}, [3]float64{0, cageTopY - r*0.04, 0}, wireR*1.5, wireR*1.5, 6, false, false)

	// Three ceramic feeder cups on wrought-iron bracket arms.
	cupR := r * 0.11
	cupH := r * 0.10
	cupY := skirtTopY + (cageTopY-skirtTopY)*0.24
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi*0.2
		cx := math.Cos(ang) * r * 0.66
		cz := math.Sin(ang) * r * 0.66
		mbdcgAddFeederCup(b, cx, cupY, cz, cupR, cupH, false)
		b.iron.addCylinder([3]float64{math.Cos(ang) * r * 0.90, cupY + cupH*0.5, math.Sin(ang) * r * 0.90}, [3]float64{cx, cupY + cupH*0.5, cz}, wireR*1.4, wireR*1.4, 6, false, false)
	}
}

// -----------------------------------------------------------------------------
// Grounding, materials, scene assembly, and GLB export
// -----------------------------------------------------------------------------

func mbdcgGround(b *mbdcgBuilders) {
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, sub := range b.all() {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

func mbdcgBuild(opts mbdcgOptions) (*scenemodel.Built, mbdcgReport, error) {
	if !mbdcgValidStyle(opts.Style) {
		return nil, mbdcgReport{}, fmt.Errorf("gen mesh birdcage: unsupported style %q", opts.Style)
	}
	resolved := mbdcgResolveDefaults(opts)
	rng := mbdcgNewRNG(resolved.Seed)
	b := mbdcgNewBuilders()

	switch resolved.Style {
	case mbdcgStyleVictorian:
		mbdcgBuildVictorian(b, resolved, rng)
	case mbdcgStyleBamboo:
		mbdcgBuildBamboo(b, resolved, rng)
	case mbdcgStyleAviary:
		mbdcgBuildAviary(b, resolved, rng)
	}

	mbdcgGround(b)

	type slot struct {
		sub *mbdcgSubmesh
		mat scenemodel.Material
	}
	slots := []slot{
		{
			sub: b.brass,
			mat: scenemodel.Material{
				Name:      "birdcage_brass",
				BaseColor: math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.26, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: b.bamboo,
			mat: scenemodel.Material{
				Name:      "birdcage_bamboo",
				BaseColor: math3d.Vec4{X: 0.64, Y: 0.44, Z: 0.20, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.04,
			},
		},
		{
			sub: b.ivory,
			mat: scenemodel.Material{
				Name:      "birdcage_ivory",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.89, Z: 0.80, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.02,
			},
		},
		{
			sub: b.iron,
			mat: scenemodel.Material{
				Name:      "birdcage_iron",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.17, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.76,
			},
		},
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name:      "birdcage_wood",
				BaseColor: math3d.Vec4{X: 0.38, Y: 0.24, Z: 0.14, W: 1.0},
				Roughness: 0.62,
				Metallic:  0.02,
			},
		},
		{
			sub: b.ceramic,
			mat: scenemodel.Material{
				Name:      "birdcage_ceramic",
				BaseColor: math3d.Vec4{X: 0.94, Y: 0.93, Z: 0.90, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.02,
			},
		},
		{
			sub: b.ceramicAccent,
			mat: scenemodel.Material{
				Name:      "birdcage_ceramic_cobalt",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.30, Z: 0.64, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.04,
			},
		},
		{
			sub: b.sand,
			mat: scenemodel.Material{
				Name:      "birdcage_sand",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.70, Z: 0.52, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("birdcage")
	if err := root.AddChild(node); err != nil {
		return nil, mbdcgReport{}, fmt.Errorf("gen mesh birdcage: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"birdcage": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "birdcage",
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

	rep := mbdcgReport{
		Style:     resolved.Style,
		Radius:    resolved.Radius,
		Height:    resolved.Height,
		Bars:      resolved.Bars,
		Open:      resolved.Open,
		Seed:      resolved.Seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mbdcgCleanVec3(bMin),
		BoundsMax: mbdcgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbdcgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mbdcgWriteGLB(outPath string, opts mbdcgOptions) (mbdcgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbdcgReport{}, errors.New("gen mesh birdcage: output path is required")
	}
	built, rep, err := mbdcgBuild(opts)
	if err != nil {
		return mbdcgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbdcgReport{}, fmt.Errorf("gen mesh birdcage: export glb: %w", err)
	}
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mbdcgReport{}, fmt.Errorf("gen mesh birdcage: mkdir: %w", err)
	}
	if err := mbdcgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbdcgReport{}, fmt.Errorf("gen mesh birdcage: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbdcgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbirdcage-*.tmp")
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
