package meshpr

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
	mprtpDefaultStyle  = "gutenberg"
	mprtpDefaultWidth  = 1.40
	mprtpDefaultDepth  = 1.80
	mprtpDefaultHeight = 2.10
	mprtpDefaultPress  = 0.25
	mprtpDefaultSheets = 12
	mprtpDefaultSeed   = int64(1)
	mprtpMinSheets     = 0
	mprtpMaxSheets     = 64
)

var MeshprintingpressCommand = &clikit.Command{
	Name:    "meshprintingpress",
	Summary: "Generate procedural printing press GLBs (gutenberg wooden screw press, albion iron hand press, rotary newspaper press)",
	Define:  mprtpDefine,
}

type mprtpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Press  float64
	Sheets int
	Seed   int64
}

type mprtpReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Press     float64    `json:"press"`
	Sheets    int        `json:"sheets"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprtpResult struct {
	clikit.Result
	mprtpReport
}

func mprtpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		press   float64
		sheets  int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mprtpDefaultStyle, "printing press `style`: gutenberg, albion, or rotary")
	fs.Float64Var(&width, "width", mprtpDefaultWidth, "overall press `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", mprtpDefaultDepth, "overall press `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", mprtpDefaultHeight, "overall press `height` along Y in meters (> 0)")
	fs.Float64Var(&press, "press", mprtpDefaultPress, "platen/lever stroke or cylinder cycle `phase` (0.0..1.0)")
	fs.IntVar(&sheets, "sheets", mprtpDefaultSheets, "number of stacked printed broadsheet `sheets` (0..64)")
	fs.Int64Var(&seed, "seed", mprtpDefaultSeed, "deterministic PRNG `seed` for sheet jitter and type layout")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh printingpress takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh printingpress needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "gutenberg", "albion", "rotary":
		default:
			return clikit.Usagef("-style must be gutenberg, albion, or rotary, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(press) || math.IsInf(press, 0) || press < 0 || press > 1 {
			return clikit.Usagef("-press must be in [0.0, 1.0], got %v", press)
		}
		if sheets < mprtpMinSheets || sheets > mprtpMaxSheets {
			return clikit.Usagef("-sheets must be in [%d, %d], got %d", mprtpMinSheets, mprtpMaxSheets, sheets)
		}

		opts := mprtpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Press:  press,
			Sheets: sheets,
			Seed:   seed,
		}

		rep, err := mprtpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprtpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshprintingpress"},
			mprtpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, press=%.2f, sheets=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Press, rep.Sheets, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ============================================================================
// Deterministic PRNG
// ============================================================================

type mprtpRNG struct {
	state uint64
}

func mprtpNewRNG(seed int64) *mprtpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprtpRNG{state: s}
}

func (r *mprtpRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mprtpRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mprtpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// ============================================================================
// Mesh Builder & Primitives
// ============================================================================

type mprtpVec3 struct {
	x, y, z float64
}

func mprtpV3(x, y, z float64) mprtpVec3 { return mprtpVec3{x, y, z} }

func (v mprtpVec3) add(o mprtpVec3) mprtpVec3 { return mprtpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mprtpVec3) sub(o mprtpVec3) mprtpVec3 { return mprtpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mprtpVec3) mul(s float64) mprtpVec3   { return mprtpVec3{v.x * s, v.y * s, v.z * s} }
func (v mprtpVec3) dot(o mprtpVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mprtpVec3) cross(o mprtpVec3) mprtpVec3 {
	return mprtpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mprtpVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mprtpVec3) norm() mprtpVec3 {
	l := v.length()
	if l < 1e-12 {
		return mprtpVec3{0, 1, 0}
	}
	return mprtpVec3{v.x / l, v.y / l, v.z / l}
}

type mprtpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mprtpSubmesh) addVertex(p, n mprtpVec3, u, v float64) uint32 {
	nn := n.norm()
	id := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (s *mprtpSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mprtpSubmesh) addQuad(p0, p1, p2, p3 mprtpVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVertex(p0, n, u0, v0)
	i1 := s.addVertex(p1, n, u1, v0)
	i2 := s.addVertex(p2, n, u1, v1)
	i3 := s.addVertex(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

// addBox adds an axis-aligned box with center c and half-extents (hx, hy, hz).
func (s *mprtpSubmesh) addBox(cx, cy, cz, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad(mprtpV3(x0, y0, z1), mprtpV3(x1, y0, z1), mprtpV3(x1, y1, z1), mprtpV3(x0, y1, z1), 0, 0, 1, 1)
	// -Z back
	s.addQuad(mprtpV3(x1, y0, z0), mprtpV3(x0, y0, z0), mprtpV3(x0, y1, z0), mprtpV3(x1, y1, z0), 0, 0, 1, 1)
	// +X right
	s.addQuad(mprtpV3(x1, y0, z1), mprtpV3(x1, y0, z0), mprtpV3(x1, y1, z0), mprtpV3(x1, y1, z1), 0, 0, 1, 1)
	// -X left
	s.addQuad(mprtpV3(x0, y0, z0), mprtpV3(x0, y0, z1), mprtpV3(x0, y1, z1), mprtpV3(x0, y1, z0), 0, 0, 1, 1)
	// +Y top
	s.addQuad(mprtpV3(x0, y1, z1), mprtpV3(x1, y1, z1), mprtpV3(x1, y1, z0), mprtpV3(x0, y1, z0), 0, 0, 1, 1)
	// -Y bottom
	s.addQuad(mprtpV3(x0, y0, z0), mprtpV3(x1, y0, z0), mprtpV3(x1, y0, z1), mprtpV3(x0, y0, z1), 0, 0, 1, 1)
}

// addBoxRotatedY adds a box centered at (cx, cy, cz) rotated by yaw around Y.
func (s *mprtpSubmesh) addBoxRotatedY(cx, cy, cz, hx, hy, hz, yaw float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	co, si := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) mprtpVec3 {
		return mprtpV3(cx+lx*co+lz*si, cy+ly, cz-lx*si+lz*co)
	}
	// +Z
	s.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), 0, 0, 1, 1)
	// -Z
	s.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), 0, 0, 1, 1)
	// +X
	s.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), 0, 0, 1, 1)
	// -X
	s.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), 0, 0, 1, 1)
	// +Y
	s.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), 0, 0, 1, 1)
	// -Y
	s.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), 0, 0, 1, 1)
}

// addOrientedBox adds a box along segment a->b with rectangular cross-section (w, h).
func (s *mprtpSubmesh) addOrientedBox(a, b mprtpVec3, w, h float64) {
	dir := b.sub(a)
	l := dir.length()
	if l < 1e-6 {
		return
	}
	fwd := dir.mul(1.0 / l)
	upRef := mprtpV3(0, 1, 0)
	if math.Abs(fwd.dot(upRef)) > 0.95 {
		upRef = mprtpV3(1, 0, 0)
	}
	right := fwd.cross(upRef).norm()
	up := right.cross(fwd).norm()

	hw := right.mul(w * 0.5)
	hh := up.mul(h * 0.5)

	a0 := a.sub(hw).sub(hh)
	a1 := a.add(hw).sub(hh)
	a2 := a.add(hw).add(hh)
	a3 := a.sub(hw).add(hh)

	b0 := b.sub(hw).sub(hh)
	b1 := b.add(hw).sub(hh)
	b2 := b.add(hw).add(hh)
	b3 := b.sub(hw).add(hh)

	// Side faces (outward CCW)
	s.addQuad(a0, b0, b1, a1, 0, 0, 1, 1)
	s.addQuad(a1, b1, b2, a2, 0, 0, 1, 1)
	s.addQuad(a2, b2, b3, a3, 0, 0, 1, 1)
	s.addQuad(a3, b3, b0, a0, 0, 0, 1, 1)
	// End caps
	s.addQuad(a3, a2, a1, a0, 0, 0, 1, 1)
	s.addQuad(b0, b1, b2, b3, 0, 0, 1, 1)
}

// addCylinder adds a capped frustum/cylinder along segment a->b with radii r0 at a and r1 at b.
func (s *mprtpSubmesh) addCylinder(a, b mprtpVec3, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	dir := b.sub(a)
	l := dir.length()
	if l < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	axis := dir.mul(1.0 / l)
	ref := mprtpV3(0, 1, 0)
	if math.Abs(axis.dot(ref)) > 0.95 {
		ref = mprtpV3(1, 0, 0)
	}
	u := axis.cross(ref).norm()
	v := axis.cross(u).norm()

	dr := r0 - r1
	slopeLen := math.Hypot(l, dr)
	cosS := l / slopeLen
	sinS := dr / slopeLen

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		co, si := math.Cos(ang), math.Sin(ang)
		radial := u.mul(co).add(v.mul(si))
		n := radial.mul(cosS).add(axis.mul(sinS)).norm()
		ringA[i] = s.addVertex(a.add(radial.mul(r0)), n, t, 0)
		ringB[i] = s.addVertex(b.add(radial.mul(r1)), n, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ringA[i], ringA[i+1], ringB[i+1])
		s.addTri(ringA[i], ringB[i+1], ringB[i])
	}

	// Bottom cap at a (normal -axis)
	if r0 > 1e-6 {
		na := axis.mul(-1)
		ca := s.addVertex(a, na, 0.5, 0.5)
		capA := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			co, si := math.Cos(ang), math.Sin(ang)
			radial := u.mul(co).add(v.mul(si))
			capA[i] = s.addVertex(a.add(radial.mul(r0)), na, 0.5+0.5*co, 0.5+0.5*si)
		}
		for i := 0; i < segs; i++ {
			s.addTri(ca, capA[i+1], capA[i])
		}
	}
	// Top cap at b (normal +axis)
	if r1 > 1e-6 {
		nb := axis
		cb := s.addVertex(b, nb, 0.5, 0.5)
		capB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			co, si := math.Cos(ang), math.Sin(ang)
			radial := u.mul(co).add(v.mul(si))
			capB[i] = s.addVertex(b.add(radial.mul(r1)), nb, 0.5+0.5*co, 0.5+0.5*si)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cb, capB[i], capB[i+1])
		}
	}
}

// addSphere adds a UV sphere centered at c with radius (rx, ry, rz).
func (s *mprtpSubmesh) addSphere(c mprtpVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)
			nx := sinP * cosT
			ny := cosP
			nz := sinP * sinT
			p := mprtpV3(c.x+nx*rx, c.y+ny*ry, c.z+nz*rz)
			n := mprtpV3(nx/rx, ny/ry, nz/rz).norm()
			row[j] = s.addVertex(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			d := grid[i][j+1]
			e := grid[i+1][j+1]
			if i != 0 {
				s.addTri(a, d, b)
			}
			if i != stacks-1 {
				s.addTri(d, e, b)
			}
		}
	}
}

// addTorus adds a torus centered at c, lying in the plane perpendicular to axis (axis must be unit).
func (s *mprtpSubmesh) addTorus(c, axis mprtpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	ax := axis.norm()
	ref := mprtpV3(0, 1, 0)
	if math.Abs(ax.dot(ref)) > 0.95 {
		ref = mprtpV3(1, 0, 0)
	}
	u := ax.cross(ref).norm()
	v := ax.cross(u).norm()

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		a0 := tu * 2 * math.Pi
		radial := u.mul(math.Cos(a0)).add(v.mul(math.Sin(a0)))
		ringCenter := c.add(radial.mul(majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			a1 := tv * 2 * math.Pi
			n := radial.mul(math.Cos(a1)).add(ax.mul(math.Sin(a1))).norm()
			p := ringCenter.add(n.mul(minorR))
			row[j] = s.addVertex(p, n, tu, tv)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			p00 := grid[i][j]
			p10 := grid[i+1][j]
			p01 := grid[i][j+1]
			p11 := grid[i+1][j+1]
			s.addTri(p00, p10, p11)
			s.addTri(p00, p11, p01)
		}
	}
}

// addSpokedWheel adds a cast-iron spoked flywheel centered at c with rotation axis along X.
func (s *mprtpSubmesh) addSpokedWheel(c mprtpVec3, radius, rimThick, hubR, width float64, spokes int, phase float64) {
	s.addTorus(c, mprtpV3(1, 0, 0), radius, rimThick, 28, 10)
	// Outer flat rim band for industrial flywheel silhouette
	s.addCylinder(mprtpV3(c.x-width*0.5, c.y, c.z), mprtpV3(c.x+width*0.5, c.y, c.z), hubR, hubR, 14)
	for i := 0; i < spokes; i++ {
		ang := phase + float64(i)*2*math.Pi/float64(spokes)
		dy := math.Cos(ang)
		dz := math.Sin(ang)
		p0 := mprtpV3(c.x, c.y+dy*hubR*0.8, c.z+dz*hubR*0.8)
		p1 := mprtpV3(c.x, c.y+dy*(radius-rimThick*0.4), c.z+dz*(radius-rimThick*0.4))
		s.addCylinder(p0, p1, rimThick*0.48, rimThick*0.38, 8)
	}
}

// addThreadedScrew adds a vertical screw spindle with helical thread ridges.
func (s *mprtpSubmesh) addThreadedScrew(cx, cz, y0, y1, coreR, threadR float64, turns int, rotPhase float64) {
	s.addCylinder(mprtpV3(cx, y0, cz), mprtpV3(cx, y1, cz), coreR, coreR, 16)
	if turns < 2 {
		turns = 2
	}
	stepsPerTurn := 12
	totalSteps := turns * stepsPerTurn
	prev := mprtpV3(0, 0, 0)
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := rotPhase + t*float64(turns)*2*math.Pi
		y := y0 + 0.02 + t*(y1-y0-0.04)
		cur := mprtpV3(cx+math.Cos(ang)*coreR, y, cz+math.Sin(ang)*coreR)
		if i > 0 {
			s.addCylinder(prev, cur, threadR, threadR, 6)
		}
		prev = cur
	}
}

// addTypeForm adds a metal chase frame filled with movable lead type rows.
func mprtpAddTypeForm(iron, lead, ink *mprtpSubmesh, cx, yBase, cz, w, d float64, rng *mprtpRNG) {
	frameH := 0.028
	bar := 0.022
	// Outer iron chase frame
	iron.addBox(cx, yBase+frameH*0.5, cz-d*0.5+bar*0.5, w*0.5, frameH*0.5, bar*0.5)
	iron.addBox(cx, yBase+frameH*0.5, cz+d*0.5-bar*0.5, w*0.5, frameH*0.5, bar*0.5)
	iron.addBox(cx-w*0.5+bar*0.5, yBase+frameH*0.5, cz, bar*0.5, frameH*0.5, d*0.5-bar)
	iron.addBox(cx+w*0.5-bar*0.5, yBase+frameH*0.5, cz, bar*0.5, frameH*0.5, d*0.5-bar)
	// Crossbar dividing two columns
	iron.addBox(cx, yBase+frameH*0.5, cz, 0.008, frameH*0.5, d*0.5-bar)

	// Lead type blocks arranged in lines inside both columns
	innerW := w*0.5 - bar - 0.025
	innerD := d - 2*bar - 0.03
	rows := 7
	rowStep := innerD / float64(rows)
	for col := -1; col <= 1; col += 2 {
		colCX := cx + float64(col)*(w*0.25-bar*0.25)
		for r := 0; r < rows; r++ {
			rz := cz - innerD*0.5 + (float64(r)+0.5)*rowStep
			lineW := innerW * rng.rangeF(0.68, 0.96)
			lineH := 0.022
			lead.addBox(colCX, yBase+lineH*0.5, rz, lineW*0.5, lineH*0.5, rowStep*0.32)
			// Thin glossy ink film on top of raised type face
			ink.addBox(colCX, yBase+lineH+0.0015, rz, lineW*0.48, 0.0015, rowStep*0.26)
		}
	}
}

// addSheetStack adds a neat pile of printed broadsheet paper sheets with subtle organic jitter.
func mprtpAddSheetStack(paper, ink *mprtpSubmesh, cx, yBase, cz, w, d float64, count int, rng *mprtpRNG) {
	if count <= 0 {
		return
	}
	sheetThick := 0.0045
	for i := 0; i < count; i++ {
		jx := rng.rangeF(-0.006, 0.006)
		jz := rng.rangeF(-0.006, 0.006)
		yaw := rng.rangeF(-0.035, 0.035)
		yc := yBase + (float64(i)+0.5)*sheetThick
		paper.addBoxRotatedY(cx+jx, yc, cz+jz, w*0.5, sheetThick*0.46, d*0.5, yaw)
		// Printed text columns on the top sheet
		if i == count-1 {
			co, si := math.Cos(yaw), math.Sin(yaw)
			for c := -1; c <= 1; c += 2 {
				lx := float64(c) * w * 0.21
				for ln := -2; ln <= 2; ln++ {
					lz := float64(ln) * d * 0.14
					px := cx + jx + lx*co + lz*si
					pz := cz + jz - lx*si + lz*co
					ink.addBoxRotatedY(px, yc+sheetThick*0.55, pz, w*0.16, 0.0008, d*0.035, yaw)
				}
			}
		}
	}
}

// ============================================================================
// Material Collection
// ============================================================================

type mprtpMeshSet struct {
	oak     *mprtpSubmesh
	iron    *mprtpSubmesh
	brass   *mprtpSubmesh
	steel   *mprtpSubmesh
	lead    *mprtpSubmesh
	ink     *mprtpSubmesh
	paper   *mprtpSubmesh
	leather *mprtpSubmesh
}

func mprtpNewMeshSet() *mprtpMeshSet {
	return &mprtpMeshSet{
		oak:     &mprtpSubmesh{},
		iron:    &mprtpSubmesh{},
		brass:   &mprtpSubmesh{},
		steel:   &mprtpSubmesh{},
		lead:    &mprtpSubmesh{},
		ink:     &mprtpSubmesh{},
		paper:   &mprtpSubmesh{},
		leather: &mprtpSubmesh{},
	}
}

func (m *mprtpMeshSet) all() []*mprtpSubmesh {
	return []*mprtpSubmesh{
		m.oak, m.iron, m.brass, m.steel, m.lead, m.ink, m.paper, m.leather,
	}
}

// ============================================================================
// Style 1: Gutenberg Renaissance Wooden Screw Printing Press
// ============================================================================

func mprtpBuildGutenberg(ms *mprtpMeshSet, opts mprtpOptions, rng *mprtpRNG) {
	// Canonical dimensions before final target dimension fitting:
	// Width ~1.40, Depth ~1.80, Height ~2.10
	press := opts.Press

	// 1. Heavy oak sill feet (left & right timber skids resting on floor y=0)
	cheekX := 0.42
	ms.oak.addBox(-cheekX, 0.07, 0.0, 0.09, 0.07, 0.62)
	ms.oak.addBox(cheekX, 0.07, 0.0, 0.09, 0.07, 0.62)
	// Cross floor ties
	ms.oak.addBox(0, 0.06, -0.46, cheekX+0.04, 0.05, 0.07)
	ms.oak.addBox(0, 0.06, 0.46, cheekX+0.04, 0.05, 0.07)

	// 2. Twin vertical timber cheeks (massive oak posts)
	ms.oak.addBox(-cheekX, 1.05, 0.0, 0.085, 0.94, 0.14)
	ms.oak.addBox(cheekX, 1.05, 0.0, 0.085, 0.94, 0.14)
	// Angled knee braces supporting cheeks on skids
	ms.oak.addOrientedBox(mprtpV3(-cheekX, 0.12, -0.42), mprtpV3(-cheekX, 0.56, -0.10), 0.09, 0.09)
	ms.oak.addOrientedBox(mprtpV3(-cheekX, 0.12, 0.42), mprtpV3(-cheekX, 0.56, 0.10), 0.09, 0.09)
	ms.oak.addOrientedBox(mprtpV3(cheekX, 0.12, -0.42), mprtpV3(cheekX, 0.56, -0.10), 0.09, 0.09)
	ms.oak.addOrientedBox(mprtpV3(cheekX, 0.12, 0.42), mprtpV3(cheekX, 0.56, 0.10), 0.09, 0.09)

	// 3. Winter beam (lower bed support), Till (guide shelf), Head beam, and Cap
	ms.oak.addBox(0, 0.72, 0.0, cheekX+0.12, 0.08, 0.18) // winter
	ms.oak.addBox(0, 1.38, 0.0, cheekX+0.04, 0.04, 0.14) // till shelf
	ms.oak.addBox(0, 1.78, 0.0, cheekX+0.16, 0.11, 0.18) // head beam
	ms.oak.addBox(0, 2.02, 0.0, cheekX+0.18, 0.06, 0.16) // cap beam
	// Iron reinforcement bolts & straps on cheeks/head
	for _, sx := range []float64{-cheekX, cheekX} {
		ms.iron.addBox(sx, 1.78, 0.15, 0.09, 0.05, 0.015)
		ms.iron.addBox(sx, 1.78, -0.15, 0.09, 0.05, 0.015)
		ms.brass.addCylinder(mprtpV3(sx, 1.89, 0), mprtpV3(sx, 2.06, 0), 0.022, 0.022, 10)
	}

	// 4. Extended rail carriage ("ribs" & wooden forestay) projecting forward (+Z)
	railLen := 1.45
	railZ0 := -0.35
	railZ1 := railZ0 + railLen
	railMidZ := 0.5 * (railZ0 + railZ1)
	// Timber carriage rails
	ms.oak.addBox(-0.22, 0.82, railMidZ, 0.045, 0.045, railLen*0.5)
	ms.oak.addBox(0.22, 0.82, railMidZ, 0.045, 0.045, railLen*0.5)
	// Polished steel slide strips on top of rails
	ms.steel.addBox(-0.22, 0.872, railMidZ, 0.022, 0.008, railLen*0.5)
	ms.steel.addBox(0.22, 0.872, railMidZ, 0.022, 0.008, railLen*0.5)
	// Front forestay legs under extended rails
	ms.oak.addBox(-0.24, 0.41, railZ1-0.08, 0.05, 0.41, 0.05)
	ms.oak.addBox(0.24, 0.41, railZ1-0.08, 0.05, 0.41, 0.05)
	ms.oak.addBox(0.0, 0.24, railZ1-0.08, 0.28, 0.04, 0.04)

	// Rounce crank under carriage
	rounceZ := 0.48
	ms.steel.addCylinder(mprtpV3(-0.30, 0.72, rounceZ), mprtpV3(0.36, 0.72, rounceZ), 0.016, 0.016, 10)
	ms.oak.addCylinder(mprtpV3(-0.12, 0.72, rounceZ), mprtpV3(0.12, 0.72, rounceZ), 0.052, 0.052, 12)
	// Crank arm & wooden handle on right side (+X)
	crankAng := press * 1.4 * math.Pi
	cy := 0.72 + math.Sin(crankAng)*0.16
	cz := rounceZ + math.Cos(crankAng)*0.16
	ms.iron.addOrientedBox(mprtpV3(0.36, 0.72, rounceZ), mprtpV3(0.36, cy, cz), 0.024, 0.024)
	ms.oak.addCylinder(mprtpV3(0.36, cy, cz), mprtpV3(0.49, cy, cz), 0.020, 0.016, 10)

	// 5. Sliding coffin bed with stone/iron bed and lead type chase
	// At press=0 bed is rolled forward (+Z) for inking; at press=1 bed is under the platen (z=0).
	coffinZ := (1.0 - press) * 0.46
	coffinY := 0.88
	coffinW, coffinD := 0.56, 0.64
	ms.oak.addBox(0, coffinY+0.035, coffinZ, coffinW*0.5, 0.035, coffinD*0.5)
	ms.steel.addBox(0, coffinY+0.078, coffinZ, coffinW*0.44, 0.010, coffinD*0.44)
	mprtpAddTypeForm(ms.iron, ms.lead, ms.ink, 0, coffinY+0.088, coffinZ, coffinW*0.74, coffinD*0.74, rng)

	// 6. Hinged Tympan & Frisket frame attached to front edge of coffin
	// Open when press=0 (angled up ~58 deg), folded nearly flat when press=1
	tympanAngle := (1.0 - press) * 1.02
	hingeZ := coffinZ + coffinD*0.5
	hingeY := coffinY + 0.09
	tLen := 0.54
	tEndY := hingeY + math.Sin(tympanAngle)*tLen
	tEndZ := hingeZ + math.Cos(tympanAngle)*tLen
	// Tympan wooden frame rails
	ms.oak.addOrientedBox(mprtpV3(-0.24, hingeY, hingeZ), mprtpV3(-0.24, tEndY, tEndZ), 0.022, 0.022)
	ms.oak.addOrientedBox(mprtpV3(0.24, hingeY, hingeZ), mprtpV3(0.24, tEndY, tEndZ), 0.022, 0.022)
	ms.oak.addOrientedBox(mprtpV3(-0.25, tEndY, tEndZ), mprtpV3(0.25, tEndY, tEndZ), 0.022, 0.022)
	// Tympan parchment sheet stretched across frame
	p0 := mprtpV3(-0.22, hingeY+0.005, hingeZ)
	p1 := mprtpV3(0.22, hingeY+0.005, hingeZ)
	p2 := mprtpV3(0.22, tEndY+0.005, tEndZ)
	p3 := mprtpV3(-0.22, tEndY+0.005, tEndZ)
	ms.paper.addQuad(p0, p1, p2, p3, 0, 0, 1, 1)
	ms.paper.addQuad(p3, p2, p1, p0, 0, 0, 1, 1)

	// 7. Central threaded brass spindle, wooden hose, platen, and pulling bar
	stroke := press * 0.16
	platenY := 1.18 - stroke
	// Threaded brass screw from head beam down through till
	ms.brass.addThreadedScrew(0, 0, 1.32-stroke*0.5, 1.88, 0.048, 0.012, 9, press*math.Pi*1.5)
	// Brass nut collar under head beam
	ms.brass.addCylinder(mprtpV3(0, 1.63, 0), mprtpV3(0, 1.72, 0), 0.085, 0.085, 14)
	// Wooden hose box guiding spindle between till and platen
	ms.oak.addBox(0, platenY+0.16, 0, 0.075, 0.12, 0.075)
	// Polished steel platen plate with iron ribs
	ms.steel.addBox(0, platenY, 0, 0.25, 0.024, 0.28)
	ms.iron.addBox(0, platenY+0.032, 0, 0.22, 0.014, 0.04)
	ms.iron.addBox(0, platenY+0.032, 0, 0.04, 0.014, 0.24)

	// Pulling bar ("devil's tail") fixed into spindle below till
	barY := 1.46 - stroke*0.5
	barYaw := 0.85 - press*1.45 // swings from right-forward across to left-front
	barLen := 0.72
	barTip := mprtpV3(math.Sin(barYaw)*barLen, barY-0.06, math.Cos(barYaw)*barLen)
	ms.iron.addCylinder(mprtpV3(0, barY, 0), barTip, 0.020, 0.015, 10)
	// Turned oak grip at the end of pulling bar
	gripEnd := barTip.add(barTip.sub(mprtpV3(0, barY, 0)).norm().mul(0.22))
	ms.oak.addCylinder(barTip, gripEnd, 0.028, 0.022, 12)
	ms.brass.addSphere(gripEnd, 0.028, 0.028, 0.028, 8, 10)

	// 8. Side inking block with pair of leather ink balls (dabbers)
	inkTableX := -0.58
	inkTableZ := 0.42
	ms.oak.addBox(inkTableX, 0.40, inkTableZ, 0.16, 0.40, 0.18)
	ms.iron.addBox(inkTableX, 0.81, inkTableZ, 0.14, 0.012, 0.16)
	ms.ink.addBox(inkTableX, 0.824, inkTableZ, 0.12, 0.004, 0.13)
	// Pair of mushroom-shaped ink balls resting on the ink block
	for bi, dz := range []float64{-0.06, 0.07} {
		bx := inkTableX + float64(bi)*0.04 - 0.02
		bz := inkTableZ + dz
		ms.ink.addSphere(mprtpV3(bx, 0.865, bz), 0.052, 0.038, 0.052, 10, 12)
		ms.leather.addCylinder(mprtpV3(bx, 0.89, bz), mprtpV3(bx, 0.92, bz), 0.045, 0.022, 10)
		ms.oak.addCylinder(mprtpV3(bx, 0.92, bz), mprtpV3(bx, 1.04, bz), 0.016, 0.020, 10)
	}

	// 9. Side paper horse / bench with stacked printed broadsheets
	if opts.Sheets > 0 {
		benchX := 0.58
		benchZ := 0.42
		ms.oak.addBox(benchX, 0.36, benchZ, 0.18, 0.025, 0.24)
		for _, lx := range []float64{-0.14, 0.14} {
			for _, lz := range []float64{-0.19, 0.19} {
				ms.oak.addBox(benchX+lx, 0.18, benchZ+lz, 0.024, 0.18, 0.024)
			}
		}
		mprtpAddSheetStack(ms.paper, ms.ink, benchX, 0.386, benchZ, 0.30, 0.40, opts.Sheets, rng)
	}
}

// ============================================================================
// Style 2: Victorian Cast-Iron Albion Toggle-Lever Hand Press
// ============================================================================

func mprtpBuildAlbion(ms *mprtpMeshSet, opts mprtpOptions, rng *mprtpRNG) {
	press := opts.Press

	// 1. Cast-iron flared pedestal feet & base stretcher
	ms.iron.addBox(-0.36, 0.06, 0.0, 0.09, 0.06, 0.46)
	ms.iron.addBox(0.36, 0.06, 0.0, 0.09, 0.06, 0.46)
	ms.iron.addBox(0, 0.09, 0.0, 0.36, 0.05, 0.12)
	// Decorative curved cast-iron legs rising to bed support
	ms.iron.addOrientedBox(mprtpV3(-0.36, 0.08, -0.26), mprtpV3(-0.34, 0.78, -0.06), 0.11, 0.11)
	ms.iron.addOrientedBox(mprtpV3(-0.36, 0.08, 0.26), mprtpV3(-0.34, 0.78, 0.06), 0.11, 0.11)
	ms.iron.addOrientedBox(mprtpV3(0.36, 0.08, -0.26), mprtpV3(0.34, 0.78, -0.06), 0.11, 0.11)
	ms.iron.addOrientedBox(mprtpV3(0.36, 0.08, 0.26), mprtpV3(0.34, 0.78, 0.06), 0.11, 0.11)

	// 2. Iconic ornate curved cast-iron "staple" arch frame
	// Built as a smooth segmented arch rising from y=0.76 at x=±0.38 to crown y=1.82 at x=0
	archSegs := 18
	prevL := mprtpV3(-0.38, 0.76, 0)
	for i := 1; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		ang := math.Pi * (1.0 - t) // pi -> 0
		x := math.Cos(ang) * 0.38
		y := 0.76 + math.Sin(ang)*0.96 + 0.12*math.Sin(ang)*math.Sin(ang)
		cur := mprtpV3(x, y, 0)
		// Slightly thicker near the crown
		w := 0.11 + 0.04*math.Sin(ang)
		ms.iron.addOrientedBox(prevL, cur, w, 0.14)
		prevL = cur
	}
	// Heavy cast-iron bolster crossbeam under bed
	ms.iron.addBox(0, 0.74, 0, 0.44, 0.07, 0.22)

	// 3. Turned brass finial crown & return spring cylinder on top of staple
	ms.brass.addCylinder(mprtpV3(0, 1.84, 0), mprtpV3(0, 1.98, 0), 0.068, 0.056, 16)
	ms.brass.addTorus(mprtpV3(0, 1.98, 0), mprtpV3(0, 1, 0), 0.056, 0.016, 16, 8)
	ms.brass.addCylinder(mprtpV3(0, 1.99, 0), mprtpV3(0, 2.08, 0), 0.042, 0.016, 14)
	ms.brass.addSphere(mprtpV3(0, 2.11, 0), 0.032, 0.036, 0.032, 10, 12)
	// Brass manufacturer nameplate on front of staple arch
	ms.brass.addBox(0, 1.66, 0.082, 0.16, 0.045, 0.010)

	// 4. Polished steel carriage rails extending forward (+Z) with ornate iron trestle leg
	railZ0, railZ1 := -0.34, 1.18
	railMidZ := 0.5 * (railZ0 + railZ1)
	railLen := railZ1 - railZ0
	ms.iron.addBox(-0.23, 0.81, railMidZ, 0.035, 0.04, railLen*0.5)
	ms.iron.addBox(0.23, 0.81, railMidZ, 0.035, 0.04, railLen*0.5)
	ms.steel.addBox(-0.23, 0.858, railMidZ, 0.018, 0.008, railLen*0.5)
	ms.steel.addBox(0.23, 0.858, railMidZ, 0.018, 0.008, railLen*0.5)
	// Front cast-iron trestle support
	ms.iron.addCylinder(mprtpV3(0, 0.0, railZ1-0.08), mprtpV3(0, 0.80, railZ1-0.08), 0.055, 0.036, 12)
	ms.iron.addBox(0, 0.04, railZ1-0.08, 0.24, 0.04, 0.09)
	ms.iron.addBox(0, 0.78, railZ1-0.08, 0.26, 0.035, 0.05)

	// Rounce wheel & crank under rails
	rounceZ := 0.52
	ms.steel.addCylinder(mprtpV3(-0.28, 0.70, rounceZ), mprtpV3(0.34, 0.70, rounceZ), 0.015, 0.015, 10)
	ms.iron.addCylinder(mprtpV3(-0.08, 0.70, rounceZ), mprtpV3(0.08, 0.70, rounceZ), 0.06, 0.06, 14)
	rAng := press * 1.6 * math.Pi
	ms.iron.addOrientedBox(mprtpV3(0.34, 0.70, rounceZ), mprtpV3(0.34, 0.70+math.Sin(rAng)*0.15, rounceZ+math.Cos(rAng)*0.15), 0.022, 0.022)
	ms.brass.addCylinder(
		mprtpV3(0.34, 0.70+math.Sin(rAng)*0.15, rounceZ+math.Cos(rAng)*0.15),
		mprtpV3(0.45, 0.70+math.Sin(rAng)*0.15, rounceZ+math.Cos(rAng)*0.15),
		0.018, 0.016, 10,
	)

	// 5. Sliding iron bed & lead type chase
	bedZ := (1.0 - press) * 0.50
	bedY := 0.865
	bedW, bedD := 0.52, 0.62
	ms.iron.addBox(0, bedY+0.025, bedZ, bedW*0.5, 0.025, bedD*0.5)
	ms.steel.addBox(0, bedY+0.056, bedZ, bedW*0.46, 0.008, bedD*0.46)
	mprtpAddTypeForm(ms.iron, ms.lead, ms.ink, 0, bedY+0.064, bedZ, bedW*0.76, bedD*0.76, rng)

	// Hinged iron tympan frame
	tympAng := (1.0 - press) * 0.95
	hZ := bedZ + bedD*0.5
	hY := bedY + 0.065
	tLen := 0.52
	tEndY := hY + math.Sin(tympAng)*tLen
	tEndZ := hZ + math.Cos(tympAng)*tLen
	ms.steel.addOrientedBox(mprtpV3(-0.22, hY, hZ), mprtpV3(-0.22, tEndY, tEndZ), 0.016, 0.016)
	ms.steel.addOrientedBox(mprtpV3(0.22, hY, hZ), mprtpV3(0.22, tEndY, tEndZ), 0.016, 0.016)
	ms.steel.addOrientedBox(mprtpV3(-0.23, tEndY, tEndZ), mprtpV3(0.23, tEndY, tEndZ), 0.016, 0.016)
	ms.paper.addQuad(
		mprtpV3(0.20, hY+0.004, hZ), mprtpV3(-0.20, hY+0.004, hZ),
		mprtpV3(-0.20, tEndY+0.004, tEndZ), mprtpV3(0.20, tEndY+0.004, tEndZ),
		1, 0, 0, 1,
	)

	// 6. Toggle-joint chill, piston, platen, and long pull-handle
	stroke := press * 0.14
	platenY := 1.15 - stroke
	// Iron piston guide box
	ms.iron.addBox(0, 1.38, 0, 0.11, 0.12, 0.11)
	// Polished steel piston ram
	ms.steel.addCylinder(mprtpV3(0, platenY+0.05, 0), mprtpV3(0, 1.54-stroke*0.5, 0), 0.036, 0.036, 14)
	// Toggle chill link (angled out when press=0, straight vertical when press=1)
	chillOff := (1.0 - press) * 0.085
	ms.steel.addOrientedBox(mprtpV3(0, 1.78, 0), mprtpV3(chillOff, 1.62, 0.02), 0.04, 0.04)
	ms.steel.addOrientedBox(mprtpV3(chillOff, 1.62, 0.02), mprtpV3(0, 1.48-stroke*0.5, 0), 0.04, 0.04)
	// Cast-iron ribbed platen with polished steel face
	ms.steel.addBox(0, platenY, 0, 0.25, 0.018, 0.29)
	ms.iron.addBox(0, platenY+0.032, 0, 0.23, 0.018, 0.27)
	// Diagonal platen stiffening ribs
	ms.iron.addOrientedBox(mprtpV3(-0.22, platenY+0.04, -0.25), mprtpV3(0.22, platenY+0.04, 0.25), 0.026, 0.034)
	ms.iron.addOrientedBox(mprtpV3(0.22, platenY+0.04, -0.25), mprtpV3(-0.22, platenY+0.04, 0.25), 0.026, 0.034)

	// Curved Victorian pull-bar lever with brass counterweight ball
	barPivot := mprtpV3(0.32, 1.54, 0.08)
	barYaw := 0.95 - press*1.45
	barEnd := mprtpV3(barPivot.x+math.Sin(barYaw)*0.68, barPivot.y-0.14, barPivot.z+math.Cos(barYaw)*0.68)
	ms.iron.addCylinder(mprtpV3(chillOff, 1.62, 0.02), barPivot, 0.020, 0.020, 10)
	ms.iron.addCylinder(barPivot, barEnd, 0.022, 0.016, 10)
	ms.oak.addCylinder(barEnd, barEnd.add(barEnd.sub(barPivot).norm().mul(0.20)), 0.026, 0.020, 10)
	// Brass counterweight sphere on opposite end of lever
	cwPos := barPivot.sub(barEnd.sub(barPivot).norm().mul(0.18))
	ms.iron.addCylinder(barPivot, cwPos, 0.016, 0.016, 8)
	ms.brass.addSphere(cwPos, 0.055, 0.055, 0.055, 10, 12)

	// 7. Side cast-iron ink slab table with hand brayer roller
	slabX, slabZ := -0.56, 0.36
	ms.iron.addCylinder(mprtpV3(slabX, 0.0, slabZ), mprtpV3(slabX, 0.78, slabZ), 0.042, 0.032, 12)
	ms.iron.addBox(slabX, 0.03, slabZ, 0.16, 0.03, 0.16)
	ms.iron.addBox(slabX, 0.80, slabZ, 0.17, 0.02, 0.20)
	ms.ink.addBox(slabX, 0.822, slabZ, 0.15, 0.004, 0.18)
	// Hand ink brayer roller resting on slab
	ms.ink.addCylinder(mprtpV3(slabX-0.09, 0.855, slabZ+0.04), mprtpV3(slabX+0.09, 0.855, slabZ+0.04), 0.026, 0.026, 12)
	ms.iron.addOrientedBox(mprtpV3(slabX-0.10, 0.855, slabZ+0.04), mprtpV3(slabX, 0.88, slabZ-0.06), 0.010, 0.010)
	ms.iron.addOrientedBox(mprtpV3(slabX+0.10, 0.855, slabZ+0.04), mprtpV3(slabX, 0.88, slabZ-0.06), 0.010, 0.010)
	ms.oak.addCylinder(mprtpV3(slabX, 0.88, slabZ-0.06), mprtpV3(slabX, 0.89, slabZ-0.18), 0.015, 0.017, 10)

	// 8. Side printed sheet stack stand
	if opts.Sheets > 0 {
		stX, stZ := 0.56, 0.36
		ms.oak.addBox(stX, 0.38, stZ, 0.18, 0.022, 0.24)
		ms.iron.addCylinder(mprtpV3(stX, 0.0, stZ), mprtpV3(stX, 0.37, stZ), 0.04, 0.03, 12)
		ms.iron.addBox(stX, 0.03, stZ, 0.16, 0.03, 0.16)
		mprtpAddSheetStack(ms.paper, ms.ink, stX, 0.402, stZ, 0.30, 0.40, opts.Sheets, rng)
	}
}

// ============================================================================
// Style 3: Early-Industrial Rotary Cylinder Newspaper Press
// ============================================================================

func mprtpBuildRotary(ms *mprtpMeshSet, opts mprtpOptions, rng *mprtpRNG) {
	press := opts.Press
	wheelPhase := press * 2 * math.Pi

	// 1. Heavy cast-iron side cheek frames & floor base plinths
	sideX := 0.48
	for _, sx := range []float64{-sideX, sideX} {
		// Floor rail
		ms.iron.addBox(sx, 0.06, 0.0, 0.07, 0.06, 0.78)
		// Front & rear vertical cast-iron standards
		ms.iron.addBox(sx, 0.76, -0.42, 0.06, 0.66, 0.09)
		ms.iron.addBox(sx, 0.76, 0.42, 0.06, 0.66, 0.09)
		// Central bearing arch frame
		ms.iron.addBox(sx, 0.72, 0.0, 0.055, 0.58, 0.34)
		// Top arched crown rail
		ms.iron.addBox(sx, 1.38, 0.0, 0.06, 0.07, 0.52)
		// Brass oil cups atop bearing caps
		ms.brass.addCylinder(mprtpV3(sx, 1.45, -0.22), mprtpV3(sx, 1.54, -0.22), 0.022, 0.028, 10)
		ms.brass.addCylinder(mprtpV3(sx, 1.45, 0.22), mprtpV3(sx, 1.54, 0.22), 0.022, 0.028, 10)
	}
	// Heavy cross-tie rods between side frames
	for _, tz := range []float64{-0.64, 0.0, 0.64} {
		ms.iron.addCylinder(mprtpV3(-sideX, 0.18, tz), mprtpV3(sideX, 0.18, tz), 0.030, 0.030, 10)
	}
	ms.iron.addCylinder(mprtpV3(-sideX, 1.38, -0.44), mprtpV3(sideX, 1.38, -0.44), 0.026, 0.026, 10)
	ms.iron.addCylinder(mprtpV3(-sideX, 1.38, 0.44), mprtpV3(sideX, 1.38, 0.44), 0.026, 0.026, 10)

	// 2. Twin spoked cast-iron flywheels on left & right shafts
	ms.iron.addSpokedWheel(mprtpV3(-sideX-0.11, 0.62, 0.12), 0.44, 0.042, 0.085, 0.08, 6, wheelPhase)
	ms.iron.addSpokedWheel(mprtpV3(sideX+0.11, 0.62, 0.12), 0.36, 0.036, 0.075, 0.07, 6, -wheelPhase)
	// Brass drive hub caps
	ms.brass.addCylinder(mprtpV3(-sideX-0.17, 0.62, 0.12), mprtpV3(-sideX-0.14, 0.62, 0.12), 0.045, 0.045, 12)
	ms.brass.addCylinder(mprtpV3(sideX+0.14, 0.62, 0.12), mprtpV3(sideX+0.17, 0.62, 0.12), 0.045, 0.045, 12)
	// Main drive shaft through both flywheels
	ms.steel.addCylinder(mprtpV3(-sideX-0.16, 0.62, 0.12), mprtpV3(sideX+0.16, 0.62, 0.12), 0.034, 0.034, 14)

	// 3. Large polished steel impression cylinder & curved lead stereo-plate drum
	// Lower impression cylinder
	ms.steel.addCylinder(mprtpV3(-sideX+0.06, 0.74, -0.06), mprtpV3(sideX-0.06, 0.74, -0.06), 0.22, 0.22, 24)
	// Upper plate cylinder wrapped in curved lead stereo plates
	plateY, plateZ := 1.14, 0.06
	ms.lead.addCylinder(mprtpV3(-sideX+0.07, plateY, plateZ), mprtpV3(sideX-0.07, plateY, plateZ), 0.19, 0.19, 24)
	// Raised inked type bands rotating with wheelPhase
	for b := 0; b < 4; b++ {
		ang := wheelPhase + float64(b)*0.5*math.Pi
		by := plateY + math.Sin(ang)*0.192
		bz := plateZ + math.Cos(ang)*0.192
		ms.ink.addBox(0, by, bz, sideX-0.14, 0.012, 0.018)
	}

	// 4. Ink roller drum stack & ink fountain perched at top
	inkRollers := [][3]float64{
		{1.42, 0.08, 0.075},
		{1.56, -0.02, 0.068},
		{1.68, 0.06, 0.060},
		{1.46, -0.14, 0.055},
	}
	for _, ir := range inkRollers {
		ms.ink.addCylinder(mprtpV3(-sideX+0.08, ir[0], ir[1]), mprtpV3(sideX-0.08, ir[0], ir[1]), ir[2], ir[2], 16)
		ms.steel.addCylinder(mprtpV3(-sideX-0.02, ir[0], ir[1]), mprtpV3(sideX+0.02, ir[0], ir[1]), 0.018, 0.018, 10)
	}
	// Upper ink fountain trough & side brackets
	ms.iron.addBox(0, 1.82, 0.04, sideX-0.06, 0.055, 0.11)
	ms.ink.addBox(0, 1.86, 0.04, sideX-0.10, 0.022, 0.085)
	for _, sx := range []float64{-sideX + 0.04, sideX - 0.04} {
		ms.iron.addBox(sx, 1.62, 0.02, 0.035, 0.24, 0.14)
	}
	// Brass pressure gauge mounted on front right frame
	ms.brass.addCylinder(mprtpV3(sideX, 1.24, 0.46), mprtpV3(sideX, 1.24, 0.51), 0.065, 0.065, 16)
	ms.paper.addCylinder(mprtpV3(sideX, 1.24, 0.505), mprtpV3(sideX, 1.24, 0.514), 0.052, 0.052, 16)

	// 5. Rear paper roll spool ("web reel") & oak feed board (-Z side)
	spoolY, spoolZ := 0.52, -0.68
	ms.steel.addCylinder(mprtpV3(-sideX-0.04, spoolY, spoolZ), mprtpV3(sideX+0.04, spoolY, spoolZ), 0.024, 0.024, 12)
	ms.paper.addCylinder(mprtpV3(-sideX+0.08, spoolY, spoolZ), mprtpV3(sideX-0.08, spoolY, spoolZ), 0.24, 0.24, 24)
	// Paper web ribbon feeding from spool up into impression cylinder
	ms.paper.addQuad(
		mprtpV3(sideX-0.09, spoolY+0.20, spoolZ+0.12),
		mprtpV3(-sideX+0.09, spoolY+0.20, spoolZ+0.12),
		mprtpV3(-sideX+0.09, 0.88, -0.22),
		mprtpV3(sideX-0.09, 0.88, -0.22),
		1, 0, 0, 1,
	)
	// Upper inclined oak feed table
	ms.oak.addOrientedBox(mprtpV3(0, 1.18, -0.82), mprtpV3(0, 0.96, -0.28), sideX*1.72, 0.035)
	// Support struts for feed table
	ms.iron.addOrientedBox(mprtpV3(-sideX+0.06, 0.72, -0.44), mprtpV3(-sideX+0.06, 1.14, -0.76), 0.03, 0.03)
	ms.iron.addOrientedBox(mprtpV3(sideX-0.06, 0.72, -0.44), mprtpV3(sideX-0.06, 1.14, -0.76), 0.03, 0.03)

	// 6. Front oak delivery table & oscillating fly-frame jogger (+Z side)
	delivZ := 0.72
	delivY := 0.56
	ms.oak.addBox(0, delivY, delivZ, sideX-0.04, 0.03, 0.30)
	// Iron support legs under delivery table
	ms.iron.addBox(-sideX+0.08, delivY*0.5, delivZ+0.22, 0.035, delivY*0.5, 0.035)
	ms.iron.addBox(sideX-0.08, delivY*0.5, delivZ+0.22, 0.035, delivY*0.5, 0.035)
	// Oscillating wooden fly fingers driven by press phase
	flyAng := 0.25 + 0.55*math.Sin(wheelPhase)
	for fi := -2; fi <= 2; fi++ {
		fx := float64(fi) * 0.14
		pStart := mprtpV3(fx, 0.76, 0.42)
		pEnd := mprtpV3(fx, 0.76+math.Sin(flyAng)*0.36, 0.42+math.Cos(flyAng)*0.36)
		ms.oak.addOrientedBox(pStart, pEnd, 0.016, 0.012)
	}

	// Stacked freshly printed newspaper broadsheets on delivery table
	if opts.Sheets > 0 {
		mprtpAddSheetStack(ms.paper, ms.ink, 0, delivY+0.032, delivZ+0.02, 0.56, 0.42, opts.Sheets, rng)
	}
}

// ============================================================================
// Scene Assembly & Normalization
// ============================================================================

func mprtpBuildScene(opts mprtpOptions) (*scenemodel.Built, mprtpReport, error) {
	ms := mprtpNewMeshSet()
	rng := mprtpNewRNG(opts.Seed)

	switch opts.Style {
	case "gutenberg":
		mprtpBuildGutenberg(ms, opts, rng)
	case "albion":
		mprtpBuildAlbion(ms, opts, rng)
	case "rotary":
		mprtpBuildRotary(ms, opts, rng)
	default:
		return nil, mprtpReport{}, fmt.Errorf("gen mesh printingpress: unsupported style %q", opts.Style)
	}

	// Compute current raw bounds
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	// Scale to requested (Width, Height, Depth), center X/Z, and ground minY = 0.
	spanX := rawMax[0] - rawMin[0]
	spanY := rawMax[1] - rawMin[1]
	spanZ := rawMax[2] - rawMin[2]
	if spanX > 1e-6 && spanY > 1e-6 && spanZ > 1e-6 {
		sx := opts.Width / spanX
		sy := opts.Height / spanY
		sz := opts.Depth / spanZ
		cx := 0.5 * (rawMin[0] + rawMax[0])
		cz := 0.5 * (rawMin[2] + rawMax[2])
		minY := rawMin[1]

		invSX := 1.0 / sx
		invSY := 1.0 / sy
		invSZ := 1.0 / sz

		for _, sub := range ms.all() {
			for i := range sub.positions {
				p := sub.positions[i]
				sub.positions[i] = math3d.Vec3{
					X: float32((float64(p.X) - cx) * sx),
					Y: float32((float64(p.Y) - minY) * sy),
					Z: float32((float64(p.Z) - cz) * sz),
				}
				n := sub.normals[i]
				nx := float64(n.X) * invSX
				ny := float64(n.Y) * invSY
				nz := float64(n.Z) * invSZ
				l := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if l > 1e-12 {
					sub.normals[i] = math3d.Vec3{
						X: float32(nx / l),
						Y: float32(ny / l),
						Z: float32(nz / l),
					}
				} else {
					sub.normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
				}
			}
		}
	}

	oakMat := scenemodel.Material{
		Name:      "seasoned_oak",
		BaseColor: math3d.Vec4{X: 0.42, Y: 0.26, Z: 0.14, W: 1},
		Roughness: 0.72,
		Metallic:  0.0,
	}
	ironMat := scenemodel.Material{
		Name:      "cast_iron",
		BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
		Roughness: 0.62,
		Metallic:  0.78,
	}
	brassMat := scenemodel.Material{
		Name:      "turned_brass",
		BaseColor: math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.24, W: 1},
		Roughness: 0.26,
		Metallic:  0.88,
	}
	steelMat := scenemodel.Material{
		Name:      "polished_steel",
		BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1},
		Roughness: 0.22,
		Metallic:  0.90,
	}
	leadMat := scenemodel.Material{
		Name:      "lead_type",
		BaseColor: math3d.Vec4{X: 0.36, Y: 0.38, Z: 0.42, W: 1},
		Roughness: 0.48,
		Metallic:  0.82,
	}
	inkMat := scenemodel.Material{
		Name:      "gloss_ink",
		BaseColor: math3d.Vec4{X: 0.04, Y: 0.04, Z: 0.05, W: 1},
		Roughness: 0.14,
		Metallic:  0.05,
	}
	paperMat := scenemodel.Material{
		Name:        "broadsheet_paper",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.93, Y: 0.89, Z: 0.79, W: 1},
		Roughness:   0.84,
		Metallic:    0.0,
	}
	leatherMat := scenemodel.Material{
		Name:      "dark_leather",
		BaseColor: math3d.Vec4{X: 0.24, Y: 0.13, Z: 0.08, W: 1},
		Roughness: 0.66,
		Metallic:  0.0,
	}

	type mprtpSpec struct {
		sub *mprtpSubmesh
		mat scenemodel.Material
	}
	specs := []mprtpSpec{
		{ms.oak, oakMat},
		{ms.iron, ironMat},
		{ms.brass, brassMat},
		{ms.steel, steelMat},
		{ms.lead, leadMat},
		{ms.ink, inkMat},
		{ms.paper, paperMat},
		{ms.leather, leatherMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("printingpress")
	if err := root.AddChild(node); err != nil {
		return nil, mprtpReport{}, fmt.Errorf("gen mesh printingpress: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"printingpress": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "printingpress",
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

	rep := mprtpReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Press:     opts.Press,
		Sheets:    opts.Sheets,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mprtpCleanVec3(bMin),
		BoundsMax: mprtpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mprtpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mprtpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshprintingpress-*.tmp")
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

func mprtpWriteGLB(outPath string, opts mprtpOptions) (mprtpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mprtpReport{}, errors.New("gen mesh printingpress: output path is required")
	}

	built, rep, err := mprtpBuildScene(opts)
	if err != nil {
		return mprtpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mprtpReport{}, fmt.Errorf("gen mesh printingpress: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mprtpReport{}, fmt.Errorf("gen mesh printingpress: mkdir: %w", err)
	}
	if err := mprtpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mprtpReport{}, fmt.Errorf("gen mesh printingpress: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
