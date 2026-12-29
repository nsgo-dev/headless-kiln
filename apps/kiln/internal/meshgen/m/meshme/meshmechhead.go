package meshme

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
	mmhdDefaultStyle    = "gundam"
	mmhdDefaultSegments = 20
	mmhdMinSegments     = 8
	mmhdMaxSegments     = 48
	mmhdDefaultSeed     = int64(1)
)

var MeshmechheadCommand = &clikit.Command{
	Name:    "meshmechhead",
	Summary: "Generate procedural giant mecha armored head, sensor pod turret, and cybernetic titan helm GLBs",
	Define:  mmhdDefine,
}

type mmhdOptions struct {
	style    string
	width    float64
	depth    float64
	height   float64
	segments int
	seed     int64
}

type mmhdReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmhdResult struct {
	clikit.Result
	mmhdReport
}

func mmhdStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "cyclops":
		return 2.30, 2.45, 2.45
	case "titan":
		return 2.60, 2.90, 2.35
	default: // gundam
		return 2.20, 2.50, 2.90
	}
}

func mmhdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmhdDefaultStyle, "mecha head `style`: gundam, cyclops, or titan")
	fs.Float64Var(&width, "width", 0, "overall head `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall head `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall head `height` in meters (0 uses style default)")
	fs.IntVar(&segments, "segments", mmhdDefaultSegments, "curved surface `segments` (8..48)")
	fs.Int64Var(&seed, "seed", mmhdDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mechhead takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mechhead needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "gundam", "cyclops", "titan":
		default:
			return clikit.Usagef("-style must be gundam, cyclops, or titan, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if segments < mmhdMinSegments || segments > mmhdMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mmhdMinSegments, mmhdMaxSegments, segments)
		}

		defW, defD, defH := mmhdStyleDefaults(style)
		if width <= 0 {
			width = defW
		}
		if depth <= 0 {
			depth = defD
		}
		if height <= 0 {
			height = defH
		}

		opts := mmhdOptions{
			style:    style,
			width:    width,
			depth:    depth,
			height:   height,
			segments: segments,
			seed:     seed,
		}

		rep, err := mmhdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmhdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmechhead"},
			mmhdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mmhdVec3 struct {
	x, y, z float64
}

func mmhdAdd3(a, b mmhdVec3) mmhdVec3 {
	return mmhdVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mmhdSub3(a, b mmhdVec3) mmhdVec3 {
	return mmhdVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mmhdScale3(v mmhdVec3, s float64) mmhdVec3 {
	return mmhdVec3{v.x * s, v.y * s, v.z * s}
}

func mmhdDot3(a, b mmhdVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mmhdCross3(a, b mmhdVec3) mmhdVec3 {
	return mmhdVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mmhdLen3(v mmhdVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mmhdNormalize3(v mmhdVec3) mmhdVec3 {
	l := mmhdLen3(v)
	if l < 1e-12 {
		return mmhdVec3{0, 1, 0}
	}
	return mmhdVec3{v.x / l, v.y / l, v.z / l}
}

func mmhdRotateXYZ(v mmhdVec3, rx, ry, rz float64) mmhdVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mmhdVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mmhdVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mmhdVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

// mmhdRNG is a deterministic splitmix64 PRNG so geometry is identical across architectures.
type mmhdRNG struct {
	state uint64
}

func mmhdNewRNG(seed int64) *mmhdRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmhdRNG{state: s}
}

func (r *mmhdRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmhdRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mmhdRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type mmhdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmhdSubmesh) addVert(p, n mmhdVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	n = mmhdNormalize3(n)
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mmhdSubmesh) addQuad(p0, p1, p2, p3 mmhdVec3) {
	e1 := mmhdSub3(p1, p0)
	e2 := mmhdSub3(p3, p0)
	n := mmhdCross3(e1, e2)
	if mmhdLen3(n) < 1e-12 {
		n = mmhdCross3(mmhdSub3(p2, p1), mmhdSub3(p0, p1))
	}
	n = mmhdNormalize3(n)
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, 1, 0)
	i2 := s.addVert(p2, n, 1, 1)
	i3 := s.addVert(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mmhdSubmesh) addTri(p0, p1, p2 mmhdVec3) {
	n := mmhdNormalize3(mmhdCross3(mmhdSub3(p1, p0), mmhdSub3(p2, p0)))
	i0 := s.addVert(p0, n, 0, 0)
	i1 := s.addVert(p1, n, 1, 0)
	i2 := s.addVert(p2, n, 0.5, 1)
	s.indices = append(s.indices, i0, i1, i2)
}

// mmhdAddBox emits an oriented box centered at c with extents (sx, sy, sz) and Euler rotations (rx, ry, rz).
func mmhdAddBox(s *mmhdSubmesh, c, size mmhdVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	local := [8]mmhdVec3{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	var w [8]mmhdVec3
	for i, p := range local {
		w[i] = mmhdAdd3(c, mmhdRotateXYZ(p, rx, ry, rz))
	}
	// +Z front, -Z back, +X right, -X left, +Y top, -Y bottom
	s.addQuad(w[4], w[5], w[6], w[7])
	s.addQuad(w[1], w[0], w[3], w[2])
	s.addQuad(w[5], w[1], w[2], w[6])
	s.addQuad(w[0], w[4], w[7], w[3])
	s.addQuad(w[7], w[6], w[2], w[3])
	s.addQuad(w[0], w[1], w[5], w[4])
}

// mmhdAddFrustumBox emits a sloped 8-corner armor block whose bottom face is (bw, bd) at y=-h/2
// and top face is (tw, td) shifted by (topOffX, topOffZ) at y=+h/2.
func mmhdAddFrustumBox(s *mmhdSubmesh, c mmhdVec3, bw, bd, tw, td, h, topOffX, topOffZ, rx, ry, rz float64) {
	hbw, hbd := bw*0.5, bd*0.5
	htw, htd := tw*0.5, td*0.5
	hy := h * 0.5
	local := [8]mmhdVec3{
		{-hbw, -hy, -hbd},
		{hbw, -hy, -hbd},
		{htw + topOffX, hy, -htd + topOffZ},
		{-htw + topOffX, hy, -htd + topOffZ},
		{-hbw, -hy, hbd},
		{hbw, -hy, hbd},
		{htw + topOffX, hy, htd + topOffZ},
		{-htw + topOffX, hy, htd + topOffZ},
	}
	var w [8]mmhdVec3
	for i, p := range local {
		w[i] = mmhdAdd3(c, mmhdRotateXYZ(p, rx, ry, rz))
	}
	s.addQuad(w[4], w[5], w[6], w[7])
	s.addQuad(w[1], w[0], w[3], w[2])
	s.addQuad(w[5], w[1], w[2], w[6])
	s.addQuad(w[0], w[4], w[7], w[3])
	s.addQuad(w[7], w[6], w[2], w[3])
	s.addQuad(w[0], w[1], w[5], w[4])
}

// mmhdAddCylinder emits a tapered cylinder or prism from p0 (radius r0) to p1 (radius r1).
func mmhdAddCylinder(s *mmhdSubmesh, p0, p1 mmhdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mmhdSub3(p1, p0)
	length := mmhdLen3(axis)
	if length < 1e-9 {
		return
	}
	dir := mmhdScale3(axis, 1.0/length)
	ref := mmhdVec3{0, 1, 0}
	if math.Abs(mmhdDot3(dir, ref)) > 0.92 {
		ref = mmhdVec3{1, 0, 0}
	}
	uAxis := mmhdNormalize3(mmhdCross3(ref, dir))
	vAxis := mmhdNormalize3(mmhdCross3(dir, uAxis))

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mmhdAdd3(mmhdScale3(uAxis, ca), mmhdScale3(vAxis, sa))
		n := mmhdNormalize3(mmhdAdd3(radDir, mmhdScale3(dir, slope)))
		v0 := mmhdAdd3(p0, mmhdScale3(radDir, r0))
		v1 := mmhdAdd3(p1, mmhdScale3(radDir, r1))
		ring0[i] = s.addVert(v0, n, t, 0)
		ring1[i] = s.addVert(v1, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.indices = append(s.indices, ring0[i], ring0[i+1], ring1[i+1], ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mmhdScale3(dir, -1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmhdAdd3(mmhdScale3(uAxis, ca), mmhdScale3(vAxis, sa))
			v0 := mmhdAdd3(p0, mmhdScale3(radDir, r0))
			rim[i] = s.addVert(v0, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, rim[i+1], rim[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := dir
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mmhdAdd3(mmhdScale3(uAxis, ca), mmhdScale3(vAxis, sa))
			v1 := mmhdAdd3(p1, mmhdScale3(radDir, r1))
			rim[i] = s.addVert(v1, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, rim[i], rim[i+1])
		}
	}
}

// mmhdAddEllipsoid emits an ellipsoid or partial dome (polar angle from phiStart to phiEnd in [0, pi]).
func mmhdAddEllipsoid(s *mmhdSubmesh, c mmhdVec3, rx, ry, rz float64, rings, segs int, phiStart, phiEnd float64, capBottom bool) {
	if rings < 3 {
		rings = 3
	}
	if segs < 4 {
		segs = 4
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := phiStart + (phiEnd-phiStart)*v
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := rx * sp * ct
			py := ry * cp
			pz := rz * sp * st
			// Outward normal for ellipsoid: (px/rx^2, py/ry^2, pz/rz^2)
			n := mmhdVec3{
				sp * ct / math.Max(rx, 1e-6),
				cp / math.Max(ry, 1e-6),
				sp * st / math.Max(rz, 1e-6),
			}
			if mmhdLen3(n) < 1e-10 {
				if cp >= 0 {
					n = mmhdVec3{0, 1, 0}
				} else {
					n = mmhdVec3{0, -1, 0}
				}
			}
			row[j] = s.addVert(mmhdAdd3(c, mmhdVec3{px, py, pz}), n, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for j := 0; j < segs; j++ {
			a := grid[r][j]
			b := grid[r+1][j]
			d := grid[r+1][j+1]
			e := grid[r][j+1]
			s.indices = append(s.indices, a, e, d, a, d, b)
		}
	}
	if capBottom && phiEnd < math.Pi-1e-4 {
		sp, cp := math.Sin(phiEnd), math.Cos(phiEnd)
		yBot := c.y + ry*cp
		nBot := mmhdVec3{0, -1, 0}
		cIdx := s.addVert(mmhdVec3{c.x, yBot, c.z}, nBot, 0.5, 0.5)
		rim := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			theta := float64(j) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rim[j] = s.addVert(mmhdVec3{c.x + rx*sp*ct, yBot, c.z + rz*sp*st}, nBot, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for j := 0; j < segs; j++ {
			s.indices = append(s.indices, cIdx, rim[j], rim[j+1])
		}
	}
}

// mmhdAddTube sweeps a circular tube along a 3D polyline using parallel-transport frames.
func mmhdAddTube(s *mmhdSubmesh, pts []mmhdVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	nPts := len(pts)
	tangents := make([]mmhdVec3, nPts)
	for i := 0; i < nPts; i++ {
		if i == 0 {
			tangents[i] = mmhdNormalize3(mmhdSub3(pts[1], pts[0]))
		} else if i == nPts-1 {
			tangents[i] = mmhdNormalize3(mmhdSub3(pts[nPts-1], pts[nPts-2]))
		} else {
			tangents[i] = mmhdNormalize3(mmhdSub3(pts[i+1], pts[i-1]))
		}
	}

	ref := mmhdVec3{0, 1, 0}
	if math.Abs(mmhdDot3(tangents[0], ref)) > 0.92 {
		ref = mmhdVec3{1, 0, 0}
	}
	uAxis := mmhdNormalize3(mmhdCross3(ref, tangents[0]))
	vAxis := mmhdNormalize3(mmhdCross3(tangents[0], uAxis))

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		if i > 0 {
			// Project previous uAxis onto plane orthogonal to tangents[i].
			t := tangents[i]
			uProj := mmhdSub3(uAxis, mmhdScale3(t, mmhdDot3(uAxis, t)))
			if mmhdLen3(uProj) < 1e-6 {
				r2 := mmhdVec3{0, 1, 0}
				if math.Abs(mmhdDot3(t, r2)) > 0.92 {
					r2 = mmhdVec3{1, 0, 0}
				}
				uAxis = mmhdNormalize3(mmhdCross3(r2, t))
			} else {
				uAxis = mmhdNormalize3(uProj)
			}
			vAxis = mmhdNormalize3(mmhdCross3(t, uAxis))
		}
		row := make([]uint32, segs+1)
		vCoord := float64(i) / float64(nPts-1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := mmhdAdd3(mmhdScale3(uAxis, ca), mmhdScale3(vAxis, sa))
			p := mmhdAdd3(pts[i], mmhdScale3(n, radius))
			row[j] = s.addVert(p, n, uCoord, vCoord)
		}
		rings[i] = row
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

// mmhdAddVFinBlade emits a tapered, diamond-section mecha V-fin blade from root to tip.
func mmhdAddVFinBlade(s *mmhdSubmesh, root, mid, tip mmhdVec3, rootHalfH, midHalfH, rootHalfT, midHalfT float64) {
	// Build a clean 3-station faceted blade (root -> mid -> tip) with diamond cross-section.
	up := mmhdVec3{0, 1, 0}
	fwd := mmhdVec3{0, 0, 1}
	rT := mmhdAdd3(root, mmhdScale3(up, rootHalfH))
	rB := mmhdAdd3(root, mmhdScale3(up, -rootHalfH))
	rF := mmhdAdd3(root, mmhdScale3(fwd, rootHalfT))
	rK := mmhdAdd3(root, mmhdScale3(fwd, -rootHalfT))

	mT := mmhdAdd3(mid, mmhdScale3(up, midHalfH))
	mB := mmhdAdd3(mid, mmhdScale3(up, -midHalfH))
	mF := mmhdAdd3(mid, mmhdScale3(fwd, midHalfT))
	mK := mmhdAdd3(mid, mmhdScale3(fwd, -midHalfT))

	// Determine winding based on side (+X vs -X) so outward normals face out.
	if tip.x >= root.x {
		// Right blade (+X)
		s.addQuad(rT, rF, mF, mT)
		s.addQuad(rF, rB, mB, mF)
		s.addQuad(rB, mB, mK, rK)
		s.addQuad(rK, rT, mT, mK)

		s.addTri(mT, tip, mF)
		s.addTri(mF, tip, mB)
		s.addTri(mB, tip, mK)
		s.addTri(mK, tip, mT)

		s.addQuad(rT, rF, rB, rK)
	} else {
		// Left blade (-X)
		s.addQuad(mT, mF, rF, rT)
		s.addQuad(mF, mB, rB, rF)
		s.addQuad(mB, mK, rK, rB)
		s.addQuad(mK, mT, rT, rK)

		s.addTri(tip, mT, mF)
		s.addTri(tip, mF, mB)
		s.addTri(tip, mB, mK)
		s.addTri(tip, mK, mT)

		s.addQuad(rT, rK, rB, rF)
	}
}

type mmhdMaterials struct {
	armorPrimary   *mmhdSubmesh
	armorSecondary *mmhdSubmesh
	trim           *mmhdSubmesh
	accent         *mmhdSubmesh
	innerFrame     *mmhdSubmesh
	chrome         *mmhdSubmesh
	optics         *mmhdSubmesh
}

func mmhdNewMaterials() *mmhdMaterials {
	return &mmhdMaterials{
		armorPrimary:   &mmhdSubmesh{},
		armorSecondary: &mmhdSubmesh{},
		trim:           &mmhdSubmesh{},
		accent:         &mmhdSubmesh{},
		innerFrame:     &mmhdSubmesh{},
		chrome:         &mmhdSubmesh{},
		optics:         &mmhdSubmesh{},
	}
}

func (m *mmhdMaterials) all() []*mmhdSubmesh {
	return []*mmhdSubmesh{
		m.armorPrimary,
		m.armorSecondary,
		m.trim,
		m.accent,
		m.innerFrame,
		m.chrome,
		m.optics,
	}
}

// mmhdBuildGundam constructs the iconic super-robot mecha head module.
func mmhdBuildGundam(m *mmhdMaterials, segs int, rng *mmhdRNG) {
	finSweep := rng.rangeF(-0.04, 0.05)
	crestLift := rng.rangeF(-0.02, 0.03)

	// 1. Neck actuator collar & hydraulic struts (Y: 0.00 .. 0.44).
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.0, 0}, mmhdVec3{0, 0.14, 0}, 0.56, 0.52, segs, true, true)
	mmhdAddCylinder(m.armorSecondary, mmhdVec3{0, 0.04, 0}, mmhdVec3{0, 0.12, 0}, 0.60, 0.57, 8, true, true)
	// Central articulated neck spine.
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.12, -0.04}, mmhdVec3{0, 0.54, -0.02}, 0.28, 0.24, segs, true, true)
	// Sloped front and rear collar gorget plates.
	mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{0, 0.20, 0.46}, 0.72, 0.16, 0.58, 0.12, 0.24, 0, -0.04, -0.22, 0, 0)
	mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{0, 0.22, -0.46}, 0.76, 0.18, 0.64, 0.14, 0.26, 0, 0.04, 0.20, 0, 0)
	// Four angled hydraulic neck pistons.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBot := mmhdVec3{sx * 0.34, 0.12, sz * 0.26}
			pMid := mmhdVec3{sx * 0.28, 0.30, sz * 0.21}
			pTop := mmhdVec3{sx * 0.23, 0.48, sz * 0.17}
			mmhdAddCylinder(m.innerFrame, pBot, pMid, 0.055, 0.055, 10, true, true)
			mmhdAddCylinder(m.chrome, pMid, pTop, 0.032, 0.032, 10, true, true)
		}
	}

	// 2. Inner dark skull core & recessed optical visor cavity (Y: 0.48 .. 1.38).
	mmhdAddFrustumBox(m.innerFrame, mmhdVec3{0, 0.94, 0.02}, 0.88, 0.96, 0.96, 1.02, 0.86, 0, -0.02, 0, 0, 0)
	// Deep eye shadow recess block behind twin eyes.
	mmhdAddBox(m.innerFrame, mmhdVec3{0, 1.00, 0.46}, mmhdVec3{0.78, 0.22, 0.18}, 0, 0, 0)
	// Twin angular glowing optical eyes tilted slightly upward toward temples.
	for _, sx := range []float64{-1, 1} {
		mmhdAddFrustumBox(m.optics, mmhdVec3{sx * 0.20, 0.99, 0.56}, 0.24, 0.06, 0.26, 0.06, 0.085, sx*0.02, 0, -0.06, sx*0.16, sx*0.12)
		// Thin dark upper/lower eye frame trim.
		mmhdAddBox(m.innerFrame, mmhdVec3{sx * 0.20, 1.045, 0.56}, mmhdVec3{0.27, 0.022, 0.075}, 0, sx*0.16, sx*0.12)
	}
	// Central nose bridge divider between twin eyes.
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 0.98, 0.58}, 0.09, 0.10, 0.06, 0.08, 0.18, 0, 0.02, 0, 0, 0)

	// 3. Vented faceplate & crimson chin guard (Y: 0.46 .. 0.92).
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 0.72, 0.48}, 0.44, 0.34, 0.62, 0.40, 0.40, 0, 0.06, 0.08, 0, 0)
	// Two horizontal recessed faceplate vent slits.
	mmhdAddBox(m.innerFrame, mmhdVec3{0, 0.77, 0.67}, mmhdVec3{0.28, 0.028, 0.05}, 0.08, 0, 0)
	mmhdAddBox(m.innerFrame, mmhdVec3{0, 0.70, 0.65}, mmhdVec3{0.24, 0.028, 0.05}, 0.08, 0, 0)
	// Iconic protruding crimson chin guard.
	mmhdAddFrustumBox(m.accent, mmhdVec3{0, 0.54, 0.56}, 0.18, 0.20, 0.24, 0.24, 0.18, 0, 0.04, 0.12, 0, 0)

	// 4. Swept cheek armor guards & jaw intake vents.
	for _, sx := range []float64{-1, 1} {
		mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{sx * 0.44, 0.76, 0.30}, 0.22, 0.58, 0.26, 0.68, 0.44, sx*0.03, 0.04, 0.04, sx*0.18, -sx*0.08)
		// Yellow/gold cheek vent trim strip.
		mmhdAddBox(m.trim, mmhdVec3{sx * 0.53, 0.72, 0.36}, mmhdVec3{0.05, 0.16, 0.18}, 0, sx*0.18, -sx*0.08)
		mmhdAddBox(m.innerFrame, mmhdVec3{sx * 0.55, 0.72, 0.36}, mmhdVec3{0.03, 0.11, 0.14}, 0, sx*0.18, -sx*0.08)
	}

	// 5. Angular armored brow helmet & crown shell (Y: 1.06 .. 1.68).
	// Heavy sloped brow visor overhang.
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 1.18, 0.42}, 1.04, 0.52, 0.94, 0.46, 0.24, 0, -0.06, -0.10, 0, 0)
	// Main cranial helmet dome (polygonal sloped armor).
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 1.44, -0.04}, 1.18, 1.24, 0.88, 1.00, 0.44, 0, -0.05, 0, 0, 0)
	// Side temple armor plates & ear sensor pods.
	for _, sx := range []float64{-1, 1} {
		mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{sx * 0.62, 1.16, -0.04}, 0.18, 0.92, 0.14, 0.82, 0.46, -sx*0.04, -0.04, 0, 0, -sx*0.10)
		// Ear sensor housing + chrome rotor ring.
		mmhdAddCylinder(m.armorSecondary, mmhdVec3{sx * 0.66, 1.04, -0.06}, mmhdVec3{sx * 0.78, 1.04, -0.06}, 0.21, 0.17, segs, true, true)
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 0.77, 1.04, -0.06}, mmhdVec3{sx * 0.82, 1.04, -0.06}, 0.11, 0.09, segs, true, true)
		mmhdAddCylinder(m.innerFrame, mmhdVec3{sx * 0.81, 1.04, -0.06}, mmhdVec3{sx * 0.84, 1.04, -0.06}, 0.06, 0.05, segs, true, true)
	}
	// Rear armored occiput shroud & twin exhaust vents.
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 1.02, -0.62}, 1.04, 0.28, 0.96, 0.34, 0.66, 0, 0.04, 0.12, 0, 0)
	for _, sx := range []float64{-1, 1} {
		mmhdAddBox(m.innerFrame, mmhdVec3{sx * 0.28, 0.92, -0.76}, mmhdVec3{0.24, 0.18, 0.08}, 0.12, 0, 0)
	}

	// 6. Central mohawk sensor crest with front & rear main cameras (Y: 1.62 .. 2.04).
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 1.78 + crestLift, -0.06}, 0.30, 1.18, 0.24, 0.96, 0.36, 0, -0.06, 0, 0, 0)
	mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{0, 1.98 + crestLift, -0.10}, 0.24, 0.94, 0.18, 0.78, 0.09, 0, -0.04, 0, 0, 0)
	// Front main camera sensor & chrome bezel.
	mmhdAddBox(m.chrome, mmhdVec3{0, 1.79 + crestLift, 0.49}, mmhdVec3{0.20, 0.18, 0.06}, -0.08, 0, 0)
	mmhdAddBox(m.optics, mmhdVec3{0, 1.79 + crestLift, 0.52}, mmhdVec3{0.15, 0.13, 0.04}, -0.08, 0, 0)
	// Rear tail sensor camera.
	mmhdAddBox(m.chrome, mmhdVec3{0, 1.78 + crestLift, -0.62}, mmhdVec3{0.18, 0.14, 0.06}, 0.10, 0, 0)
	mmhdAddBox(m.optics, mmhdVec3{0, 1.78 + crestLift, -0.65}, mmhdVec3{0.13, 0.09, 0.04}, 0.10, 0, 0)

	// 7. Iconic sweeping V-fin crest antenna & crimson forehead jewel.
	mmhdAddFrustumBox(m.accent, mmhdVec3{0, 1.32, 0.68}, 0.14, 0.12, 0.19, 0.14, 0.24, 0, 0.02, -0.14, 0, 0)
	for _, sx := range []float64{-1, 1} {
		// Primary wide gold V-fin blade.
		mmhdAddVFinBlade(
			m.trim,
			mmhdVec3{sx * 0.07, 1.30, 0.70},
			mmhdVec3{sx * 0.56, 1.66 + finSweep, 0.60},
			mmhdVec3{sx * 1.10, 2.16 + finSweep*1.8, 0.44},
			0.075, 0.055, 0.042, 0.028,
		)
		// Secondary inner white/gold sub-antenna blade.
		mmhdAddVFinBlade(
			m.armorPrimary,
			mmhdVec3{sx * 0.08, 1.38, 0.66},
			mmhdVec3{sx * 0.36, 1.78 + finSweep, 0.56},
			mmhdVec3{sx * 0.62, 2.26 + finSweep*1.5, 0.42},
			0.042, 0.032, 0.026, 0.018,
		)
	}

	// 8. Twin side vulcan cannon barrels recessed into the temples.
	for _, sx := range []float64{-1, 1} {
		mmhdAddCylinder(m.innerFrame, mmhdVec3{sx * 0.46, 1.34, 0.34}, mmhdVec3{sx * 0.46, 1.34, 0.58}, 0.055, 0.050, 10, true, true)
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 0.46, 1.34, 0.56}, mmhdVec3{sx * 0.46, 1.34, 0.63}, 0.046, 0.042, 10, true, true)
	}
}

// mmhdBuildCyclops constructs the gritty military grunt mecha head with domed helmet and mono-eye track.
func mmhdBuildCyclops(m *mmhdMaterials, segs int, rng *mmhdRNG) {
	eyePan := rng.rangeF(-0.26, 0.26)
	antennaTilt := rng.rangeF(0.08, 0.16)

	// 1. Armored neck collar & rear hydraulic dampers (Y: 0.00 .. 0.42).
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.0, 0}, mmhdVec3{0, 0.14, 0}, 0.60, 0.56, segs, true, true)
	mmhdAddCylinder(m.armorSecondary, mmhdVec3{0, 0.04, 0}, mmhdVec3{0, 0.16, 0}, 0.66, 0.62, segs, true, true)
	// Collar armor bolts.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi * 0.25
		bx, bz := math.Cos(ang)*0.61, math.Sin(ang)*0.61
		mmhdAddCylinder(m.chrome, mmhdVec3{bx, 0.15, bz}, mmhdVec3{bx, 0.19, bz}, 0.035, 0.030, 8, true, true)
	}
	// Central ribbed neck stalk.
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.14, 0}, mmhdVec3{0, 0.52, 0}, 0.34, 0.30, segs, true, true)
	for _, ry := range []float64{0.22, 0.30, 0.38} {
		mmhdAddCylinder(m.armorSecondary, mmhdVec3{0, ry, 0}, mmhdVec3{0, ry + 0.04, 0}, 0.39, 0.39, segs, true, true)
	}
	// Twin rear hydraulic dampers.
	for _, sx := range []float64{-1, 1} {
		mmhdAddCylinder(m.innerFrame, mmhdVec3{sx * 0.34, 0.14, -0.34}, mmhdVec3{sx * 0.30, 0.34, -0.28}, 0.06, 0.06, 10, true, true)
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 0.30, 0.34, -0.28}, mmhdVec3{sx * 0.26, 0.54, -0.22}, 0.035, 0.035, 10, true, true)
	}

	// 2. Lower jaw, armored cheek base, and protruding military breather snout (Y: 0.44 .. 0.90).
	mmhdAddCylinder(m.armorPrimary, mmhdVec3{0, 0.48, 0}, mmhdVec3{0, 0.88, 0}, 0.68, 0.62, segs, true, true)
	// Protruding snout intake block at front (+Z).
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 0.66, 0.66}, 0.44, 0.42, 0.38, 0.36, 0.38, 0, 0.04, 0.08, 0, 0)
	// Recessed horizontal breather grille in snout.
	mmhdAddBox(m.innerFrame, mmhdVec3{0, 0.64, 0.86}, mmhdVec3{0.28, 0.20, 0.06}, 0.08, 0, 0)
	for _, gy := range []float64{0.58, 0.64, 0.70} {
		mmhdAddBox(m.armorSecondary, mmhdVec3{0, gy, 0.89}, mmhdVec3{0.26, 0.025, 0.03}, 0.08, 0, 0)
	}
	// Armored chin skid plate.
	mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{0, 0.46, 0.62}, 0.34, 0.26, 0.40, 0.32, 0.10, 0, 0.02, 0.12, 0, 0)

	// 3. Recessed horizontal mono-eye optic track (Y: 0.86 .. 1.18).
	// Recessed dark inner cylinder forming the deep horizontal visor trench.
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.86, 0}, mmhdVec3{0, 1.18, 0}, 0.56, 0.56, segs, true, true)
	// Metallic mono-eye guide rail ring inside the trench.
	mmhdAddCylinder(m.chrome, mmhdVec3{0, 1.00, 0}, mmhdVec3{0, 1.04, 0}, 0.58, 0.58, segs, false, false)
	// Side armored vertical struts framing the rear of the optic track.
	for _, sx := range []float64{-1, 1} {
		mmhdAddBox(m.armorPrimary, mmhdVec3{sx * 0.56, 1.02, -0.22}, mmhdVec3{0.16, 0.34, 0.48}, 0, -sx*0.24, 0)
	}
	// Rear optic bay armor backplate.
	mmhdAddCylinder(m.armorPrimary, mmhdVec3{0, 0.84, -0.10}, mmhdVec3{0, 1.20, -0.10}, 0.62, 0.62, segs, true, true)

	// Glowing crimson mono-eye camera lens assembly mounted on the track.
	eyeDir := mmhdVec3{math.Sin(eyePan), 0, math.Cos(eyePan)}
	eyeBase := mmhdAdd3(mmhdVec3{0, 1.02, 0}, mmhdScale3(eyeDir, 0.54))
	eyeMid := mmhdAdd3(mmhdVec3{0, 1.02, 0}, mmhdScale3(eyeDir, 0.64))
	eyeFront := mmhdAdd3(mmhdVec3{0, 1.02, 0}, mmhdScale3(eyeDir, 0.68))
	mmhdAddCylinder(m.innerFrame, eyeBase, eyeMid, 0.14, 0.13, segs, true, true)
	mmhdAddCylinder(m.chrome, eyeMid, eyeFront, 0.125, 0.115, segs, true, true)
	mmhdAddEllipsoid(m.optics, eyeFront, 0.095, 0.095, 0.065, 8, segs, 0, math.Pi, false)

	// 4. Heavy domed steel helmet & riveted brow lip (Y: 1.16 .. 1.88).
	// Riveted overhanging brow ring.
	mmhdAddCylinder(m.armorSecondary, mmhdVec3{0, 1.16, 0.02}, mmhdVec3{0, 1.26, 0.02}, 0.72, 0.70, segs, true, true)
	// Thick domed steel helmet cap.
	mmhdAddEllipsoid(m.armorPrimary, mmhdVec3{0, 1.22, 0.0}, 0.70, 0.62, 0.72, 12, segs, 0, math.Pi*0.52, true)
	// Crown armor seam ridge & bolted top inspection hatch.
	mmhdAddBox(m.armorSecondary, mmhdVec3{0, 1.78, -0.02}, mmhdVec3{0.14, 0.10, 0.64}, 0, 0, 0)
	mmhdAddCylinder(m.armorSecondary, mmhdVec3{0, 1.80, -0.08}, mmhdVec3{0, 1.87, -0.08}, 0.22, 0.19, 12, true, true)
	// Flared rear nape armor apron.
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 0.78, -0.66}, 0.96, 0.24, 0.80, 0.22, 0.68, 0, 0.10, 0.26, 0, 0)

	// 5. Twin segmented ribbed breathing cables curving from snout to rear collar.
	for _, sx := range []float64{-1, 1} {
		cablePts := []mmhdVec3{
			{sx * 0.22, 0.64, 0.78},
			{sx * 0.56, 0.62, 0.62},
			{sx * 0.76, 0.60, 0.26},
			{sx * 0.78, 0.56, -0.14},
			{sx * 0.62, 0.52, -0.50},
			{sx * 0.34, 0.48, -0.66},
		}
		// Inner dark flexible conduit.
		mmhdAddTube(m.innerFrame, cablePts, 0.068, 10)
		// Segmented armored rings along the breathing cable.
		for i := 0; i < len(cablePts)-1; i++ {
			for k := 0; k < 2; k++ {
				t0 := float64(k)*0.48 + 0.08
				t1 := t0 + 0.28
				pA := mmhdAdd3(mmhdScale3(cablePts[i], 1-t0), mmhdScale3(cablePts[i+1], t0))
				pB := mmhdAdd3(mmhdScale3(cablePts[i], 1-t1), mmhdScale3(cablePts[i+1], t1))
				mmhdAddCylinder(m.armorSecondary, pA, pB, 0.095, 0.095, 10, true, true)
			}
		}
		// Front snout manifold socket.
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 0.18, 0.64, 0.76}, mmhdVec3{sx * 0.28, 0.64, 0.79}, 0.09, 0.09, 10, true, true)
	}

	// 6. Asymmetric right-side comms antenna pod & left-side exhaust ear cap.
	// Right-side comms pod (+X).
	mmhdAddBox(m.armorSecondary, mmhdVec3{0.68, 1.32, -0.14}, mmhdVec3{0.20, 0.28, 0.32}, 0, 0, -0.18)
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0.76, 1.44, -0.16}, mmhdVec3{0.82, 1.62, -0.20}, 0.048, 0.036, 10, true, true)
	mmhdAddCylinder(m.trim, mmhdVec3{0.82, 1.62, -0.20}, mmhdVec3{0.82 + antennaTilt, 2.26, -0.34}, 0.026, 0.010, 8, true, true)
	mmhdAddEllipsoid(m.chrome, mmhdVec3{0.82 + antennaTilt, 2.27, -0.34}, 0.022, 0.022, 0.022, 6, 8, 0, math.Pi, false)
	// Comms status beacon LED.
	mmhdAddBox(m.optics, mmhdVec3{0.78, 1.36, -0.02}, mmhdVec3{0.03, 0.06, 0.06}, 0, 0, -0.18)
	// Left-side armored ear cap (-X).
	mmhdAddCylinder(m.armorSecondary, mmhdVec3{-0.64, 1.04, -0.08}, mmhdVec3{-0.76, 1.04, -0.08}, 0.20, 0.16, 12, true, true)
	mmhdAddBox(m.innerFrame, mmhdVec3{-0.76, 1.04, -0.08}, mmhdVec3{0.04, 0.14, 0.18}, 0, 0, 0)
}

// mmhdBuildTitan constructs the heavy western battlemech armored sensor turret head.
func mmhdBuildTitan(m *mmhdMaterials, segs int, rng *mmhdRNG) {
	lidarRot := rng.rangeF(-0.35, 0.35)

	// 1. Heavy turret pedestal & quad exposed hydraulic pistons (Y: 0.00 .. 0.48).
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.0, 0}, mmhdVec3{0, 0.16, 0}, 0.78, 0.72, 8, true, true)
	mmhdAddCylinder(m.armorSecondary, mmhdVec3{0, 0.05, 0}, mmhdVec3{0, 0.18, 0}, 0.84, 0.80, 8, true, true)
	// Central armored turret bearing shaft.
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.16, 0}, mmhdVec3{0, 0.56, 0}, 0.42, 0.38, segs, true, true)
	// Quad heavy hydraulic pistons around the neck.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mmhdVec3{sx * 0.54, 0.14, sz * 0.42}
			p1 := mmhdVec3{sx * 0.46, 0.36, sz * 0.36}
			p2 := mmhdVec3{sx * 0.38, 0.58, sz * 0.30}
			mmhdAddCylinder(m.innerFrame, p0, p1, 0.085, 0.085, 10, true, true)
			mmhdAddCylinder(m.chrome, p1, p2, 0.050, 0.050, 10, true, true)
			// Piston mounting clevis.
			mmhdAddBox(m.armorSecondary, p0, mmhdVec3{0.16, 0.12, 0.16}, 0, 0, 0)
		}
	}

	// 2. Heavy sloped polygonal battlemech turret hull (Y: 0.50 .. 1.54).
	// Lower armored hull tub.
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 0.74, 0.0}, 1.48, 1.80, 1.76, 2.04, 0.48, 0, 0.04, 0, 0, 0)
	// Upper sloped glacis & turret roof armor.
	mmhdAddFrustumBox(m.armorPrimary, mmhdVec3{0, 1.24, -0.04}, 1.76, 1.98, 1.32, 1.54, 0.54, 0, -0.08, 0, 0, 0)
	// Sloped armored brow hood over cockpit visor.
	mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{0, 1.24, 0.88}, 1.36, 0.46, 1.18, 0.36, 0.24, 0, -0.08, 0.16, 0, 0)
	// Lower front glacis armored jaw plate.
	mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{0, 0.72, 0.94}, 1.10, 0.34, 1.32, 0.42, 0.34, 0, 0.06, -0.22, 0, 0)

	// 3. Recessed multi-pane glowing tactical cockpit visor slit (Y: 0.92 .. 1.14, +Z).
	mmhdAddBox(m.innerFrame, mmhdVec3{0, 1.02, 0.96}, mmhdVec3{1.16, 0.22, 0.22}, -0.06, 0, 0)
	// Main glowing visor slit.
	mmhdAddBox(m.optics, mmhdVec3{0, 1.02, 1.05}, mmhdVec3{1.06, 0.13, 0.06}, -0.06, 0, 0)
	// Two armored vertical cockpit mullions dividing the visor into 3 panes.
	for _, sx := range []float64{-1, 1} {
		mmhdAddBox(m.innerFrame, mmhdVec3{sx * 0.26, 1.02, 1.07}, mmhdVec3{0.06, 0.19, 0.08}, -0.06, 0, 0)
	}
	// Hazard-amber trim strip along front chin brow.
	mmhdAddBox(m.trim, mmhdVec3{0, 0.84, 1.09}, mmhdVec3{0.84, 0.045, 0.04}, -0.22, 0, 0)

	// 4. Stepped side sponson armor, reactive tiles, and grab-bars.
	for _, sx := range []float64{-1, 1} {
		mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{sx * 0.92, 0.98, -0.04}, 0.24, 1.46, 0.18, 1.24, 0.56, -sx*0.04, 0, 0, 0, -sx*0.08)
		// Reactive armor tiles with accent stripe.
		for _, tz := range []float64{-0.42, 0.02, 0.46} {
			mmhdAddBox(m.armorPrimary, mmhdVec3{sx * 1.03, 0.98, tz}, mmhdVec3{0.08, 0.34, 0.34}, 0, 0, -sx*0.08)
		}
		mmhdAddBox(m.accent, mmhdVec3{sx * 1.06, 1.18, -0.20}, mmhdVec3{0.04, 0.08, 0.72}, 0, 0, -sx*0.08)
		// Side chrome bumper / maintenance grab-bar.
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 1.06, 0.78, -0.52}, mmhdVec3{sx * 1.06, 0.78, 0.42}, 0.028, 0.028, 8, true, true)
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 0.94, 0.78, -0.52}, mmhdVec3{sx * 1.06, 0.78, -0.52}, 0.026, 0.026, 8, true, true)
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 0.94, 0.78, 0.42}, mmhdVec3{sx * 1.06, 0.78, 0.42}, 0.026, 0.026, 8, true, true)
	}

	// 5. Rear bustle & armored cooling radiator fins.
	mmhdAddFrustumBox(m.armorSecondary, mmhdVec3{0, 1.04, -1.04}, 1.32, 0.38, 1.14, 0.32, 0.66, 0, 0.04, 0, 0, 0)
	for i := -3; i <= 3; i++ {
		mmhdAddBox(m.innerFrame, mmhdVec3{float64(i) * 0.15, 1.02, -1.24}, mmhdVec3{0.05, 0.48, 0.14}, 0, 0, 0)
	}

	// 6. Top lidar dome & secondary comms mast (Y: 1.50 .. 2.02).
	mmhdAddCylinder(m.armorSecondary, mmhdVec3{0, 1.48, -0.06}, mmhdVec3{0, 1.62, -0.06}, 0.52, 0.46, segs, true, true)
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 1.60, -0.06}, mmhdVec3{0, 1.72, -0.06}, 0.36, 0.36, segs, true, true)
	mmhdAddCylinder(m.optics, mmhdVec3{0, 1.70, -0.06}, mmhdVec3{0, 1.80, -0.06}, 0.33, 0.33, segs, false, false)
	mmhdAddCylinder(m.chrome, mmhdVec3{0, 1.79, -0.06}, mmhdVec3{0, 1.84, -0.06}, 0.35, 0.34, segs, true, true)
	mmhdAddEllipsoid(m.armorPrimary, mmhdVec3{0, 1.83, -0.06}, 0.34, 0.18, 0.34, 8, segs, 0, math.Pi*0.5, true)
	// Directional optical rangefinder bump on the lidar ring.
	lDir := mmhdVec3{math.Sin(lidarRot), 0, math.Cos(lidarRot)}
	mmhdAddCylinder(m.innerFrame,
		mmhdAdd3(mmhdVec3{0, 1.75, -0.06}, mmhdScale3(lDir, 0.28)),
		mmhdAdd3(mmhdVec3{0, 1.75, -0.06}, mmhdScale3(lDir, 0.44)),
		0.075, 0.068, 10, true, true)
	// Rear-left armored comms whip mast.
	mmhdAddCylinder(m.innerFrame, mmhdVec3{-0.52, 1.48, -0.58}, mmhdVec3{-0.56, 1.98, -0.68}, 0.042, 0.016, 8, true, true)

	// 7. Twin cheek spotlight / target-acquisition pods.
	for _, sx := range []float64{-1, 1} {
		// Mounting bracket arm.
		mmhdAddBox(m.armorSecondary, mmhdVec3{sx * 0.94, 0.96, 0.72}, mmhdVec3{0.26, 0.16, 0.24}, 0, sx*0.18, 0)
		// Spotlight cylindrical housing.
		mmhdAddCylinder(m.innerFrame, mmhdVec3{sx * 1.04, 0.96, 0.56}, mmhdVec3{sx * 1.04, 0.96, 0.94}, 0.15, 0.16, segs, true, true)
		mmhdAddCylinder(m.chrome, mmhdVec3{sx * 1.04, 0.96, 0.92}, mmhdVec3{sx * 1.04, 0.96, 0.98}, 0.155, 0.145, segs, true, true)
		mmhdAddCylinder(m.optics, mmhdVec3{sx * 1.04, 0.96, 0.96}, mmhdVec3{sx * 1.04, 0.96, 0.995}, 0.125, 0.12, segs, true, true)
		// Top armored spotlight guard brow.
		mmhdAddBox(m.armorSecondary, mmhdVec3{sx * 1.04, 1.11, 0.78}, mmhdVec3{0.24, 0.05, 0.42}, 0.06, 0, 0)
	}

	// 8. Underslung chin laser designator gimbal pod.
	mmhdAddCylinder(m.innerFrame, mmhdVec3{0, 0.46, 0.74}, mmhdVec3{0, 0.58, 0.74}, 0.16, 0.18, 12, true, true)
	mmhdAddCylinder(m.chrome, mmhdVec3{0, 0.50, 0.84}, mmhdVec3{0, 0.50, 0.96}, 0.085, 0.075, 12, true, true)
	mmhdAddEllipsoid(m.optics, mmhdVec3{0, 0.50, 0.96}, 0.06, 0.06, 0.035, 6, 10, 0, math.Pi, false)
}

type mmhdPalette struct {
	armorPrimary   [3]float32
	primaryRough   float32
	primaryMetal   float32
	armorSecondary [3]float32
	secondRough    float32
	secondMetal    float32
	trim           [3]float32
	trimRough      float32
	trimMetal      float32
	accent         [3]float32
	accentRough    float32
	accentMetal    float32
	opticsBase     [3]float32
	opticsGlow     [3]float32
}

func mmhdPaletteForStyle(style string) mmhdPalette {
	switch style {
	case "cyclops":
		return mmhdPalette{
			armorPrimary:   [3]float32{0.33, 0.40, 0.28},
			primaryRough:   0.58,
			primaryMetal:   0.22,
			armorSecondary: [3]float32{0.20, 0.24, 0.19},
			secondRough:    0.62,
			secondMetal:    0.30,
			trim:           [3]float32{0.68, 0.54, 0.24},
			trimRough:      0.45,
			trimMetal:      0.68,
			accent:         [3]float32{0.52, 0.16, 0.14},
			accentRough:    0.50,
			accentMetal:    0.35,
			opticsBase:     [3]float32{0.98, 0.16, 0.22},
			opticsGlow:     [3]float32{1.65, 0.20, 0.28},
		}
	case "titan":
		return mmhdPalette{
			armorPrimary:   [3]float32{0.30, 0.34, 0.38},
			primaryRough:   0.48,
			primaryMetal:   0.55,
			armorSecondary: [3]float32{0.18, 0.20, 0.23},
			secondRough:    0.52,
			secondMetal:    0.60,
			trim:           [3]float32{0.78, 0.48, 0.14},
			trimRough:      0.42,
			trimMetal:      0.65,
			accent:         [3]float32{0.70, 0.26, 0.12},
			accentRough:    0.48,
			accentMetal:    0.30,
			opticsBase:     [3]float32{0.98, 0.70, 0.15},
			opticsGlow:     [3]float32{1.45, 0.85, 0.15},
		}
	default: // gundam
		return mmhdPalette{
			armorPrimary:   [3]float32{0.90, 0.92, 0.95},
			primaryRough:   0.36,
			primaryMetal:   0.15,
			armorSecondary: [3]float32{0.14, 0.25, 0.56},
			secondRough:    0.38,
			secondMetal:    0.25,
			trim:           [3]float32{0.92, 0.72, 0.14},
			trimRough:      0.28,
			trimMetal:      0.78,
			accent:         [3]float32{0.78, 0.14, 0.16},
			accentRough:    0.34,
			accentMetal:    0.22,
			opticsBase:     [3]float32{0.20, 0.95, 0.92},
			opticsGlow:     [3]float32{0.35, 1.40, 1.35},
		}
	}
}

// mmhdFitAndGround scales all submeshes to match target (width, height, depth),
// centers X/Z around 0, grounds minY to 0, and re-normalizes normals with inverse-transpose.
func mmhdFitAndGround(subs []*mmhdSubmesh, targetW, targetH, targetD float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, s := range subs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	if curW <= 1e-9 || curH <= 1e-9 || curD <= 1e-9 {
		return
	}

	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD

	for _, s := range subs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx := float64(n.X) / sx
			ny := float64(n.Y) / sy
			nz := float64(n.Z) / sz
			nv := mmhdNormalize3(mmhdVec3{nx, ny, nz})
			s.normals[i] = math3d.Vec3{X: float32(nv.x), Y: float32(nv.y), Z: float32(nv.z)}
		}
	}
}

func mmhdBuild(opts mmhdOptions) (*scenemodel.Built, mmhdReport, error) {
	mats := mmhdNewMaterials()
	rng := mmhdNewRNG(opts.seed)

	switch opts.style {
	case "gundam":
		mmhdBuildGundam(mats, opts.segments, rng)
	case "cyclops":
		mmhdBuildCyclops(mats, opts.segments, rng)
	case "titan":
		mmhdBuildTitan(mats, opts.segments, rng)
	default:
		return nil, mmhdReport{}, fmt.Errorf("gen mesh mechhead: unsupported style %q", opts.style)
	}

	mmhdFitAndGround(mats.all(), opts.width, opts.height, opts.depth)

	pal := mmhdPaletteForStyle(opts.style)
	matDefs := []struct {
		sub *mmhdSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.armorPrimary,
			mat: scenemodel.Material{
				Name:      "mechhead_armor_primary",
				BaseColor: math3d.Vec4{X: pal.armorPrimary[0], Y: pal.armorPrimary[1], Z: pal.armorPrimary[2], W: 1.0},
				Roughness: pal.primaryRough,
				Metallic:  pal.primaryMetal,
			},
		},
		{
			sub: mats.armorSecondary,
			mat: scenemodel.Material{
				Name:      "mechhead_armor_secondary",
				BaseColor: math3d.Vec4{X: pal.armorSecondary[0], Y: pal.armorSecondary[1], Z: pal.armorSecondary[2], W: 1.0},
				Roughness: pal.secondRough,
				Metallic:  pal.secondMetal,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "mechhead_trim",
				BaseColor: math3d.Vec4{X: pal.trim[0], Y: pal.trim[1], Z: pal.trim[2], W: 1.0},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "mechhead_accent",
				BaseColor: math3d.Vec4{X: pal.accent[0], Y: pal.accent[1], Z: pal.accent[2], W: 1.0},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: mats.innerFrame,
			mat: scenemodel.Material{
				Name:      "mechhead_inner_frame",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.16, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.85,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "mechhead_chrome",
				BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.83, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.94,
			},
		},
		{
			sub: mats.optics,
			mat: scenemodel.Material{
				Name:      "mechhead_optics",
				BaseColor: math3d.Vec4{X: pal.opticsBase[0], Y: pal.opticsBase[1], Z: pal.opticsBase[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.opticsGlow[0], Y: pal.opticsGlow[1], Z: pal.opticsGlow[2]},
				Roughness: 0.12,
				Metallic:  0.05,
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
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mechhead")
	if err := root.AddChild(node); err != nil {
		return nil, mmhdReport{}, fmt.Errorf("gen mesh mechhead: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mechhead": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mechhead",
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

	rep := mmhdReport{
		Style:     opts.style,
		Width:     opts.width,
		Depth:     opts.depth,
		Height:    opts.height,
		Segments:  opts.segments,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmhdCleanVec3(bMin),
		BoundsMax: mmhdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmhdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = math.Round(v[i]*1e5) / 1e5
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mmhdWriteGLB(outPath string, opts mmhdOptions) (mmhdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmhdReport{}, errors.New("gen mesh mechhead: output path is required")
	}

	built, rep, err := mmhdBuild(opts)
	if err != nil {
		return mmhdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmhdReport{}, fmt.Errorf("gen mesh mechhead: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmhdReport{}, fmt.Errorf("gen mesh mechhead: mkdir: %w", err)
	}
	if err := mmhdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmhdReport{}, fmt.Errorf("gen mesh mechhead: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmhdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmechhead-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
