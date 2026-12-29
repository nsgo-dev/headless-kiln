package meshpi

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mrplDefaultStyle  = "classical"
	mrplDefaultWidth  = 1.2
	mrplDefaultDepth  = 1.2
	mrplDefaultHeight = 3.8
	mrplDefaultBreak  = 0.58
	mrplDefaultFlutes = 16
	mrplDefaultSeed   = int64(1)
)

// mrplCommand builds the ruined-classical, ruined-dungeon and ruined-egyptian styles of kiln gen mesh pillar, the models kiln gen mesh ruinedpillar made before it was merged into pillar.
var mrplCommand = &clikit.Command{
	Name:   "meshpillar",
	Define: mrplDefine,
}

type mrplOptions struct {
	Style  string  `json:"style"`
	Width  float64 `json:"width"`
	Depth  float64 `json:"depth"`
	Height float64 `json:"height"`
	Break  float64 `json:"break"`
	Flutes int     `json:"flutes"`
	Seed   int64   `json:"seed"`
}

type mrplReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Break     float64    `json:"break"`
	Flutes    int        `json:"flutes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrplResult struct {
	clikit.Result
	mrplReport
}

func mrplDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		brk     float64
		flutes  int
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrplDefaultStyle, "ruined pillar `style`: classical, dungeon, or egyptian")
	fs.Float64Var(&width, "width", mrplDefaultWidth, "plinth base `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mrplDefaultDepth, "plinth base `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mrplDefaultHeight, "intact reference column `height` in meters (> 0)")
	fs.Float64Var(&brk, "break", mrplDefaultBreak, "fracture height `ratio` along the shaft (0..1)")
	fs.IntVar(&flutes, "flutes", mrplDefaultFlutes, "shaft `flutes` count for classical columns (0 or 6..32)")
	fs.Int64Var(&seed, "seed", mrplDefaultSeed, "deterministic PRNG `seed` for fracture profile, fallen drums, and rubble")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pillar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pillar needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "classical", "dungeon", "egyptian":
		default:
			return clikit.Usagef("-style must be classical, dungeon, or egyptian, got %q", style)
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
		if math.IsNaN(brk) || math.IsInf(brk, 0) || brk < 0 || brk > 1 {
			return clikit.Usagef("-break must be finite and in [0, 1], got %v", brk)
		}
		if flutes != 0 && (flutes < 6 || flutes > 32) {
			return clikit.Usagef("-flutes must be 0 or in [6, 32], got %d", flutes)
		}

		opts := mrplOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Break:  brk,
			Flutes: flutes,
			Seed:   seed,
		}

		rep, err := mrplWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrplResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpillar"},
			mrplReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, break=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Break,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mrplSlot struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrplMatSet struct {
	marble          *mrplSlot
	marbleFracture  *mrplSlot
	sandstone       *mrplSlot
	sandstoneRelief *mrplSlot
	dungeonAshlar   *mrplSlot
	rubbleStone     *mrplSlot
	mossyIvy        *mrplSlot
	rustedIron      *mrplSlot
	desertSand      *mrplSlot
	order           []*mrplSlot
}

func mrplSRGBChannel(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mrplSRGB(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mrplSRGBChannel(r),
		Y: mrplSRGBChannel(g),
		Z: mrplSRGBChannel(b),
		W: 1.0,
	}
}

func mrplNewMatSet() *mrplMatSet {
	m := &mrplMatSet{
		marble: &mrplSlot{
			name:      "weathered_marble",
			color:     mrplSRGB(0.84, 0.81, 0.75),
			roughness: 0.62,
			metallic:  0.02,
		},
		marbleFracture: &mrplSlot{
			name:      "marble_fracture",
			color:     mrplSRGB(0.89, 0.87, 0.82),
			roughness: 0.78,
			metallic:  0.0,
		},
		sandstone: &mrplSlot{
			name:      "carved_sandstone",
			color:     mrplSRGB(0.79, 0.67, 0.48),
			roughness: 0.76,
			metallic:  0.0,
		},
		sandstoneRelief: &mrplSlot{
			name:      "sandstone_relief",
			color:     mrplSRGB(0.62, 0.50, 0.34),
			roughness: 0.82,
			metallic:  0.0,
		},
		dungeonAshlar: &mrplSlot{
			name:      "dark_dungeon_ashlar",
			color:     mrplSRGB(0.34, 0.35, 0.37),
			roughness: 0.82,
			metallic:  0.04,
		},
		rubbleStone: &mrplSlot{
			name:      "rubble_stone",
			color:     mrplSRGB(0.52, 0.50, 0.47),
			roughness: 0.88,
			metallic:  0.0,
		},
		mossyIvy: &mrplSlot{
			name:      "mossy_ivy",
			color:     mrplSRGB(0.22, 0.36, 0.17),
			roughness: 0.85,
			metallic:  0.0,
		},
		rustedIron: &mrplSlot{
			name:      "rusted_iron",
			color:     mrplSRGB(0.34, 0.21, 0.15),
			roughness: 0.68,
			metallic:  0.72,
		},
		desertSand: &mrplSlot{
			name:      "desert_sand",
			color:     mrplSRGB(0.83, 0.74, 0.56),
			roughness: 0.92,
			metallic:  0.0,
		},
	}
	m.order = []*mrplSlot{
		m.marble,
		m.marbleFracture,
		m.sandstone,
		m.sandstoneRelief,
		m.dungeonAshlar,
		m.rubbleStone,
		m.mossyIvy,
		m.rustedIron,
		m.desertSand,
	}
	return m
}

func (s *mrplSlot) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
	if nl > 1e-12 {
		inv := float32(1.0 / nl)
		n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}
	} else {
		n = math3d.Vec3{Y: 1}
	}
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, n)
	s.uvs = append(s.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (s *mrplSlot) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mrplSlot) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mrplV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mrplAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mrplSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mrplScale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mrplCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mrplNorm(a math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z))
	if l <= 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mrplRotEuler(p math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	return mrplV3(x, y, z)
}

func mrplCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mrplClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// mrplAddBox adds an oriented rectangular prism centered at center with extents (sx, sy, sz)
// and Euler rotation (rx, ry, rz).
func mrplAddBox(s *mrplSlot, center math3d.Vec3, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
		u float64
		w float64
	}
	faces := []face{
		{mrplV3(0, 0, 1), [4]math3d.Vec3{mrplV3(-hx, -hy, hz), mrplV3(hx, -hy, hz), mrplV3(hx, hy, hz), mrplV3(-hx, hy, hz)}, sx, sy},
		{mrplV3(0, 0, -1), [4]math3d.Vec3{mrplV3(hx, -hy, -hz), mrplV3(-hx, -hy, -hz), mrplV3(-hx, hy, -hz), mrplV3(hx, hy, -hz)}, sx, sy},
		{mrplV3(1, 0, 0), [4]math3d.Vec3{mrplV3(hx, -hy, hz), mrplV3(hx, -hy, -hz), mrplV3(hx, hy, -hz), mrplV3(hx, hy, hz)}, sz, sy},
		{mrplV3(-1, 0, 0), [4]math3d.Vec3{mrplV3(-hx, -hy, -hz), mrplV3(-hx, -hy, hz), mrplV3(-hx, hy, hz), mrplV3(-hx, hy, -hz)}, sz, sy},
		{mrplV3(0, 1, 0), [4]math3d.Vec3{mrplV3(-hx, hy, hz), mrplV3(hx, hy, hz), mrplV3(hx, hy, -hz), mrplV3(-hx, hy, -hz)}, sx, sz},
		{mrplV3(0, -1, 0), [4]math3d.Vec3{mrplV3(-hx, -hy, -hz), mrplV3(hx, -hy, -hz), mrplV3(hx, -hy, hz), mrplV3(-hx, -hy, hz)}, sx, sz},
	}
	for _, f := range faces {
		rn := mrplNorm(mrplRotEuler(f.n, rx, ry, rz))
		uvs := [4][2]float32{
			{0, 0},
			{float32(f.u), 0},
			{float32(f.u), float32(f.w)},
			{0, float32(f.w)},
		}
		var idx [4]uint32
		for i := range 4 {
			p := mrplAdd(center, mrplRotEuler(f.v[i], rx, ry, rz))
			idx[i] = s.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

// mrplAddChamferedPlinth adds a vertical rectangular prism with 45-degree chamfered corners
// and optional top bevel from y0 to y1.
func mrplAddChamferedPlinth(s *mrplSlot, cx, cz, y0, y1, w, d, chamfer float64) {
	hw, hd := w*0.5, d*0.5
	c := math.Min(chamfer, math.Min(hw*0.45, hd*0.45))
	if c < 1e-4 {
		mrplAddBox(s, mrplV3(cx, (y0+y1)*0.5, cz), w, y1-y0, d, 0, 0, 0)
		return
	}
	ring := [][2]float64{
		{hw - c, hd},
		{hw, hd - c},
		{hw, -hd + c},
		{hw - c, -hd},
		{-hw + c, -hd},
		{-hw, -hd + c},
		{-hw, hd - c},
		{-hw + c, hd},
	}
	nPts := len(ring)
	h := y1 - y0
	perim := 0.0
	for i := range nPts {
		a := ring[i]
		b := ring[(i+1)%nPts]
		dx, dz := b[0]-a[0], b[1]-a[1]
		segL := math.Hypot(dx, dz)
		// Outward normal for clockwise ring in XZ (Y up): (dz, 0, -dx) normalized
		nx, nz := dz/segL, -dx/segL
		// Verify outward: dot with midpoint (a+b)/2 should be positive
		mx, mz := (a[0]+b[0])*0.5, (a[1]+b[1])*0.5
		if nx*mx+nz*mz < 0 {
			nx, nz = -nx, -nz
		}
		n := mrplV3(nx, 0, nz)
		p0 := mrplV3(cx+a[0], y0, cz+a[1])
		p1 := mrplV3(cx+b[0], y0, cz+b[1])
		p2 := mrplV3(cx+b[0], y1, cz+b[1])
		p3 := mrplV3(cx+a[0], y1, cz+a[1])
		// Ensure CCW winding facing outward
		e1 := mrplSub(p1, p0)
		e2 := mrplSub(p3, p0)
		cr := mrplCross(e1, e2)
		if float64(cr.X*n.X+cr.Y*n.Y+cr.Z*n.Z) < 0 {
			p0, p1 = p1, p0
			p3, p2 = p2, p3
		}
		v0 := s.addVert(p0, n, float32(perim), 0)
		v1 := s.addVert(p1, n, float32(perim+segL), 0)
		v2 := s.addVert(p2, n, float32(perim+segL), float32(h))
		v3 := s.addVert(p3, n, float32(perim), float32(h))
		s.addQuad(v0, v1, v2, v3)
		perim += segL
	}
	// Top cap
	topN := mrplV3(0, 1, 0)
	topC := s.addVert(mrplV3(cx, y1, cz), topN, 0.5, 0.5)
	botN := mrplV3(0, -1, 0)
	botC := s.addVert(mrplV3(cx, y0, cz), botN, 0.5, 0.5)
	for i := range nPts {
		a := ring[i]
		b := ring[(i+1)%nPts]
		pA := mrplV3(cx+a[0], y1, cz+a[1])
		pB := mrplV3(cx+b[0], y1, cz+b[1])
		ta := s.addVert(pA, topN, float32(0.5+a[0]/w), float32(0.5+a[1]/d))
		tb := s.addVert(pB, topN, float32(0.5+b[0]/w), float32(0.5+b[1]/d))
		// Check winding for +Y normal
		e1 := mrplSub(pA, mrplV3(cx, y1, cz))
		e2 := mrplSub(pB, mrplV3(cx, y1, cz))
		if mrplCross(e1, e2).Y >= 0 {
			s.addTri(topC, ta, tb)
		} else {
			s.addTri(topC, tb, ta)
		}

		qA := mrplV3(cx+a[0], y0, cz+a[1])
		qB := mrplV3(cx+b[0], y0, cz+b[1])
		ba := s.addVert(qA, botN, float32(0.5+a[0]/w), float32(0.5+a[1]/d))
		bb := s.addVert(qB, botN, float32(0.5+b[0]/w), float32(0.5+b[1]/d))
		if mrplCross(e1, e2).Y >= 0 {
			s.addTri(botC, bb, ba)
		} else {
			s.addTri(botC, ba, bb)
		}
	}
}

type mrplProfilePt struct {
	r float64
	y float64
}

// mrplAddLathe revolves a vertical profile (r, y) around (cx, cz) with smooth normals.
func mrplAddLathe(s *mrplSlot, cx, cz float64, profile []mrplProfilePt, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	// Compute cumulative V along profile
	vCoord := make([]float64, nProf)
	for i := 1; i < nProf; i++ {
		vCoord[i] = vCoord[i-1] + math.Hypot(profile[i].r-profile[i-1].r, profile[i].y-profile[i-1].y)
	}
	// Profile 2D outward normals (dr, dy) -> (dy, -dr)
	pNorm := make([][2]float64, nProf)
	for i := range nProf {
		var dr, dy float64
		if i == 0 {
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		} else if i == nProf-1 {
			dr = profile[nProf-1].r - profile[nProf-2].r
			dy = profile[nProf-1].y - profile[nProf-2].y
		} else {
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].y - profile[i-1].y
		}
		l := math.Hypot(dr, dy)
		if l < 1e-9 {
			pNorm[i] = [2]float64{1, 0}
		} else {
			pNorm[i] = [2]float64{dy / l, -dr / l}
		}
	}

	grid := make([][]uint32, nProf)
	for i := range nProf {
		grid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + profile[i].r*ct
			py := profile[i].y
			pz := cz + profile[i].r*st
			nx := pNorm[i][0] * ct
			ny := pNorm[i][1]
			nz := pNorm[i][0] * st
			u := float32(float64(j) / float64(segs))
			grid[i][j] = s.addVert(mrplV3(px, py, pz), mrplV3(nx, ny, nz), u, float32(vCoord[i]))
		}
	}

	for i := 0; i < nProf-1; i++ {
		for j := 0; j < segs; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			// theta increases from +X toward +Z, which is clockwise from +Y; so (a, d, c, b) faces outward
			s.addQuad(a, d, c, b)
		}
	}

	if capBottom && profile[0].r > 1e-5 {
		y0 := profile[0].y
		r0 := profile[0].r
		n := mrplV3(0, -1, 0)
		center := s.addVert(mrplV3(cx, y0, cz), n, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			ring[j] = s.addVert(mrplV3(cx+r0*ct, y0, cz+r0*st), n, float32(0.5+0.5*ct), float32(0.5+0.5*st))
		}
		for j := 0; j < segs; j++ {
			s.addTri(center, ring[j], ring[j+1])
		}
	}
	if capTop && profile[nProf-1].r > 1e-5 {
		y1 := profile[nProf-1].y
		r1 := profile[nProf-1].r
		n := mrplV3(0, 1, 0)
		center := s.addVert(mrplV3(cx, y1, cz), n, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			ring[j] = s.addVert(mrplV3(cx+r1*ct, y1, cz+r1*st), n, float32(0.5+0.5*ct), float32(0.5+0.5*st))
		}
		for j := 0; j < segs; j++ {
			s.addTri(center, ring[j+1], ring[j])
		}
	}
}

// mrplAddCylinder adds an oriented cylinder from p0 to p1 with radii r0..r1.
func mrplAddCylinder(s *mrplSlot, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mrplSub(p1, p0)
	length := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mrplNorm(axis)
	ref := mrplV3(0, 1, 0)
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = mrplV3(1, 0, 0)
	}
	uAxis := mrplNorm(mrplCross(ref, dir))
	vAxis := mrplNorm(mrplCross(dir, uAxis))

	dr := r0 - r1
	nScale := math.Hypot(length, dr)
	slopeAxial := dr / nScale
	slopeRadial := length / nScale

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		theta := 2.0 * math.Pi * float64(j) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mrplAdd(mrplScale(uAxis, ct), mrplScale(vAxis, st))
		n := mrplNorm(mrplAdd(mrplScale(rad, slopeRadial), mrplScale(dir, slopeAxial)))
		q0 := mrplAdd(p0, mrplScale(rad, r0))
		q1 := mrplAdd(p1, mrplScale(rad, r1))
		u := float32(float64(j) / float64(segs))
		ring0[j] = s.addVert(q0, n, u, 0)
		ring1[j] = s.addVert(q1, n, u, float32(length))
	}
	for j := 0; j < segs; j++ {
		s.addQuad(ring0[j], ring0[j+1], ring1[j+1], ring1[j])
	}
	if cap0 && r0 > 1e-5 {
		n0 := mrplScale(dir, -1)
		c0 := s.addVert(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mrplAdd(mrplScale(uAxis, ct), mrplScale(vAxis, st))
			capRing[j] = s.addVert(mrplAdd(p0, mrplScale(rad, r0)), n0, float32(0.5+0.5*ct), float32(0.5+0.5*st))
		}
		for j := 0; j < segs; j++ {
			s.addTri(c0, capRing[j+1], capRing[j])
		}
	}
	if cap1 && r1 > 1e-5 {
		c1 := s.addVert(p1, dir, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			rad := mrplAdd(mrplScale(uAxis, ct), mrplScale(vAxis, st))
			capRing[j] = s.addVert(mrplAdd(p1, mrplScale(rad, r1)), dir, float32(0.5+0.5*ct), float32(0.5+0.5*st))
		}
		for j := 0; j < segs; j++ {
			s.addTri(c1, capRing[j], capRing[j+1])
		}
	}
}

// mrplAddRockChunk adds a deterministic faceted stone rubble chunk or organic moss cushion.
func mrplAddRockChunk(s *mrplSlot, rng *rand.Rand, center math3d.Vec3, rx, ry, rz float64, detail int) {
	rings := 4
	segs := 7
	if detail > 0 {
		rings = 5
		segs = 10
	}
	// Generate deterministic radial perturbation harmonics
	p1 := rng.Float64() * 2 * math.Pi
	p2 := rng.Float64() * 2 * math.Pi
	p3 := rng.Float64() * 2 * math.Pi
	yaw := rng.Float64() * 2 * math.Pi

	sample := func(lat, lon float64) math3d.Vec3 {
		clat, slat := math.Cos(lat), math.Sin(lat)
		clon, slon := math.Cos(lon), math.Sin(lon)
		n := 1.0 +
			0.18*math.Sin(3*lon+p1)*clat +
			0.12*math.Cos(2*lat+2*lon+p2) +
			0.09*math.Sin(5*lon-lat+p3)*clat
		p := mrplV3(rx*n*clat*clon, ry*n*slat, rz*n*clat*slon)
		return mrplAdd(center, mrplRotEuler(p, 0, yaw, 0))
	}

	grid := make([][]math3d.Vec3, rings+1)
	for i := 0; i <= rings; i++ {
		lat := -math.Pi*0.5 + math.Pi*float64(i)/float64(rings)
		grid[i] = make([]math3d.Vec3, segs)
		for j := 0; j < segs; j++ {
			lon := 2 * math.Pi * float64(j) / float64(segs)
			grid[i][j] = sample(lat, lon)
		}
	}

	addFlatTri := func(a, b, c math3d.Vec3, ua, va, ub, vb, uc, vc float32) {
		e1 := mrplSub(b, a)
		e2 := mrplSub(c, a)
		cr := mrplCross(e1, e2)
		if float64(cr.X*cr.X+cr.Y*cr.Y+cr.Z*cr.Z) < 1e-12 {
			return
		}
		n := mrplNorm(cr)
		// Ensure normal points away from center
		mid := mrplScale(mrplAdd(mrplAdd(a, b), c), 1.0/3.0)
		toMid := mrplSub(mid, center)
		if float64(n.X*toMid.X+n.Y*toMid.Y+n.Z*toMid.Z) < 0 {
			b, c = c, b
			ub, uc = uc, ub
			vb, vc = vc, vb
			n = mrplScale(n, -1)
		}
		i0 := s.addVert(a, n, ua, va)
		i1 := s.addVert(b, n, ub, vb)
		i2 := s.addVert(c, n, uc, vc)
		s.addTri(i0, i1, i2)
	}

	for i := 0; i < rings; i++ {
		v0 := float32(i) / float32(rings)
		v1 := float32(i+1) / float32(rings)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			u0 := float32(j) / float32(segs)
			u1 := float32(j+1) / float32(segs)
			a := grid[i][j]
			b := grid[i][jn]
			c := grid[i+1][jn]
			d := grid[i+1][j]
			if i > 0 {
				addFlatTri(a, d, b, u0, v0, u0, v1, u1, v0)
			}
			if i < rings-1 {
				addFlatTri(b, d, c, u1, v0, u0, v1, u1, v1)
			}
		}
	}
}

// mrplAddTorusRing adds a torus (or partial arc) in the local XY plane rotated by (rx, ry, rz).
func mrplAddTorusRing(s *mrplSlot, center math3d.Vec3, majorR, minorR float64, startAngle, endAngle float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		t := float64(i) / float64(majorSegs)
		phi := startAngle + (endAngle-startAngle)*t
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			u := float64(j) / float64(minorSegs)
			psi := 2 * math.Pi * u
			cs, ss := math.Cos(psi), math.Sin(psi)
			r := majorR + minorR*cs
			localP := mrplV3(r*cp, r*sp, minorR*ss)
			localN := mrplV3(cs*cp, cs*sp, ss)
			p := mrplAdd(center, mrplRotEuler(localP, rx, ry, rz))
			n := mrplNorm(mrplRotEuler(localN, rx, ry, rz))
			grid[i][j] = s.addVert(p, n, float32(t*2), float32(u))
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mrplFluteRadius computes the sculpted radial profile for fluted classical columns (concave)
// or bundled Egyptian papyrus columns (convex).
func mrplFluteRadius(baseR, theta float64, flutes int, depth float64, convex bool) float64 {
	if flutes <= 0 || depth <= 0 {
		return baseR
	}
	phase := math.Mod(theta*float64(flutes)/(2*math.Pi), 1.0)
	if phase < 0 {
		phase += 1.0
	}
	if convex {
		// Bundled papyrus stalk lobes: rounded convex ribs with crisp clefts
		rib := math.Sin(phase * math.Pi)
		return baseR * (1.0 - depth*(1.0-rib))
	}
	// Classical concave flute with narrow flat fillet between flutes
	const fillet = 0.14
	if phase < fillet*0.5 || phase > 1.0-fillet*0.5 {
		return baseR
	}
	t := (phase - fillet*0.5) / (1.0 - fillet)
	groove := math.Sin(t * math.Pi)
	return baseR * (1.0 - depth*groove)
}

// mrplFractureHeight evaluates a jagged diagonally sheared fracture surface height at angle theta.
func mrplFractureHeight(baseBreakY, radius, theta, shearSlope, shearAzimuth, jagAmp, p1, p2, p3 float64) float64 {
	shear := shearSlope * radius * math.Cos(theta-shearAzimuth)
	jag := jagAmp * (0.50*math.Sin(2*theta+p1) + 0.30*math.Cos(5*theta+p2) + 0.20*math.Sin(9*theta+p3))
	return baseBreakY + shear + jag
}

// mrplAddFracturedShaft builds a standing fluted/ribbed column shaft from y0 up to a diagonally
// sheared jagged fracture top, emitting exterior geometry to outerSlot and the broken core cap to capSlot.
func mrplAddFracturedShaft(
	outerSlot, capSlot *mrplSlot,
	rng *rand.Rand,
	cx, cz, y0, fullShaftH, breakRatio, rBase, rTop float64,
	flutes int, fluteDepth float64, convexFlutes bool,
	shearSlope, jagAmp float64,
) (topCenterY float64, shearAzimuth float64) {
	segs := 48
	if flutes > 0 {
		segs = flutes * 4
		if segs < 32 {
			segs = 32
		}
		if segs > 96 {
			segs = 96
		}
	}
	rings := 14

	shearAzimuth = rng.Float64() * 2 * math.Pi
	p1 := rng.Float64() * 2 * math.Pi
	p2 := rng.Float64() * 2 * math.Pi
	p3 := rng.Float64() * 2 * math.Pi

	baseBreakY := y0 + fullShaftH*mrplClamp(breakRatio, 0.14, 0.96)
	minTopY := y0 + math.Max(0.14, fullShaftH*0.08)

	// Precompute rim heights per angular column
	rimY := make([]float64, segs+1)
	avgRimY := 0.0
	for j := 0; j <= segs; j++ {
		theta := 2 * math.Pi * float64(j) / float64(segs)
		hy := mrplFractureHeight(baseBreakY, rBase, theta, shearSlope, shearAzimuth, jagAmp, p1, p2, p3)
		if hy < minTopY {
			hy = minTopY
		}
		rimY[j] = hy
		if j < segs {
			avgRimY += hy
		}
	}
	topCenterY = avgRimY / float64(segs)

	// Build shaft exterior grid
	posGrid := make([][]math3d.Vec3, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		posGrid[i] = make([]math3d.Vec3, segs+1)
		for j := 0; j <= segs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(segs)
			py := y0 + (rimY[j]-y0)*t
			hFrac := mrplClamp((py-y0)/math.Max(fullShaftH, 1e-4), 0, 1)
			// Subtle classical entasis bulge
			entasis := 1.0 + 0.025*math.Sin(hFrac*math.Pi)
			rNominal := (rBase + (rTop-rBase)*hFrac) * entasis
			r := mrplFluteRadius(rNominal, theta, flutes, fluteDepth, convexFlutes)
			// Slight inward chip right at fracture rim
			if i == rings {
				r *= 0.985
			}
			posGrid[i][j] = mrplV3(cx+r*math.Cos(theta), py, cz+r*math.Sin(theta))
		}
	}

	// Emit shaft exterior with finite-difference smooth normals
	vertGrid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		vertGrid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			jPrev := (j - 1 + segs) % segs
			jNext := (j + 1) % segs
			iPrev := i - 1
			if iPrev < 0 {
				iPrev = 0
			}
			iNext := i + 1
			if iNext > rings {
				iNext = rings
			}
			tTheta := mrplSub(posGrid[i][jNext], posGrid[i][jPrev])
			tUp := mrplSub(posGrid[iNext][j], posGrid[iPrev][j])
			// theta increases clockwise from +Y, so cross(tUp, tTheta) points outward
			n := mrplNorm(mrplCross(tUp, tTheta))
			p := posGrid[i][j]
			toOut := mrplV3(float64(p.X)-cx, 0, float64(p.Z)-cz)
			if float64(n.X*toOut.X+n.Z*toOut.Z) < 0 {
				n = mrplScale(n, -1)
			}
			u := float32(float64(j) / float64(segs) * 2.0)
			v := float32(float64(p.Y) - y0)
			vertGrid[i][j] = outerSlot.addVert(p, n, u, v)
		}
	}

	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			outerSlot.addQuad(vertGrid[i][j], vertGrid[i+1][j], vertGrid[i+1][j+1], vertGrid[i][j+1])
		}
	}

	// Build jagged sheared fracture cap with 2 concentric rings + center hub
	hubP := mrplV3(cx, topCenterY+jagAmp*0.35, cz)
	midRing := make([]math3d.Vec3, segs+1)
	for j := 0; j <= segs; j++ {
		theta := 2 * math.Pi * float64(j) / float64(segs)
		rim := posGrid[rings][j]
		ridge := jagAmp * 0.45 * math.Sin(3*theta+p2)
		midRing[j] = mrplV3(
			cx+(float64(rim.X)-cx)*0.52,
			(float64(rim.Y)+float64(hubP.Y))*0.5+ridge,
			cz+(float64(rim.Z)-cz)*0.52,
		)
	}

	addCapTri := func(a, b, c math3d.Vec3) {
		cr := mrplCross(mrplSub(b, a), mrplSub(c, a))
		if float64(cr.X*cr.X+cr.Y*cr.Y+cr.Z*cr.Z) < 1e-12 {
			return
		}
		n := mrplNorm(cr)
		if n.Y < 0 {
			b, c = c, b
			n = mrplScale(n, -1)
		}
		ua, va := float32((float64(a.X)-cx)/(2*rBase)+0.5), float32((float64(a.Z)-cz)/(2*rBase)+0.5)
		ub, vb := float32((float64(b.X)-cx)/(2*rBase)+0.5), float32((float64(b.Z)-cz)/(2*rBase)+0.5)
		uc, vc := float32((float64(c.X)-cx)/(2*rBase)+0.5), float32((float64(c.Z)-cz)/(2*rBase)+0.5)
		ia := capSlot.addVert(a, n, ua, va)
		ib := capSlot.addVert(b, n, ub, vb)
		ic := capSlot.addVert(c, n, uc, vc)
		capSlot.addTri(ia, ib, ic)
	}

	for j := 0; j < segs; j++ {
		addCapTri(posGrid[rings][j], posGrid[rings][j+1], midRing[j])
		addCapTri(posGrid[rings][j+1], midRing[j+1], midRing[j])
		addCapTri(midRing[j], midRing[j+1], hubP)
	}

	return topCenterY, shearAzimuth
}

// mrplAddFallenDrum builds a toppled fluted/ribbed column drum lying on the ground at (cx, cz),
// resting on y >= 0, with jagged fractured end caps.
func mrplAddFallenDrum(
	outerSlot, capSlot *mrplSlot,
	rng *rand.Rand,
	cx, cz, radius, length, yaw, pitchTilt float64,
	flutes int, fluteDepth float64, convexFlutes bool,
) {
	segs := 36
	if flutes > 0 {
		segs = flutes * 3
		if segs < 24 {
			segs = 24
		}
		if segs > 72 {
			segs = 72
		}
	}
	rings := 6
	p1 := rng.Float64() * 2 * math.Pi
	p2 := rng.Float64() * 2 * math.Pi
	jag := radius * 0.14
	shear := radius * 0.22

	// Drum local axis is X in [-length/2, +length/2], resting center Y = radius*0.97 + sin(|pitchTilt|)*length*0.5
	centerY := radius*0.97 + math.Abs(math.Sin(pitchTilt))*length*0.5
	center := mrplV3(cx, centerY, cz)

	localToWorld := func(p math3d.Vec3) math3d.Vec3 {
		return mrplAdd(center, mrplRotEuler(p, 0, yaw, pitchTilt))
	}

	xStart := make([]float64, segs+1)
	xEnd := make([]float64, segs+1)
	for j := 0; j <= segs; j++ {
		theta := 2 * math.Pi * float64(j) / float64(segs)
		xStart[j] = -length*0.5 + shear*0.6*math.Cos(theta+p1) + jag*math.Sin(3*theta+p2)
		xEnd[j] = length*0.5 + shear*math.Sin(theta-p2) + jag*math.Cos(4*theta+p1)
	}

	posGrid := make([][]math3d.Vec3, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		posGrid[i] = make([]math3d.Vec3, segs+1)
		for j := 0; j <= segs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(segs)
			lx := xStart[j] + (xEnd[j]-xStart[j])*t
			r := mrplFluteRadius(radius, theta, flutes, fluteDepth, convexFlutes)
			ly := r * math.Sin(theta)
			lz := r * math.Cos(theta)
			posGrid[i][j] = localToWorld(mrplV3(lx, ly, lz))
		}
	}

	vertGrid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		vertGrid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			jPrev := (j - 1 + segs) % segs
			jNext := (j + 1) % segs
			iPrev := i - 1
			if iPrev < 0 {
				iPrev = 0
			}
			iNext := i + 1
			if iNext > rings {
				iNext = rings
			}
			tA := mrplSub(posGrid[iNext][j], posGrid[iPrev][j])
			tT := mrplSub(posGrid[i][jNext], posGrid[i][jPrev])
			n := mrplNorm(mrplCross(tT, tA))
			toOut := mrplSub(posGrid[i][j], center)
			if float64(n.X*toOut.X+n.Y*toOut.Y+n.Z*toOut.Z) < 0 {
				n = mrplScale(n, -1)
			}
			u := float32(float64(j) / float64(segs) * 2.0)
			v := float32(float64(i) / float64(rings) * length)
			vertGrid[i][j] = outerSlot.addVert(posGrid[i][j], n, u, v)
		}
	}

	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			outerSlot.addQuad(vertGrid[i][j], vertGrid[i+1][j], vertGrid[i+1][j+1], vertGrid[i][j+1])
		}
	}

	// End caps (jagged fractured faces)
	capHub0 := localToWorld(mrplV3(-length*0.5-jag*0.3, 0, 0))
	capHub1 := localToWorld(mrplV3(length*0.5+jag*0.3, 0, 0))
	dir0 := mrplNorm(mrplSub(capHub0, center))
	dir1 := mrplNorm(mrplSub(capHub1, center))

	addEndCap := func(ring []math3d.Vec3, hub, outDir math3d.Vec3) {
		for j := 0; j < segs; j++ {
			a, b, c := ring[j], ring[j+1], hub
			cr := mrplCross(mrplSub(b, a), mrplSub(c, a))
			if float64(cr.X*cr.X+cr.Y*cr.Y+cr.Z*cr.Z) < 1e-12 {
				continue
			}
			n := mrplNorm(cr)
			if float64(n.X*outDir.X+n.Y*outDir.Y+n.Z*outDir.Z) < 0 {
				b, c = c, b
				n = mrplScale(n, -1)
			}
			ia := capSlot.addVert(a, n, 0, 0)
			ib := capSlot.addVert(b, n, 1, 0)
			ic := capSlot.addVert(c, n, 0.5, 1)
			capSlot.addTri(ia, ib, ic)
		}
	}
	addEndCap(posGrid[0], capHub0, dir0)
	addEndCap(posGrid[rings], capHub1, dir1)
}

// mrplAddBrokenVoluteCapital places a fallen, partially broken Ionic volute capital on the ground.
func mrplAddBrokenVoluteCapital(marble, fracture *mrplSlot, cx, cz, shaftR, yaw float64) {
	abacusW := shaftR * 2.55
	abacusH := shaftR * 0.34
	voluteR := shaftR * 0.44
	baseY := voluteR * 0.92
	tiltZ := 0.24

	xf := func(p math3d.Vec3) math3d.Vec3 {
		return mrplAdd(mrplV3(cx, baseY, cz), mrplRotEuler(p, 0.14, yaw, tiltZ))
	}

	// Echinus drum
	p0 := xf(mrplV3(0, -shaftR*0.26, 0))
	p1 := xf(mrplV3(0, shaftR*0.22, 0))
	mrplAddCylinder(marble, p0, p1, shaftR*0.96, shaftR*1.12, 24, true, true)

	// Twin Ionic volute scroll bolsters on left (-X) and right (+X)
	for _, side := range []float64{-1, 1} {
		// Bolster cylinder running along Z
		b0 := xf(mrplV3(side*shaftR*1.08, shaftR*0.14, -shaftR*0.86))
		b1 := xf(mrplV3(side*shaftR*1.08, shaftR*0.14, shaftR*0.86))
		mrplAddCylinder(marble, b0, b1, voluteR, voluteR, 18, true, true)
		// Carved spiral scroll rings on front and back of bolster
		for _, zSide := range []float64{-1, 1} {
			ringC := xf(mrplV3(side*shaftR*1.08, shaftR*0.14, zSide*shaftR*0.88))
			mrplAddTorusRing(marble, ringC, voluteR*0.66, voluteR*0.14, 0, 2*math.Pi, 16, 8, 0.14, yaw, tiltZ)
			mrplAddTorusRing(marble, ringC, voluteR*0.30, voluteR*0.10, 0, 2*math.Pi, 12, 6, 0.14, yaw, tiltZ)
		}
	}

	// Chipped/broken abacus slab (offset slightly as if one corner sheared off)
	abC := xf(mrplV3(-shaftR*0.12, shaftR*0.42, 0))
	mrplAddBox(marble, abC, abacusW*0.82, abacusH, abacusW*0.92, 0.14, yaw, tiltZ)
	// Sheared fracture wedge on the broken side
	fracC := xf(mrplV3(shaftR*0.92, shaftR*0.40, shaftR*0.1))
	mrplAddBox(fracture, fracC, abacusW*0.18, abacusH*0.88, abacusW*0.72, 0.14, yaw+0.12, tiltZ+0.18)
}

func mrplBuildClassical(mats *mrplMatSet, opts mrplOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	baseFoot := math.Min(w, d)
	shaftR := baseFoot * 0.34
	topR := shaftR * 0.87

	// 1. Stepped Attic plinth (two tiers)
	step1H := math.Min(h*0.045, 0.18)
	step2H := math.Min(h*0.055, 0.22)
	mrplAddChamferedPlinth(mats.marble, 0, 0, 0, step1H, w, d, baseFoot*0.03)
	mrplAddChamferedPlinth(mats.marble, 0, 0, step1H, step1H+step2H, w*0.86, d*0.86, baseFoot*0.035)

	// 2. Classical Attic torus-scotia-torus base molding
	baseY0 := step1H + step2H
	moldingH := math.Min(h*0.095, shaftR*0.85)
	profile := []mrplProfilePt{
		{r: shaftR * 1.32, y: baseY0},
		{r: shaftR * 1.36, y: baseY0 + moldingH*0.14},
		{r: shaftR * 1.32, y: baseY0 + moldingH*0.28},
		{r: shaftR * 1.14, y: baseY0 + moldingH*0.36},
		{r: shaftR * 1.07, y: baseY0 + moldingH*0.50},
		{r: shaftR * 1.13, y: baseY0 + moldingH*0.64},
		{r: shaftR * 1.24, y: baseY0 + moldingH*0.74},
		{r: shaftR * 1.21, y: baseY0 + moldingH*0.86},
		{r: shaftR * 1.06, y: baseY0 + moldingH*0.94},
		{r: shaftR * 1.01, y: baseY0 + moldingH},
	}
	mrplAddLathe(mats.marble, 0, 0, profile, 36, true, true)

	// 3. Standing fluted marble shaft with jagged diagonal shear fracture
	shaftY0 := baseY0 + moldingH
	fullShaftH := math.Max(0.4, h-shaftY0)
	topY, shearAz := mrplAddFracturedShaft(
		mats.marble, mats.marbleFracture, rng,
		0, 0, shaftY0, fullShaftH, opts.Break,
		shaftR, topR, opts.Flutes, 0.085, false,
		0.55, shaftR*0.16,
	)

	// 4. Rusted iron center dowel pin protruding from the sheared drum core
	pinLen := shaftR * 0.34
	mrplAddCylinder(
		mats.rustedIron,
		mrplV3(0, topY-pinLen*0.25, 0),
		mrplV3(0.02*math.Cos(shearAz), topY+pinLen*0.75, 0.02*math.Sin(shearAz)),
		shaftR*0.075, shaftR*0.068, 10, true, true,
	)

	// 5. Fallen toppled fluted column drums & broken Ionic volute capital
	fallAngle := shearAz + 0.35
	if opts.Break < 0.92 {
		drum1Dist := baseFoot*0.78 + shaftR*0.85
		drum1Len := math.Max(0.45, fullShaftH*0.26)
		drum1X := math.Cos(fallAngle) * drum1Dist
		drum1Z := math.Sin(fallAngle) * drum1Dist
		mrplAddFallenDrum(
			mats.marble, mats.marbleFracture, rng,
			drum1X, drum1Z, shaftR*0.95, drum1Len,
			fallAngle+0.95, 0.04, opts.Flutes, 0.085, false,
		)

		if opts.Break < 0.78 {
			drum2Dist := baseFoot*0.95 + shaftR*2.05
			drum2Angle := fallAngle + 0.58
			drum2Len := math.Max(0.38, fullShaftH*0.20)
			drum2X := math.Cos(drum2Angle) * drum2Dist
			drum2Z := math.Sin(drum2Angle) * drum2Dist
			mrplAddFallenDrum(
				mats.marble, mats.marbleFracture, rng,
				drum2X, drum2Z, shaftR*0.90, drum2Len,
				drum2Angle-0.42, -0.05, opts.Flutes, 0.085, false,
			)
		}

		// Broken Ionic volute capital resting near the fallen drum
		capAngle := fallAngle - 0.62
		capDist := baseFoot*0.82 + shaftR*1.18
		mrplAddBrokenVoluteCapital(
			mats.marble, mats.marbleFracture,
			math.Cos(capAngle)*capDist, math.Sin(capAngle)*capDist,
			topR, capAngle+0.7,
		)
	}

	// 6. Moss patches on plinth steps and torus crevices
	mossCount := 7
	for i := range mossCount {
		ang := float64(i)*2*math.Pi/float64(mossCount) + rng.Float64()*0.45
		dist := baseFoot*0.36 + rng.Float64()*baseFoot*0.18
		my := step1H
		if i%2 == 0 {
			my = step1H + step2H
			dist = shaftR * (1.18 + rng.Float64()*0.25)
		}
		rx := baseFoot * (0.09 + rng.Float64()*0.07)
		ry := baseFoot * (0.035 + rng.Float64()*0.025)
		rz := baseFoot * (0.08 + rng.Float64()*0.06)
		mrplAddRockChunk(mats.mossyIvy, rng, mrplV3(math.Cos(ang)*dist, my+ry*0.35, math.Sin(ang)*dist), rx, ry, rz, 0)
	}

	// 7. Scattered marble chips and stone rubble around the base
	rubbleCount := 14
	for i := range rubbleCount {
		ang := rng.Float64() * 2 * math.Pi
		dist := baseFoot*0.58 + rng.Float64()*baseFoot*0.95
		rx := baseFoot * (0.04 + rng.Float64()*0.075)
		ry := baseFoot * (0.028 + rng.Float64()*0.048)
		rz := baseFoot * (0.04 + rng.Float64()*0.07)
		slot := mats.rubbleStone
		if i%3 == 0 {
			slot = mats.marble
		}
		mrplAddRockChunk(slot, rng, mrplV3(math.Cos(ang)*dist, ry*0.62, math.Sin(ang)*dist), rx, ry, rz, 0)
	}
}

// mrplAddIvyVine builds a creeping vine stem with diamond leaf clusters climbing a pier face.
func mrplAddIvyVine(ivy *mrplSlot, rng *rand.Rand, x0, z0, nx, nz, yStart, yEnd, spanW float64) {
	steps := 12
	prev := mrplV3(x0, yStart, z0)
	// Tangent along the wall face
	tx, tz := -nz, nx
	phase := rng.Float64() * 2 * math.Pi
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := yStart + (yEnd-yStart)*t
		sway := math.Sin(t*5.5+phase) * spanW * 0.24
		outOff := 0.015 + 0.008*math.Cos(t*7.0+phase)
		curr := mrplV3(x0+tx*sway+nx*outOff, y, z0+tz*sway+nz*outOff)
		mrplAddCylinder(ivy, prev, curr, 0.016*(1.0-0.35*t), 0.014*(1.0-0.35*t), 6, false, true)
		// Leaf cluster pads branching off the stem
		if i%2 == 1 {
			for _, side := range []float64{-1, 1} {
				lx := float64(curr.X) + tx*side*(0.04+rng.Float64()*0.04) + nx*0.02
				ly := float64(curr.Y) + (rng.Float64()-0.5)*0.04
				lz := float64(curr.Z) + tz*side*(0.04+rng.Float64()*0.04) + nz*0.02
				mrplAddRockChunk(ivy, rng, mrplV3(lx, ly, lz), 0.055, 0.045, 0.032, 0)
			}
		}
		prev = curr
	}
}

func mrplBuildDungeon(mats *mrplMatSet, opts mrplOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	baseFoot := math.Min(w, d)

	// 1. Heavy gothic chamfered plinth & beveled water-table ledge
	plinth1H := math.Min(h*0.07, 0.28)
	plinth2H := math.Min(h*0.05, 0.20)
	mrplAddChamferedPlinth(mats.dungeonAshlar, 0, 0, 0, plinth1H, w, d, baseFoot*0.08)
	mrplAddChamferedPlinth(mats.dungeonAshlar, 0, 0, plinth1H, plinth1H+plinth2H, w*0.86, d*0.86, baseFoot*0.06)

	// 2. Course-by-course shattered square ashlar pier with proud corner quoins
	pierW := w * 0.72
	pierD := d * 0.72
	pierY0 := plinth1H + plinth2H
	fullShaftH := math.Max(0.5, h-pierY0)
	breakY := pierY0 + fullShaftH*mrplClamp(opts.Break, 0.16, 0.94)

	courses := int(math.Max(4, math.Round(fullShaftH/0.34)))
	courseH := fullShaftH / float64(courses)
	mortarGap := 0.012
	shearAngle := rng.Float64() * 2 * math.Pi
	shearDirX := math.Cos(shearAngle)
	shearDirZ := math.Sin(shearAngle)
	shearSpan := baseFoot * 0.55

	highestIntactY := pierY0
	for c := range courses {
		cy0 := pierY0 + float64(c)*courseH
		cy1 := cy0 + courseH - mortarGap
		cyMid := (cy0 + cy1) * 0.5

		// Inner masonry mortar core for this course if below max fracture
		if cy0 < breakY+shearSpan*0.65 {
			coreH := math.Min(cy1, breakY+shearSpan*0.2) - cy0
			if coreH > 0.04 {
				mrplAddBox(mats.rubbleStone, mrplV3(0, cy0+coreH*0.5, 0), pierW*0.84, coreH, pierD*0.84, 0, 0, 0)
			}
		}

		// 4 corner quoins per course, alternating long/short arms
		longX := (c%2 == 0)
		qThick := math.Min(pierW, pierD) * 0.34
		qLong := math.Min(pierW, pierD) * 0.46
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				qx := sx * (pierW*0.5 - qThick*0.42)
				qz := sz * (pierD*0.5 - qThick*0.42)
				localCut := breakY + (sx*shearDirX+sz*shearDirZ)*shearSpan*0.55 + (rng.Float64()-0.5)*courseH*0.65
				if cy0 >= localCut {
					continue
				}
				bh := math.Min(cy1, localCut) - cy0
				if bh < 0.05 {
					continue
				}
				bw, bd := qThick, qLong
				if longX {
					bw, bd = qLong, qThick
				}
				// Slight weathering jitter on upper shattered courses
				tilt := 0.0
				if cy1 > breakY-courseH {
					tilt = (rng.Float64() - 0.5) * 0.06
				}
				cxPos := sx * (pierW*0.5 - bw*0.46)
				czPos := sz * (pierD*0.5 - bd*0.46)
				_ = qx
				_ = qz
				mrplAddBox(mats.dungeonAshlar, mrplV3(cxPos, cy0+bh*0.5, czPos), bw, bh, bd, tilt, 0, -tilt)
				if cy0+bh > highestIntactY {
					highestIntactY = cy0 + bh
				}
			}
		}

		// Infill ashlar blocks on the 4 faces between corner quoins
		if cyMid < breakY+shearSpan*0.35 {
			faceSpanX := pierW * 0.36
			faceSpanZ := pierD * 0.36
			for _, side := range []struct {
				x, z, bw, bd, dot float64
			}{
				{0, pierD * 0.40, faceSpanX, pierD * 0.22, shearDirZ},
				{0, -pierD * 0.40, faceSpanX, pierD * 0.22, -shearDirZ},
				{pierW * 0.40, 0, pierW * 0.22, faceSpanZ, shearDirX},
				{-pierW * 0.40, 0, pierW * 0.22, faceSpanZ, -shearDirX},
			} {
				localCut := breakY + side.dot*shearSpan*0.5 + (rng.Float64()-0.5)*courseH*0.5
				if cy0 >= localCut {
					continue
				}
				bh := math.Min(cy1, localCut) - cy0
				if bh < 0.05 {
					continue
				}
				mrplAddBox(mats.dungeonAshlar, mrplV3(side.x, cy0+bh*0.5, side.z), side.bw, bh, side.bd, 0, 0, 0)
			}
		}
	}

	// 3. Exposed jagged rubble core crowning the shattered top
	for i := range 6 {
		ang := float64(i)*2*math.Pi/6.0 + rng.Float64()*0.5
		dist := baseFoot * (0.06 + rng.Float64()*0.18)
		localY := breakY + (math.Cos(ang)*shearDirX+math.Sin(ang)*shearDirZ)*shearSpan*0.38
		if localY < pierY0+0.15 {
			localY = pierY0 + 0.15
		}
		mrplAddRockChunk(mats.rubbleStone, rng,
			mrplV3(math.Cos(ang)*dist, localY, math.Sin(ang)*dist),
			pierW*0.16, courseH*0.34, pierD*0.16, 0,
		)
	}

	// 4. Fractured rusted iron torch bracket mounted on the +Z face (below fracture)
	bracketY := math.Min(pierY0+fullShaftH*0.42, math.Max(pierY0+0.35, breakY-0.25))
	faceZ := pierD * 0.51
	// Iron wall backplate
	mrplAddBox(mats.rustedIron, mrplV3(0, bracketY, faceZ+0.015), 0.11, 0.34, 0.03, 0, 0, 0.05)
	// Four iron corner rivets
	for _, rx := range []float64{-0.032, 0.032} {
		for _, ry := range []float64{-0.12, 0.12} {
			mrplAddBox(mats.rustedIron, mrplV3(rx, bracketY+ry, faceZ+0.034), 0.02, 0.02, 0.018, 0, 0, 0)
		}
	}
	// Bent forged support arm & diagonal brace
	armTip := mrplV3(0.03, bracketY+0.12, faceZ+0.26)
	mrplAddCylinder(mats.rustedIron, mrplV3(0, bracketY+0.04, faceZ+0.025), armTip, 0.018, 0.015, 8, true, true)
	mrplAddCylinder(mats.rustedIron, mrplV3(0, bracketY-0.12, faceZ+0.025), mrplV3(0.02, bracketY+0.08, faceZ+0.18), 0.014, 0.013, 8, true, true)
	// Fractured/tilted torch sconce ring + lower collar
	mrplAddTorusRing(mats.rustedIron, mrplAdd(armTip, mrplV3(0, 0.03, 0.02)), 0.068, 0.013, 0, 1.85*math.Pi, 16, 7, math.Pi*0.5+0.22, 0.15, 0.18)
	mrplAddTorusRing(mats.rustedIron, mrplAdd(armTip, mrplV3(0, -0.05, 0.01)), 0.042, 0.010, 0, 2*math.Pi, 12, 6, math.Pi*0.5+0.22, 0.15, 0.18)

	// Hanging rusted iron shackle ring on the +X face
	ringY := math.Min(pierY0+fullShaftH*0.30, math.Max(pierY0+0.28, breakY-0.30))
	mrplAddBox(mats.rustedIron, mrplV3(pierW*0.51+0.015, ringY, 0), 0.03, 0.08, 0.08, 0, 0, 0)
	mrplAddTorusRing(mats.rustedIron, mrplV3(pierW*0.51+0.04, ringY-0.065, 0), 0.065, 0.014, 0, 2*math.Pi, 16, 7, 0, math.Pi*0.5, 0.18)

	// 5. Creeping ivy vines climbing two faces + damp plinth moss
	ivyTop1 := math.Min(highestIntactY, breakY+0.1)
	if ivyTop1 > pierY0+0.25 {
		mrplAddIvyVine(mats.mossyIvy, rng, -pierW*0.51, pierD*0.08, -1, 0, plinth1H, ivyTop1, pierD*0.7)
		mrplAddIvyVine(mats.mossyIvy, rng, pierW*0.12, -pierD*0.51, 0, -1, plinth1H, ivyTop1*0.86, pierW*0.7)
	}
	for i := range 6 {
		ang := float64(i)*2*math.Pi/6.0 + rng.Float64()*0.5
		dist := baseFoot * (0.42 + rng.Float64()*0.14)
		mrplAddRockChunk(mats.mossyIvy, rng,
			mrplV3(math.Cos(ang)*dist, plinth1H+0.025, math.Sin(ang)*dist),
			baseFoot*0.11, 0.035, baseFoot*0.09, 0,
		)
	}

	// 6. Scattered fallen ashlar blocks & masonry rubble around the base
	fallenBlocks := 5
	if opts.Break > 0.85 {
		fallenBlocks = 2
	}
	for i := range fallenBlocks {
		ang := shearAngle + (float64(i)-float64(fallenBlocks-1)*0.5)*0.68 + (rng.Float64()-0.5)*0.25
		dist := baseFoot*0.78 + rng.Float64()*baseFoot*0.65
		bw := baseFoot * (0.24 + rng.Float64()*0.14)
		bh := courseH * (0.72 + rng.Float64()*0.28)
		bd := baseFoot * (0.22 + rng.Float64()*0.12)
		tilt := (rng.Float64() - 0.5) * 0.14
		cy := bh*0.5 + math.Abs(math.Sin(tilt))*math.Max(bw, bd)*0.5
		mrplAddBox(mats.dungeonAshlar, mrplV3(math.Cos(ang)*dist, cy, math.Sin(ang)*dist), bw, bh, bd, tilt, rng.Float64()*math.Pi, -tilt*0.5)
	}
	for range 14 {
		ang := rng.Float64() * 2 * math.Pi
		dist := baseFoot*0.60 + rng.Float64()*baseFoot*0.95
		rx := baseFoot * (0.045 + rng.Float64()*0.075)
		ry := baseFoot * (0.030 + rng.Float64()*0.055)
		rz := baseFoot * (0.045 + rng.Float64()*0.07)
		mrplAddRockChunk(mats.rubbleStone, rng, mrplV3(math.Cos(ang)*dist, ry*0.62, math.Sin(ang)*dist), rx, ry, rz, 0)
	}
}

// mrplAddSandSkirt builds an asymmetric wind-drifted desert sand skirt banking against the plinth.
func mrplAddSandSkirt(sand *mrplSlot, rng *rand.Rand, innerR, outerR, peakH, windAz float64) {
	radSegs := 36
	rings := 6
	p1 := rng.Float64() * 2 * math.Pi
	p2 := rng.Float64() * 2 * math.Pi

	posGrid := make([][]math3d.Vec3, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		posGrid[i] = make([]math3d.Vec3, radSegs+1)
		for j := 0; j <= radSegs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(radSegs)
			windBias := 0.65 + 0.55*math.Cos(theta-windAz)
			ripple := 1.0 + 0.12*math.Sin(3*theta+p1) + 0.08*math.Cos(5*theta+p2)
			rOuter := outerR * (0.85 + 0.28*math.Cos(theta-windAz)) * ripple
			r := innerR + (rOuter-innerR)*t
			// Smooth dune bell curve: highest near innerR on windward side, tapering smoothly to y=0 at outer edge
			falloff := math.Pow(1.0-t, 1.8)
			y := peakH * windBias * ripple * falloff
			if i == rings {
				y = 0
			}
			posGrid[i][j] = mrplV3(r*math.Cos(theta), y, r*math.Sin(theta))
		}
	}

	vertGrid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		vertGrid[i] = make([]uint32, radSegs+1)
		for j := 0; j <= radSegs; j++ {
			jPrev := (j - 1 + radSegs) % radSegs
			jNext := (j + 1) % radSegs
			iPrev := i - 1
			if iPrev < 0 {
				iPrev = 0
			}
			iNext := i + 1
			if iNext > rings {
				iNext = rings
			}
			tR := mrplSub(posGrid[iNext][j], posGrid[iPrev][j])
			tT := mrplSub(posGrid[i][jNext], posGrid[i][jPrev])
			n := mrplNorm(mrplCross(tR, tT))
			if n.Y < 0 {
				n = mrplScale(n, -1)
			}
			u := float32(float64(j) / float64(radSegs) * 3.0)
			v := float32(float64(i) / float64(rings) * 2.0)
			vertGrid[i][j] = sand.addVert(posGrid[i][j], n, u, v)
		}
	}

	for i := 0; i < rings; i++ {
		for j := 0; j < radSegs; j++ {
			sand.addQuad(vertGrid[i][j], vertGrid[i][j+1], vertGrid[i+1][j+1], vertGrid[i+1][j])
		}
	}
}

func mrplBuildEgyptian(mats *mrplMatSet, opts mrplOptions, rng *rand.Rand) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	baseFoot := math.Min(w, d)
	plinthR := baseFoot * 0.50
	shaftR := baseFoot * 0.36
	topR := shaftR * 0.84

	// 1. Circular tapered desert sandstone temple plinth drum
	plinthH := math.Min(h*0.09, 0.34)
	plinthProfile := []mrplProfilePt{
		{r: plinthR, y: 0},
		{r: plinthR * 0.99, y: plinthH * 0.72},
		{r: plinthR * 0.92, y: plinthH * 0.92},
		{r: shaftR * 1.06, y: plinthH},
	}
	mrplAddLathe(mats.sandstone, 0, 0, plinthProfile, 36, true, true)

	// 2. Bulbous lotus-base transition collar above plinth
	bulbH := math.Min(h*0.08, shaftR*0.72)
	bulbY0 := plinthH
	bulbProfile := []mrplProfilePt{
		{r: shaftR * 0.94, y: bulbY0},
		{r: shaftR * 1.08, y: bulbY0 + bulbH*0.35},
		{r: shaftR * 1.09, y: bulbY0 + bulbH*0.65},
		{r: shaftR * 1.01, y: bulbY0 + bulbH},
	}
	mrplAddLathe(mats.sandstone, 0, 0, bulbProfile, 36, true, true)

	// 3. Standing bundled papyrus/lotus column stump (12 convex stalks) with diagonal fracture
	shaftY0 := bulbY0 + bulbH
	fullShaftH := math.Max(0.45, h-shaftY0)
	topY, shearAz := mrplAddFracturedShaft(
		mats.sandstone, mats.sandstoneRelief, rng,
		0, 0, shaftY0, fullShaftH, opts.Break,
		shaftR, topR, 12, 0.075, true,
		0.48, shaftR*0.18,
	)

	// 4. Carved horizontal hieroglyph / cartouche relief collar bands around the shaft
	bandYs := []float64{
		shaftY0 + fullShaftH*0.16,
		shaftY0 + fullShaftH*0.44,
	}
	for _, by := range bandYs {
		if by+0.14 >= topY-shaftR*0.35 {
			continue
		}
		hFrac := mrplClamp((by-shaftY0)/fullShaftH, 0, 1)
		bandR := (shaftR + (topR-shaftR)*hFrac) * 1.035
		bandH := math.Min(0.16, fullShaftH*0.065)
		// Upper and lower fillet rings
		bandProf := []mrplProfilePt{
			{r: bandR * 0.99, y: by},
			{r: bandR * 1.03, y: by + bandH*0.15},
			{r: bandR * 1.01, y: by + bandH*0.25},
			{r: bandR * 1.01, y: by + bandH*0.75},
			{r: bandR * 1.03, y: by + bandH*0.85},
			{r: bandR * 0.99, y: by + bandH},
		}
		mrplAddLathe(mats.sandstoneRelief, 0, 0, bandProf, 36, false, false)

		// Rhythmic carved cartouche / hieroglyph relief glyphs around the collar
		glyphCount := 12
		for g := range glyphCount {
			ang := float64(g) * 2 * math.Pi / float64(glyphCount)
			gx := math.Cos(ang) * (bandR * 1.02)
			gz := math.Sin(ang) * (bandR * 1.02)
			mrplAddBox(mats.sandstone, mrplV3(gx, by+bandH*0.5, gz), 0.032, bandH*0.56, 0.055, 0, -ang, 0)
		}
	}

	// 5. Fallen cracked abacus block & broken papyrus bell capital debris
	fallAz := shearAz + 0.4
	if opts.Break < 0.92 {
		// Cracked thick square abacus slab lying tilted beside the plinth
		abDist := plinthR + baseFoot*0.58
		abW := shaftR * 2.1
		abH := shaftR * 0.62
		abTilt := 0.22
		abY := abH*0.48 + math.Sin(abTilt)*abW*0.35
		mrplAddBox(mats.sandstone, mrplV3(math.Cos(fallAz)*abDist, abY, math.Sin(fallAz)*abDist), abW*0.72, abH, abW*0.92, abTilt, fallAz+0.5, 0.08)
		// Split fracture edge along the cracked abacus
		mrplAddBox(mats.sandstoneRelief, mrplV3(math.Cos(fallAz)*(abDist+abW*0.26), abY*0.72, math.Sin(fallAz)*(abDist+abW*0.26)), abW*0.26, abH*0.78, abW*0.76, abTilt+0.12, fallAz+0.5, 0.28)

		// Fallen bundled papyrus drum chunk
		drumAz := fallAz - 0.85
		drumDist := plinthR + shaftR*1.45
		mrplAddFallenDrum(
			mats.sandstone, mats.sandstoneRelief, rng,
			math.Cos(drumAz)*drumDist, math.Sin(drumAz)*drumDist,
			topR*1.04, math.Max(0.42, fullShaftH*0.24),
			drumAz+1.1, 0.05, 12, 0.075, true,
		)
	}

	// 6. Wind-drifted desert sand skirt banking against the plinth
	windAz := shearAz - 0.7
	mrplAddSandSkirt(mats.desertSand, rng, plinthR*0.82, plinthR*2.25, plinthH*0.88, windAz)

	// 7. Scattered weathered sandstone rubble chunks half-buried in the sand skirt
	for i := range 12 {
		ang := rng.Float64() * 2 * math.Pi
		dist := plinthR*1.12 + rng.Float64()*baseFoot*0.85
		rx := baseFoot * (0.045 + rng.Float64()*0.075)
		ry := baseFoot * (0.028 + rng.Float64()*0.05)
		rz := baseFoot * (0.045 + rng.Float64()*0.075)
		slot := mats.rubbleStone
		if i%2 == 0 {
			slot = mats.sandstone
		}
		mrplAddRockChunk(slot, rng, mrplV3(math.Cos(ang)*dist, ry*0.58, math.Sin(ang)*dist), rx, ry, rz, 0)
	}
}

func mrplBuildScene(opts mrplOptions) (*scenemodel.Built, mrplReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	mats := mrplNewMatSet()

	switch opts.Style {
	case "classical":
		mrplBuildClassical(mats, opts, rng)
	case "dungeon":
		mrplBuildDungeon(mats, opts, rng)
	case "egyptian":
		mrplBuildEgyptian(mats, opts, rng)
	default:
		return nil, mrplReport{}, fmt.Errorf("gen mesh pillar: unsupported style %q", opts.Style)
	}

	// Ground entire scene cleanly on y = 0
	minY := math.Inf(1)
	for _, sl := range mats.order {
		for _, p := range sl.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range mats.order {
			for i := range sl.positions {
				sl.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	nextID := uint32(0)

	for _, sl := range mats.order {
		if len(sl.positions) == 0 || len(sl.indices) == 0 {
			continue
		}
		for _, p := range sl.positions {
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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.positions,
			Normals:   sl.normals,
			UVs:       sl.uvs,
			Indices:   sl.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
			},
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	for axis := range 3 {
		bMin[axis] = mrplCleanZero(bMin[axis])
		bMax[axis] = mrplCleanZero(bMax[axis])
	}

	nodeName := "ruined_pillar_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mrplReport{}, err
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

	rep := mrplReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Break:     opts.Break,
		Flutes:    opts.Flutes,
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

func mrplWriteGLB(outPath string, opts mrplOptions) (mrplReport, error) {
	built, rep, err := mrplBuildScene(opts)
	if err != nil {
		return mrplReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrplReport{}, fmt.Errorf("gen mesh pillar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrplReport{}, err
	}
	if err := mrplWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrplReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mrplWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpillar-*.tmp")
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
