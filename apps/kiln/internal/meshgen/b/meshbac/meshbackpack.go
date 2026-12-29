package meshbac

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
	mbkpDefaultPreset  = "tactical"
	mbkpDefaultScale   = 1.0
	mbkpDefaultPouches = 2
	mbkpDefaultSeed    = int64(1)
	mbkpMinPouches     = 1
	mbkpMaxPouches     = 4
	mbkpMinScale       = 0.05
	mbkpMaxScale       = 20.0
)

var MeshbackpackCommand = &clikit.Command{
	Name:    "meshbackpack",
	Summary: "Generate procedural game-ready backpack prop GLBs (tactical, adventurer, hiking, school, scifi, courier)",
	Define:  mbkpDefine,
}

type mbkpOptions struct {
	Preset  string
	Scale   float64
	Bedroll *bool
	Pouches int
	Color   string
	Seed    int64
}

type mbkpReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Bedroll   bool       `json:"bedroll"`
	Pouches   int        `json:"pouches"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbkpResult struct {
	clikit.Result
	mbkpReport
}

func mbkpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		bedroll bool
		pouches int
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mbkpDefaultPreset, "backpack `style`: tactical, adventurer, hiking, school, scifi, or courier")
	fs.Float64Var(&scale, "scale", mbkpDefaultScale, "uniform `scale` multiplier (0.05..20.0)")
	fs.BoolVar(&bedroll, "bedroll", false, "include rolled sleeping pad/bedroll on top (default true for adventurer and hiking)")
	fs.IntVar(&pouches, "pouches", mbkpDefaultPouches, "number of external `pouches` (1..4)")
	fs.StringVar(&color, "color", "", "pack `color` palette: olive, tan, leather, navy, red, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mbkpDefaultSeed, "deterministic PRNG `seed` for subtle organic prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh backpack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh backpack needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mbkpValidPreset(presetNorm) {
			return clikit.Usagef("-style must be tactical, adventurer, hiking, school, scifi, or courier, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mbkpMinScale || scale > mbkpMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.2f, %.1f], got %v", mbkpMinScale, mbkpMaxScale, scale)
		}
		if pouches < mbkpMinPouches || pouches > mbkpMaxPouches {
			return clikit.Usagef("-pouches must be in [%d, %d], got %d", mbkpMinPouches, mbkpMaxPouches, pouches)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(color))
		if colorNorm != "" && !mbkpValidColor(colorNorm) {
			return clikit.Usagef("-color must be olive, tan, leather, navy, red, or scifi, got %q", color)
		}

		bedrollExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "bedroll" {
				bedrollExplicit = true
			}
		})
		var bedrollPtr *bool
		if bedrollExplicit {
			v := bedroll
			bedrollPtr = &v
		}

		opts := mbkpOptions{
			Preset:  presetNorm,
			Scale:   scale,
			Bedroll: bedrollPtr,
			Pouches: pouches,
			Color:   colorNorm,
			Seed:    seed,
		}

		rep, err := mbkpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbkpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbackpack"},
			mbkpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, bedroll=%v, pouches=%d, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Bedroll, rep.Pouches, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbkpValidPreset(p string) bool {
	switch p {
	case "tactical", "adventurer", "hiking", "school", "scifi", "courier":
		return true
	default:
		return false
	}
}

func mbkpValidColor(c string) bool {
	switch c {
	case "olive", "tan", "leather", "navy", "red", "scifi":
		return true
	default:
		return false
	}
}

func mbkpDefaultColorForPreset(preset string) string {
	switch preset {
	case "tactical":
		return "olive"
	case "adventurer":
		return "leather"
	case "hiking":
		return "red"
	case "school":
		return "navy"
	case "scifi":
		return "scifi"
	case "courier":
		return "tan"
	default:
		return "olive"
	}
}

func mbkpDefaultBedrollForPreset(preset string) bool {
	return preset == "adventurer" || preset == "hiking"
}

type mbkpPalette struct {
	shell        [3]float64
	shellRough   float32
	shellMetal   float32
	straps       [3]float64
	strapsRough  float32
	hardware     [3]float64
	hardRough    float32
	hardMetal    float32
	bedroll      [3]float64
	bedrollRough float32
	metal        [3]float64
	metalRough   float32
	metalMetal   float32
	glow         [3]float64
	glowEmissive float64
}

func mbkpResolvePalette(preset, colorName string) mbkpPalette {
	// Base shell & strap tones by color selection.
	var shell, straps, bedroll [3]float64
	switch colorName {
	case "olive":
		shell = [3]float64{0.27, 0.31, 0.20}
		straps = [3]float64{0.15, 0.17, 0.12}
		bedroll = [3]float64{0.38, 0.36, 0.28}
	case "tan":
		shell = [3]float64{0.58, 0.49, 0.35}
		straps = [3]float64{0.26, 0.22, 0.16}
		bedroll = [3]float64{0.44, 0.39, 0.31}
	case "leather":
		shell = [3]float64{0.42, 0.24, 0.14}
		straps = [3]float64{0.23, 0.13, 0.08}
		bedroll = [3]float64{0.54, 0.48, 0.38}
	case "navy":
		shell = [3]float64{0.16, 0.23, 0.36}
		straps = [3]float64{0.10, 0.12, 0.16}
		bedroll = [3]float64{0.62, 0.56, 0.42}
	case "red":
		shell = [3]float64{0.62, 0.16, 0.15}
		straps = [3]float64{0.14, 0.15, 0.17}
		bedroll = [3]float64{0.24, 0.42, 0.48}
	case "scifi":
		shell = [3]float64{0.78, 0.81, 0.85}
		straps = [3]float64{0.20, 0.23, 0.27}
		bedroll = [3]float64{0.70, 0.56, 0.24}
	default:
		shell = [3]float64{0.27, 0.31, 0.20}
		straps = [3]float64{0.15, 0.17, 0.12}
		bedroll = [3]float64{0.38, 0.36, 0.28}
	}

	pal := mbkpPalette{
		shell:        shell,
		shellRough:   0.82,
		shellMetal:   0.04,
		straps:       straps,
		strapsRough:  0.88,
		hardware:     [3]float64{0.25, 0.27, 0.30},
		hardRough:    0.35,
		hardMetal:    0.85,
		bedroll:      bedroll,
		bedrollRough: 0.92,
		metal:        [3]float64{0.58, 0.62, 0.66},
		metalRough:   0.28,
		metalMetal:   0.88,
		glow:         [3]float64{0.18, 0.86, 1.0},
		glowEmissive: 1.4,
	}

	switch preset {
	case "adventurer":
		pal.shellRough = 0.68
		pal.hardware = [3]float64{0.76, 0.58, 0.24} // aged brass
		pal.hardRough = 0.32
		pal.hardMetal = 0.88
		pal.metal = [3]float64{0.46, 0.54, 0.52} // pewter/flask
		pal.glow = [3]float64{1.0, 0.72, 0.28}   // warm lantern core
		pal.glowEmissive = 1.6
	case "hiking":
		pal.shellRough = 0.70
		pal.metal = [3]float64{0.66, 0.68, 0.72} // brushed aluminum poles
		pal.glow = [3]float64{0.92, 0.96, 1.0}   // reflective strip
		pal.glowEmissive = 0.45
	case "school":
		pal.shellRough = 0.76
		pal.hardware = [3]float64{0.72, 0.74, 0.78} // chrome zippers
		pal.metal = [3]float64{0.28, 0.62, 0.76}    // anodized bottle
	case "scifi":
		pal.shellRough = 0.32
		pal.shellMetal = 0.38
		pal.hardware = [3]float64{0.34, 0.38, 0.44}
		pal.metal = [3]float64{0.74, 0.78, 0.82} // pressurized titanium O2 tanks
		pal.metalRough = 0.22
		pal.metalMetal = 0.92
		pal.glow = [3]float64{0.14, 0.90, 1.0} // cyan telemetry bar
		pal.glowEmissive = 2.0
	case "courier":
		pal.shellRough = 0.52 // waterproof tarpaulin
		pal.hardware = [3]float64{0.22, 0.24, 0.26}
		pal.glow = [3]float64{0.96, 0.82, 0.22} // hi-vis reflective amber band
		pal.glowEmissive = 0.55
	}
	return pal
}

type mbkpNormOpts struct {
	preset  string
	color   string
	scale   float64
	bedroll bool
	pouches int
	seed    int64
}

func mbkpNormalize(opts mbkpOptions) (mbkpNormOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbkpDefaultPreset
	}
	if !mbkpValidPreset(preset) {
		return mbkpNormOpts{}, fmt.Errorf("gen mesh backpack: unknown style %q", preset)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = mbkpDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mbkpMinScale || scale > mbkpMaxScale {
		return mbkpNormOpts{}, fmt.Errorf("gen mesh backpack: invalid scale %v", scale)
	}
	pouches := opts.Pouches
	if pouches == 0 {
		pouches = mbkpDefaultPouches
	}
	if pouches < mbkpMinPouches || pouches > mbkpMaxPouches {
		return mbkpNormOpts{}, fmt.Errorf("gen mesh backpack: pouches must be in [%d, %d], got %d", mbkpMinPouches, mbkpMaxPouches, pouches)
	}
	colorName := strings.ToLower(strings.TrimSpace(opts.Color))
	if colorName == "" {
		colorName = mbkpDefaultColorForPreset(preset)
	}
	if !mbkpValidColor(colorName) {
		return mbkpNormOpts{}, fmt.Errorf("gen mesh backpack: unknown color %q", colorName)
	}
	bedroll := mbkpDefaultBedrollForPreset(preset)
	if opts.Bedroll != nil {
		bedroll = *opts.Bedroll
	}
	return mbkpNormOpts{
		preset:  preset,
		color:   colorName,
		scale:   scale,
		bedroll: bedroll,
		pouches: pouches,
		seed:    opts.Seed,
	}, nil
}

// mbkpRNG is a deterministic xorshift64* PRNG.
type mbkpRNG struct {
	state uint64
}

func mbkpNewRNG(seed int64) *mbkpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	r := &mbkpRNG{state: s}
	// Warm up a few steps.
	for i := 0; i < 4; i++ {
		r.next()
	}
	return r
}

func (r *mbkpRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbkpRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func (r *mbkpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mbkpVec3 struct {
	x, y, z float64
}

func (v mbkpVec3) add(o mbkpVec3) mbkpVec3 { return mbkpVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mbkpVec3) sub(o mbkpVec3) mbkpVec3 { return mbkpVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mbkpVec3) mul(s float64) mbkpVec3  { return mbkpVec3{v.x * s, v.y * s, v.z * s} }

func mbkpCross(a, b mbkpVec3) mbkpVec3 {
	return mbkpVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mbkpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbkpNormVec(v mbkpVec3) mbkpVec3 {
	x, y, z := mbkpNormalize3(v.x, v.y, v.z)
	return mbkpVec3{x, y, z}
}

type mbkpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbkpSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbkpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbkpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbkpSubmesh) addQuad(a, b, c, d, n mbkpVec3, uScale, vScale float64) {
	va := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	vb := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, uScale, 0)
	vc := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, uScale, vScale)
	vd := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vScale)
	m.addTri(va, vb, vc)
	m.addTri(va, vc, vd)
}

// mbkpAddBox appends an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func mbkpAddBox(m *mbkpSubmesh, c mbkpVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz

	// +Z front
	m.addQuad(mbkpVec3{x0, y0, z1}, mbkpVec3{x1, y0, z1}, mbkpVec3{x1, y1, z1}, mbkpVec3{x0, y1, z1}, mbkpVec3{0, 0, 1}, sx, sy)
	// -Z back
	m.addQuad(mbkpVec3{x1, y0, z0}, mbkpVec3{x0, y0, z0}, mbkpVec3{x0, y1, z0}, mbkpVec3{x1, y1, z0}, mbkpVec3{0, 0, -1}, sx, sy)
	// +X right
	m.addQuad(mbkpVec3{x1, y0, z1}, mbkpVec3{x1, y0, z0}, mbkpVec3{x1, y1, z0}, mbkpVec3{x1, y1, z1}, mbkpVec3{1, 0, 0}, sz, sy)
	// -X left
	m.addQuad(mbkpVec3{x0, y0, z0}, mbkpVec3{x0, y0, z1}, mbkpVec3{x0, y1, z1}, mbkpVec3{x0, y1, z0}, mbkpVec3{-1, 0, 0}, sz, sy)
	// +Y top
	m.addQuad(mbkpVec3{x0, y1, z1}, mbkpVec3{x1, y1, z1}, mbkpVec3{x1, y1, z0}, mbkpVec3{x0, y1, z0}, mbkpVec3{0, 1, 0}, sx, sz)
	// -Y bottom
	m.addQuad(mbkpVec3{x0, y0, z0}, mbkpVec3{x1, y0, z0}, mbkpVec3{x1, y0, z1}, mbkpVec3{x0, y0, z1}, mbkpVec3{0, -1, 0}, sx, sz)
}

// mbkpAddRoundedBox builds a lofted rounded-corner prism centered at (cx, yBottom..yTop, cz)
// with optional top taper and front bulge for realistic pack shells and pouches.
func mbkpAddRoundedBox(m *mbkpSubmesh, cx, yBottom, yTop, cz, sx, sz, cornerR, topScaleX, topScaleZ, frontBulge float64, rings, segsPerCorner int) {
	if rings < 2 {
		rings = 2
	}
	if segsPerCorner < 1 {
		segsPerCorner = 1
	}
	hx := sx * 0.5
	hz := sz * 0.5
	cr := math.Min(cornerR, math.Min(hx, hz)*0.85)
	if cr < 1e-4 {
		cr = 1e-4
	}

	// Precompute 2D superellipse/rounded-rect contour in unit space around (0,0).
	type pt2 struct{ x, z, nx, nz float64 }
	var profile []pt2
	corners := [4][3]float64{
		{hx - cr, hz - cr, 0},
		{-(hx - cr), hz - cr, math.Pi * 0.5},
		{-(hx - cr), -(hz - cr), math.Pi},
		{hx - cr, -(hz - cr), math.Pi * 1.5},
	}
	for _, c := range corners {
		for s := 0; s <= segsPerCorner; s++ {
			a := c[2] + (math.Pi*0.5)*float64(s)/float64(segsPerCorner)
			ca, sa := math.Cos(a), math.Sin(a)
			profile = append(profile, pt2{
				x:  c[0] + cr*ca,
				z:  c[1] + cr*sa,
				nx: ca,
				nz: sa,
			})
		}
	}
	nProf := len(profile)

	ringIdx := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		y := yBottom + (yTop-yBottom)*t
		// Smooth bevel pinch at very bottom and very top.
		edgePinch := 1.0
		if r == 0 || r == rings {
			edgePinch = 0.92
		}
		scX := (1.0 + (topScaleX-1.0)*t) * edgePinch
		scZ := (1.0 + (topScaleZ-1.0)*t) * edgePinch
		bulge := math.Sin(t*math.Pi) * frontBulge

		row := make([]uint32, nProf)
		for i, p := range profile {
			px := cx + p.x*scX
			pz := cz + p.z*scZ
			if p.z > 0 {
				pz += bulge * (p.z / hz)
			}
			ny := 0.0
			if r == 0 {
				ny = -0.35
			} else if r == rings {
				ny = 0.35
			}
			u := float64(i) / float64(nProf)
			row[i] = m.addVertex(px, y, pz, p.nx, ny, p.nz, u, t)
		}
		ringIdx[r] = row
	}

	// Side quads.
	for r := 0; r < rings; r++ {
		for i := 0; i < nProf; i++ {
			ni := (i + 1) % nProf
			a := ringIdx[r][i]
			b := ringIdx[r][ni]
			c := ringIdx[r+1][ni]
			d := ringIdx[r+1][i]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}

	// Bottom cap.
	bCenter := m.addVertex(cx, yBottom, cz, 0, -1, 0, 0.5, 0.5)
	bRing := make([]uint32, nProf)
	for i, p := range profile {
		bRing[i] = m.addVertex(cx+p.x*0.92, yBottom, cz+p.z*0.92, 0, -1, 0, 0.5+p.x/sx, 0.5+p.z/sz)
	}
	for i := 0; i < nProf; i++ {
		ni := (i + 1) % nProf
		m.addTri(bCenter, bRing[ni], bRing[i])
	}

	// Top cap.
	tCenter := m.addVertex(cx, yTop, cz, 0, 1, 0, 0.5, 0.5)
	tRing := make([]uint32, nProf)
	for i, p := range profile {
		tRing[i] = m.addVertex(cx+p.x*topScaleX*0.92, yTop, cz+p.z*topScaleZ*0.92, 0, 1, 0, 0.5+p.x/sx, 0.5+p.z/sz)
	}
	for i := 0; i < nProf; i++ {
		ni := (i + 1) % nProf
		m.addTri(tCenter, tRing[ni], tRing[i])
	}
}

// mbkpBasis builds an orthonormal frame (u, v, axis) for a unit axis vector.
func mbkpBasis(axis mbkpVec3) (mbkpVec3, mbkpVec3) {
	up := mbkpVec3{0, 1, 0}
	if math.Abs(axis.y) > 0.9 {
		up = mbkpVec3{1, 0, 0}
	}
	u := mbkpNormVec(mbkpCross(up, axis))
	v := mbkpNormVec(mbkpCross(axis, u))
	return u, v
}

// mbkpAddCylinder appends a cylinder (or frustum) between p0 and p1.
func mbkpAddCylinder(m *mbkpSubmesh, p0, p1 mbkpVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 6 {
		segs = 6
	}
	diff := p1.sub(p0)
	length := math.Sqrt(diff.x*diff.x + diff.y*diff.y + diff.z*diff.z)
	if length < 1e-6 {
		return
	}
	axis := diff.mul(1.0 / length)
	u, v := mbkpBasis(axis)

	ring0 := make([]uint32, segs)
	ring1 := make([]uint32, segs)
	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.mul(ca).add(v.mul(sa))
		n := mbkpNormVec(radial.add(axis.mul(slope)))
		q0 := p0.add(radial.mul(r0))
		q1 := p1.add(radial.mul(r1))
		uf := float64(i) / float64(segs)
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, uf, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, uf, length)
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addTri(ring0[i], ring0[ni], ring1[ni])
		m.addTri(ring0[i], ring1[ni], ring1[i])
	}

	if capEnds {
		n0 := axis.mul(-1)
		c0 := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		cap0 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			q0 := p0.add(radial.mul(r0))
			cap0[i] = m.addVertex(q0.x, q0.y, q0.z, n0.x, n0.y, n0.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(c0, cap0[ni], cap0[i])
		}

		c1 := m.addVertex(p1.x, p1.y, p1.z, axis.x, axis.y, axis.z, 0.5, 0.5)
		cap1 := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
			q1 := p1.add(radial.mul(r1))
			cap1[i] = m.addVertex(q1.x, q1.y, q1.z, axis.x, axis.y, axis.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			m.addTri(c1, cap1[i], cap1[ni])
		}
	}
}

// mbkpAddCapsule appends a cylinder between p0 and p1 with hemispherical domes at both ends.
func mbkpAddCapsule(m *mbkpSubmesh, p0, p1 mbkpVec3, r float64, segs, domeRings int) {
	if segs < 8 {
		segs = 8
	}
	if domeRings < 2 {
		domeRings = 2
	}
	mbkpAddCylinder(m, p0, p1, r, r, segs, false)

	diff := p1.sub(p0)
	length := math.Sqrt(diff.x*diff.x + diff.y*diff.y + diff.z*diff.z)
	if length < 1e-6 {
		return
	}
	axis := diff.mul(1.0 / length)
	u, v := mbkpBasis(axis)

	addDome := func(center, dir mbkpVec3, flip bool) {
		rings := make([][]uint32, domeRings+1)
		for k := 0; k <= domeRings; k++ {
			phi := (math.Pi * 0.5) * float64(k) / float64(domeRings)
			cp, sp := math.Cos(phi), math.Sin(phi)
			row := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				radial := u.mul(math.Cos(ang)).add(v.mul(math.Sin(ang)))
				n := mbkpNormVec(radial.mul(cp).add(dir.mul(sp)))
				q := center.add(n.mul(r))
				row[i] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, float64(i)/float64(segs), float64(k)/float64(domeRings))
			}
			rings[k] = row
		}
		for k := 0; k < domeRings; k++ {
			for i := 0; i < segs; i++ {
				ni := (i + 1) % segs
				a, b, c, d := rings[k][i], rings[k][ni], rings[k+1][ni], rings[k+1][i]
				if flip {
					m.addTri(a, c, b)
					m.addTri(a, d, c)
				} else {
					m.addTri(a, b, c)
					m.addTri(a, c, d)
				}
			}
		}
	}

	addDome(p0, axis.mul(-1), true)
	addDome(p1, axis, false)
}

// mbkpAddTorus appends a torus centered at c with normal axis n.
func mbkpAddTorus(m *mbkpSubmesh, c, axis mbkpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	ax := mbkpNormVec(axis)
	u, v := mbkpBasis(ax)

	grid := make([][]uint32, majorSegs)
	for i := 0; i < majorSegs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		radial := u.mul(math.Cos(a)).add(v.mul(math.Sin(a)))
		ringCenter := c.add(radial.mul(majorR))
		row := make([]uint32, minorSegs)
		for j := 0; j < minorSegs; j++ {
			b := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			n := mbkpNormVec(radial.mul(math.Cos(b)).add(ax.mul(math.Sin(b))))
			p := ringCenter.add(n.mul(minorR))
			row[j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		ni := (i + 1) % majorSegs
		for j := 0; j < minorSegs; j++ {
			nj := (j + 1) % minorSegs
			a, b, cIdx, d := grid[i][j], grid[ni][j], grid[ni][nj], grid[i][nj]
			m.addTri(a, b, cIdx)
			m.addTri(a, cIdx, d)
		}
	}
}

// mbkpAddStrapPath sweeps a rectangular strap cross-section (width along sideDir, thickness along normal)
// along a 3D polyline.
func mbkpAddStrapPath(m *mbkpSubmesh, pts []mbkpVec3, sideDir mbkpVec3, width, thickness float64) {
	if len(pts) < 2 {
		return
	}
	sd := mbkpNormVec(sideDir)
	hw := width * 0.5
	ht := thickness * 0.5

	type frame struct {
		c [4]mbkpVec3
	}
	frames := make([]frame, len(pts))
	for i, p := range pts {
		var tan mbkpVec3
		switch {
		case i == 0:
			tan = pts[1].sub(pts[0])
		case i == len(pts)-1:
			tan = pts[i].sub(pts[i-1])
		default:
			tan = pts[i+1].sub(pts[i-1])
		}
		tan = mbkpNormVec(tan)
		n := mbkpNormVec(mbkpCross(sd, tan))
		s := mbkpNormVec(mbkpCross(tan, n))
		frames[i] = frame{
			c: [4]mbkpVec3{
				p.add(s.mul(-hw)).add(n.mul(-ht)),
				p.add(s.mul(hw)).add(n.mul(-ht)),
				p.add(s.mul(hw)).add(n.mul(ht)),
				p.add(s.mul(-hw)).add(n.mul(ht)),
			},
		}
	}

	for i := 0; i < len(frames)-1; i++ {
		f0, f1 := frames[i].c, frames[i+1].c
		for e := 0; e < 4; e++ {
			ne := (e + 1) % 4
			a, b, c, d := f0[e], f0[ne], f1[ne], f1[e]
			n := mbkpNormVec(mbkpCross(b.sub(a), d.sub(a)))
			m.addQuad(a, b, c, d, n, width, 0.1)
		}
	}

	// Start and end caps.
	fStart := frames[0].c
	nStart := mbkpNormVec(mbkpCross(fStart[3].sub(fStart[0]), fStart[1].sub(fStart[0])))
	m.addQuad(fStart[0], fStart[3], fStart[2], fStart[1], nStart, width, thickness)

	fEnd := frames[len(frames)-1].c
	nEnd := mbkpNormVec(mbkpCross(fEnd[1].sub(fEnd[0]), fEnd[3].sub(fEnd[0])))
	m.addQuad(fEnd[0], fEnd[1], fEnd[2], fEnd[3], nEnd, width, thickness)
}

// mbkpBuilder holds the six PBR submeshes for a backpack.
type mbkpBuilder struct {
	shell    *mbkpSubmesh
	straps   *mbkpSubmesh
	hardware *mbkpSubmesh
	bedroll  *mbkpSubmesh
	metal    *mbkpSubmesh
	glow     *mbkpSubmesh
	rng      *mbkpRNG
}

func mbkpNewBuilder(seed int64) *mbkpBuilder {
	return &mbkpBuilder{
		shell:    &mbkpSubmesh{},
		straps:   &mbkpSubmesh{},
		hardware: &mbkpSubmesh{},
		bedroll:  &mbkpSubmesh{},
		metal:    &mbkpSubmesh{},
		glow:     &mbkpSubmesh{},
		rng:      mbkpNewRNG(seed),
	}
}

// mbkpAddHarness adds padded shoulder straps, back padding, sternum strap, and top grab handle.
func (b *mbkpBuilder) addHarness(packW, packH, packD float64, hipBelt bool) {
	backZ := -packD * 0.5

	// Back comfort pad cushions (left/right lumbar + upper back).
	padW := packW * 0.34
	padH := packH * 0.34
	for _, side := range []float64{-1, 1} {
		mbkpAddBox(b.straps, mbkpVec3{side * packW * 0.23, packH * 0.68, backZ - 0.012}, padW, padH, 0.022)
		mbkpAddBox(b.straps, mbkpVec3{side * packW * 0.23, packH * 0.26, backZ - 0.014}, padW, padH*0.85, 0.024)
	}

	// Curved twin shoulder straps looping out toward -Z and anchoring at bottom corners.
	strapW := math.Max(0.048, packW*0.145)
	for _, side := range []float64{-1, 1} {
		sx := side * packW * 0.26
		outerX := side * packW * 0.36
		pts := []mbkpVec3{
			{sx, packH * 0.88, backZ + 0.005},
			{sx, packH * 0.86, backZ - 0.055},
			{outerX, packH * 0.72, backZ - 0.095},
			{outerX, packH * 0.50, backZ - 0.105},
			{outerX, packH * 0.28, backZ - 0.085},
			{side * packW * 0.38, packH * 0.14, backZ - 0.035},
			{side * packW * 0.42, packH * 0.11, backZ + 0.005},
		}
		mbkpAddStrapPath(b.straps, pts, mbkpVec3{1, 0, 0}, strapW, 0.014)

		// Shoulder strap adjuster buckle + D-ring.
		mbkpAddBox(b.hardware, mbkpVec3{outerX, packH * 0.34, backZ - 0.094}, strapW*1.12, 0.024, 0.018)
		mbkpAddTorus(b.hardware, mbkpVec3{outerX, packH * 0.62, backZ - 0.106}, mbkpVec3{0, 0, 1}, 0.014, 0.003, 12, 6)
	}

	// Sternum cross strap + center clip.
	mbkpAddBox(b.straps, mbkpVec3{0, packH * 0.58, backZ - 0.106}, packW*0.68, 0.022, 0.009)
	mbkpAddBox(b.hardware, mbkpVec3{0, packH * 0.58, backZ - 0.109}, 0.032, 0.028, 0.014)

	// Optional padded hip belt.
	if hipBelt {
		for _, side := range []float64{-1, 1} {
			pts := []mbkpVec3{
				{side * packW * 0.45, packH * 0.12, backZ + 0.01},
				{side * packW * 0.52, packH * 0.12, backZ - 0.05},
				{side * packW * 0.40, packH * 0.12, backZ - 0.11},
				{side * packW * 0.16, packH * 0.12, backZ - 0.13},
			}
			mbkpAddStrapPath(b.straps, pts, mbkpVec3{0, 1, 0}, 0.068, 0.018)
		}
		mbkpAddBox(b.hardware, mbkpVec3{0, packH * 0.12, backZ - 0.132}, 0.056, 0.046, 0.020)
	}

	// Top grab handle loop.
	hPts := []mbkpVec3{
		{-packW * 0.22, packH * 0.96, backZ + 0.03},
		{-packW * 0.16, packH + 0.042, backZ + 0.02},
		{0, packH + 0.054, backZ + 0.02},
		{packW * 0.16, packH + 0.042, backZ + 0.02},
		{packW * 0.22, packH * 0.96, backZ + 0.03},
	}
	mbkpAddStrapPath(b.straps, hPts, mbkpVec3{0, 0, 1}, 0.024, 0.010)
}

// addBedroll straps a rolled sleeping pad / wool blanket horizontally across the top of the pack.
func (b *mbkpBuilder) addBedroll(packW, packH, packD float64) {
	rollLen := packW * 1.12
	rollR := math.Min(0.068, packD*0.30)
	jitterY := b.rng.rangeF(-0.004, 0.004)
	jitterTilt := b.rng.rangeF(-0.008, 0.008)
	cy := packH + rollR*0.88 + jitterY
	cz := packD * 0.04

	p0 := mbkpVec3{-rollLen * 0.5, cy - jitterTilt, cz}
	p1 := mbkpVec3{rollLen * 0.5, cy + jitterTilt, cz}
	mbkpAddCylinder(b.bedroll, p0, p1, rollR, rollR, 18, true)

	// Inner spiral core indentation rings at each end for visual detail.
	mbkpAddCylinder(b.straps, mbkpVec3{-rollLen*0.5 - 0.003, cy - jitterTilt, cz}, mbkpVec3{-rollLen*0.5 + 0.004, cy - jitterTilt, cz}, rollR*0.36, rollR*0.36, 12, true)
	mbkpAddCylinder(b.straps, mbkpVec3{rollLen*0.5 - 0.004, cy + jitterTilt, cz}, mbkpVec3{rollLen*0.5 + 0.003, cy + jitterTilt, cz}, rollR*0.36, rollR*0.36, 12, true)

	// Two cinch straps + buckles holding the bedroll onto the pack lid.
	for _, side := range []float64{-1, 1} {
		sx := side * rollLen * 0.28
		mbkpAddTorus(b.straps, mbkpVec3{sx, cy, cz}, mbkpVec3{1, 0, 0}, rollR+0.005, 0.007, 18, 6)
		mbkpAddBox(b.hardware, mbkpVec3{sx, cy + rollR*0.15, cz + rollR + 0.010}, 0.024, 0.030, 0.012)
	}
}

// addExternalPouches places 1..4 external pockets depending on count and style.
func (b *mbkpBuilder) addExternalPouches(packW, packH, packD float64, count int, hardShell bool) {
	frontZ := packD * 0.5
	corner := 0.024
	if hardShell {
		corner = 0.012
	}

	// Pouch 1: lower main front pouch.
	p1W := packW * 0.74
	p1H := packH * 0.34
	p1D := packD * 0.32
	p1Y0 := packH * 0.10
	mbkpAddRoundedBox(b.shell, 0, p1Y0, p1Y0+p1H, frontZ+p1D*0.42, p1W, p1D, corner, 0.96, 0.92, 0.012, 3, 2)
	// Zipper track + pull tab.
	mbkpAddBox(b.hardware, mbkpVec3{0, p1Y0 + p1H*0.78, frontZ + p1D*0.90}, p1W*0.86, 0.009, 0.010)
	mbkpAddBox(b.hardware, mbkpVec3{p1W * 0.28, p1Y0 + p1H*0.74, frontZ + p1D*0.96}, 0.012, 0.024, 0.008)

	if count >= 2 {
		// Pouch 2: upper front admin/accessory pouch.
		p2W := packW * 0.64
		p2H := packH * 0.24
		p2D := packD * 0.26
		p2Y0 := packH * 0.50
		mbkpAddRoundedBox(b.shell, 0, p2Y0, p2Y0+p2H, frontZ+p2D*0.42, p2W, p2D, corner, 0.94, 0.90, 0.010, 3, 2)
		mbkpAddBox(b.hardware, mbkpVec3{0, p2Y0 + p2H*0.76, frontZ + p2D*0.88}, p2W*0.82, 0.009, 0.010)
	}

	if count >= 3 {
		// Pouch 3: left side utility pocket (-X).
		sW := packD * 0.56
		sH := packH * 0.30
		sD := packW * 0.22
		sY0 := packH * 0.14
		mbkpAddRoundedBox(b.shell, -(packW*0.5 + sD*0.42), sY0, sY0+sH, 0.01, sD, sW, corner*0.7, 0.95, 0.95, 0.005, 3, 2)
		mbkpAddBox(b.hardware, mbkpVec3{-(packW*0.5 + sD*0.88), sY0 + sH*0.72, 0.01}, 0.010, 0.022, sW*0.55)
	}

	if count >= 4 {
		// Pouch 4: right side utility pocket (+X).
		sW := packD * 0.56
		sH := packH * 0.30
		sD := packW * 0.22
		sY0 := packH * 0.14
		mbkpAddRoundedBox(b.shell, packW*0.5+sD*0.42, sY0, sY0+sH, 0.01, sD, sW, corner*0.7, 0.95, 0.95, 0.005, 3, 2)
		mbkpAddBox(b.hardware, mbkpVec3{packW*0.5 + sD*0.88, sY0 + sH*0.72, 0.01}, 0.010, 0.022, sW*0.55)
	}
}

func (b *mbkpBuilder) buildTactical(cfg mbkpNormOpts) {
	packW := 0.36 + b.rng.rangeF(-0.01, 0.01)
	packH := 0.54 + b.rng.rangeF(-0.01, 0.01)
	packD := 0.24

	// Main boxy rucksack shell + top flap lid.
	mbkpAddRoundedBox(b.shell, 0, 0, packH*0.92, 0, packW, packD, 0.035, 0.94, 0.92, 0.015, 5, 3)
	mbkpAddRoundedBox(b.shell, 0, packH*0.84, packH, 0.008, packW*1.03, packD*1.06, 0.032, 0.92, 0.90, 0.010, 3, 2)

	// External pouches (1..4).
	b.addExternalPouches(packW, packH, packD, cfg.pouches, false)

	// Front MOLLE PALS webbing rows.
	frontZ := packD * 0.5
	for row := 0; row < 3; row++ {
		ry := packH*0.18 + float64(row)*0.042
		mbkpAddBox(b.straps, mbkpVec3{0, ry, frontZ + packD*0.32 + 0.008}, packW*0.66, 0.016, 0.007)
	}

	// Twin vertical compression buckle straps over the top lid.
	for _, side := range []float64{-1, 1} {
		sx := side * packW * 0.28
		mbkpAddBox(b.straps, mbkpVec3{sx, packH * 0.72, frontZ + 0.020}, 0.026, packH*0.52, 0.009)
		mbkpAddBox(b.straps, mbkpVec3{sx, packH + 0.004, 0.01}, 0.026, 0.009, packD*0.95)
		mbkpAddBox(b.hardware, mbkpVec3{sx, packH * 0.58, frontZ + 0.026}, 0.034, 0.042, 0.016)
	}

	// Side compression straps.
	for _, side := range []float64{-1, 1} {
		for _, frac := range []float64{0.34, 0.68} {
			mbkpAddBox(b.straps, mbkpVec3{side * (packW*0.5 + 0.006), packH * frac, 0}, 0.010, 0.022, packD*0.86)
			mbkpAddBox(b.hardware, mbkpVec3{side * (packW*0.5 + 0.010), packH * frac, packD * 0.20}, 0.014, 0.028, 0.028)
		}
	}

	// Right-side canteen pouch + metallic canteen cap/neck.
	cantX := packW*0.5 + 0.050
	if cfg.pouches >= 4 {
		cantX += 0.055
	}
	mbkpAddCylinder(b.straps, mbkpVec3{cantX, packH * 0.14, -0.02}, mbkpVec3{cantX, packH * 0.34, -0.02}, 0.046, 0.048, 14, true)
	mbkpAddCylinder(b.metal, mbkpVec3{cantX, packH * 0.34, -0.02}, mbkpVec3{cantX, packH * 0.43, -0.02}, 0.042, 0.036, 14, true)
	mbkpAddCylinder(b.hardware, mbkpVec3{cantX, packH * 0.43, -0.02}, mbkpVec3{cantX, packH * 0.46, -0.02}, 0.018, 0.018, 12, true)

	b.addHarness(packW, packH, packD, true)
	if cfg.bedroll {
		b.addBedroll(packW, packH, packD)
	}
}

func (b *mbkpBuilder) buildAdventurer(cfg mbkpNormOpts) {
	packW := 0.35 + b.rng.rangeF(-0.01, 0.01)
	packH := 0.50 + b.rng.rangeF(-0.01, 0.01)
	packD := 0.23

	// Soft tapered leather-and-canvas rucksack body.
	mbkpAddRoundedBox(b.shell, 0, 0, packH*0.88, 0, packW, packD, 0.055, 0.86, 0.84, 0.028, 6, 3)

	// Draped leather top flap overhanging the front face.
	mbkpAddRoundedBox(b.shell, 0, packH*0.76, packH*0.98, 0.018, packW*1.02, packD*1.05, 0.045, 0.90, 0.86, 0.015, 4, 2)
	mbkpAddBox(b.shell, mbkpVec3{0, packH * 0.68, packD*0.5 + 0.014}, packW*0.86, packH*0.20, 0.022)

	// External satchel pouches.
	b.addExternalPouches(packW, packH, packD, cfg.pouches, false)

	// Twin vertical leather straps with brass buckles.
	for _, side := range []float64{-1, 1} {
		sx := side * packW * 0.26
		mbkpAddBox(b.straps, mbkpVec3{sx, packH * 0.64, packD*0.5 + 0.028}, 0.026, packH*0.44, 0.009)
		mbkpAddBox(b.hardware, mbkpVec3{sx, packH * 0.54, packD*0.5 + 0.034}, 0.034, 0.036, 0.012)
		// Brass rivets on flap.
		mbkpAddCylinder(b.hardware, mbkpVec3{sx, packH * 0.80, packD*0.5 + 0.022}, mbkpVec3{sx, packH * 0.80, packD*0.5 + 0.034}, 0.007, 0.007, 8, true)
	}

	// Side potion/water flask on +X.
	flaskX := packW*0.5 + 0.052
	if cfg.pouches >= 4 {
		flaskX += 0.050
	}
	mbkpAddCapsule(b.metal, mbkpVec3{flaskX, packH * 0.24, 0.01}, mbkpVec3{flaskX, packH * 0.34, 0.01}, 0.044, 14, 3)
	mbkpAddCylinder(b.metal, mbkpVec3{flaskX, packH * 0.38, 0.01}, mbkpVec3{flaskX, packH * 0.43, 0.01}, 0.016, 0.014, 12, true)
	mbkpAddCylinder(b.hardware, mbkpVec3{flaskX, packH * 0.43, 0.01}, mbkpVec3{flaskX, packH * 0.46, 0.01}, 0.018, 0.015, 10, true)
	mbkpAddTorus(b.straps, mbkpVec3{flaskX, packH * 0.29, 0.01}, mbkpVec3{0, 1, 0}, 0.047, 0.006, 14, 6)

	// Coiled rope hanging on -X side.
	ropeX := -(packW*0.5 + 0.038)
	if cfg.pouches >= 3 {
		ropeX -= 0.048
	}
	for c := 0; c < 3; c++ {
		offX := ropeX - float64(c)*0.014
		mbkpAddTorus(b.bedroll, mbkpVec3{offX, packH * 0.56, 0.02}, mbkpVec3{1, 0, 0}, 0.068, 0.009, 18, 7)
	}

	// Small hanging brass camp lantern on front-right corner.
	lanX := packW * 0.36
	lanY := packH * 0.36
	lanZ := packD*0.5 + 0.072
	mbkpAddCylinder(b.hardware, mbkpVec3{lanX, lanY - 0.045, lanZ}, mbkpVec3{lanX, lanY - 0.030, lanZ}, 0.026, 0.024, 12, true)
	mbkpAddCylinder(b.glow, mbkpVec3{lanX, lanY - 0.030, lanZ}, mbkpVec3{lanX, lanY + 0.025, lanZ}, 0.020, 0.020, 12, true)
	mbkpAddCylinder(b.hardware, mbkpVec3{lanX, lanY + 0.025, lanZ}, mbkpVec3{lanX, lanY + 0.044, lanZ}, 0.026, 0.012, 12, true)

	b.addHarness(packW, packH, packD, false)
	if cfg.bedroll {
		b.addBedroll(packW, packH, packD)
	}
}

func (b *mbkpBuilder) buildHiking(cfg mbkpNormOpts) {
	packW := 0.33 + b.rng.rangeF(-0.01, 0.01)
	packH := 0.68 + b.rng.rangeF(-0.015, 0.015)
	packD := 0.24

	// Tall slender internal-frame expedition body + floating top brain lid.
	mbkpAddRoundedBox(b.shell, 0, 0, packH*0.86, 0, packW, packD, 0.045, 0.90, 0.88, 0.020, 6, 3)
	mbkpAddRoundedBox(b.shell, 0, packH*0.84, packH, 0.012, packW*1.04, packD*1.04, 0.038, 0.88, 0.86, 0.012, 3, 2)

	// External pockets.
	b.addExternalPouches(packW, packH, packD, cfg.pouches, false)

	// Twin side trekking poles strapped along left and right edges.
	for _, side := range []float64{-1, 1} {
		px := side * (packW*0.5 + 0.026)
		if (side < 0 && cfg.pouches >= 3) || (side > 0 && cfg.pouches >= 4) {
			px += side * 0.048
		}
		pz := -0.04
		// Pole shaft.
		mbkpAddCylinder(b.metal, mbkpVec3{px, 0.04, pz}, mbkpVec3{px, packH + 0.08, pz}, 0.008, 0.009, 10, true)
		// Foam grip handle at top.
		mbkpAddCylinder(b.straps, mbkpVec3{px, packH - 0.04, pz}, mbkpVec3{px, packH + 0.09, pz}, 0.015, 0.014, 10, true)
		// Snow basket near bottom.
		mbkpAddCylinder(b.hardware, mbkpVec3{px, 0.07, pz}, mbkpVec3{px, 0.082, pz}, 0.028, 0.028, 12, true)
		// Retention elastic loops.
		mbkpAddTorus(b.straps, mbkpVec3{px, packH * 0.30, pz}, mbkpVec3{0, 1, 0}, 0.016, 0.004, 10, 6)
		mbkpAddTorus(b.straps, mbkpVec3{px, packH * 0.72, pz}, mbkpVec3{0, 1, 0}, 0.016, 0.004, 10, 6)
	}

	// Reflective alpine safety strips on front & top lid.
	frontZ := packD * 0.5
	mbkpAddBox(b.glow, mbkpVec3{0, packH * 0.91, frontZ + 0.024}, packW*0.58, 0.016, 0.006)
	mbkpAddBox(b.glow, mbkpVec3{0, packH * 0.45, frontZ + packD*0.30}, packW*0.44, 0.014, 0.006)

	b.addHarness(packW, packH, packD, true)
	if cfg.bedroll {
		b.addBedroll(packW, packH, packD)
	}
}

func (b *mbkpBuilder) buildSchool(cfg mbkpNormOpts) {
	packW := 0.33 + b.rng.rangeF(-0.008, 0.008)
	packH := 0.44 + b.rng.rangeF(-0.008, 0.008)
	packD := 0.20

	// Classic dome-top rounded backpack body.
	mbkpAddRoundedBox(b.shell, 0, 0, packH*0.74, 0, packW, packD, 0.048, 0.96, 0.94, 0.018, 5, 3)
	// Domed upper crown.
	mbkpAddRoundedBox(b.shell, 0, packH*0.70, packH, -0.006, packW*0.95, packD*0.93, 0.055, 0.64, 0.62, 0.012, 4, 3)

	// Main compartment zipper seam along the upper arc.
	mbkpAddBox(b.hardware, mbkpVec3{0, packH * 0.99, 0.01}, packW*0.48, 0.008, 0.010)
	mbkpAddBox(b.hardware, mbkpVec3{packW * 0.14, packH * 0.99, 0.018}, 0.014, 0.018, 0.010)

	// External zippered pockets (1..4).
	b.addExternalPouches(packW, packH, packD, cfg.pouches, false)

	// Side water bottle sleeve + insulated water bottle on +X.
	botX := packW*0.5 + 0.036
	if cfg.pouches >= 4 {
		botX += 0.048
	}
	mbkpAddCylinder(b.straps, mbkpVec3{botX, packH * 0.08, 0}, mbkpVec3{botX, packH * 0.34, 0}, 0.038, 0.040, 14, true)
	mbkpAddCylinder(b.metal, mbkpVec3{botX, packH * 0.34, 0}, mbkpVec3{botX, packH * 0.50, 0}, 0.035, 0.035, 14, true)
	mbkpAddCylinder(b.hardware, mbkpVec3{botX, packH * 0.50, 0}, mbkpVec3{botX, packH * 0.54, 0}, 0.020, 0.020, 12, true)

	b.addHarness(packW, packH, packD, false)
	if cfg.bedroll {
		b.addBedroll(packW, packH, packD)
	}
}

func (b *mbkpBuilder) buildSciFi(cfg mbkpNormOpts) {
	packW := 0.38 + b.rng.rangeF(-0.01, 0.01)
	packH := 0.56 + b.rng.rangeF(-0.01, 0.01)
	packD := 0.24

	// Hard-shell beveled exo-suit life-support carapace.
	mbkpAddRoundedBox(b.shell, 0, 0, packH, 0, packW, packD, 0.022, 0.88, 0.84, 0.006, 5, 2)
	// Upper armored cowl / thermal radiator hood.
	mbkpAddRoundedBox(b.shell, 0, packH*0.76, packH*1.04, 0.012, packW*0.86, packD*0.92, 0.016, 0.84, 0.80, 0.0, 3, 1)

	// External modular hard-case utility pods.
	b.addExternalPouches(packW, packH, packD, cfg.pouches, true)

	// Twin pressurized cylindrical O2 tanks on left and right flanks.
	tankOffset := packW*0.5 + 0.056
	if cfg.pouches >= 3 {
		tankOffset += 0.038
	}
	for _, side := range []float64{-1, 1} {
		tx := side * tankOffset
		mbkpAddCapsule(b.metal, mbkpVec3{tx, packH * 0.22, -0.01}, mbkpVec3{tx, packH * 0.72, -0.01}, 0.048, 16, 4)
		// Tank clamp collars.
		mbkpAddTorus(b.hardware, mbkpVec3{tx, packH * 0.32, -0.01}, mbkpVec3{0, 1, 0}, 0.051, 0.008, 16, 6)
		mbkpAddTorus(b.hardware, mbkpVec3{tx, packH * 0.62, -0.01}, mbkpVec3{0, 1, 0}, 0.051, 0.008, 16, 6)
		// Top valve manifold + feed pipe into main housing.
		mbkpAddCylinder(b.hardware, mbkpVec3{tx, packH * 0.76, -0.01}, mbkpVec3{tx, packH * 0.84, -0.01}, 0.018, 0.014, 12, true)
		mbkpAddCylinder(b.hardware, mbkpVec3{tx, packH * 0.82, -0.01}, mbkpVec3{side * packW * 0.38, packH * 0.82, -0.01}, 0.010, 0.010, 10, true)
	}

	// Glowing telemetry status bar + side diagnostic LEDs.
	frontZ := packD * 0.5
	mbkpAddBox(b.hardware, mbkpVec3{0, packH * 0.88, frontZ + 0.012}, packW*0.54, 0.046, 0.018)
	mbkpAddBox(b.glow, mbkpVec3{0, packH * 0.88, frontZ + 0.022}, packW*0.44, 0.020, 0.008)
	for _, side := range []float64{-1, 1} {
		mbkpAddBox(b.glow, mbkpVec3{side * packW * 0.34, packH * 0.88, frontZ + 0.018}, 0.018, 0.018, 0.008)
	}

	// Comm antenna mast on top-right shoulder with glowing tip beacon.
	antX := packW * 0.32
	antZ := -0.04
	mbkpAddCylinder(b.hardware, mbkpVec3{antX, packH * 0.96, antZ}, mbkpVec3{antX, packH + 0.04, antZ}, 0.018, 0.014, 12, true)
	mbkpAddCylinder(b.metal, mbkpVec3{antX, packH + 0.04, antZ}, mbkpVec3{antX, packH + 0.24, antZ}, 0.006, 0.004, 10, true)
	mbkpAddCapsule(b.glow, mbkpVec3{antX, packH + 0.24, antZ}, mbkpVec3{antX, packH + 0.26, antZ}, 0.010, 10, 2)

	// Rigid exo-harness yoke.
	b.addHarness(packW, packH, packD, true)
	if cfg.bedroll {
		b.addBedroll(packW, packH, packD)
	}
}

func (b *mbkpBuilder) buildCourier(cfg mbkpNormOpts) {
	packW := 0.37 + b.rng.rangeF(-0.01, 0.01)
	packH := 0.56 + b.rng.rangeF(-0.01, 0.01)
	packD := 0.22

	// Boxy urban waterproof roll-top delivery pack.
	mbkpAddRoundedBox(b.shell, 0, 0, packH*0.86, 0, packW, packD, 0.020, 1.02, 0.98, 0.006, 4, 2)
	// Folded roll-top collar cylinder/bar across the top edge.
	mbkpAddRoundedBox(b.shell, 0, packH*0.84, packH, 0.006, packW*1.04, packD*0.58, 0.026, 0.98, 0.92, 0.0, 3, 2)

	// External pockets.
	b.addExternalPouches(packW, packH, packD, cfg.pouches, false)

	// Center vertical roll-top closure strap with G-hook buckle.
	frontZ := packD * 0.5
	mbkpAddBox(b.straps, mbkpVec3{0, packH * 0.78, frontZ + 0.012}, 0.032, packH*0.42, 0.009)
	mbkpAddBox(b.straps, mbkpVec3{0, packH + 0.005, 0.0}, 0.032, 0.010, packD*0.64)
	mbkpAddBox(b.hardware, mbkpVec3{0, packH * 0.66, frontZ + 0.018}, 0.040, 0.038, 0.014)

	// High-visibility reflective bands on front and sides.
	mbkpAddBox(b.glow, mbkpVec3{0, packH * 0.80, frontZ + 0.008}, packW*0.92, 0.024, 0.006)
	mbkpAddBox(b.glow, mbkpVec3{0, packH * 0.07, frontZ + 0.008}, packW*0.88, 0.020, 0.006)
	for _, side := range []float64{-1, 1} {
		mbkpAddBox(b.glow, mbkpVec3{side * (packW*0.5 + 0.004), packH * 0.78, 0}, 0.006, 0.024, packD*0.82)
	}

	b.addHarness(packW, packH, packD, false)
	if cfg.bedroll {
		b.addBedroll(packW, packH, packD)
	}
}

func mbkpCleanVec3(v [3]float64) [3]float64 {
	var out [3]float64
	for i := 0; i < 3; i++ {
		if math.Abs(v[i]) < 1e-9 {
			out[i] = 0
		} else {
			out[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return out
}

func mbkpBuildScene(opts mbkpOptions) (*scenemodel.Built, mbkpReport, error) {
	cfg, err := mbkpNormalize(opts)
	if err != nil {
		return nil, mbkpReport{}, err
	}

	b := mbkpNewBuilder(cfg.seed)
	switch cfg.preset {
	case "tactical":
		b.buildTactical(cfg)
	case "adventurer":
		b.buildAdventurer(cfg)
	case "hiking":
		b.buildHiking(cfg)
	case "school":
		b.buildSchool(cfg)
	case "scifi":
		b.buildSciFi(cfg)
	case "courier":
		b.buildCourier(cfg)
	default:
		return nil, mbkpReport{}, fmt.Errorf("gen mesh backpack: unsupported style %q", cfg.preset)
	}

	submeshes := []*mbkpSubmesh{b.shell, b.straps, b.hardware, b.bedroll, b.metal, b.glow}

	// Ground on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sc := float32(cfg.scale)
	shiftY := float32(-minY)
	for _, sm := range submeshes {
		for i := range sm.positions {
			sm.positions[i].X *= sc
			sm.positions[i].Y = (sm.positions[i].Y + shiftY) * sc
			sm.positions[i].Z *= sc
		}
	}

	pal := mbkpResolvePalette(cfg.preset, cfg.color)
	type mbkpGroup struct {
		mesh *mbkpSubmesh
		mat  scenemodel.Material
	}
	groups := []mbkpGroup{
		{
			mesh: b.shell,
			mat: scenemodel.Material{
				Name:      "backpack_shell",
				BaseColor: math3d.Vec4{X: float32(pal.shell[0]), Y: float32(pal.shell[1]), Z: float32(pal.shell[2]), W: 1},
				Roughness: pal.shellRough,
				Metallic:  pal.shellMetal,
			},
		},
		{
			mesh: b.straps,
			mat: scenemodel.Material{
				Name:      "backpack_straps",
				BaseColor: math3d.Vec4{X: float32(pal.straps[0]), Y: float32(pal.straps[1]), Z: float32(pal.straps[2]), W: 1},
				Roughness: pal.strapsRough,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.hardware,
			mat: scenemodel.Material{
				Name:      "backpack_hardware",
				BaseColor: math3d.Vec4{X: float32(pal.hardware[0]), Y: float32(pal.hardware[1]), Z: float32(pal.hardware[2]), W: 1},
				Roughness: pal.hardRough,
				Metallic:  pal.hardMetal,
			},
		},
		{
			mesh: b.bedroll,
			mat: scenemodel.Material{
				Name:      "backpack_bedroll",
				BaseColor: math3d.Vec4{X: float32(pal.bedroll[0]), Y: float32(pal.bedroll[1]), Z: float32(pal.bedroll[2]), W: 1},
				Roughness: pal.bedrollRough,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.metal,
			mat: scenemodel.Material{
				Name:      "backpack_metal",
				BaseColor: math3d.Vec4{X: float32(pal.metal[0]), Y: float32(pal.metal[1]), Z: float32(pal.metal[2]), W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			mesh: b.glow,
			mat: scenemodel.Material{
				Name:      "backpack_glow",
				BaseColor: math3d.Vec4{X: float32(pal.glow[0]), Y: float32(pal.glow[1]), Z: float32(pal.glow[2]), W: 1},
				Roughness: 0.22,
				Metallic:  0.10,
				Emissive: math3d.Vec3{
					X: float32(pal.glow[0] * pal.glowEmissive),
					Y: float32(pal.glow[1] * pal.glowEmissive),
					Z: float32(pal.glow[2] * pal.glowEmissive),
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("backpack")
	if err := root.AddChild(node); err != nil {
		return nil, mbkpReport{}, fmt.Errorf("gen mesh backpack: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"backpack": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "backpack",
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

	rep := mbkpReport{
		Preset:    cfg.preset,
		Color:     cfg.color,
		Scale:     cfg.scale,
		Bedroll:   cfg.bedroll,
		Pouches:   cfg.pouches,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbkpCleanVec3(bMin),
		BoundsMax: mbkpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbkpWriteGLB(outPath string, opts mbkpOptions) (mbkpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbkpReport{}, errors.New("gen mesh backpack: output path is required")
	}
	built, rep, err := mbkpBuildScene(opts)
	if err != nil {
		return mbkpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbkpReport{}, fmt.Errorf("gen mesh backpack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbkpReport{}, fmt.Errorf("gen mesh backpack: mkdir: %w", err)
	}
	if err := mbkpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbkpReport{}, fmt.Errorf("gen mesh backpack: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbkpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbackpack-*.tmp")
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
