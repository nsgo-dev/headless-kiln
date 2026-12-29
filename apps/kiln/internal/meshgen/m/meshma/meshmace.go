package meshma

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
	mmceDefaultPreset  = "flanged"
	mmceDefaultScale   = 1.0
	mmceDefaultFlanges = 6
	mmceDefaultSpikes  = true
	mmceDefaultStand   = false
	mmceDefaultFinish  = "steel"
	mmceDefaultSeed    = int64(1)

	mmceMinFlanges = 4
	mmceMaxFlanges = 10
)

var MeshmaceCommand = &clikit.Command{
	Name:    "meshmace",
	Summary: "Generate procedural medieval flanged mace, morningstar, paladin mace, war-maul, royal scepter, and studded war club GLBs",
	Define:  mmceDefine,
}

type mmceOptions struct {
	Preset  string
	Scale   float64
	Flanges int
	Spikes  bool
	Stand   bool
	Finish  string
	Seed    int64
}

type mmceReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Flanges   int        `json:"flanges"`
	Spikes    bool       `json:"spikes"`
	Stand     bool       `json:"stand"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmceResult struct {
	clikit.Result
	mmceReport
}

func mmceDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		flanges int
		spikes  bool
		stand   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmceDefaultPreset, "mace `style`: flanged, morningstar, paladin, maul, scepter, or club")
	fs.Float64Var(&scale, "scale", mmceDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&flanges, "flanges", mmceDefaultFlanges, "number of flanges, spike columns, or stud rows `N` (4..10)")
	fs.BoolVar(&spikes, "spikes", mmceDefaultSpikes, "include crown or head thrusting spikes")
	fs.BoolVar(&stand, "stand", mmceDefaultStand, "include oak weapon display plinth")
	fs.StringVar(&finish, "finish", mmceDefaultFinish, "metal `finish`: steel, darkiron, gold, bronze, or weathered")
	fs.Int64Var(&seed, "seed", mmceDefaultSeed, "deterministic PRNG `seed` for subtle craft variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mace takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mace needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mmceValidPreset(preset) {
			return clikit.Usagef("-style must be flanged, morningstar, paladin, maul, scepter, or club, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mmceValidFinish(finish) {
			return clikit.Usagef("-finish must be steel, darkiron, gold, bronze, or weathered, got %q", finish)
		}

		if !mmceIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if flanges < mmceMinFlanges || flanges > mmceMaxFlanges {
			return clikit.Usagef("-flanges must be in [%d, %d], got %d", mmceMinFlanges, mmceMaxFlanges, flanges)
		}

		opts := mmceOptions{
			Preset:  preset,
			Scale:   scale,
			Flanges: flanges,
			Spikes:  spikes,
			Stand:   stand,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mmceWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmceResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmace"},
			mmceReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, flanges=%d, spikes=%t, stand=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Flanges, rep.Spikes, rep.Stand, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmceValidPreset(p string) bool {
	switch p {
	case "flanged", "morningstar", "paladin", "maul", "scepter", "club":
		return true
	default:
		return false
	}
}

func mmceValidFinish(f string) bool {
	switch f {
	case "steel", "darkiron", "gold", "bronze", "weathered":
		return true
	default:
		return false
	}
}

func mmceIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmceCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mmceCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmceCleanFloat(v[0]), mmceCleanFloat(v[1]), mmceCleanFloat(v[2])}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG
// ---------------------------------------------------------------------------

type mmceRNG struct {
	state uint64
}

func mmceNewRNG(seed int64) *mmceRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmceRNG{state: s}
}

func (r *mmceRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mmceRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmceRNG) jitter(frac float64) float64 {
	return 1.0 + (r.float64()*2.0-1.0)*frac
}

// ---------------------------------------------------------------------------
// Procedural Mesh Builder
// ---------------------------------------------------------------------------

type mmceSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmceSubmesh) addVertex(pos, norm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, pos)
	m.normals = append(m.normals, mmceNormalize3(norm))
	m.uvs = append(m.uvs, uv)
	return idx
}

func (m *mmceSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmceSubmesh) addFlatTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := mmceSub3(p1, p0)
	e2 := mmceSub3(p2, p0)
	n := mmceNormalize3(mmceCross3(e1, e2))
	i0 := m.addVertex(p0, n, uv0)
	i1 := m.addVertex(p1, n, uv1)
	i2 := m.addVertex(p2, n, uv2)
	m.addTri(i0, i1, i2)
}

func (m *mmceSubmesh) addFlatQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := mmceSub3(p1, p0)
	e2 := mmceSub3(p2, p0)
	n := mmceNormalize3(mmceCross3(e1, e2))
	i0 := m.addVertex(p0, n, uv0)
	i1 := m.addVertex(p1, n, uv1)
	i2 := m.addVertex(p2, n, uv2)
	i3 := m.addVertex(p3, n, uv3)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mmceSubmesh) minY() float64 {
	if len(m.positions) == 0 {
		return math.Inf(1)
	}
	lo := math.Inf(1)
	for _, p := range m.positions {
		if float64(p.Y) < lo {
			lo = float64(p.Y)
		}
	}
	return lo
}

func (m *mmceSubmesh) transform(dy, scale float64) {
	s := float32(scale)
	off := float32(dy)
	for i := range m.positions {
		m.positions[i] = math3d.Vec3{
			X: m.positions[i].X * s,
			Y: (m.positions[i].Y + off) * s,
			Z: m.positions[i].Z * s,
		}
	}
}

// addLathe revolves a slice of (radius, y) rings around the Y axis.
// Rings must be ordered from bottom to top (increasing y).
func (m *mmceSubmesh) addLathe(rings [][2]float64, segs int, capBot, capTop bool) {
	if len(rings) < 2 || segs < 3 {
		return
	}
	ringCount := len(rings)
	yMin := rings[0][1]
	ySpan := rings[ringCount-1][1] - yMin
	if ySpan <= 1e-9 {
		ySpan = 1.0
	}

	// Precompute 2D outward radial normals for each ring.
	nr := make([][2]float64, ringCount)
	for i := 0; i < ringCount; i++ {
		var dr, dy float64
		switch {
		case i == 0:
			dr = rings[1][0] - rings[0][0]
			dy = rings[1][1] - rings[0][1]
		case i == ringCount-1:
			dr = rings[i][0] - rings[i-1][0]
			dy = rings[i][1] - rings[i-1][1]
		default:
			dr = rings[i+1][0] - rings[i-1][0]
			dy = rings[i+1][1] - rings[i-1][1]
		}
		// Tangent is (dr, dy); outward normal in (r, y) plane is (dy, -dr).
		len2 := math.Hypot(dy, -dr)
		if len2 < 1e-9 {
			nr[i] = [2]float64{1, 0}
		} else {
			nr[i] = [2]float64{dy / len2, -dr / len2}
		}
	}

	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for i, ring := range rings {
		r, y := ring[0], ring[1]
		v := float32((y - yMin) / ySpan)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := math3d.Vec3{X: float32(r * ca), Y: float32(y), Z: float32(r * sa)}
			norm := math3d.Vec3{
				X: float32(nr[i][0] * ca),
				Y: float32(nr[i][1]),
				Z: float32(nr[i][0] * sa),
			}
			m.addVertex(pos, norm, math3d.Vec2{X: float32(u), Y: v})
		}
	}

	for i := 0; i < ringCount-1; i++ {
		row0 := base + uint32(i)*stride
		row1 := base + uint32(i+1)*stride
		for s := 0; s < segs; s++ {
			a := row0 + uint32(s)
			b := row0 + uint32(s+1)
			c := row1 + uint32(s+1)
			d := row1 + uint32(s)
			// Outward CCW winding when viewed from outside (+r).
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}

	if capBot && rings[0][0] > 1e-6 {
		m.addDisk(rings[0][1], rings[0][0], segs, false)
	}
	if capTop && rings[ringCount-1][0] > 1e-6 {
		m.addDisk(rings[ringCount-1][1], rings[ringCount-1][0], segs, true)
	}
}

func (m *mmceSubmesh) addDisk(y, r float64, segs int, faceUp bool) {
	if r <= 1e-6 || segs < 3 {
		return
	}
	ny := float32(-1)
	if faceUp {
		ny = 1
	}
	n := math3d.Vec3{Y: ny}
	center := m.addVertex(math3d.Vec3{Y: float32(y)}, n, math3d.Vec2{X: 0.5, Y: 0.5})
	first := uint32(len(m.positions))
	for s := 0; s <= segs; s++ {
		ang := float64(s) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(
			math3d.Vec3{X: float32(r * ca), Y: float32(y), Z: float32(r * sa)},
			n,
			math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)},
		)
	}
	for s := 0; s < segs; s++ {
		i0 := first + uint32(s)
		i1 := first + uint32(s+1)
		if faceUp {
			m.addTri(center, i1, i0)
		} else {
			m.addTri(center, i0, i1)
		}
	}
}

func (m *mmceSubmesh) addCylinder(y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	m.addLathe([][2]float64{{r0, y0}, {r1, y1}}, segs, capBot, capTop)
}

// addFlutedShaft builds a shaft whose cross-section alternates between outer ridges and concave flutes.
func (m *mmceSubmesh) addFlutedShaft(y0, y1, r0, r1, fluteDepth float64, flutes int) {
	if flutes < 4 {
		flutes = 4
	}
	segs := flutes * 2
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)
	rings := 6
	for rIdx := 0; rIdx <= rings; rIdx++ {
		t := float64(rIdx) / float64(rings)
		y := y0 + (y1-y0)*t
		rBase := r0 + (r1-r0)*t
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			r := rBase
			if s%2 == 1 {
				r = rBase * (1.0 - fluteDepth)
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := math3d.Vec3{X: float32(r * ca), Y: float32(y), Z: float32(r * sa)}
			norm := math3d.Vec3{X: float32(ca), Y: 0, Z: float32(sa)}
			m.addVertex(pos, norm, math3d.Vec2{X: float32(u), Y: float32(t)})
		}
	}
	for rIdx := 0; rIdx < rings; rIdx++ {
		row0 := base + uint32(rIdx)*stride
		row1 := base + uint32(rIdx+1)*stride
		for s := 0; s < segs; s++ {
			a := row0 + uint32(s)
			b := row0 + uint32(s+1)
			c := row1 + uint32(s+1)
			d := row1 + uint32(s)
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}
	m.addDisk(y0, r0*(1.0-0.5*fluteDepth), segs, false)
	m.addDisk(y1, r1*(1.0-0.5*fluteDepth), segs, true)
}

func (m *mmceSubmesh) addTorus(centerY, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || minorR <= 1e-6 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			pos := math3d.Vec3{
				X: float32(r * ct),
				Y: float32(centerY + minorR*sp),
				Z: float32(r * st),
			}
			norm := math3d.Vec3{
				X: float32(cp * ct),
				Y: float32(sp),
				Z: float32(cp * st),
			}
			m.addVertex(pos, norm, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for i := 0; i < majSegs; i++ {
		row0 := base + uint32(i)*stride
		row1 := base + uint32(i+1)*stride
		for j := 0; j < minSegs; j++ {
			a := row0 + uint32(j)
			b := row0 + uint32(j+1)
			c := row1 + uint32(j+1)
			d := row1 + uint32(j)
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func (m *mmceSubmesh) addSphere(cx, cy, cz, r float64, latSegs, lonSegs int) {
	if latSegs < 4 || lonSegs < 6 || r <= 1e-6 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(lonSegs + 1)
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := -0.5*math.Pi + v*math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			pos := math3d.Vec3{
				X: float32(cx + r*nx),
				Y: float32(cy + r*ny),
				Z: float32(cz + r*nz),
			}
			norm := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			m.addVertex(pos, norm, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		row0 := base + uint32(lat)*stride
		row1 := base + uint32(lat+1)*stride
		for lon := 0; lon < lonSegs; lon++ {
			a := row0 + uint32(lon)
			b := row0 + uint32(lon+1)
			c := row1 + uint32(lon+1)
			d := row1 + uint32(lon)
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}
}

// addCone adds an oriented sharp cone or pyramid from basePt to tipPt with base radius r.
func (m *mmceSubmesh) addCone(basePt, tipPt math3d.Vec3, r float64, segs int) {
	if segs < 3 || r <= 1e-6 {
		return
	}
	axis := mmceSub3(tipPt, basePt)
	h := mmceLen3(axis)
	if h <= 1e-6 {
		return
	}
	dir := mmceScale3(axis, 1.0/h)
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(mmceDot3(dir, up))) > 0.95 {
		up = math3d.Vec3{X: 1}
	}
	uAxis := mmceNormalize3(mmceCross3(up, dir))
	vAxis := mmceNormalize3(mmceCross3(dir, uAxis))

	ringPts := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := float32(math.Cos(ang)*r), float32(math.Sin(ang)*r)
		ringPts[i] = mmceAdd3(basePt, mmceAdd3(mmceScale3(uAxis, ca), mmceScale3(vAxis, sa)))
	}

	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		// Side facet facing outward.
		m.addFlatTri(ringPts[i], ringPts[next], tipPt,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: 0.5 * (u0 + u1), Y: 1},
		)
		// Base cap facing -dir.
		m.addFlatTri(basePt, ringPts[next], ringPts[i],
			math3d.Vec2{X: 0.5, Y: 0.5},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u0, Y: 0},
		)
	}
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with side lengths (sx, sy, sz).
func (m *mmceSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p := [8]math3d.Vec3{
		{X: float32(cx - hx), Y: float32(cy - hy), Z: float32(cz - hz)},
		{X: float32(cx + hx), Y: float32(cy - hy), Z: float32(cz - hz)},
		{X: float32(cx + hx), Y: float32(cy + hy), Z: float32(cz - hz)},
		{X: float32(cx - hx), Y: float32(cy + hy), Z: float32(cz - hz)},
		{X: float32(cx - hx), Y: float32(cy - hy), Z: float32(cz + hz)},
		{X: float32(cx + hx), Y: float32(cy - hy), Z: float32(cz + hz)},
		{X: float32(cx + hx), Y: float32(cy + hy), Z: float32(cz + hz)},
		{X: float32(cx - hx), Y: float32(cy + hy), Z: float32(cz + hz)},
	}
	uv0 := math3d.Vec2{X: 0, Y: 0}
	uv1 := math3d.Vec2{X: 1, Y: 0}
	uv2 := math3d.Vec2{X: 1, Y: 1}
	uv3 := math3d.Vec2{X: 0, Y: 1}

	m.addFlatQuad(p[4], p[5], p[6], p[7], uv0, uv1, uv2, uv3) // +Z
	m.addFlatQuad(p[1], p[0], p[3], p[2], uv0, uv1, uv2, uv3) // -Z
	m.addFlatQuad(p[5], p[1], p[2], p[6], uv0, uv1, uv2, uv3) // +X
	m.addFlatQuad(p[0], p[4], p[7], p[3], uv0, uv1, uv2, uv3) // -X
	m.addFlatQuad(p[7], p[6], p[2], p[3], uv0, uv1, uv2, uv3) // +Y
	m.addFlatQuad(p[0], p[1], p[5], p[4], uv0, uv1, uv2, uv3) // -Y
}

// mmceFlangePoint defines one cross-section station of a radial Gothic mace flange.
type mmceFlangePoint struct {
	y         float64
	rInner    float64
	rOuter    float64
	halfThick float64
}

// addFlange builds a closed beveled blade protruding radially at angle around the Y axis.
func (m *mmceSubmesh) addFlange(angle float64, profile []mmceFlangePoint) {
	if len(profile) < 2 {
		return
	}
	ca, sa := math.Cos(angle), math.Sin(angle)
	tx, tz := -sa, ca // tangent perpendicular to radial direction

	pt := func(r, y, t float64) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(r*ca + t*tx),
			Y: float32(y),
			Z: float32(r*sa + t*tz),
		}
	}

	n := len(profile)
	for i := 0; i < n-1; i++ {
		p0, p1 := profile[i], profile[i+1]
		v0 := float32(i) / float32(n-1)
		v1 := float32(i+1) / float32(n-1)
		// Tapered outer edge thickness for sharp beveled look.
		e0 := p0.halfThick * 0.22
		e1 := p1.halfThick * 0.22

		in0L, in0R := pt(p0.rInner, p0.y, -p0.halfThick), pt(p0.rInner, p0.y, p0.halfThick)
		in1L, in1R := pt(p1.rInner, p1.y, -p1.halfThick), pt(p1.rInner, p1.y, p1.halfThick)
		out0L, out0R := pt(p0.rOuter, p0.y, -e0), pt(p0.rOuter, p0.y, e0)
		out1L, out1R := pt(p1.rOuter, p1.y, -e1), pt(p1.rOuter, p1.y, e1)

		// Left bevel face (-tangent).
		m.addFlatQuad(in0L, in1L, out1L, out0L,
			math3d.Vec2{X: 0, Y: v0}, math3d.Vec2{X: 0, Y: v1},
			math3d.Vec2{X: 1, Y: v1}, math3d.Vec2{X: 1, Y: v0})
		// Right bevel face (+tangent).
		m.addFlatQuad(out0R, out1R, in1R, in0R,
			math3d.Vec2{X: 1, Y: v0}, math3d.Vec2{X: 1, Y: v1},
			math3d.Vec2{X: 0, Y: v1}, math3d.Vec2{X: 0, Y: v0})
		// Outer striking edge (+radial).
		m.addFlatQuad(out0L, out1L, out1R, out0R,
			math3d.Vec2{X: 0, Y: v0}, math3d.Vec2{X: 0, Y: v1},
			math3d.Vec2{X: 1, Y: v1}, math3d.Vec2{X: 1, Y: v0})
		// Inner root face (-radial).
		m.addFlatQuad(in0L, in0R, in1R, in1L,
			math3d.Vec2{X: 0, Y: v0}, math3d.Vec2{X: 1, Y: v0},
			math3d.Vec2{X: 1, Y: v1}, math3d.Vec2{X: 0, Y: v1})
	}

	// Bottom and top caps.
	pb := profile[0]
	eb := pb.halfThick * 0.22
	m.addFlatQuad(
		pt(pb.rInner, pb.y, -pb.halfThick),
		pt(pb.rOuter, pb.y, -eb),
		pt(pb.rOuter, pb.y, eb),
		pt(pb.rInner, pb.y, pb.halfThick),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1},
	)
	ptop := profile[n-1]
	et := ptop.halfThick * 0.22
	m.addFlatQuad(
		pt(ptop.rInner, ptop.y, ptop.halfThick),
		pt(ptop.rOuter, ptop.y, et),
		pt(ptop.rOuter, ptop.y, -et),
		pt(ptop.rInner, ptop.y, -ptop.halfThick),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1},
	)
}

// addOctaGem builds a faceted octagonal crystal gem centered at (cx, cy, cz).
func (m *mmceSubmesh) addOctaGem(cx, cy, cz, rx, ry, rz float64) {
	segs := 8
	top := math3d.Vec3{X: float32(cx), Y: float32(cy + ry), Z: float32(cz)}
	bot := math3d.Vec3{X: float32(cx), Y: float32(cy - ry), Z: float32(cz)}
	mid := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		mid[i] = math3d.Vec3{
			X: float32(cx + rx*math.Cos(ang)),
			Y: float32(cy),
			Z: float32(cz + rz*math.Sin(ang)),
		}
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		u0, u1 := float32(i)/float32(segs), float32(i+1)/float32(segs)
		m.addFlatTri(mid[next], mid[i], top,
			math3d.Vec2{X: u1, Y: 0.5}, math3d.Vec2{X: u0, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		m.addFlatTri(mid[i], mid[next], bot,
			math3d.Vec2{X: u0, Y: 0.5}, math3d.Vec2{X: u1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 0})
	}
}

// addGripWrap adds a ribbed stitched leather or velvet grip wrap along [y0, y1].
func (m *mmceSubmesh) addGripWrap(y0, y1, r float64, bands int) {
	if bands < 4 {
		bands = 4
	}
	rings := make([][2]float64, 0, bands*2+3)
	rings = append(rings, [2]float64{r * 0.96, y0})
	span := y1 - y0
	for i := 0; i < bands; i++ {
		tMid := (float64(i) + 0.5) / float64(bands)
		tEnd := float64(i+1) / float64(bands)
		rings = append(rings, [2]float64{r * 1.045, y0 + span*tMid})
		if i < bands-1 {
			rings = append(rings, [2]float64{r * 0.975, y0 + span*tEnd})
		}
	}
	rings = append(rings, [2]float64{r * 0.96, y1})
	m.addLathe(rings, 18, true, true)
}

// addRivetRing places small spherical brass rivets around the shaft or collar at y.
func (m *mmceSubmesh) addRivetRing(y, radius, rivetR float64, count int) {
	for i := 0; i < count; i++ {
		ang := float64(i) / float64(count) * 2.0 * math.Pi
		m.addSphere(radius*math.Cos(ang), y, radius*math.Sin(ang), rivetR, 5, 8)
	}
}

// ---------------------------------------------------------------------------
// Vector math helpers
// ---------------------------------------------------------------------------

func mmceAdd3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mmceSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mmceScale3(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mmceDot3(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mmceCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mmceLen3(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func mmceNormalize3(a math3d.Vec3) math3d.Vec3 {
	l := mmceLen3(a)
	if l < 1e-7 {
		return math3d.Vec3{Y: 1}
	}
	return mmceScale3(a, 1.0/l)
}

// ---------------------------------------------------------------------------
// Preset Geometry Builders
// ---------------------------------------------------------------------------

type mmceParts struct {
	head   *mmceSubmesh
	collar *mmceSubmesh
	shaft  *mmceSubmesh
	grip   *mmceSubmesh
	pommel *mmceSubmesh
	stand  *mmceSubmesh
}

// mmceBuildFlanged builds a classic 15th-century Gothic flanged knight's mace (~0.68m).
func mmceBuildFlanged(opts mmceOptions, rng *mmceRNG, p *mmceParts) {
	shaftR := 0.015 * rng.jitter(0.03)

	// Spiked pommel at bottom.
	p.pommel.addLathe([][2]float64{
		{0.002, 0.000},
		{0.014, 0.020},
		{0.024, 0.036},
		{0.022, 0.048},
		{shaftR * 1.05, 0.060},
	}, 12, false, true)
	p.collar.addTorus(0.060, shaftR*1.12, 0.0045, 16, 8)

	// Stitched leather grip.
	p.grip.addGripWrap(0.062, 0.215, shaftR*1.18, 9)

	// Flared handguard ring and brass collar above grip.
	p.collar.addLathe([][2]float64{
		{shaftR * 1.15, 0.214},
		{shaftR * 2.05, 0.228},
		{shaftR * 1.90, 0.236},
		{shaftR * 1.15, 0.246},
	}, 18, true, true)
	p.collar.addRivetRing(0.232, shaftR*1.98, 0.0028, 8)

	// Fluted steel shaft.
	p.shaft.addFlutedShaft(0.244, 0.455, shaftR*1.04, shaftR*1.16, 0.14, 8)

	// Neck collar below mace head.
	p.collar.addLathe([][2]float64{
		{shaftR * 1.15, 0.452},
		{0.026, 0.464},
		{0.028, 0.476},
		{0.024, 0.486},
	}, 16, true, true)
	p.collar.addRivetRing(0.470, 0.027, 0.0032, opts.Flanges)

	// Head core barrel.
	p.head.addLathe([][2]float64{
		{0.022, 0.484},
		{0.026, 0.540},
		{0.024, 0.610},
		{0.018, 0.635},
	}, 16, true, true)

	// Gothic ogee-profiled vertical flanges.
	flangeReach := 0.072 * rng.jitter(0.03)
	flangeProfile := []mmceFlangePoint{
		{y: 0.486, rInner: 0.020, rOuter: 0.030, halfThick: 0.0055},
		{y: 0.515, rInner: 0.022, rOuter: flangeReach * 0.72, halfThick: 0.0058},
		{y: 0.556, rInner: 0.023, rOuter: flangeReach, halfThick: 0.0062},
		{y: 0.592, rInner: 0.021, rOuter: flangeReach * 0.86, halfThick: 0.0052},
		{y: 0.628, rInner: 0.016, rOuter: 0.026, halfThick: 0.0042},
	}
	for i := 0; i < opts.Flanges; i++ {
		ang := float64(i) / float64(opts.Flanges) * 2.0 * math.Pi
		p.head.addFlange(ang, flangeProfile)
	}

	// Crown cap & optional thrusting spike.
	p.collar.addTorus(0.634, 0.018, 0.004, 16, 8)
	if opts.Spikes {
		p.head.addCone(math3d.Vec3{Y: 0.634}, math3d.Vec3{Y: 0.715}, 0.015, 6)
	} else {
		p.head.addLathe([][2]float64{
			{0.018, 0.634},
			{0.014, 0.650},
			{0.004, 0.658},
		}, 12, false, true)
	}
}

// mmceBuildMorningstar builds a spiked spherical iron ball head on a banded hardwood haft (~0.78m).
func mmceBuildMorningstar(opts mmceOptions, rng *mmceRNG, p *mmceParts) {
	shaftR := 0.017 * rng.jitter(0.03)

	// Flanged iron pommel cap.
	p.pommel.addLathe([][2]float64{
		{0.004, 0.000},
		{0.022, 0.018},
		{0.025, 0.032},
		{shaftR * 1.08, 0.048},
	}, 14, false, true)

	// Leather grip wrap.
	p.grip.addGripWrap(0.048, 0.220, shaftR*1.16, 10)
	p.collar.addTorus(0.222, shaftR*1.20, 0.0045, 16, 8)

	// Hardwood ash haft.
	p.shaft.addCylinder(0.220, 0.560, shaftR*1.02, shaftR*1.18, 16, true, true)

	// Reinforcing brass/iron bands and rivets along haft.
	for _, bandY := range []float64{0.340, 0.455} {
		p.collar.addCylinder(bandY-0.011, bandY+0.011, shaftR*1.22, shaftR*1.22, 16, true, true)
		p.collar.addRivetRing(bandY, shaftR*1.24, 0.003, 6)
	}

	// Heavy socket collar beneath ball head.
	p.collar.addLathe([][2]float64{
		{shaftR * 1.18, 0.535},
		{0.030, 0.558},
		{0.034, 0.576},
		{0.028, 0.588},
	}, 16, true, true)

	// Spherical iron ball head.
	ballY := 0.640
	ballR := 0.068 * rng.jitter(0.025)
	p.head.addSphere(0, ballY, 0, ballR, 14, 20)

	// Equatorial decorative brass band.
	p.collar.addTorus(ballY, ballR*0.99, 0.0045, 20, 8)

	// Radial spike columns (3 latitude rings).
	lats := []struct {
		elev  float64
		phase float64
		lenM  float64
	}{
		{-0.48, 0.5, 0.85},
		{0.0, 0.0, 1.05},
		{0.48, 0.5, 0.85},
	}
	spikeLen := 0.048
	spikeBaseR := 0.012
	if !opts.Spikes {
		spikeLen = 0.016
		spikeBaseR = 0.014
	}
	for _, lat := range lats {
		cp, sp := math.Cos(lat.elev), math.Sin(lat.elev)
		for i := 0; i < opts.Flanges; i++ {
			ang := (float64(i) + lat.phase) / float64(opts.Flanges) * 2.0 * math.Pi
			dx, dy, dz := cp*math.Cos(ang), sp, cp*math.Sin(ang)
			basePt := math3d.Vec3{
				X: float32(dx * (ballR * 0.88)),
				Y: float32(ballY + dy*(ballR*0.88)),
				Z: float32(dz * (ballR * 0.88)),
			}
			tipDist := ballR + spikeLen*lat.lenM
			tipPt := math3d.Vec3{
				X: float32(dx * tipDist),
				Y: float32(ballY + dy*tipDist),
				Z: float32(dz * tipDist),
			}
			p.head.addCone(basePt, tipPt, spikeBaseR, 4)
		}
	}

	// Top thrusting spike or domed cap.
	if opts.Spikes {
		p.head.addCone(math3d.Vec3{Y: float32(ballY + ballR*0.85)}, math3d.Vec3{Y: float32(ballY + ballR + 0.098)}, 0.016, 4)
	} else {
		p.collar.addTorus(ballY+ballR*0.95, 0.018, 0.005, 14, 8)
	}
}

// mmceBuildPaladin builds an ornate gilded sunburst-flanged heavy paladin mace with faceted crystal pommel (~0.92m).
func mmceBuildPaladin(opts mmceOptions, rng *mmceRNG, p *mmceParts) {
	shaftR := 0.017 * rng.jitter(0.025)

	// Faceted crystal gem pommel in brass bezel housing.
	p.pommel.addOctaGem(0, 0.026, 0, 0.024, 0.026, 0.024)
	p.collar.addLathe([][2]float64{
		{0.025, 0.036},
		{0.029, 0.052},
		{shaftR * 1.25, 0.072},
	}, 8, true, true)

	// Sculpted leather grip with dual gold accent rings.
	p.grip.addGripWrap(0.072, 0.275, shaftR*1.20, 11)
	p.collar.addTorus(0.174, shaftR*1.28, 0.0045, 16, 8)

	// Flared filigree guard collar.
	p.collar.addLathe([][2]float64{
		{shaftR * 1.18, 0.274},
		{0.038, 0.292},
		{0.042, 0.304},
		{0.030, 0.316},
		{shaftR * 1.15, 0.328},
	}, 16, true, true)
	p.collar.addRivetRing(0.298, 0.040, 0.0035, 8)

	// Fluted metallic shaft with mid-collar.
	p.shaft.addFlutedShaft(0.326, 0.610, shaftR*1.08, shaftR*1.26, 0.16, 8)
	p.collar.addTorus(0.470, shaftR*1.32, 0.0055, 16, 8)

	// Ornate stepped neck collar.
	p.collar.addLathe([][2]float64{
		{shaftR * 1.24, 0.606},
		{0.034, 0.624},
		{0.040, 0.640},
		{0.032, 0.654},
	}, 16, true, true)
	p.collar.addRivetRing(0.634, 0.039, 0.0038, opts.Flanges)

	// Heavy core cylinder.
	p.head.addLathe([][2]float64{
		{0.030, 0.652},
		{0.036, 0.720},
		{0.032, 0.798},
		{0.024, 0.828},
	}, 16, true, true)

	// Sunburst double-peaked wide flanges.
	reach := 0.095 * rng.jitter(0.03)
	sunProfile := []mmceFlangePoint{
		{y: 0.654, rInner: 0.026, rOuter: 0.044, halfThick: 0.0075},
		{y: 0.692, rInner: 0.030, rOuter: reach * 0.88, halfThick: 0.0080},
		{y: 0.725, rInner: 0.031, rOuter: reach * 0.76, halfThick: 0.0072},
		{y: 0.760, rInner: 0.030, rOuter: reach, halfThick: 0.0082},
		{y: 0.798, rInner: 0.026, rOuter: reach * 0.78, halfThick: 0.0068},
		{y: 0.826, rInner: 0.020, rOuter: 0.036, halfThick: 0.0055},
	}
	for i := 0; i < opts.Flanges; i++ {
		ang := float64(i) / float64(opts.Flanges) * 2.0 * math.Pi
		p.head.addFlange(ang, sunProfile)
		// Alternating brass filigree ridge halfway between flanges.
		midAng := (float64(i) + 0.5) / float64(opts.Flanges) * 2.0 * math.Pi
		p.collar.addFlange(midAng, []mmceFlangePoint{
			{y: 0.675, rInner: 0.028, rOuter: 0.044, halfThick: 0.0040},
			{y: 0.742, rInner: 0.031, rOuter: 0.056, halfThick: 0.0044},
			{y: 0.805, rInner: 0.026, rOuter: 0.042, halfThick: 0.0038},
		})
	}

	// Crowned halo ring and spire.
	p.collar.addTorus(0.828, 0.028, 0.006, 16, 8)
	if opts.Spikes {
		p.head.addCone(math3d.Vec3{Y: 0.826}, math3d.Vec3{Y: 0.935}, 0.020, 6)
	} else {
		p.collar.addOctaGem(0, 0.852, 0, 0.020, 0.024, 0.020)
	}
}

// mmceBuildMaul builds a heavy two-handed octagonal iron war-maul on a long iron-shod ash shaft (~1.38m).
func mmceBuildMaul(opts mmceOptions, rng *mmceRNG, p *mmceParts) {
	shaftR := 0.021 * rng.jitter(0.025)

	// Heavy iron butt-cap pommel.
	p.pommel.addLathe([][2]float64{
		{0.006, 0.000},
		{0.026, 0.022},
		{0.028, 0.048},
		{shaftR * 1.08, 0.068},
	}, 8, false, true)

	// Dual-hand leather grip zones along long ash shaft.
	p.grip.addGripWrap(0.070, 0.300, shaftR*1.14, 12)
	p.shaft.addCylinder(0.298, 0.520, shaftR*1.04, shaftR*1.06, 16, true, true)
	p.grip.addGripWrap(0.518, 0.720, shaftR*1.14, 10)
	p.shaft.addCylinder(0.718, 1.040, shaftR*1.06, shaftR*1.18, 16, true, true)

	// Iron-shod reinforcing collar rings and langet straps.
	for _, bandY := range []float64{0.302, 0.518, 0.722, 0.880, 1.020} {
		p.collar.addCylinder(bandY-0.012, bandY+0.012, shaftR*1.24, shaftR*1.24, 12, true, true)
		p.collar.addRivetRing(bandY, shaftR*1.26, 0.0035, 6)
	}

	// Massive octagonal heavy war-maul head block.
	headR := 0.092 * rng.jitter(0.025)
	p.head.addLathe([][2]float64{
		{shaftR * 1.35, 1.025},
		{headR * 0.72, 1.055},
		{headR, 1.095},
		{headR * 1.06, 1.180},
		{headR, 1.265},
		{headR * 0.74, 1.300},
		{0.036, 1.320},
	}, 8, true, true)

	// Heavy forged reinforcing flange ribs around the octagonal maul head.
	ribProfile := []mmceFlangePoint{
		{y: 1.060, rInner: headR * 0.65, rOuter: headR * 0.88, halfThick: 0.010},
		{y: 1.110, rInner: headR * 0.85, rOuter: headR * 1.16, halfThick: 0.011},
		{y: 1.180, rInner: headR * 0.90, rOuter: headR * 1.22, halfThick: 0.012},
		{y: 1.250, rInner: headR * 0.85, rOuter: headR * 1.16, halfThick: 0.011},
		{y: 1.295, rInner: headR * 0.65, rOuter: headR * 0.88, halfThick: 0.010},
	}
	for i := 0; i < opts.Flanges; i++ {
		ang := float64(i) / float64(opts.Flanges) * 2.0 * math.Pi
		p.head.addFlange(ang, ribProfile)
	}

	// Brass collar rings framing the maul head.
	p.collar.addTorus(1.065, headR*0.84, 0.007, 16, 8)
	p.collar.addTorus(1.292, headR*0.84, 0.007, 16, 8)

	// Optional heavy top thrusting spike and equatorial armor-piercing spikes.
	if opts.Spikes {
		p.head.addCone(math3d.Vec3{Y: 1.312}, math3d.Vec3{Y: 1.425}, 0.026, 4)
		for i := 0; i < 4; i++ {
			ang := float64(i) * 0.5 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p.head.addCone(
				math3d.Vec3{X: float32(ca * headR * 0.96), Y: 1.180, Z: float32(sa * headR * 0.96)},
				math3d.Vec3{X: float32(ca * (headR + 0.055)), Y: 1.180, Z: float32(sa * (headR + 0.055))},
				0.016, 4,
			)
		}
	}
}

// mmceBuildScepter builds a royal gilded ceremonial mace with crowned orb head and velvet grip (~0.74m).
func mmceBuildScepter(opts mmceOptions, rng *mmceRNG, p *mmceParts) {
	shaftR := 0.0135 * rng.jitter(0.025)

	// Turned royal finial pommel.
	p.pommel.addLathe([][2]float64{
		{0.002, 0.000},
		{0.012, 0.015},
		{0.020, 0.032},
		{0.015, 0.048},
		{0.022, 0.058},
		{shaftR * 1.06, 0.068},
	}, 16, false, true)

	// Royal velvet-wrapped grip.
	p.grip.addGripWrap(0.068, 0.245, shaftR*1.18, 12)

	// Floral flared brass collars.
	p.collar.addLathe([][2]float64{
		{shaftR * 1.12, 0.244},
		{0.028, 0.258},
		{0.032, 0.268},
		{0.020, 0.280},
		{shaftR * 1.05, 0.292},
	}, 18, true, true)

	// Slender turned metallic shaft with decorative center node.
	p.shaft.addCylinder(0.290, 0.505, shaftR, shaftR*1.10, 18, true, true)
	p.collar.addSphere(0, 0.400, 0, shaftR*1.55, 8, 14)

	// Crown base chalice collar.
	p.collar.addLathe([][2]float64{
		{shaftR * 1.12, 0.502},
		{0.028, 0.520},
		{0.042, 0.542},
		{0.046, 0.556},
		{0.036, 0.568},
	}, 18, true, true)
	p.collar.addRivetRing(0.550, 0.046, 0.004, opts.Flanges*2)

	// Fluted ceremonial orb core.
	orbY := 0.618
	orbR := 0.056 * rng.jitter(0.02)
	p.head.addSphere(0, orbY, 0, orbR, 14, 20)
	p.collar.addTorus(orbY, orbR*1.02, 0.005, 20, 8)

	// Arched imperial crown ribs encircling the orb.
	archProfile := []mmceFlangePoint{
		{y: 0.562, rInner: 0.028, rOuter: 0.052, halfThick: 0.0055},
		{y: 0.592, rInner: 0.046, rOuter: 0.072, halfThick: 0.0060},
		{y: 0.628, rInner: 0.048, rOuter: 0.076, halfThick: 0.0058},
		{y: 0.662, rInner: 0.036, rOuter: 0.062, halfThick: 0.0052},
		{y: 0.684, rInner: 0.018, rOuter: 0.034, halfThick: 0.0045},
	}
	for i := 0; i < opts.Flanges; i++ {
		ang := float64(i) / float64(opts.Flanges) * 2.0 * math.Pi
		p.head.addFlange(ang, archProfile)
	}

	// Top diadem ring and optional royal spire finial.
	p.collar.addTorus(0.686, 0.028, 0.0055, 16, 8)
	if opts.Spikes {
		p.head.addCone(math3d.Vec3{Y: 0.686}, math3d.Vec3{Y: 0.770}, 0.014, 6)
		p.collar.addSphere(0, 0.706, 0, 0.014, 8, 12)
	} else {
		p.collar.addSphere(0, 0.704, 0, 0.018, 10, 14)
	}
}

// mmceBuildClub builds an iron-studded heavy wooden barbarian war club / kanabo (~1.05m).
func mmceBuildClub(opts mmceOptions, rng *mmceRNG, p *mmceParts) {
	gripR := 0.019 * rng.jitter(0.03)

	// Iron butt-ring pommel.
	p.pommel.addLathe([][2]float64{
		{0.010, 0.000},
		{0.026, 0.016},
		{0.028, 0.030},
		{gripR * 1.06, 0.044},
	}, 12, true, true)

	// Corded leather grip wrap.
	p.grip.addGripWrap(0.044, 0.285, gripR*1.16, 13)
	p.collar.addTorus(0.288, gripR*1.20, 0.0055, 14, 8)

	// Tapered octagonal/polygonal hardwood kanabo body.
	barrelTopR := 0.062 * rng.jitter(0.03)
	p.shaft.addLathe([][2]float64{
		{gripR * 1.02, 0.285},
		{gripR * 1.25, 0.420},
		{barrelTopR * 0.68, 0.560},
		{barrelTopR * 0.90, 0.720},
		{barrelTopR, 0.880},
		{barrelTopR * 0.96, 0.990},
		{barrelTopR * 0.70, 1.035},
		{0.018, 1.052},
	}, 8, true, true)

	// Heavy forged iron reinforcing rings shrunk around the wooden barrel.
	ringHeights := [][2]float64{
		{0.520, barrelTopR * 0.64},
		{0.740, barrelTopR * 0.93},
		{0.975, barrelTopR * 0.99},
	}
	for _, rh := range ringHeights {
		p.collar.addCylinder(rh[0]-0.016, rh[0]+0.016, rh[1]*1.04, rh[1]*1.04, 8, true, true)
	}

	// Columns of iron studs or spikes riveted along the upper striking barrel.
	rowYs := []float64{0.610, 0.680, 0.805, 0.875, 0.935}
	for rIdx, ry := range rowYs {
		t := (ry - 0.560) / (0.990 - 0.560)
		localR := barrelTopR * (0.68 + 0.30*math.Sin(t*math.Pi*0.72))
		phase := 0.0
		if rIdx%2 == 1 {
			phase = 0.5
		}
		for i := 0; i < opts.Flanges; i++ {
			ang := (float64(i) + phase) / float64(opts.Flanges) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			if opts.Spikes {
				basePt := math3d.Vec3{X: float32(ca * localR * 0.92), Y: float32(ry), Z: float32(sa * localR * 0.92)}
				tipPt := math3d.Vec3{X: float32(ca * (localR + 0.026)), Y: float32(ry), Z: float32(sa * (localR + 0.026))}
				p.head.addCone(basePt, tipPt, 0.010, 4)
			} else {
				p.head.addSphere(ca*localR, ry, sa*localR, 0.011, 6, 8)
			}
		}
	}

	// Iron end cap and optional top spike.
	p.head.addCylinder(1.028, 1.050, barrelTopR*0.72, 0.024, 8, true, true)
	if opts.Spikes {
		p.head.addCone(math3d.Vec3{Y: 1.046}, math3d.Vec3{Y: 1.125}, 0.018, 4)
	}
}

// mmceAddDisplayStand builds a stepped oak weapon display plinth with brass cradle socket.
// The plinth sits below y=0 before the final grounding pass shifts everything so minY == 0.
func mmceAddDisplayStand(p *mmceParts, weaponMinY float64) {
	// Place plinth top just beneath the mace pommel.
	deckY := weaponMinY - 0.012
	baseY := deckY - 0.085

	// Stepped beveled octagonal oak plinth.
	p.stand.addLathe([][2]float64{
		{0.165, baseY},
		{0.165, baseY + 0.028},
		{0.145, baseY + 0.036},
		{0.140, baseY + 0.068},
		{0.118, deckY},
	}, 8, true, true)

	// Brass mounting collar ring & cradle socket supporting the pommel.
	p.collar.addTorus(deckY+0.004, 0.044, 0.007, 16, 8)
	p.collar.addCylinder(deckY, weaponMinY+0.018, 0.036, 0.028, 12, true, true)
}

// ---------------------------------------------------------------------------
// Material Palette
// ---------------------------------------------------------------------------

type mmceMatSpec struct {
	baseColor math3d.Vec4
	emissive  math3d.Vec3
	roughness float32
	metallic  float32
}

func mmceFinishMaterial(finish string) mmceMatSpec {
	switch finish {
	case "darkiron":
		return mmceMatSpec{
			baseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
			roughness: 0.44,
			metallic:  0.86,
		}
	case "gold":
		return mmceMatSpec{
			baseColor: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.22, W: 1.0},
			roughness: 0.22,
			metallic:  0.96,
		}
	case "bronze":
		return mmceMatSpec{
			baseColor: math3d.Vec4{X: 0.64, Y: 0.42, Z: 0.22, W: 1.0},
			roughness: 0.34,
			metallic:  0.88,
		}
	case "weathered":
		return mmceMatSpec{
			baseColor: math3d.Vec4{X: 0.34, Y: 0.31, Z: 0.28, W: 1.0},
			roughness: 0.62,
			metallic:  0.68,
		}
	default: // "steel"
		return mmceMatSpec{
			baseColor: math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.69, W: 1.0},
			roughness: 0.28,
			metallic:  0.92,
		}
	}
}

func mmceMaterials(opts mmceOptions) (head, collar, shaft, grip, pommel, stand scenemodel.Material) {
	fin := mmceFinishMaterial(opts.Finish)

	head = scenemodel.Material{
		Name:        "mace_head",
		DoubleSided: true,
		BaseColor:   fin.baseColor,
		Roughness:   fin.roughness,
		Metallic:    fin.metallic,
	}

	collar = scenemodel.Material{
		Name:      "mace_collar",
		BaseColor: math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.22, W: 1.0},
		Roughness: 0.28,
		Metallic:  0.90,
	}
	if opts.Finish == "weathered" {
		collar.BaseColor = math3d.Vec4{X: 0.52, Y: 0.42, Z: 0.24, W: 1.0}
		collar.Roughness = 0.52
	}

	// Shaft: fluted metal for flanged/paladin/scepter, hardwood for morningstar/maul/club.
	switch opts.Preset {
	case "flanged", "paladin", "scepter":
		shaft = scenemodel.Material{
			Name: "mace_shaft",
			BaseColor: math3d.Vec4{
				X: fin.baseColor.X * 0.84,
				Y: fin.baseColor.Y * 0.84,
				Z: fin.baseColor.Z * 0.86,
				W: 1.0,
			},
			Roughness: fin.roughness + 0.08,
			Metallic:  fin.metallic * 0.92,
		}
	default:
		shaft = scenemodel.Material{
			Name:      "mace_shaft",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.21, Z: 0.11, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.04,
		}
	}

	// Grip: royal velvet for scepter, stitched leather for all other presets.
	if opts.Preset == "scepter" {
		grip = scenemodel.Material{
			Name:      "mace_grip",
			BaseColor: math3d.Vec4{X: 0.46, Y: 0.06, Z: 0.09, W: 1.0},
			Roughness: 0.86,
			Metallic:  0.02,
		}
	} else {
		grip = scenemodel.Material{
			Name:      "mace_grip",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.12, Z: 0.07, W: 1.0},
			Roughness: 0.82,
			Metallic:  0.03,
		}
	}

	// Pommel: faceted crystal for paladin, matching metal finish for others.
	if opts.Preset == "paladin" {
		pommel = scenemodel.Material{
			Name:      "mace_pommel",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.62, Z: 0.94, W: 1.0},
			Emissive:  math3d.Vec3{X: 0.10, Y: 0.32, Z: 0.56},
			Roughness: 0.12,
			Metallic:  0.10,
		}
	} else {
		pommel = scenemodel.Material{
			Name:      "mace_pommel",
			BaseColor: fin.baseColor,
			Roughness: fin.roughness + 0.04,
			Metallic:  fin.metallic,
		}
	}

	stand = scenemodel.Material{
		Name:      "mace_stand",
		BaseColor: math3d.Vec4{X: 0.26, Y: 0.16, Z: 0.09, W: 1.0},
		Roughness: 0.72,
		Metallic:  0.04,
	}

	return head, collar, shaft, grip, pommel, stand
}

// ---------------------------------------------------------------------------
// Scene Assembly & GLB Export
// ---------------------------------------------------------------------------

func mmceBuildScene(opts mmceOptions) (*scenemodel.Built, mmceReport, error) {
	if !mmceValidPreset(opts.Preset) {
		return nil, mmceReport{}, fmt.Errorf("gen mesh mace: unsupported style %q", opts.Preset)
	}
	if !mmceValidFinish(opts.Finish) {
		return nil, mmceReport{}, fmt.Errorf("gen mesh mace: unsupported finish %q", opts.Finish)
	}
	if !mmceIsFinite(opts.Scale) || opts.Scale <= 0 {
		return nil, mmceReport{}, fmt.Errorf("gen mesh mace: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Flanges < mmceMinFlanges || opts.Flanges > mmceMaxFlanges {
		return nil, mmceReport{}, fmt.Errorf("gen mesh mace: flanges must be in [%d, %d], got %d", mmceMinFlanges, mmceMaxFlanges, opts.Flanges)
	}

	p := &mmceParts{
		head:   &mmceSubmesh{},
		collar: &mmceSubmesh{},
		shaft:  &mmceSubmesh{},
		grip:   &mmceSubmesh{},
		pommel: &mmceSubmesh{},
		stand:  &mmceSubmesh{},
	}
	rng := mmceNewRNG(opts.Seed)

	switch opts.Preset {
	case "flanged":
		mmceBuildFlanged(opts, rng, p)
	case "morningstar":
		mmceBuildMorningstar(opts, rng, p)
	case "paladin":
		mmceBuildPaladin(opts, rng, p)
	case "maul":
		mmceBuildMaul(opts, rng, p)
	case "scepter":
		mmceBuildScepter(opts, rng, p)
	case "club":
		mmceBuildClub(opts, rng, p)
	}

	weaponMinY := math.Inf(1)
	for _, sub := range []*mmceSubmesh{p.head, p.collar, p.shaft, p.grip, p.pommel} {
		if y := sub.minY(); y < weaponMinY {
			weaponMinY = y
		}
	}
	if math.IsInf(weaponMinY, 1) {
		weaponMinY = 0
	}

	if opts.Stand {
		mmceAddDisplayStand(p, weaponMinY)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	allSubs := []*mmceSubmesh{p.head, p.collar, p.shaft, p.grip, p.pommel, p.stand}
	globalMinY := math.Inf(1)
	for _, sub := range allSubs {
		if y := sub.minY(); y < globalMinY {
			globalMinY = y
		}
	}
	if math.IsInf(globalMinY, 1) {
		globalMinY = 0
	}
	for _, sub := range allSubs {
		sub.transform(-globalMinY, opts.Scale)
	}

	headMat, collarMat, shaftMat, gripMat, pommelMat, standMat := mmceMaterials(opts)

	parts := make([]scenemodel.Part, 0, 6)
	addPart := func(sub *mmceSubmesh, mat scenemodel.Material) {
		if len(sub.positions) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	addPart(p.head, headMat)
	addPart(p.collar, collarMat)
	addPart(p.shaft, shaftMat)
	addPart(p.grip, gripMat)
	addPart(p.pommel, pommelMat)
	if opts.Stand {
		addPart(p.stand, standMat)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mace")
	if err := root.AddChild(node); err != nil {
		return nil, mmceReport{}, fmt.Errorf("gen mesh mace: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mace": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mace",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := mmceReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Flanges:   opts.Flanges,
		Spikes:    opts.Spikes,
		Stand:     opts.Stand,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mmceCleanVec3(bMin),
		BoundsMax: mmceCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmceWriteGLB(outPath string, opts mmceOptions) (mmceReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmceReport{}, errors.New("gen mesh mace: output path is required")
	}

	built, rep, err := mmceBuildScene(opts)
	if err != nil {
		return mmceReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmceReport{}, fmt.Errorf("gen mesh mace: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmceReport{}, fmt.Errorf("gen mesh mace: mkdir: %w", err)
	}
	if err := mmceWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmceReport{}, fmt.Errorf("gen mesh mace: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmceWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmace-*.tmp")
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
