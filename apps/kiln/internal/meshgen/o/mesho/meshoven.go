package mesho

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

var MeshovenCommand = &clikit.Command{
	Name:    "meshoven",
	Summary: "Generate procedural kitchen range, wood-fired pizza oven, commercial stove, vintage cookstove, bakery deck oven, and retro stove GLBs",
	Define:  movnDefine,
}

const (
	movnDefaultPreset = "range"
	movnDefaultScale  = 1.0
	movnDefaultSeed   = int64(1)
)

type movnOptions struct {
	Preset   string
	Scale    float64
	Lit      bool
	Cookware bool
	Open     bool
	Color    string
	Seed     int64
}

type movnResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Cookware  bool       `json:"cookware"`
	Open      bool       `json:"open"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func movnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		lit      bool
		cookware bool
		open     bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", movnDefaultPreset, "oven `style`: range, pizza, commercial, vintage, bakery, or retro; kiln gen mesh woodstove is the full version of vintage")
	fs.Float64Var(&scale, "scale", movnDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&lit, "lit", true, "include warm interior oven glow or pizza hearth flames")
	fs.BoolVar(&cookware, "cookware", true, "include cookware (pot, skillet, kettle, loaves, or pizza peel)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: hinge oven door ajar revealing interior wire racks")
	fs.StringVar(&color, "color", "", "body finish `color`: steel, black, brick, cream, or red (empty uses style default)")
	fs.Int64Var(&seed, "seed", movnDefaultSeed, "deterministic PRNG `seed` for subtle detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh oven takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh oven needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case "range", "pizza", "commercial", "vintage", "bakery", "retro":
		default:
			return clikit.Usagef("-style must be range, pizza, commercial, vintage, bakery, or retro, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm != "" {
			switch colorNorm {
			case "steel", "black", "brick", "cream", "red":
			default:
				return clikit.Usagef("-color must be steel, black, brick, cream, or red, got %q", color)
			}
		}

		opts := movnOptions{
			Preset:   presetNorm,
			Scale:    scale,
			Lit:      lit,
			Cookware: cookware,
			Open:     open,
			Color:    colorNorm,
			Seed:     seed,
		}

		rep, err := movnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := rep
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshoven"}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, lit=%t, cookware=%t, open=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Color, doc.Scale, doc.Lit, doc.Cookware, doc.Open,
				doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Math Helpers
// -----------------------------------------------------------------------------

type movnRNG struct {
	state uint64
}

func movnNewRNG(seed int64) *movnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &movnRNG{state: s}
}

func (r *movnRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *movnRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *movnRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func movnCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func movnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{movnCleanFloat(v[0]), movnCleanFloat(v[1]), movnCleanFloat(v[2])}
}

func movnRotateEuler(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func movnNormalize3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

// -----------------------------------------------------------------------------
// Procedural Submesh Builder
// -----------------------------------------------------------------------------

type movnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *movnSubmesh) empty() bool {
	return len(sm.positions) == 0 || len(sm.indices) == 0
}

func (sm *movnSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	sm.normals = append(sm.normals, movnNormalize3(nx, ny, nz))
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *movnSubmesh) addTri(a, b, c uint32) {
	sm.indices = append(sm.indices, a, b, c)
}

func (sm *movnSubmesh) addQuad(a, b, c, d uint32) {
	sm.indices = append(sm.indices, a, b, c, a, c, d)
}

func (sm *movnSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (sm *movnSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n  [3]float64
		vs [4][3]float64
	}{
		// +Z front
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z back
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X right
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X left
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y top
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y bottom
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		nx, ny, nz := movnRotateEuler(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var ids [4]uint32
		for i, v := range f.vs {
			px, py, pz := movnRotateEuler(v[0], v[1], v[2], rx, ry, rz)
			ids[i] = sm.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sm.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (sm *movnSubmesh) addCylinderY(cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 4 || y1 <= y0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	h := y1 - y0
	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := sm.addVertex(cx+c0*r0, y0, cz+s0*r0, c0, slope, s0, u0, 0)
		v1 := sm.addVertex(cx+c1*r0, y0, cz+s1*r0, c1, slope, s1, u1, 0)
		v2 := sm.addVertex(cx+c1*r1, y1, cz+s1*r1, c1, slope, s1, u1, 1)
		v3 := sm.addVertex(cx+c0*r1, y1, cz+s0*r1, c0, slope, s0, u0, 1)
		sm.addQuad(v0, v3, v2, v1)
	}
	if r1 > 0 {
		center := sm.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+c*r1, y1, cz+s*r1, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if r0 > 0 {
		center := sm.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+c*r0, y0, cz+s*r0, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func (sm *movnSubmesh) addCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 4 || z1 <= z0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	l := z1 - z0
	slope := (r0 - r1) / l
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := sm.addVertex(cx+c0*r0, cy+s0*r0, z0, c0, s0, slope, u0, 0)
		v1 := sm.addVertex(cx+c1*r0, cy+s1*r0, z0, c1, s1, slope, u1, 0)
		v2 := sm.addVertex(cx+c1*r1, cy+s1*r1, z1, c1, s1, slope, u1, 1)
		v3 := sm.addVertex(cx+c0*r1, cy+s0*r1, z1, c0, s0, slope, u0, 1)
		sm.addQuad(v0, v1, v2, v3)
	}
	if r1 > 0 {
		center := sm.addVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+c*r1, cy+s*r1, z1, 0, 0, 1, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
	if r0 > 0 {
		center := sm.addVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(cx+c*r0, cy+s*r0, z0, 0, 0, -1, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

func (sm *movnSubmesh) addCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 4 || x1 <= x0 || (r0 <= 0 && r1 <= 0) {
		return
	}
	l := x1 - x0
	slope := (r0 - r1) / l
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := sm.addVertex(x0, cy+c0*r0, cz+s0*r0, slope, c0, s0, u0, 0)
		v1 := sm.addVertex(x0, cy+c1*r0, cz+s1*r0, slope, c1, s1, u1, 0)
		v2 := sm.addVertex(x1, cy+c1*r1, cz+s1*r1, slope, c1, s1, u1, 1)
		v3 := sm.addVertex(x1, cy+c0*r1, cz+s0*r1, slope, c0, s0, u0, 1)
		sm.addQuad(v0, v1, v2, v3)
	}
	if r1 > 0 {
		center := sm.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(x1, cy+c*r1, cz+s*r1, 1, 0, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[i], ring[(i+1)%segs])
		}
	}
	if r0 > 0 {
		center := sm.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = sm.addVertex(x0, cy+c*r0, cz+s*r0, -1, 0, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			sm.addTri(center, ring[(i+1)%segs], ring[i])
		}
	}
}

func (sm *movnSubmesh) addDome(cx, baseY, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 2 || segs < 6 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		phi := (math.Pi * 0.5) * float64(r) / float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			theta := 2 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := baseY + ry*sp
			pz := cz + rz*cp*st
			nx := (cp * ct) / rx
			ny := sp / ry
			nz := (cp * st) / rz
			grid[r][s] = sm.addVertex(px, py, pz, nx, ny, nz, float64(s)/float64(segs), float64(r)/float64(rings))
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sm.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
	// Bottom cap so the dome is watertight.
	center := sm.addVertex(cx, baseY, cz, 0, -1, 0, 0.5, 0.5)
	ring := make([]uint32, segs)
	for s := 0; s < segs; s++ {
		theta := 2 * math.Pi * float64(s) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		ring[s] = sm.addVertex(cx+rx*ct, baseY, cz+rz*st, 0, -1, 0, 0.5+0.5*ct, 0.5+0.5*st)
	}
	for s := 0; s < segs; s++ {
		sm.addTri(center, ring[s], ring[(s+1)%segs])
	}
}

func (sm *movnSubmesh) addTorusY(cx, cy, cz, majorR, minorR float64, segs, tubeSegs int) {
	if segs < 6 || tubeSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	grid := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := 2 * math.Pi * float64(i) / float64(segs)
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := 2 * math.Pi * float64(j) / float64(tubeSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := majorR + minorR*cv
			px := cx + r*cu
			py := cy + minorR*sv
			pz := cz + r*su
			nx := cv * cu
			ny := sv
			nz := cv * su
			grid[i][j] = sm.addVertex(px, py, pz, nx, ny, nz, float64(i)/float64(segs), float64(j)/float64(tubeSegs))
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			sm.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (sm *movnSubmesh) addArchTunnel(cx, baseY, z0, z1, innerR, outerR float64, segs int) {
	if segs < 4 || z1 <= z0 || outerR <= innerR {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer arch surface.
		o0 := sm.addVertex(cx+c0*outerR, baseY+s0*outerR, z0, c0, s0, 0, u0, 0)
		o1 := sm.addVertex(cx+c1*outerR, baseY+s1*outerR, z0, c1, s1, 0, u1, 0)
		o2 := sm.addVertex(cx+c1*outerR, baseY+s1*outerR, z1, c1, s1, 0, u1, 1)
		o3 := sm.addVertex(cx+c0*outerR, baseY+s0*outerR, z1, c0, s0, 0, u0, 1)
		sm.addQuad(o0, o1, o2, o3)

		// Inner arch ceiling.
		n0 := sm.addVertex(cx+c0*innerR, baseY+s0*innerR, z0, -c0, -s0, 0, u0, 0)
		n1 := sm.addVertex(cx+c1*innerR, baseY+s1*innerR, z0, -c1, -s1, 0, u1, 0)
		n2 := sm.addVertex(cx+c1*innerR, baseY+s1*innerR, z1, -c1, -s1, 0, u1, 1)
		n3 := sm.addVertex(cx+c0*innerR, baseY+s0*innerR, z1, -c0, -s0, 0, u0, 1)
		sm.addQuad(n0, n3, n2, n1)

		// Front face (+Z).
		f0 := sm.addVertex(cx+c0*innerR, baseY+s0*innerR, z1, 0, 0, 1, u0, 0)
		f1 := sm.addVertex(cx+c0*outerR, baseY+s0*outerR, z1, 0, 0, 1, u0, 1)
		f2 := sm.addVertex(cx+c1*outerR, baseY+s1*outerR, z1, 0, 0, 1, u1, 1)
		f3 := sm.addVertex(cx+c1*innerR, baseY+s1*innerR, z1, 0, 0, 1, u1, 0)
		sm.addQuad(f0, f1, f2, f3)

		// Back face (-Z).
		b0 := sm.addVertex(cx+c0*innerR, baseY+s0*innerR, z0, 0, 0, -1, u0, 0)
		b1 := sm.addVertex(cx+c1*innerR, baseY+s1*innerR, z0, 0, 0, -1, u1, 0)
		b2 := sm.addVertex(cx+c1*outerR, baseY+s1*outerR, z0, 0, 0, -1, u1, 1)
		b3 := sm.addVertex(cx+c0*outerR, baseY+s0*outerR, z0, 0, 0, -1, u0, 1)
		sm.addQuad(b0, b1, b2, b3)
	}
}

// -----------------------------------------------------------------------------
// Material Buckets & Palettes
// -----------------------------------------------------------------------------

type movnParts struct {
	body     *movnSubmesh
	iron     *movnSubmesh
	chrome   *movnSubmesh
	glass    *movnSubmesh
	glow     *movnSubmesh
	cookware *movnSubmesh
	wood     *movnSubmesh
}

func movnNewParts() *movnParts {
	return &movnParts{
		body:     &movnSubmesh{},
		iron:     &movnSubmesh{},
		chrome:   &movnSubmesh{},
		glass:    &movnSubmesh{},
		glow:     &movnSubmesh{},
		cookware: &movnSubmesh{},
		wood:     &movnSubmesh{},
	}
}

func (mp *movnParts) all() []*movnSubmesh {
	return []*movnSubmesh{mp.body, mp.iron, mp.chrome, mp.glass, mp.glow, mp.cookware, mp.wood}
}

func movnDefaultColorForPreset(preset string) string {
	switch preset {
	case "pizza":
		return "brick"
	case "vintage":
		return "black"
	case "retro":
		return "cream"
	default:
		return "steel"
	}
}

func movnBodyMaterial(colorName, preset string) scenemodel.Material {
	switch colorName {
	case "black":
		return scenemodel.Material{
			Name:      "oven_body_black",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.095, Z: 0.105, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.65,
		}
	case "brick":
		return scenemodel.Material{
			Name:      "oven_body_brick",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.25, Z: 0.16, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.02,
		}
	case "cream":
		return scenemodel.Material{
			Name:               "oven_body_cream",
			BaseColor:          math3d.Vec4{X: 0.90, Y: 0.86, Z: 0.74, W: 1.0},
			Roughness:          0.22,
			Metallic:           0.08,
			Clearcoat:          0.80,
			ClearcoatRoughness: 0.12,
		}
	case "red":
		return scenemodel.Material{
			Name:               "oven_body_red",
			BaseColor:          math3d.Vec4{X: 0.68, Y: 0.11, Z: 0.11, W: 1.0},
			Roughness:          0.20,
			Metallic:           0.12,
			Clearcoat:          0.85,
			ClearcoatRoughness: 0.10,
		}
	default:
		// Brushed stainless steel.
		rough := float32(0.28)
		if preset == "commercial" || preset == "bakery" {
			rough = 0.32
		}
		return scenemodel.Material{
			Name:      "oven_body_steel",
			BaseColor: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1.0},
			Roughness: rough,
			Metallic:  0.88,
		}
	}
}

func movnCookwareMaterial(preset string) scenemodel.Material {
	switch preset {
	case "bakery":
		// Golden-brown baked sourdough crust.
		return scenemodel.Material{
			Name:      "oven_bread_crust",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.50, Z: 0.24, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.0,
		}
	case "vintage", "retro":
		// Warm polished copper cookware.
		return scenemodel.Material{
			Name:      "oven_cookware_copper",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.45, Z: 0.26, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.92,
		}
	default:
		// Brushed copper-bottom stainless / steel cookware.
		return scenemodel.Material{
			Name:      "oven_cookware_metal",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.52, Z: 0.34, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.86,
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Oven Component Helpers
// -----------------------------------------------------------------------------

func movnAddBurner(mp *movnParts, cx, topY, cz, r float64) {
	// Recessed burner bowl & cast-iron flame spreader cap.
	mp.iron.addCylinderY(cx, topY, topY+0.012, cz, r*0.72, r*0.64, 14)
	mp.chrome.addCylinderY(cx, topY+0.012, topY+0.022, cz, r*0.56, r*0.56, 14)
	mp.iron.addCylinderY(cx, topY+0.022, topY+0.030, cz, r*0.60, r*0.52, 14)

	// Cast-iron square grate frame + 4 radial support fingers.
	gw := r * 2.35
	gy := topY + 0.034
	bar := 0.014
	mp.iron.addBox(cx, gy, cz+gw*0.5, gw, bar, bar)
	mp.iron.addBox(cx, gy, cz-gw*0.5, gw, bar, bar)
	mp.iron.addBox(cx+gw*0.5, gy, cz, bar, bar, gw)
	mp.iron.addBox(cx-gw*0.5, gy, cz, bar, bar, gw)
	// Four finger supports pointing inward toward the burner ring.
	fingerLen := gw*0.36 - r*0.28
	if fingerLen > 0.01 {
		off := gw*0.5 - fingerLen*0.5
		mp.iron.addBox(cx, gy, cz+off, bar*0.85, bar, fingerLen)
		mp.iron.addBox(cx, gy, cz-off, bar*0.85, bar, fingerLen)
		mp.iron.addBox(cx+off, gy, cz, fingerLen, bar, bar*0.85)
		mp.iron.addBox(cx-off, gy, cz, fingerLen, bar, bar*0.85)
	}
}

func movnAddKnob(mp *movnParts, cx, cy, zFront, r float64) {
	mp.chrome.addCylinderZ(cx, cy, zFront, zFront+0.012, r*1.12, r*1.04, 12)
	mp.iron.addCylinderZ(cx, cy, zFront+0.012, zFront+0.034, r*0.86, r*0.78, 12)
	// Pointer fin on the knob face.
	mp.chrome.addBox(cx, cy+r*0.25, zFront+0.038, r*0.22, r*0.90, 0.010)
}

func movnAddWireRack(mp *movnParts, cx, y, cz, w, d float64, bars int) {
	r := 0.0045
	mp.chrome.addBox(cx, y, cz+d*0.5, w, r*2, r*2)
	mp.chrome.addBox(cx, y, cz-d*0.5, w, r*2, r*2)
	mp.chrome.addBox(cx-w*0.5, y, cz, r*2, r*2, d)
	mp.chrome.addBox(cx+w*0.5, y, cz, r*2, r*2, d)
	for i := 1; i < bars; i++ {
		x := cx - w*0.5 + w*float64(i)/float64(bars)
		mp.chrome.addBox(x, y, cz, r*1.4, r*1.4, d)
	}
}

// movnAddOvenDoor adds a bottom-hinged windowed oven door with chrome handle.
// When open is true, the door tilts forward around its bottom hinge by ~42 degrees.
func movnAddOvenDoor(mp *movnParts, cx, bottomY, zFront, w, h, thick float64, open bool, hasWindow bool) {
	angle := 0.0
	if open {
		angle = 0.74 // ~42.4 degrees outward around bottom hinge
	}
	pivotY := bottomY
	pivotZ := zFront

	placeBox := func(sm *movnSubmesh, lx, ly, lz, sx, sy, sz float64) {
		ry, rz := ly*math.Cos(angle)-lz*math.Sin(angle), ly*math.Sin(angle)+lz*math.Cos(angle)
		sm.addRotatedBox(cx+lx, pivotY+ry, pivotZ+rz, sx, sy, sz, angle, 0, 0)
	}

	if hasWindow {
		borderX := w * 0.14
		borderY := h * 0.16
		winW := w - borderX*2
		winH := h - borderY*2
		// Top, bottom, left, right frame rails.
		placeBox(mp.body, 0, h-borderY*0.5, thick*0.5, w, borderY, thick)
		placeBox(mp.body, 0, borderY*0.5, thick*0.5, w, borderY, thick)
		placeBox(mp.body, -(w*0.5 - borderX*0.5), h*0.5, thick*0.5, borderX, winH, thick)
		placeBox(mp.body, w*0.5-borderX*0.5, h*0.5, thick*0.5, borderX, winH, thick)
		// Window glass pane.
		placeBox(mp.glass, 0, h*0.5, thick*0.52, winW, winH, thick*0.28)
		// Thin dark inner trim frame around window.
		placeBox(mp.iron, 0, h-borderY, thick*0.62, winW+0.016, 0.012, thick*0.35)
		placeBox(mp.iron, 0, borderY, thick*0.62, winW+0.016, 0.012, thick*0.35)
	} else {
		placeBox(mp.body, 0, h*0.5, thick*0.5, w, h, thick)
		placeBox(mp.iron, 0, h*0.5, thick*0.95, w*0.86, h*0.78, 0.008)
	}

	// Tubular chrome handle & two standoffs near top of door.
	handleY := h - h*0.10
	handleZ := thick + 0.042
	handleW := w * 0.78
	placeBox(mp.chrome, 0, handleY, handleZ, handleW, 0.020, 0.020)
	for _, side := range []float64{-1, 1} {
		placeBox(mp.chrome, side*(handleW*0.42), handleY, thick+0.020, 0.018, 0.018, 0.044)
	}
}

func movnAddStockpot(mp *movnParts, cx, baseY, cz, r, h float64) {
	mp.cookware.addCylinderY(cx, baseY, baseY+h, cz, r, r*1.02, 16)
	// Slightly domed lid with chrome top knob.
	mp.chrome.addCylinderY(cx, baseY+h, baseY+h+0.010, cz, r*1.04, r*0.92, 16)
	mp.cookware.addDome(cx, baseY+h+0.010, cz, r*0.92, 0.026, r*0.92, 4, 14)
	mp.chrome.addCylinderY(cx, baseY+h+0.032, baseY+h+0.056, cz, 0.016, 0.022, 10)
	// Side loop handles.
	for _, side := range []float64{-1, 1} {
		mp.chrome.addBox(cx+side*(r+0.022), baseY+h*0.78, cz, 0.036, 0.014, 0.048)
	}
}

func movnAddSkillet(mp *movnParts, cx, baseY, cz, r, h, yaw float64) {
	mp.iron.addCylinderY(cx, baseY, baseY+h, cz, r*0.88, r, 16)
	// Long handle angled outward by yaw.
	handleLen := r * 1.45
	hx := math.Cos(yaw) * (r + handleLen*0.46)
	hz := math.Sin(yaw) * (r + handleLen*0.46)
	mp.iron.addRotatedBox(cx+hx, baseY+h*0.85, cz+hz, handleLen, 0.014, 0.026, 0, -yaw, 0.10)
}

func movnAddCopperKettle(mp *movnParts, cx, baseY, cz, r float64) {
	mp.cookware.addCylinderY(cx, baseY, baseY+r*0.35, cz, r*0.96, r, 16)
	mp.cookware.addDome(cx, baseY+r*0.35, cz, r, r*0.82, r, 6, 16)
	// Lid knob.
	mp.wood.addCylinderY(cx, baseY+r*1.14, baseY+r*1.32, cz, 0.016, 0.022, 10)
	// Spout pointing forward-right.
	mp.cookware.addRotatedBox(cx+r*0.85, baseY+r*0.65, cz+r*0.25, r*0.65, 0.026, 0.026, 0, -0.30, 0.58)
	// Top arched bail handle.
	mp.iron.addBox(cx-r*0.72, baseY+r*1.08, cz, 0.014, r*0.58, 0.014)
	mp.iron.addBox(cx+r*0.72, baseY+r*1.08, cz, 0.014, r*0.58, 0.014)
	mp.wood.addCylinderX(cx-r*0.72, cx+r*0.72, baseY+r*1.36, cz, 0.014, 0.014, 10)
}

func movnAddFlames(mp *movnParts, cx, baseY, cz, spread float64, rng *movnRNG) {
	// Glowing ember bed.
	mp.glow.addCylinderY(cx, baseY, baseY+0.028, cz, spread*1.15, spread*0.90, 12)
	// Layered flame tongues.
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + rng.rangeFloat(-0.25, 0.25)
		dist := spread * rng.rangeFloat(0.10, 0.55)
		fx := cx + math.Cos(ang)*dist
		fz := cz + math.Sin(ang)*dist
		fh := spread * rng.rangeFloat(0.65, 1.25)
		fw := spread * rng.rangeFloat(0.22, 0.34)
		tiltX := rng.rangeFloat(-0.22, 0.22)
		tiltZ := rng.rangeFloat(-0.22, 0.22)
		mp.glow.addRotatedBox(fx, baseY+fh*0.5, fz, fw, fh, fw*0.55, tiltX, ang, tiltZ)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: Modern Residential 4-Burner Gas Range
// -----------------------------------------------------------------------------

func movnBuildRange(opts movnOptions, rng *movnRNG, mp *movnParts) {
	w, d, bodyH := 0.76, 0.68, 0.90
	backH := 0.24
	kickH := 0.07

	// Toe-kick base & leveling feet.
	mp.iron.addBox(0, kickH*0.5, -0.02, w*0.92, kickH, d*0.88)
	// Main side panels, back wall, bottom floor, and top deck around recessed oven cavity.
	sideT := 0.065
	cavBottom := kickH + 0.14
	cavTop := bodyH - 0.13
	cavW := w - sideT*2
	cavH := cavTop - cavBottom

	// Left & right walls.
	mp.body.addBox(-(w*0.5 - sideT*0.5), kickH+(bodyH-kickH)*0.5, 0, sideT, bodyH-kickH, d)
	mp.body.addBox(w*0.5-sideT*0.5, kickH+(bodyH-kickH)*0.5, 0, sideT, bodyH-kickH, d)
	// Rear panel.
	mp.body.addBox(0, kickH+(bodyH-kickH)*0.5, -d*0.5+0.03, cavW, bodyH-kickH, 0.06)
	// Lower warming drawer housing & drawer front.
	mp.body.addBox(0, kickH+0.07, 0.0, cavW, 0.14, d-0.04)
	mp.body.addBox(0, kickH+0.07, d*0.5+0.012, w*0.94, 0.125, 0.024)
	mp.chrome.addBox(0, kickH+0.11, d*0.5+0.036, w*0.64, 0.014, 0.014)
	// Cavity interior floor, ceiling, and dark enamel side liners.
	mp.iron.addBox(0, cavBottom+0.01, -0.02, cavW, 0.02, d-0.10)
	mp.iron.addBox(0, cavTop-0.01, -0.02, cavW, 0.02, d-0.10)
	mp.iron.addBox(0, (cavBottom+cavTop)*0.5, -d*0.5+0.07, cavW, cavH, 0.02)
	// Two wire oven racks inside cavity.
	movnAddWireRack(mp, 0, cavBottom+cavH*0.32, 0.0, cavW*0.90, d*0.72, 9)
	movnAddWireRack(mp, 0, cavBottom+cavH*0.65, 0.0, cavW*0.90, d*0.72, 9)

	// Warm interior glow when lit.
	if opts.Lit {
		mp.glow.addBox(0, cavBottom+cavH*0.50, -d*0.5+0.10, cavW*0.74, cavH*0.68, 0.02)
	}

	// Windowed hinged oven door.
	movnAddOvenDoor(mp, 0, cavBottom, d*0.5, w*0.94, cavH, 0.036, opts.Open, true)

	// Upper front control console & top deck.
	ctrlH := bodyH - cavTop
	mp.body.addBox(0, cavTop+ctrlH*0.5, 0, cavW, ctrlH, d)
	mp.iron.addBox(0, bodyH-0.011, 0.02, w*0.94, 0.026, d*0.86)
	// Chrome trim strip under control knobs.
	mp.chrome.addBox(0, cavTop+0.012, d*0.5+0.008, w*0.96, 0.014, 0.014)
	// Five rotary control knobs (4 burners + oven temp).
	for i := 0; i < 5; i++ {
		kx := -w*0.38 + float64(i)*(w*0.76/4.0)
		movnAddKnob(mp, kx, cavTop+ctrlH*0.52, d*0.5, 0.022)
	}

	// Four gas burners with cast-iron grates.
	burners := [4][3]float64{
		{-0.19, 0.14, 0.078},  // front-left large
		{0.19, 0.14, 0.074},   // front-right large
		{-0.19, -0.14, 0.064}, // rear-left medium
		{0.19, -0.14, 0.064},  // rear-right medium
	}
	for _, b := range burners {
		movnAddBurner(mp, b[0], bodyH, b[1], b[2])
	}

	// Raised rear backsplash with digital clock display.
	mp.body.addBox(0, bodyH+backH*0.5, -d*0.5+0.055, w, backH, 0.11)
	mp.iron.addBox(0, bodyH+backH*0.56, -d*0.5+0.114, 0.24, 0.075, 0.012)
	if opts.Lit {
		mp.glow.addBox(0, bodyH+backH*0.56, -d*0.5+0.122, 0.16, 0.032, 0.008)
	}

	// Cookware: simmering stockpot & frying skillet.
	if opts.Cookware {
		potYaw := rng.rangeFloat(-0.25, 0.25)
		movnAddStockpot(mp, -0.19+rng.rangeFloat(-0.01, 0.01), bodyH+0.041, 0.14, 0.105, 0.14)
		movnAddSkillet(mp, 0.19, bodyH+0.041, 0.14, 0.115, 0.036, 0.55+potYaw)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Italian Domed Wood-Fired Pizza Oven
// -----------------------------------------------------------------------------

func movnBuildPizza(opts movnOptions, rng *movnRNG, mp *movnParts) {
	baseW, baseD, baseH := 1.32, 1.32, 0.90
	slabH := 0.11
	hearthY := baseH + slabH

	// Heavy masonry base pedestal with side pillars and rear wall around arched firewood storage.
	pillarW := 0.28
	mp.body.addBox(-(baseW*0.5 - pillarW*0.5), baseH*0.5, 0, pillarW, baseH, baseD)
	mp.body.addBox(baseW*0.5-pillarW*0.5, baseH*0.5, 0, pillarW, baseH, baseD)
	mp.body.addBox(0, baseH*0.5, -baseD*0.5+0.14, baseW-pillarW*2, baseH, 0.28)
	mp.iron.addBox(0, 0.04, 0, baseW*0.98, 0.08, baseD*0.98)
	// Front decorative masonry arch over firewood alcove.
	alcoveR := (baseW - pillarW*2) * 0.5
	mp.body.addArchTunnel(0, baseH-alcoveR-0.08, baseD*0.5-0.28, baseD*0.5, alcoveR*0.86, alcoveR*1.08, 12)
	mp.body.addBox(0, baseH-0.07, 0, baseW, 0.14, baseD)

	// Stacked firewood logs inside the lower alcove.
	logCount := 7
	for i := 0; i < logCount; i++ {
		row := i / 4
		col := i % 4
		lx := -0.22 + float64(col)*0.145 + float64(row)*0.06 + rng.rangeFloat(-0.012, 0.012)
		ly := 0.13 + float64(row)*0.105
		lr := 0.046 + rng.rangeFloat(-0.005, 0.006)
		mp.wood.addCylinderZ(lx, ly, -0.24, 0.42+rng.rangeFloat(-0.04, 0.04), lr, lr*0.95, 8)
	}

	// Refractory hearth slab overhanging the base.
	mp.iron.addBox(0, baseH+slabH*0.5, 0.04, baseW+0.12, slabH, baseD+0.16)

	// Main Italian brick/mosaic dome.
	domeRx, domeRy, domeRz := 0.62, 0.56, 0.62
	mp.body.addDome(0, hearthY, -0.04, domeRx, domeRy, domeRz, 10, 22)
	// Decorative brick base collar ring.
	mp.iron.addTorusY(0, hearthY+0.03, -0.04, domeRx*1.01, 0.032, 22, 8)

	// Protruding arched firebox mouth tunnel.
	mouthZ0 := 0.42
	mouthZ1 := 0.72
	mp.body.addArchTunnel(0, hearthY+0.02, mouthZ0, mouthZ1, 0.21, 0.30, 14)
	mp.iron.addArchTunnel(0, hearthY+0.02, mouthZ1-0.02, mouthZ1+0.03, 0.20, 0.26, 14)
	// Dark interior hearth backdrop inside mouth.
	mp.iron.addBox(0, hearthY+0.13, 0.36, 0.40, 0.24, 0.06)

	// Cast-iron oven mouth door: closed or leaning/ajar when open.
	if opts.Open {
		mp.iron.addRotatedBox(-0.46, hearthY+0.12, mouthZ1-0.04, 0.36, 0.24, 0.024, 0, 0.55, 0)
		mp.chrome.addRotatedBox(-0.46, hearthY+0.12, mouthZ1-0.01, 0.12, 0.018, 0.032, 0, 0.55, 0)
	} else {
		mp.iron.addBox(0, hearthY+0.12, mouthZ1+0.02, 0.38, 0.22, 0.022)
		mp.chrome.addBox(0, hearthY+0.12, mouthZ1+0.048, 0.14, 0.018, 0.022)
	}

	// Vertical cylindrical chimney flue rising above the front throat.
	flueZ := 0.52
	flueBaseY := hearthY + 0.28
	flueTopY := hearthY + 0.92
	mp.iron.addCylinderY(0, flueBaseY, flueTopY, flueZ, 0.095, 0.088, 14)
	mp.chrome.addCylinderY(0, flueBaseY+0.04, flueBaseY+0.10, flueZ, 0.108, 0.108, 14)
	// Rain cap cone above chimney.
	mp.iron.addCylinderY(0, flueTopY+0.04, flueTopY+0.12, flueZ, 0.155, 0.02, 14)
	for _, side := range []float64{-1, 1} {
		mp.iron.addBox(side*0.07, flueTopY+0.02, flueZ, 0.012, 0.06, 0.012)
	}

	// Glowing flames inside the hearth when lit.
	if opts.Lit {
		movnAddFlames(mp, 0, hearthY+0.02, 0.44, 0.14, rng)
	}

	// Long wooden pizza peel leaning against right side + baking pan on hearth.
	if opts.Cookware {
		// Peel handle + flat paddle.
		mp.wood.addRotatedBox(baseW*0.5+0.14, 0.72, 0.48, 0.032, 1.38, 0.024, 0.08, 0.12, -0.14)
		mp.wood.addRotatedBox(baseW*0.5+0.23, 0.18, 0.52, 0.30, 0.34, 0.016, 0.08, 0.12, -0.14)
		// Round pizza pan resting on front hearth ledge.
		mp.cookware.addCylinderY(0.0, hearthY+0.01, hearthY+0.025, 0.62, 0.16, 0.16, 16)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Commercial Restaurant 6-Burner Range + Griddle
// -----------------------------------------------------------------------------

func movnBuildCommercial(opts movnOptions, rng *movnRNG, mp *movnParts) {
	w, d, bodyH := 1.52, 0.84, 0.90
	legH := 0.16
	backH := 0.62

	// Four heavy-duty cylindrical stainless legs with flanged feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (w*0.5 - 0.08)
			lz := sz * (d*0.5 - 0.08)
			mp.chrome.addCylinderY(lx, 0, 0.02, lz, 0.045, 0.036, 10)
			mp.chrome.addCylinderY(lx, 0.02, legH, lz, 0.030, 0.030, 10)
		}
	}

	// Main heavy-gauge stainless cabinet with two side-by-side oven cavities.
	cavBottom := legH + 0.04
	cavTop := bodyH - 0.16
	cavH := cavTop - cavBottom
	sideT := 0.06
	midT := 0.06
	eachW := (w - sideT*2 - midT) * 0.5

	// Outer walls, center divider, back wall, floor, and upper manifold box.
	mp.body.addBox(-(w*0.5 - sideT*0.5), legH+(bodyH-legH)*0.5, 0, sideT, bodyH-legH, d)
	mp.body.addBox(w*0.5-sideT*0.5, legH+(bodyH-legH)*0.5, 0, sideT, bodyH-legH, d)
	mp.body.addBox(0, legH+(bodyH-legH)*0.5, 0, midT, bodyH-legH, d)
	mp.body.addBox(0, legH+(bodyH-legH)*0.5, -d*0.5+0.035, w-sideT*2, bodyH-legH, 0.07)
	mp.body.addBox(0, legH+0.02, 0, w, 0.04, d)
	mp.body.addBox(0, cavTop+(bodyH-cavTop)*0.5, 0, w, bodyH-cavTop, d)

	// Two oven cavities with racks, glow, and heavy solid doors.
	for _, side := range []float64{-1, 1} {
		cx := side * (midT*0.5 + eachW*0.5)
		mp.iron.addBox(cx, (cavBottom+cavTop)*0.5, -d*0.5+0.08, eachW, cavH, 0.02)
		movnAddWireRack(mp, cx, cavBottom+cavH*0.36, 0, eachW*0.88, d*0.72, 8)
		movnAddWireRack(mp, cx, cavBottom+cavH*0.68, 0, eachW*0.88, d*0.72, 8)
		if opts.Lit {
			mp.glow.addBox(cx, cavBottom+cavH*0.52, -d*0.5+0.10, eachW*0.72, cavH*0.60, 0.02)
		}
		movnAddOvenDoor(mp, cx, cavBottom, d*0.5, eachW+0.02, cavH, 0.044, opts.Open, false)
	}

	// Heavy chrome bullnose front bumper rail & 8 rotary control knobs.
	mp.chrome.addCylinderX(-w*0.5, w*0.5, bodyH-0.04, d*0.5+0.045, 0.026, 0.026, 12)
	for i := 0; i < 8; i++ {
		kx := -w*0.44 + float64(i)*(w*0.88/7.0)
		movnAddKnob(mp, kx, cavTop+0.075, d*0.5, 0.022)
	}

	// Left side: 6 heavy commercial burners (3 columns x 2 rows).
	for col := 0; col < 3; col++ {
		bx := -w*0.38 + float64(col)*0.29
		for row := 0; row < 2; row++ {
			bz := -0.18 + float64(row)*0.34
			movnAddBurner(mp, bx, bodyH, bz, 0.092)
		}
	}

	// Right side: flat-top steel griddle plate with 3-sided splash guards.
	griddleX := w*0.5 - 0.27
	griddleW := 0.46
	mp.iron.addBox(griddleX, bodyH+0.022, 0.0, griddleW, 0.044, d*0.84)
	mp.body.addBox(griddleX+griddleW*0.5-0.01, bodyH+0.068, -0.02, 0.02, 0.06, d*0.80)
	mp.body.addBox(griddleX-griddleW*0.5+0.01, bodyH+0.068, -0.02, 0.02, 0.06, d*0.80)
	mp.body.addBox(griddleX, bodyH+0.068, -d*0.42+0.01, griddleW, 0.06, 0.02)

	// High rear riser & elevated salamander utensil shelf.
	mp.body.addBox(0, bodyH+backH*0.5, -d*0.5+0.03, w, backH, 0.06)
	shelfY := bodyH + backH - 0.04
	mp.body.addBox(0, shelfY, -d*0.5+0.19, w, 0.036, 0.32)
	mp.chrome.addCylinderX(-w*0.48, w*0.48, shelfY+0.045, -d*0.5+0.33, 0.010, 0.010, 8)
	for _, side := range []float64{-1, 1} {
		mp.chrome.addBox(side*(w*0.46), shelfY-0.08, -d*0.5+0.16, 0.024, 0.16, 0.26)
	}

	if opts.Cookware {
		movnAddStockpot(mp, -w*0.38, bodyH+0.041, -0.18, 0.125, 0.19)
		movnAddSkillet(mp, -w*0.38+0.29, bodyH+0.041, 0.16, 0.12, 0.038, 0.40+rng.rangeFloat(-0.2, 0.2))
		// Cast-iron griddle press resting on flat-top.
		mp.iron.addBox(griddleX+rng.rangeFloat(-0.04, 0.04), bodyH+0.056, 0.05, 0.16, 0.022, 0.12)
		mp.chrome.addBox(griddleX, bodyH+0.086, 0.05, 0.10, 0.014, 0.016)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Vintage 1900s Ornate Cast-Iron Wood Cookstove
// -----------------------------------------------------------------------------

func movnBuildVintage(opts movnOptions, rng *movnRNG, mp *movnParts) {
	w, d, bodyH := 1.12, 0.72, 0.84
	legH := 0.18

	// Four ornate stepped cast-iron cabriole legs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (w*0.5 - 0.08)
			lz := sz * (d*0.5 - 0.08)
			mp.iron.addBox(lx, 0.03, lz, 0.09, 0.06, 0.09)
			mp.iron.addRotatedBox(lx-sx*0.015, legH*0.55, lz-sz*0.015, 0.065, legH*0.90, 0.065, sz*0.14, 0, -sx*0.14)
		}
	}

	// Lower skirt molding & ash lip ledge.
	mp.body.addBox(0, legH+0.04, 0, w+0.06, 0.08, d+0.04)
	mp.chrome.addBox(0, legH+0.04, d*0.5+0.035, w+0.08, 0.032, 0.04)

	// Main cast-iron cookstove chest: left firebox + right baking oven.
	chestH := bodyH - legH - 0.08
	chestBottom := legH + 0.08
	mp.body.addBox(0, chestBottom+chestH*0.5, -0.02, w, chestH, d-0.04)

	// Nickel/chrome corner pilasters & side towel rail.
	for _, sx := range []float64{-1, 1} {
		mp.chrome.addBox(sx*(w*0.5-0.02), chestBottom+chestH*0.5, d*0.5-0.01, 0.042, chestH, 0.032)
	}
	mp.chrome.addCylinderZ(w*0.5+0.06, bodyH-0.06, -d*0.36, d*0.36, 0.012, 0.012, 10)
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addBox(w*0.5+0.03, bodyH-0.06, sz*d*0.32, 0.06, 0.02, 0.02)
	}

	// Left firebox door with vent slots & glowing embers behind vents when lit.
	fbX := -w * 0.28
	mp.iron.addBox(fbX, chestBottom+chestH*0.58, d*0.5+0.008, w*0.32, chestH*0.52, 0.028)
	mp.chrome.addBox(fbX, chestBottom+chestH*0.58, d*0.5+0.024, w*0.26, chestH*0.42, 0.008)
	if opts.Lit {
		for i := -2; i <= 2; i++ {
			mp.glow.addBox(fbX+float64(i)*0.042, chestBottom+chestH*0.58, d*0.5+0.026, 0.020, 0.09, 0.008)
		}
	}
	// Ash pan door below firebox.
	mp.iron.addBox(fbX, chestBottom+chestH*0.18, d*0.5+0.008, w*0.30, chestH*0.20, 0.026)
	mp.chrome.addBox(fbX, chestBottom+chestH*0.18, d*0.5+0.026, 0.12, 0.018, 0.016)

	// Right oven door (ajar when open) with circular chrome temperature dial.
	ovX := w * 0.18
	ovW := w * 0.44
	ovH := chestH * 0.78
	movnAddWireRack(mp, ovX, chestBottom+ovH*0.45, 0.06, ovW*0.80, d*0.60, 7)
	movnAddOvenDoor(mp, ovX, chestBottom+chestH*0.10, d*0.5, ovW, ovH, 0.034, opts.Open, false)
	if !opts.Open {
		mp.chrome.addCylinderZ(ovX, chestBottom+chestH*0.52, d*0.5+0.032, d*0.5+0.052, 0.056, 0.052, 14)
	}

	// Overhanging cast-iron cooktop with 4 circular stove eyes.
	mp.iron.addBox(0, bodyH+0.022, 0, w+0.08, 0.044, d+0.06)
	eyePos := [4][2]float64{{-0.30, 0.14}, {-0.30, -0.14}, {0.10, 0.14}, {0.10, -0.14}}
	for _, ep := range eyePos {
		mp.iron.addCylinderY(ep[0], bodyH+0.044, bodyH+0.054, ep[1], 0.105, 0.102, 16)
		mp.chrome.addTorusY(ep[0], bodyH+0.052, ep[1], 0.102, 0.008, 16, 6)
	}

	// Raised ornate backsplash & warming closet.
	backH := 0.48
	mp.body.addBox(0, bodyH+0.04+backH*0.5, -d*0.5+0.04, w, backH, 0.08)
	mp.body.addBox(0, bodyH+backH-0.06, -d*0.5+0.16, w*0.96, 0.18, 0.24)
	mp.chrome.addBox(0, bodyH+backH-0.06, -d*0.5+0.285, w*0.88, 0.13, 0.014)

	// Tall vertical stovepipe chimney rising from rear center-left.
	pipeX := -0.22
	pipeZ := -d*0.5 + 0.12
	mp.iron.addCylinderY(pipeX, bodyH+0.04, 1.72, pipeZ, 0.072, 0.072, 14)
	mp.chrome.addCylinderY(pipeX, bodyH+0.06, bodyH+0.12, pipeZ, 0.084, 0.084, 14)

	if opts.Cookware {
		movnAddCopperKettle(mp, -0.30+rng.rangeFloat(-0.015, 0.015), bodyH+0.054, 0.14, 0.095)
		movnAddStockpot(mp, 0.10, bodyH+0.054, -0.14, 0.095, 0.11)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Commercial 3-Deck Artisan Bread Bakery Oven
// -----------------------------------------------------------------------------

func movnBuildBakery(opts movnOptions, rng *movnRNG, mp *movnParts) {
	w, d := 1.36, 0.96
	standH := 0.56
	deckH := 0.34
	decks := 3

	// Heavy tubular steel stand with 4 legs & lower sheet-pan storage shelf.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mp.iron.addBox(sx*(w*0.5-0.05), standH*0.5, sz*(d*0.5-0.05), 0.06, standH, 0.06)
			mp.chrome.addCylinderY(sx*(w*0.5-0.05), 0, 0.025, sz*(d*0.5-0.05), 0.045, 0.040, 10)
		}
	}
	mp.body.addBox(0, 0.16, 0, w-0.06, 0.032, d-0.08)

	// 3 stacked insulated baking decks.
	ctrlW := 0.24
	chamberW := w - ctrlW - 0.08
	chamberX := -ctrlW * 0.5

	for i := 0; i < decks; i++ {
		y0 := standH + float64(i)*deckH
		// Outer deck enclosure & right-side control column.
		mp.body.addBox(0, y0+deckH*0.5, -0.03, w, deckH-0.012, d-0.06)
		// Recessed stone baking chamber floor & dark interior.
		mp.iron.addBox(chamberX, y0+0.035, 0.02, chamberW, 0.03, d-0.14)
		mp.iron.addBox(chamberX, y0+deckH*0.5, -d*0.5+0.10, chamberW, deckH-0.08, 0.02)

		if opts.Lit {
			mp.glow.addBox(chamberX, y0+deckH-0.06, 0.0, chamberW*0.76, 0.018, d*0.55)
		}

		// Baking loaves inside each deck when cookware enabled.
		if opts.Cookware {
			for l := 0; l < 3; l++ {
				lx := chamberX - chamberW*0.30 + float64(l)*(chamberW*0.30) + rng.rangeFloat(-0.015, 0.015)
				lz := 0.08 + rng.rangeFloat(-0.04, 0.04)
				mp.cookware.addDome(lx, y0+0.05, lz, 0.11, 0.085, 0.075, 5, 12)
			}
		}

		// Glass viewing door (middle deck ajar when -open=true).
		doorOpen := opts.Open && i == 1
		movnAddOvenDoor(mp, chamberX, y0+0.03, d*0.5-0.03, chamberW, deckH-0.06, 0.032, doorOpen, true)

		// Right-side control column: steam pressure gauge, temp knob, indicator lamp.
		ctrlX := w*0.5 - ctrlW*0.5
		mp.iron.addBox(ctrlX, y0+deckH*0.5, d*0.5-0.02, ctrlW-0.03, deckH-0.04, 0.02)
		mp.chrome.addCylinderZ(ctrlX, y0+deckH*0.68, d*0.5-0.01, d*0.5+0.018, 0.042, 0.038, 14)
		movnAddKnob(mp, ctrlX-0.04, y0+deckH*0.30, d*0.5-0.01, 0.020)
		if opts.Lit {
			mp.glow.addCylinderZ(ctrlX+0.045, y0+deckH*0.30, d*0.5-0.01, d*0.5+0.014, 0.014, 0.014, 10)
		}
	}

	// Overhanging top steam exhaust canopy hood & flue stub.
	hoodY := standH + float64(decks)*deckH
	hoodH := 0.22
	mp.body.addBox(0, hoodY+hoodH*0.5, 0.08, w+0.06, hoodH, d+0.18)
	mp.chrome.addBox(0, hoodY+0.015, d*0.5+0.175, w+0.06, 0.026, 0.016)
	mp.iron.addCylinderY(0, hoodY+hoodH, hoodY+hoodH+0.14, -0.10, 0.11, 0.11, 14)

	// Cooling tray with extra loaves on lower rack when cookware enabled.
	if opts.Cookware {
		mp.chrome.addBox(0, 0.185, 0.04, 0.68, 0.016, 0.44)
		for l := 0; l < 2; l++ {
			mp.cookware.addDome(-0.16+float64(l)*0.32, 0.193, 0.04, 0.11, 0.08, 0.075, 5, 12)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 6: 1950s Retro Enameled Gas Stove
// -----------------------------------------------------------------------------

func movnBuildRetro(opts movnOptions, rng *movnRNG, mp *movnParts) {
	w, d, bodyH := 0.88, 0.68, 0.90
	kickH := 0.08
	backH := 0.28

	// Recessed dark toe-kick with bright chrome wrap-around trim.
	mp.iron.addBox(0, kickH*0.5, -0.02, w*0.92, kickH, d*0.86)
	mp.chrome.addBox(0, kickH+0.016, d*0.5+0.008, w+0.01, 0.028, 0.020)

	// Main enameled cabinet body.
	cavBottom := kickH + 0.04
	cavTop := bodyH - 0.15
	cavH := cavTop - cavBottom
	mp.body.addBox(0, kickH+(bodyH-kickH)*0.5, -0.02, w, bodyH-kickH, d-0.04)

	// Classic 1950s chrome side spear trim strips.
	for _, side := range []float64{-1, 1} {
		mp.chrome.addBox(side*(w*0.5+0.008), bodyH-0.14, 0.04, 0.016, 0.024, d*0.76)
	}

	// Split 1950s front doors: left wide windowed oven door + right narrow storage/broiler door.
	ovenW := w * 0.62
	sideW := w * 0.30
	ovenX := -w*0.5 + ovenW*0.5 + 0.02
	sideX := w*0.5 - sideW*0.5 - 0.02

	// Wire rack & optional glow inside main oven.
	movnAddWireRack(mp, ovenX, cavBottom+cavH*0.42, 0.04, ovenW*0.82, d*0.66, 8)
	if opts.Lit {
		mp.glow.addBox(ovenX, cavBottom+cavH*0.52, -0.18, ovenW*0.68, cavH*0.56, 0.02)
	}
	movnAddOvenDoor(mp, ovenX, cavBottom, d*0.5-0.02, ovenW, cavH, 0.038, opts.Open, true)

	// Right-hand retro compartment door with vertical chrome handle & medallion.
	mp.body.addBox(sideX, cavBottom+cavH*0.5, d*0.5, sideW, cavH, 0.036)
	mp.chrome.addBox(sideX-sideW*0.32, cavBottom+cavH*0.62, d*0.5+0.036, 0.018, 0.16, 0.020)
	mp.chrome.addCylinderZ(sideX, cavBottom+cavH*0.82, d*0.5+0.016, d*0.5+0.028, 0.026, 0.022, 12)

	// Chrome control bezel strip & 5 retro knobs.
	mp.chrome.addBox(0, cavTop+0.075, d*0.5-0.01, w*0.96, 0.11, 0.024)
	for i := 0; i < 5; i++ {
		kx := -w*0.38 + float64(i)*(w*0.76/4.0)
		movnAddKnob(mp, kx, cavTop+0.075, d*0.5+0.002, 0.024)
	}

	// Enameled stovetop with 4 burners & grates.
	mp.body.addBox(0, bodyH+0.01, 0, w+0.02, 0.024, d+0.02)
	burners := [4][2]float64{{-0.24, 0.13}, {0.24, 0.13}, {-0.24, -0.14}, {0.24, -0.14}}
	for _, b := range burners {
		movnAddBurner(mp, b[0], bodyH+0.022, b[1], 0.072)
	}

	// Tall 1950s sculpted backsplash with chrome clock bezel & condiment rail.
	mp.body.addBox(0, bodyH+backH*0.5, -d*0.5+0.055, w, backH, 0.11)
	mp.chrome.addBox(0, bodyH+backH+0.012, -d*0.5+0.055, w+0.02, 0.024, 0.12)
	// Round chrome clock housing in center of backsplash.
	mp.chrome.addCylinderZ(0, bodyH+backH*0.56, -d*0.5+0.10, -d*0.5+0.13, 0.072, 0.068, 16)
	if opts.Lit {
		mp.glow.addCylinderZ(0, bodyH+backH*0.56, -d*0.5+0.125, -d*0.5+0.136, 0.054, 0.054, 16)
	}
	// Chrome condiment shelf rail.
	mp.chrome.addCylinderX(-w*0.44, w*0.44, bodyH+backH*0.18, -d*0.5+0.15, 0.008, 0.008, 8)

	if opts.Cookware {
		movnAddCopperKettle(mp, 0.24+rng.rangeFloat(-0.01, 0.01), bodyH+0.062, 0.13, 0.088)
		movnAddStockpot(mp, -0.24, bodyH+0.062, -0.14, 0.095, 0.115)
	}
}

// -----------------------------------------------------------------------------
// Scene Assembly, Grounding & GLB Export
// -----------------------------------------------------------------------------

func movnBuildScene(opts movnOptions) (*scenemodel.Built, movnResult, error) {
	colorName := opts.Color
	if colorName == "" {
		colorName = movnDefaultColorForPreset(opts.Preset)
	}

	rng := movnNewRNG(opts.Seed)
	mp := movnNewParts()

	switch opts.Preset {
	case "range":
		movnBuildRange(opts, rng, mp)
	case "pizza":
		movnBuildPizza(opts, rng, mp)
	case "commercial":
		movnBuildCommercial(opts, rng, mp)
	case "vintage":
		movnBuildVintage(opts, rng, mp)
	case "bakery":
		movnBuildBakery(opts, rng, mp)
	case "retro":
		movnBuildRetro(opts, rng, mp)
	default:
		return nil, movnResult{}, fmt.Errorf("gen mesh oven: unknown style %q", opts.Preset)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range mp.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		scale := float32(opts.Scale)
		shiftY := float32(minY)
		for _, sm := range mp.all() {
			for i := range sm.positions {
				p := sm.positions[i]
				sm.positions[i] = math3d.Vec3{
					X: p.X * scale,
					Y: (p.Y - shiftY) * scale,
					Z: p.Z * scale,
				}
			}
		}
	}

	ironMat := scenemodel.Material{
		Name:      "oven_cast_iron",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
		Roughness: 0.72,
		Metallic:  0.78,
	}
	chromeMat := scenemodel.Material{
		Name:      "oven_chrome",
		BaseColor: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.96,
	}
	glassMat := scenemodel.Material{
		Name:               "oven_glass",
		BaseColor:          math3d.Vec4{X: 0.72, Y: 0.80, Z: 0.85, W: 0.30},
		Roughness:          0.06,
		Metallic:           0.05,
		Clearcoat:          0.95,
		ClearcoatRoughness: 0.04,
		AlphaMode:          render3d.AlphaBlend,
	}
	glowMat := scenemodel.Material{
		Name:      "oven_glow",
		BaseColor: math3d.Vec4{X: 1.0, Y: 0.56, Z: 0.18, W: 1.0},
		Roughness: 0.20,
		Metallic:  0.0,
		Emissive:  math3d.Vec3{X: 2.4, Y: 1.15, Z: 0.25},
	}
	woodMat := scenemodel.Material{
		Name:      "oven_wood",
		BaseColor: math3d.Vec4{X: 0.48, Y: 0.31, Z: 0.18, W: 1.0},
		Roughness: 0.78,
		Metallic:  0.0,
	}

	entries := []struct {
		sm  *movnSubmesh
		mat scenemodel.Material
	}{
		{mp.body, movnBodyMaterial(colorName, opts.Preset)},
		{mp.iron, ironMat},
		{mp.chrome, chromeMat},
		{mp.glass, glassMat},
		{mp.glow, glowMat},
		{mp.cookware, movnCookwareMaterial(opts.Preset)},
		{mp.wood, woodMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.sm.empty() {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.WithArea(e.sm.positions, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	objName := "oven_" + opts.Preset
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, movnResult{}, fmt.Errorf("gen mesh oven: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{objName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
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

	rep := movnResult{
		Preset:    opts.Preset,
		Color:     colorName,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Cookware:  opts.Cookware,
		Open:      opts.Open,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: movnCleanVec3(bMin),
		BoundsMax: movnCleanVec3(bMax),
	}
	return built, rep, nil
}

func movnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshoven-*.tmp")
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

func movnWriteGLB(outPath string, opts movnOptions) (movnResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return movnResult{}, errors.New("gen mesh oven: output path is required")
	}
	built, rep, err := movnBuildScene(opts)
	if err != nil {
		return movnResult{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return movnResult{}, fmt.Errorf("gen mesh oven: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return movnResult{}, fmt.Errorf("gen mesh oven: mkdir: %w", err)
	}
	if err := movnWriteFileAtomic(outPath, glbBytes); err != nil {
		return movnResult{}, fmt.Errorf("gen mesh oven: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
