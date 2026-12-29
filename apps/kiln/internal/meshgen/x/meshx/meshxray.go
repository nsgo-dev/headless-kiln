package meshx

import (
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mxryDefaultPreset = "radiology"
	mxryDefaultFinish = "clinical"
	mxryDefaultScale  = 1.0
	mxryDefaultLit    = true
	mxryDefaultFilms  = 2
	mxryDefaultSeed   = int64(1)

	mxryMinFilms = 1
	mxryMaxFilms = 4
)

var MeshxrayCommand = &clikit.Command{
	Name:    "meshxray",
	Summary: "Generate procedural hospital, airport-security, dental, and vintage X-ray prop GLBs (radiology, lightbox, mobile, airport, dental, vintage)",
	Define:  mxryDefine,
}

type mxryOptions struct {
	Preset string
	Finish string
	Scale  float64
	Lit    bool
	Films  int
	Seed   int64
}

type mxryReport struct {
	Output      string     `json:"output"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Lit         bool       `json:"lit"`
	Films       int        `json:"films"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mxryResult struct {
	clikit.Result
	mxryReport
}

func mxryDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		films   int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mxryDefaultPreset, "X-ray prop `style`: radiology, lightbox, mobile, airport, dental, or vintage; kiln gen mesh xrayscanner is the full version of airport")
	fs.Float64Var(&scale, "scale", mxryDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&lit, "lit", mxryDefaultLit, "include emissive glowing lightbox, collimator lamp, and monitor screens")
	fs.IntVar(&films, "films", mxryDefaultFilms, "number of radiograph `film` sheets on lightbox (1..4)")
	fs.StringVar(&finish, "finish", mxryDefaultFinish, "surface `finish` palette: clinical, gray, chrome, airport, or weathered")
	fs.Int64Var(&seed, "seed", mxryDefaultSeed, "deterministic PRNG `seed` for subtle structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh xray takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh xray needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "radiology", "lightbox", "mobile", "airport", "dental", "vintage":
		default:
			return clikit.Usagef("-style must be radiology, lightbox, mobile, airport, dental, or vintage, got %q", preset)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "clinical", "gray", "chrome", "airport", "weathered":
		default:
			return clikit.Usagef("-finish must be clinical, gray, chrome, airport, or weathered, got %q", finish)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if films < mxryMinFilms || films > mxryMaxFilms {
			return clikit.Usagef("-films must be in [%d, %d], got %d", mxryMinFilms, mxryMaxFilms, films)
		}

		opts := mxryOptions{
			Preset: preset,
			Finish: finish,
			Scale:  scale,
			Lit:    lit,
			Films:  films,
			Seed:   seed,
		}

		rep, err := mxryWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mxryResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshxray"},
			mxryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, lit=%t, films=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Lit, rep.Films, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mxryRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type mxryRNG struct {
	state uint64
}

func mxryNewRNG(seed int64) *mxryRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mxryRNG{state: s}
}

func (r *mxryRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mxryRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mxryRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mxryVec3 struct {
	x, y, z float64
}

func mxryNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func mxryTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mxryNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mxryCleanVec3(v [3]float64) [3]float64 {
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

// mxrySubmesh accumulates indexed triangles with unit normals and UVs.
type mxrySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mxrySubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mxryNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mxrySubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mxrySubmesh) addQuad(a, b, c, d mxryVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mxryTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func (m *mxrySubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mxryRotateXYZ(v mxryVec3, rx, ry, rz float64) mxryVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v.y, v.z = v.y*c-v.z*s, v.y*s+v.z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v.x, v.z = v.x*c+v.z*s, -v.x*s+v.z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v.x, v.y = v.x*c-v.y*s, v.x*s+v.y*c
	}
	return v
}

// addRotatedBox appends a box centered at (cx, cy, cz) rotated by Euler angles (rx, ry, rz) in radians.
func (m *mxrySubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(x, y, z float64) mxryVec3 {
		p := mxryRotateXYZ(mxryVec3{x, y, z}, rx, ry, rz)
		return mxryVec3{cx + p.x, cy + p.y, cz + p.z}
	}

	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	// +Z front
	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z back
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X right
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X left
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y top
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

// addCylinder appends a tapered cylinder/cone along the segment from p0 to p1.
func (m *mxrySubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, capped bool) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-7 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mxryNormalize3(
		refY*az-refZ*ay,
		refZ*ax-refX*az,
		refX*ay-refY*ax,
	)
	vx, vy, vz := mxryNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		nx, ny, nz := mxryNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)

		m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, nx, ny, nz, t, 0)
		m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, nx, ny, nz, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i2, i3)
		m.addTri(i0, i3, i1)
	}

	if capped {
		if r0 > 1e-7 {
			c0 := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
			ring0 := uint32(len(m.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ux*ca + vx*sa
				ry := uy*ca + vy*sa
				rz := uz*ca + vz*sa
				m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c0, ring0+uint32(i+1), ring0+uint32(i))
			}
		}
		if r1 > 1e-7 {
			c1 := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
			ring1 := uint32(len(m.positions))
			for i := 0; i <= segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				rx := ux*ca + vx*sa
				ry := uy*ca + vy*sa
				rz := uz*ca + vz*sa
				m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				m.addTri(c1, ring1+uint32(i), ring1+uint32(i+1))
			}
		}
	}
}

// addSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mxrySubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	baseIdx := uint32(len(m.positions))
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			m.addVertex(cx+rx*nx, cy+ry*ny, cz+rz*nz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	stride := uint32(lonSegs + 1)
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			if j > 0 {
				m.addTri(a, d, b)
			}
			if j < latSegs-1 {
				m.addTri(d, c, b)
			}
		}
	}
}

// addCable appends a smooth polyline cable along pts with radius r.
func (m *mxrySubmesh) addCable(pts []mxryVec3, r float64, segs int) {
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		m.addCylinder(a.x, a.y, a.z, b.x, b.y, b.z, r, r, segs, false)
		if i > 0 {
			m.addSphere(a.x, a.y, a.z, r*1.04, r*1.04, r*1.04, 4, segs)
		}
	}
}

// mxryBuilder holds all distinct material submeshes for an X-ray prop.
type mxryBuilder struct {
	frame    mxrySubmesh // clinical enameled steel frame & boom arm
	darkLead mxrySubmesh // dark lead-lined collimator, rubber curtains, cables, wheels
	metal    mxrySubmesh // brushed chrome/stainless rails, columns, rollers, handles
	lightbox mxrySubmesh // glowing cool-white lightbox panel, collimator lamp, monitors, bone relief
	film     mxrySubmesh // dark blue/cyan radiograph film sheets
	glass    mxrySubmesh // tinted lead-glass partition, vacuum bulb, dial covers
	accent   mxrySubmesh // clinical teal/safety yellow cushion, switches, indicators
}

func (b *mxryBuilder) allSubmeshes() []*mxrySubmesh {
	return []*mxrySubmesh{
		&b.frame,
		&b.darkLead,
		&b.metal,
		&b.lightbox,
		&b.film,
		&b.glass,
		&b.accent,
	}
}

// mxryAddCaster adds a swivel caster wheel assembly grounded with wheel bottom at y=0.
func (b *mxryBuilder) addCaster(cx, cz, wheelR, wheelW float64) {
	// Tire
	b.darkLead.addCylinder(cx-wheelW*0.5, wheelR, cz, cx+wheelW*0.5, wheelR, cz, wheelR, wheelR, 12, true)
	// Hub
	b.metal.addCylinder(cx-wheelW*0.58, wheelR, cz, cx+wheelW*0.58, wheelR, cz, wheelR*0.42, wheelR*0.42, 10, true)
	// Swivel fork & stem
	b.metal.addBox(cx, wheelR*1.55, cz, wheelW*1.3, wheelR*0.9, wheelR*0.9)
	b.metal.addCylinder(cx, wheelR*1.95, cz, cx, wheelR*2.45, cz, wheelR*0.34, wheelR*0.34, 10, true)
}

// mxryAddFilmSheet adds a radiograph film sheet facing +Z with stylized anatomical X-ray relief.
func (b *mxryBuilder) addFilmSheet(cx, cy, cz, w, h, tiltZ float64, patternIdx int) {
	// Dark translucent-look radiograph sheet.
	b.film.addRotatedBox(cx, cy, cz, w, h, 0.004, 0, 0, tiltZ)

	// Thin white film border marker notch at top-right.
	notch := mxryRotateXYZ(mxryVec3{w * 0.36, h * 0.42, 0.0035}, 0, 0, tiltZ)
	b.lightbox.addRotatedBox(cx+notch.x, cy+notch.y, cz+notch.z, w*0.14, h*0.035, 0.002, 0, 0, tiltZ)

	putBone := func(lx, ly, sx, sy, ang float64) {
		p := mxryRotateXYZ(mxryVec3{lx, ly, 0.0032}, 0, 0, tiltZ)
		b.lightbox.addRotatedBox(cx+p.x, cy+p.y, cz+p.z, sx, sy, 0.0025, 0, 0, tiltZ+ang)
	}

	switch patternIdx % 4 {
	case 0:
		// Stylized skull radiograph (cranium, jaw, orbits, nasal cavity, cervical spine).
		cranium := mxryRotateXYZ(mxryVec3{0, h * 0.11, 0.003}, 0, 0, tiltZ)
		b.lightbox.addSphere(cx+cranium.x, cy+cranium.y, cz+cranium.z, w*0.26, h*0.20, 0.0035, 6, 12)
		// Dark eye sockets layered slightly proud of cranium.
		for _, side := range []float64{-1, 1} {
			eye := mxryRotateXYZ(mxryVec3{side * w * 0.095, h * 0.10, 0.0052}, 0, 0, tiltZ)
			b.film.addSphere(cx+eye.x, cy+eye.y, cz+eye.z, w*0.062, h*0.048, 0.0028, 4, 8)
		}
		// Mandible & teeth bar.
		putBone(0, -h*0.11, w*0.24, h*0.10, 0)
		putBone(0, -h*0.055, w*0.18, h*0.025, 0)
		// Cervical vertebrae.
		for k := 0; k < 3; k++ {
			putBone(0, -h*0.20-float64(k)*h*0.055, w*0.11, h*0.032, 0)
		}
	case 1:
		// Stylized chest ribcage & thoracic spine radiograph.
		putBone(0, 0.0, w*0.065, h*0.68, 0)
		// Clavicles.
		putBone(-w*0.15, h*0.27, w*0.22, h*0.032, -0.18)
		putBone(w*0.15, h*0.27, w*0.22, h*0.032, 0.18)
		// Paired ribs curving downward.
		for r := 0; r < 6; r++ {
			ry := h*0.19 - float64(r)*h*0.088
			rw := w * (0.28 + 0.04*math.Sin(float64(r)*0.65))
			putBone(-rw*0.58, ry, rw, h*0.032, 0.14)
			putBone(rw*0.58, ry, rw, h*0.032, -0.14)
		}
	case 2:
		// Stylized hand radiograph (palm metacarpals + 5 finger phalanges).
		putBone(0, -h*0.24, w*0.26, h*0.11, 0)
		fingerX := []float64{-0.22, -0.10, 0.0, 0.10, 0.20}
		fingerH := []float64{0.22, 0.34, 0.38, 0.33, 0.26}
		fingerAng := []float64{0.35, 0.08, 0.0, -0.06, -0.14}
		for f := 0; f < 5; f++ {
			fx := w * fingerX[f]
			fh := h * fingerH[f]
			putBone(fx, -h*0.04+fh*0.42, w*0.045, fh, fingerAng[f])
		}
	default:
		// Stylized pelvis & femur heads radiograph.
		putBone(0, h*0.18, w*0.08, h*0.22, 0)
		putBone(-w*0.20, h*0.06, w*0.28, h*0.22, 0.22)
		putBone(w*0.20, h*0.06, w*0.28, h*0.22, -0.22)
		putBone(0, -h*0.05, w*0.30, h*0.08, 0)
		putBone(-w*0.24, -h*0.22, w*0.08, h*0.26, 0.08)
		putBone(w*0.24, -h*0.22, w*0.08, h*0.26, -0.08)
	}
}

// mxryAddLightboxPanel builds a clinical X-ray illuminator box centered at (cx, cy, cz), facing +Z.
func (b *mxryBuilder) addLightboxPanel(cx, cy, cz float64, films int, rng *mxryRNG, withDeskFeet bool) {
	panelW := 0.38
	totalW := float64(films)*panelW + 0.12
	totalH := 0.56
	depth := 0.10

	// Outer enameled steel cabinet.
	b.frame.addBox(cx, cy, cz, totalW, totalH, depth)
	// Rear ventilation panel.
	b.darkLead.addBox(cx, cy, cz-depth*0.51, totalW*0.84, totalH*0.76, 0.01)

	// Beveled trim bars around front diffuser.
	bezel := 0.035
	frontZ := cz + depth*0.5
	b.frame.addBox(cx, cy+totalH*0.5-bezel*0.5, frontZ+0.008, totalW, bezel, 0.018)
	b.frame.addBox(cx, cy-totalH*0.5+bezel*0.5, frontZ+0.008, totalW, bezel*1.4, 0.018)
	b.frame.addBox(cx-totalW*0.5+bezel*0.5, cy, frontZ+0.008, bezel, totalH, 0.018)
	b.frame.addBox(cx+totalW*0.5-bezel*0.5, cy, frontZ+0.008, bezel, totalH, 0.018)

	// Glowing cool-white diffuser screen.
	screenW := totalW - bezel*2.1
	screenH := totalH - bezel*2.5
	screenY := cy + bezel*0.2
	b.lightbox.addBox(cx, screenY, frontZ+0.002, screenW, screenH, 0.008)

	// Vertical panel divider mullions between film bays.
	for i := 1; i < films; i++ {
		mx := cx - totalW*0.5 + 0.06 + float64(i)*panelW
		b.metal.addBox(mx, screenY, frontZ+0.010, 0.014, screenH, 0.012)
	}

	// Top spring film-clip bar & clip tabs.
	barY := cy + totalH*0.5 - bezel*1.05
	b.metal.addCylinder(cx-screenW*0.48, barY, frontZ+0.016, cx+screenW*0.48, barY, frontZ+0.016, 0.007, 0.007, 10, true)

	// Film sheets clipped onto the diffuser.
	filmW := panelW * 0.84
	filmH := screenH * 0.86
	for i := 0; i < films; i++ {
		fx := cx - totalW*0.5 + 0.06 + (float64(i)+0.5)*panelW
		tilt := rng.rangeF(-0.022, 0.022)
		jitterY := rng.rangeF(-0.006, 0.006)
		b.addFilmSheet(fx, screenY+jitterY, frontZ+0.013, filmW, filmH, tilt, i)
		// Two chrome clips per sheet.
		for _, side := range []float64{-0.28, 0.28} {
			b.metal.addBox(fx+filmW*side, barY-0.012, frontZ+0.020, 0.028, 0.028, 0.010)
		}
	}

	// Bottom power switch, dimmer dial, and indicator LED.
	ctrlY := cy - totalH*0.5 + bezel*0.7
	b.accent.addBox(cx+totalW*0.5-0.09, ctrlY, frontZ+0.020, 0.026, 0.018, 0.014)
	b.darkLead.addCylinder(cx+totalW*0.5-0.15, ctrlY, frontZ+0.016, cx+totalW*0.5-0.15, ctrlY, frontZ+0.032, 0.012, 0.010, 10, true)
	b.lightbox.addSphere(cx+totalW*0.5-0.05, ctrlY, frontZ+0.020, 0.007, 0.007, 0.007, 4, 8)

	if withDeskFeet {
		// Angled desk stand feet with rubber pads.
		footY := cy - totalH*0.5 - 0.035
		for _, side := range []float64{-1, 1} {
			fx := cx + side*(totalW*0.38)
			b.metal.addBox(fx, footY+0.018, cz+0.02, 0.036, 0.036, 0.24)
			b.darkLead.addBox(fx, footY-0.006, cz+0.02, 0.042, 0.012, 0.26)
		}
		// Rear wall-mount brackets.
		for _, side := range []float64{-1, 1} {
			b.metal.addBox(cx+side*totalW*0.36, cy+totalH*0.32, cz-depth*0.55, 0.04, 0.06, 0.016)
		}
	}
}

// mxryBuildRadiology builds a complete hospital radiology X-ray room station.
func mxryBuildRadiology(b *mxryBuilder, opts mxryOptions, rng *mxryRNG) {
	// 1. Floor rails along X behind the exam table.
	railZ := -0.78
	for _, dz := range []float64{-0.16, 0.16} {
		b.metal.addBox(0.0, 0.016, railZ+dz, 2.50, 0.032, 0.042)
		for _, ex := range []float64{-1.25, 1.25} {
			b.darkLead.addBox(ex, 0.026, railZ+dz, 0.045, 0.052, 0.060)
		}
	}

	// 2. Examination table pedestal, hydraulic base, tabletop, mattress, and bucky tray.
	tableZ := 0.14
	b.darkLead.addBox(0.0, 0.035, tableZ, 1.38, 0.07, 0.68)
	b.frame.addBox(0.0, 0.36, tableZ, 1.24, 0.58, 0.54)
	// Side service access vents & foot pedals.
	b.darkLead.addBox(0.0, 0.34, tableZ+0.275, 0.90, 0.24, 0.014)
	for _, px := range []float64{-0.22, 0.22} {
		b.metal.addBox(px, 0.045, tableZ+0.39, 0.14, 0.028, 0.12)
	}
	// Sliding bucky tray cassette holder under tabletop.
	buckyX := rng.rangeF(-0.12, 0.12)
	b.metal.addBox(buckyX, 0.70, tableZ, 0.58, 0.065, 0.56)
	b.darkLead.addBox(buckyX, 0.70, tableZ+0.30, 0.24, 0.036, 0.035)
	b.metal.addCylinder(buckyX-0.08, 0.70, tableZ+0.33, buckyX+0.08, 0.70, tableZ+0.33, 0.010, 0.010, 8, true)

	// Floating radiographic tabletop and cushioned patient pad.
	b.frame.addBox(0.0, 0.77, tableZ, 2.12, 0.075, 0.78)
	b.metal.addBox(0.0, 0.77, tableZ+0.40, 2.08, 0.028, 0.022)
	b.metal.addBox(0.0, 0.77, tableZ-0.40, 2.08, 0.028, 0.022)
	b.accent.addBox(0.0, 0.825, tableZ, 2.02, 0.038, 0.70)

	// 3. Floor-mounted telescopic vertical column + overhead articulated X-ray tube collimator head.
	colX := rng.rangeF(-0.15, 0.15)
	// Rolling floor carriage.
	b.frame.addBox(colX, 0.12, railZ, 0.44, 0.18, 0.42)
	for _, sx := range []float64{-0.16, 0.16} {
		for _, sz := range []float64{-0.16, 0.16} {
			b.darkLead.addCylinder(colX+sx-0.02, 0.048, railZ+sz, colX+sx+0.02, 0.048, railZ+sz, 0.032, 0.032, 10, true)
		}
	}
	// Telescopic column mast.
	b.metal.addBox(colX, 1.15, railZ, 0.17, 1.92, 0.17)
	b.frame.addBox(colX, 0.92, railZ-0.06, 0.22, 1.38, 0.12)
	b.darkLead.addBox(colX, 2.12, railZ, 0.22, 0.06, 0.22)

	// Vertical carriage & horizontal telescopic boom arm extending over table.
	armY := 1.78
	b.frame.addBox(colX, armY, railZ+0.08, 0.26, 0.30, 0.26)
	b.metal.addBox(colX, armY, (railZ+tableZ)*0.5, 0.11, 0.11, tableZ-railZ+0.12)
	b.frame.addBox(colX, armY, tableZ-0.14, 0.16, 0.16, 0.36)

	// Overhead X-ray tube assembly & collimator head.
	tubeY := armY - 0.18
	b.metal.addCylinder(colX, armY-0.04, tableZ, colX, tubeY+0.10, tableZ, 0.055, 0.055, 12, true)
	// Cylindrical lead-shielded tube housing along X.
	b.frame.addCylinder(colX-0.25, tubeY, tableZ, colX+0.25, tubeY, tableZ, 0.105, 0.105, 16, true)
	for _, end := range []float64{-0.26, 0.26} {
		b.darkLead.addCylinder(colX+end*0.96, tubeY, tableZ, colX+end*1.12, tubeY, tableZ, 0.095, 0.075, 14, true)
	}
	// Collimator box below tube with glowing collimator light window & control knobs.
	b.darkLead.addBox(colX, tubeY-0.17, tableZ, 0.22, 0.18, 0.22)
	b.lightbox.addBox(colX, tubeY-0.265, tableZ, 0.14, 0.012, 0.14)
	b.lightbox.addBox(colX, tubeY-0.14, tableZ+0.114, 0.12, 0.055, 0.008)
	// Positioning handlebar in front of collimator.
	b.metal.addCylinder(colX-0.16, tubeY-0.16, tableZ+0.18, colX+0.16, tubeY-0.16, tableZ+0.18, 0.012, 0.012, 10, true)
	for _, sx := range []float64{-0.16, 0.16} {
		b.metal.addCylinder(colX+sx, tubeY-0.16, tableZ+0.11, colX+sx, tubeY-0.16, tableZ+0.18, 0.011, 0.011, 8, true)
	}

	// High-voltage umbilical cables looping from column top to both ends of the X-ray tube.
	for _, sx := range []float64{-0.24, 0.24} {
		pts := []mxryVec3{
			{colX + sx*0.35, 2.08, railZ + 0.05},
			{colX + sx*0.72, 2.18, railZ + 0.36},
			{colX + sx*0.95, 2.02, tableZ - 0.18},
			{colX + sx, tubeY + 0.06, tableZ},
		}
		b.darkLead.addCable(pts, 0.018, 8)
	}

	// 4. Lead-glass operator control partition & console desk to the right (+X).
	partX := 1.56
	partZ := 0.10
	// Base foot plate & lower lead-lined steel barrier.
	b.darkLead.addBox(partX, 0.025, partZ, 0.42, 0.05, 1.24)
	b.frame.addBox(partX, 0.56, partZ, 0.09, 1.02, 1.16)
	// Upper frame around lead-glass viewing window.
	b.frame.addBox(partX, 1.94, partZ, 0.09, 0.10, 1.16)
	b.frame.addBox(partX, 1.50, partZ-0.54, 0.09, 0.86, 0.08)
	b.frame.addBox(partX, 1.50, partZ+0.54, 0.09, 0.86, 0.08)
	// Tinted lead-glass window pane.
	b.glass.addBox(partX, 1.50, partZ, 0.024, 0.78, 1.00)
	// Operator console shelf & monitor on operator side (+X).
	b.frame.addBox(partX+0.26, 0.86, partZ, 0.46, 0.05, 0.96)
	b.metal.addBox(partX+0.28, 0.44, partZ-0.42, 0.05, 0.84, 0.05)
	b.metal.addBox(partX+0.28, 0.44, partZ+0.42, 0.05, 0.84, 0.05)
	// Angled operator monitor & exposure keyboard.
	b.darkLead.addRotatedBox(partX+0.18, 1.08, partZ-0.14, 0.05, 0.30, 0.40, 0, 0, -0.14)
	b.lightbox.addRotatedBox(partX+0.205, 1.08, partZ-0.14, 0.012, 0.25, 0.35, 0, 0, -0.14)
	b.darkLead.addBox(partX+0.34, 0.90, partZ+0.18, 0.20, 0.03, 0.34)
	b.accent.addCylinder(partX+0.36, 0.915, partZ+0.26, partX+0.36, 0.945, partZ+0.26, 0.024, 0.024, 10, true)

	// 5. Companion wall-mounted radiograph viewer stand behind left side (-X) carrying -films sheets.
	lbX := -1.32
	lbZ := -0.78
	b.metal.addBox(lbX, 0.65, lbZ-0.06, 0.08, 1.30, 0.08)
	b.darkLead.addBox(lbX, 0.025, lbZ-0.06, 0.56, 0.05, 0.34)
	b.addLightboxPanel(lbX, 1.48, lbZ, opts.Films, rng, false)
}

// mxryBuildLightbox builds a standalone clinical radiograph illuminator lightbox.
func mxryBuildLightbox(b *mxryBuilder, opts mxryOptions, rng *mxryRNG) {
	b.addLightboxPanel(0, 0.32, 0, opts.Films, rng, true)
}

// mxryBuildMobile builds a wheeled bedside portable digital X-ray cart.
func mxryBuildMobile(b *mxryBuilder, opts mxryOptions, rng *mxryRNG) {
	// 4 swiveling caster wheels grounded at y=0.
	wheelR := 0.065
	for _, sx := range []float64{-0.26, 0.26} {
		for _, sz := range []float64{-0.42, 0.42} {
			b.addCaster(sx, sz, wheelR, 0.042)
		}
	}

	// Lower lead-shielded battery & generator chassis.
	baseY := wheelR*2.4 + 0.28
	b.darkLead.addBox(0, wheelR*2.4+0.02, 0, 0.68, 0.05, 1.08)
	b.frame.addBox(0, baseY, 0, 0.62, 0.50, 0.98)
	// Front & rear rubber bumpers.
	b.darkLead.addBox(0, wheelR*2.4+0.06, 0.52, 0.66, 0.07, 0.05)
	b.darkLead.addBox(0, wheelR*2.4+0.06, -0.52, 0.66, 0.07, 0.05)
	// Side ventilation louvers.
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 4; k++ {
			b.darkLead.addBox(side*0.314, baseY-0.08+float64(k)*0.065, 0.04, 0.014, 0.024, 0.52)
		}
	}
	// Rear DR detector cassette slot & stored plate.
	b.darkLead.addBox(0, baseY+0.04, -0.50, 0.48, 0.42, 0.05)
	b.accent.addBox(0, baseY+0.08, -0.505, 0.42, 0.34, 0.024)

	// Sloped operator touchscreen console at rear (-Z) + push handlebar.
	b.frame.addBox(0, baseY+0.36, -0.26, 0.58, 0.24, 0.42)
	b.darkLead.addRotatedBox(0, baseY+0.51, -0.28, 0.48, 0.035, 0.34, 0.42, 0, 0)
	b.lightbox.addRotatedBox(0, baseY+0.525, -0.275, 0.42, 0.012, 0.27, 0.42, 0, 0)
	// Push handlebar behind console.
	b.metal.addCylinder(-0.28, baseY+0.44, -0.56, 0.28, baseY+0.44, -0.56, 0.016, 0.016, 10, true)
	for _, sx := range []float64{-0.27, 0.27} {
		b.metal.addCylinder(sx, baseY+0.36, -0.45, sx, baseY+0.44, -0.56, 0.015, 0.015, 8, true)
	}
	// Exposure button accent.
	b.accent.addCylinder(0.22, baseY+0.48, -0.14, 0.22, baseY+0.52, -0.14, 0.020, 0.020, 10, true)

	// Telescoping vertical column near front-center.
	mastZ := 0.18
	b.frame.addCylinder(0, baseY+0.24, mastZ, 0, baseY+1.22, mastZ, 0.075, 0.070, 14, true)
	b.metal.addCylinder(0, baseY+1.20, mastZ, 0, baseY+1.58, mastZ, 0.052, 0.052, 14, true)
	b.darkLead.addCylinder(0, baseY+1.56, mastZ, 0, baseY+1.62, mastZ, 0.068, 0.068, 12, true)

	// Counterbalanced extendable boom arm pointing forward (+Z).
	boomY := baseY + 1.44
	boomYaw := rng.rangeF(-0.08, 0.08)
	b.frame.addRotatedBox(0, boomY, mastZ+0.34, 0.14, 0.14, 0.84, 0, boomYaw, 0)
	b.metal.addRotatedBox(0, boomY, mastZ+0.78, 0.085, 0.085, 0.46, 0, boomYaw, 0)
	// Rear counterweight block.
	b.darkLead.addRotatedBox(0, boomY, mastZ-0.14, 0.18, 0.18, 0.16, 0, boomYaw, 0)

	// Tube head & collimator at boom tip.
	tipX := math.Sin(boomYaw) * 0.96
	tipZ := mastZ + math.Cos(boomYaw)*0.96
	headY := boomY - 0.20
	b.metal.addCylinder(tipX, boomY-0.04, tipZ, tipX, headY+0.09, tipZ, 0.042, 0.042, 12, true)
	b.frame.addCylinder(tipX-0.20, headY, tipZ, tipX+0.20, headY, tipZ, 0.088, 0.088, 14, true)
	b.darkLead.addBox(tipX, headY-0.14, tipZ, 0.19, 0.15, 0.19)
	b.lightbox.addBox(tipX, headY-0.22, tipZ, 0.12, 0.012, 0.12)
	b.metal.addCylinder(tipX-0.13, headY-0.14, tipZ+0.15, tipX+0.13, headY-0.14, tipZ+0.15, 0.010, 0.010, 8, true)

	// High-voltage cable from mast to tube head.
	b.darkLead.addCable([]mxryVec3{
		{0.08, baseY + 1.54, mastZ},
		{0.16, boomY + 0.18, mastZ + 0.44},
		{tipX + 0.14, headY + 0.06, tipZ},
	}, 0.015, 8)
}

// mxryBuildAirport builds an airport security checkpoint baggage X-ray tunnel scanner.
func mxryBuildAirport(b *mxryBuilder, opts mxryOptions, rng *mxryRNG) {
	beltY := 0.78
	beltW := 0.72
	tunnelLen := 1.48
	tunnelH := 1.44
	tunnelW := 1.06

	// 1. Central lead-shielded X-ray tunnel housing (left wall, right wall, top canopy, lower machine bay).
	// Lower machine bay under conveyor.
	b.frame.addBox(0, beltY*0.48, 0, tunnelLen, beltY*0.92, tunnelW)
	b.darkLead.addBox(0, 0.03, 0, tunnelLen+0.04, 0.06, tunnelW+0.04)
	// Side walls flanking tunnel opening.
	wallThick := (tunnelW - beltW) * 0.5
	for _, side := range []float64{-1, 1} {
		wz := side * (beltW*0.5 + wallThick*0.5)
		b.frame.addBox(0, beltY+0.34, wz, tunnelLen, 0.68, wallThick)
		// Warning trim stripe on outer housing.
		b.accent.addBox(0, beltY+0.58, side*(tunnelW*0.5+0.008), tunnelLen*0.92, 0.065, 0.016)
	}
	// Top X-ray generator cowling.
	b.frame.addBox(0, tunnelH-0.14, 0, tunnelLen*0.96, 0.28, tunnelW)
	b.darkLead.addBox(0, tunnelH+0.01, 0, tunnelLen*0.72, 0.04, tunnelW*0.74)

	// Emergency stop buttons on both ends.
	for _, sx := range []float64{-tunnelLen * 0.5, tunnelLen * 0.5} {
		b.accent.addCylinder(sx, beltY+0.12, tunnelW*0.5+0.01, sx, beltY+0.12, tunnelW*0.5+0.055, 0.028, 0.028, 10, true)
	}

	// Overhead status beacon & indicator light bar.
	b.metal.addCylinder(0, tunnelH+0.02, 0, 0, tunnelH+0.26, 0, 0.024, 0.024, 10, true)
	b.darkLead.addCylinder(0, tunnelH+0.26, 0, 0, tunnelH+0.30, 0, 0.052, 0.052, 12, true)
	b.lightbox.addCylinder(0, tunnelH+0.30, 0, 0, tunnelH+0.42, 0, 0.048, 0.046, 12, true)
	b.accent.addCylinder(0, tunnelH+0.42, 0, 0, tunnelH+0.47, 0, 0.046, 0.036, 12, true)

	// 2. Entry and exit lead-rubber radiation curtain strips.
	strips := 9
	stripW := (beltW - 0.04) / float64(strips)
	for _, endX := range []float64{-tunnelLen*0.5 + 0.03, tunnelLen*0.5 - 0.03} {
		for s := 0; s < strips; s++ {
			sz := -beltW*0.5 + 0.02 + (float64(s)+0.5)*stripW
			sway := rng.rangeF(-0.045, 0.045)
			b.darkLead.addRotatedBox(endX, beltY+0.31, sz, 0.014, 0.56, stripW*0.88, 0, 0, sway)
		}
	}

	// 3. Powered dark rubber conveyor belt running through the tunnel.
	b.darkLead.addBox(0, beltY, 0, tunnelLen+0.70, 0.05, beltW-0.02)

	// 4. Stainless steel entry and exit baggage roller tables.
	for _, side := range []float64{-1, 1} {
		tx := side * (tunnelLen*0.5 + 0.85)
		tableL := 1.04
		// Side rails & support legs.
		for _, sz := range []float64{-beltW * 0.5, beltW * 0.5} {
			b.metal.addBox(tx, beltY-0.01, sz, tableL, 0.075, 0.04)
			legX := tx + side*(tableL*0.42)
			b.metal.addCylinder(legX, 0.03, sz, legX, beltY-0.03, sz, 0.024, 0.024, 10, true)
			b.darkLead.addCylinder(legX, 0.0, sz, legX, 0.03, sz, 0.038, 0.038, 10, true)
		}
		// Crossbar between legs.
		legX := tx + side*(tableL*0.42)
		b.metal.addCylinder(legX, 0.24, -beltW*0.5, legX, 0.24, beltW*0.5, 0.018, 0.018, 8, true)
		// Cylindrical steel rollers.
		rollers := 8
		for r := 0; r < rollers; r++ {
			rx := tx - tableL*0.44 + float64(r)*(tableL*0.88/float64(rollers-1))
			b.metal.addCylinder(rx, beltY-0.005, -beltW*0.46, rx, beltY-0.005, beltW*0.46, 0.022, 0.022, 10, true)
		}
	}

	// 5. Side operator podium with dual angled X-ray monitors and control keyboard.
	opX := 0.12
	opZ := tunnelW*0.5 + 0.56
	b.darkLead.addBox(opX, 0.025, opZ, 0.84, 0.05, 0.54)
	b.frame.addBox(opX, 0.48, opZ, 0.76, 0.86, 0.46)
	b.frame.addBox(opX, 0.93, opZ, 0.92, 0.05, 0.56)
	// Operator control keyboard & trackball.
	b.darkLead.addRotatedBox(opX, 0.98, opZ+0.12, 0.56, 0.04, 0.20, 0.18, 0, 0)
	b.accent.addSphere(opX+0.20, 1.00, opZ+0.12, 0.024, 0.024, 0.024, 5, 10)
	// Dual angled operator monitors facing +Z.
	for _, mx := range []float64{-0.24, 0.24} {
		yaw := -mx * 0.45
		b.metal.addCylinder(opX+mx, 0.95, opZ-0.12, opX+mx, 1.12, opZ-0.12, 0.022, 0.022, 10, true)
		b.darkLead.addRotatedBox(opX+mx, 1.24, opZ-0.10, 0.42, 0.30, 0.04, -0.10, yaw, 0)
		b.lightbox.addRotatedBox(opX+mx, 1.24, opZ-0.075, 0.37, 0.25, 0.012, -0.10, yaw, 0)
		// Stylized luggage scan silhouette on screen.
		b.film.addRotatedBox(opX+mx, 1.24, opZ-0.066, 0.22, 0.14, 0.008, -0.10, yaw, 0)
	}
}

// mxryBuildDental builds an articulated scissor-arm dental X-ray cone emitter on a weighted stand.
func mxryBuildDental(b *mxryBuilder, opts mxryOptions, rng *mxryRNG) {
	// Weighted 4-leg wheeled floor pedestal.
	wheelR := 0.038
	for _, ang := range []float64{0.25 * math.Pi, 0.75 * math.Pi, 1.25 * math.Pi, 1.75 * math.Pi} {
		lx := math.Cos(ang) * 0.34
		lz := math.Sin(ang) * 0.34
		b.addCaster(lx, lz, wheelR, 0.028)
		b.metal.addCylinder(0, wheelR*2.4, 0, lx, wheelR*2.4, lz, 0.028, 0.022, 10, true)
	}
	// Central weighted hub & vertical column.
	b.frame.addCylinder(0, wheelR*2.2, 0, 0, wheelR*2.2+0.12, 0, 0.11, 0.085, 16, true)
	b.metal.addCylinder(0, wheelR*2.2+0.10, 0, 0, 1.56, 0, 0.044, 0.042, 14, true)

	// Column-mounted exposure control box with glowing LCD and timer knob.
	b.frame.addBox(0, 1.12, 0.09, 0.24, 0.32, 0.14)
	b.lightbox.addBox(0, 1.20, 0.164, 0.14, 0.07, 0.010)
	b.darkLead.addCylinder(-0.05, 1.06, 0.16, -0.05, 1.06, 0.19, 0.024, 0.022, 10, true)
	b.accent.addCylinder(0.05, 1.06, 0.16, 0.05, 1.06, 0.19, 0.020, 0.020, 10, true)

	// Articulated pantograph scissor-arm assembly.
	p0 := mxryVec3{0, 1.52, 0}
	elbowRaise := rng.rangeF(0.32, 0.42)
	p1 := mxryVec3{0, 1.52 + elbowRaise, 0.56}
	p2 := mxryVec3{0, 1.44, 1.06}

	// Shoulder swivel joint.
	b.darkLead.addSphere(p0.x, p0.y, p0.z, 0.062, 0.062, 0.062, 6, 12)
	// Lower twin parallel scissor tubes.
	for _, dy := range []float64{-0.032, 0.032} {
		b.frame.addCylinder(p0.x, p0.y+dy, p0.z, p1.x, p1.y+dy, p1.z, 0.018, 0.018, 10, true)
	}
	// Elbow pivot knuckle.
	b.metal.addCylinder(-0.048, p1.y, p1.z, 0.048, p1.y, p1.z, 0.044, 0.044, 12, true)
	// Upper twin parallel scissor tubes.
	for _, dy := range []float64{-0.026, 0.026} {
		b.frame.addCylinder(p1.x, p1.y+dy, p1.z, p2.x, p2.y+dy, p2.z, 0.016, 0.016, 10, true)
	}
	// Wrist swivel knuckle & U-yoke fork.
	b.metal.addCylinder(p2.x, p2.y+0.04, p2.z, p2.x, p2.y-0.08, p2.z, 0.032, 0.032, 12, true)
	b.metal.addBox(p2.x, p2.y-0.09, p2.z, 0.24, 0.028, 0.040)
	for _, sx := range []float64{-0.11, 0.11} {
		b.metal.addBox(p2.x+sx, p2.y-0.21, p2.z, 0.024, 0.24, 0.038)
	}

	// Cylindrical dental X-ray tube head + long collimating PID cone pointing down-forward.
	headY := p2.y - 0.30
	headZ := p2.z
	pitch := rng.rangeF(0.32, 0.48) // tilted downward toward patient chair
	dirY := -math.Sin(pitch)
	dirZ := math.Cos(pitch)
	// Tube body.
	b.frame.addCylinder(
		0, headY-dirY*0.14, headZ-dirZ*0.14,
		0, headY+dirY*0.12, headZ+dirZ*0.12,
		0.082, 0.082, 16, true,
	)
	// Side angle protractor dials.
	for _, sx := range []float64{-0.095, 0.095} {
		b.accent.addCylinder(sx*0.85, headY, headZ, sx*1.12, headY, headZ, 0.042, 0.042, 12, true)
	}
	// Collimating PID cone.
	coneStartY := headY + dirY*0.12
	coneStartZ := headZ + dirZ*0.12
	coneEndY := headY + dirY*0.42
	coneEndZ := headZ + dirZ*0.42
	b.darkLead.addCylinder(0, coneStartY, coneStartZ, 0, coneEndY, coneEndZ, 0.048, 0.034, 14, true)
	b.lightbox.addCylinder(
		0, coneEndY-dirY*0.015, coneEndZ-dirZ*0.015,
		0, coneEndY+dirY*0.008, coneEndZ+dirZ*0.008,
		0.035, 0.032, 14, true,
	)
}

// mxryBuildVintage builds a retro 1950s enamel-and-chrome medical X-ray floor stand & transformer console.
func mxryBuildVintage(b *mxryBuilder, opts mxryOptions, rng *mxryRNG) {
	// 1. Cast-iron tripod/H-base on vintage caster feet.
	standX := -0.34
	footR := 0.032
	for _, ang := range []float64{0, 2.0 * math.Pi / 3.0, 4.0 * math.Pi / 3.0} {
		fx := standX + math.Cos(ang)*0.40
		fz := math.Sin(ang) * 0.40
		b.darkLead.addCylinder(fx, 0, fz, fx, footR*1.6, fz, footR, footR*0.8, 10, true)
		b.frame.addCylinder(standX, 0.08, 0, fx, footR*1.5, fz, 0.048, 0.032, 10, true)
	}
	// Central cast-iron bell pedestal & fluted chrome column.
	b.frame.addCylinder(standX, 0.06, 0, standX, 0.34, 0, 0.14, 0.085, 16, true)
	b.metal.addCylinder(standX, 0.32, 0, standX, 1.88, 0, 0.048, 0.044, 16, true)
	b.metal.addSphere(standX, 1.92, 0, 0.062, 0.062, 0.062, 6, 12)

	// Sliding counterweight collar & curved horizontal arm.
	armY := 1.46 + rng.rangeF(-0.06, 0.06)
	b.frame.addCylinder(standX, armY-0.09, 0, standX, armY+0.09, 0, 0.082, 0.082, 14, true)
	b.darkLead.addCylinder(standX-0.08, armY, 0, standX-0.16, armY, 0, 0.022, 0.028, 10, true)
	b.metal.addCylinder(standX, armY, 0, standX, armY, 0.56, 0.030, 0.028, 12, true)

	// Exposed Coolidge/Crookes glass vacuum X-ray tube bulb in chrome cradle.
	bulbZ := 0.56
	bulbY := armY - 0.12
	b.metal.addBox(standX, armY-0.03, bulbZ, 0.42, 0.036, 0.044)
	for _, sx := range []float64{-0.18, 0.18} {
		b.metal.addCylinder(standX+sx, armY-0.04, bulbZ, standX+sx, bulbY+0.04, bulbZ, 0.014, 0.014, 8, true)
	}
	// Glass central bulb & twin glass stem necks.
	b.glass.addSphere(standX, bulbY, bulbZ, 0.115, 0.115, 0.115, 8, 16)
	b.glass.addCylinder(standX-0.28, bulbY, bulbZ, standX+0.28, bulbY, bulbZ, 0.036, 0.036, 14, true)
	// Internal tungsten target anode & glowing filament core.
	b.metal.addCylinder(standX-0.22, bulbY, bulbZ, standX-0.02, bulbY, bulbZ, 0.014, 0.022, 10, true)
	b.metal.addCylinder(standX+0.04, bulbY, bulbZ, standX+0.22, bulbY, bulbZ, 0.018, 0.012, 10, true)
	b.lightbox.addSphere(standX, bulbY, bulbZ, 0.032, 0.024, 0.024, 5, 10)
	// External cooling radiator fins on anode end & ceramic terminals.
	for k := 0; k < 5; k++ {
		fx := standX + 0.29 + float64(k)*0.022
		b.darkLead.addCylinder(fx, bulbY, bulbZ, fx+0.008, bulbY, bulbZ, 0.068, 0.068, 14, true)
	}
	b.accent.addCylinder(standX-0.34, bulbY, bulbZ, standX-0.28, bulbY, bulbZ, 0.034, 0.042, 12, true)
	b.accent.addCylinder(standX+0.40, bulbY, bulbZ, standX+0.44, bulbY, bulbZ, 0.026, 0.026, 10, true)

	// 2. Retro 1950s sloped analog-dial transformer console beside the stand (+X).
	conX := 0.56
	conZ := -0.06
	b.darkLead.addBox(conX, 0.035, conZ, 0.56, 0.07, 0.46)
	b.frame.addBox(conX, 0.48, conZ, 0.52, 0.84, 0.42)
	// Chrome trim bands on cabinet.
	b.metal.addBox(conX, 0.22, conZ+0.214, 0.48, 0.024, 0.014)
	b.metal.addBox(conX, 0.78, conZ+0.214, 0.48, 0.024, 0.014)
	// Sloped upper instrument hood with twin round analog gauges.
	b.frame.addRotatedBox(conX, 0.99, conZ-0.02, 0.52, 0.28, 0.36, 0.34, 0, 0)
	for _, gx := range []float64{-0.13, 0.13} {
		b.metal.addCylinder(conX+gx, 1.03, conZ+0.13, conX+gx, 1.01, conZ+0.18, 0.082, 0.082, 16, true)
		b.lightbox.addCylinder(conX+gx, 1.028, conZ+0.15, conX+gx, 1.012, conZ+0.182, 0.070, 0.070, 14, true)
		b.darkLead.addRotatedBox(conX+gx, 1.015, conZ+0.188, 0.008, 0.052, 0.006, 0.34, 0, rng.rangeF(-0.55, 0.55))
		b.glass.addCylinder(conX+gx, 1.02, conZ+0.184, conX+gx, 1.01, conZ+0.194, 0.074, 0.074, 14, true)
	}
	// Bakelite rotary selector knobs & toggle switches.
	for _, kx := range []float64{-0.16, 0.0, 0.16} {
		b.darkLead.addCylinder(conX+kx, 0.88, conZ+0.20, conX+kx, 0.88, conZ+0.25, 0.028, 0.022, 10, true)
	}
	b.accent.addSphere(conX, 1.11, conZ+0.11, 0.018, 0.018, 0.018, 5, 10)

	// High-voltage ceramic insulators on console top & braided cables arching to the vacuum tube.
	for idx, ix := range []float64{-0.14, 0.14} {
		b.accent.addCylinder(conX+ix, 1.10, conZ-0.12, conX+ix, 1.24, conZ-0.12, 0.032, 0.022, 10, true)
		targetX := standX - 0.33
		if idx == 1 {
			targetX = standX + 0.42
		}
		b.darkLead.addCable([]mxryVec3{
			{conX + ix, 1.24, conZ - 0.12},
			{(conX + ix + targetX) * 0.5, 1.62 + float64(idx)*0.08, 0.20},
			{targetX, bulbY + 0.02, bulbZ},
		}, 0.014, 8)
	}
}

type mxryPalette struct {
	frameColor    math3d.Vec4
	frameRough    float32
	frameMetal    float32
	darkColor     math3d.Vec4
	darkRough     float32
	darkMetal     float32
	metalColor    math3d.Vec4
	metalRough    float32
	metalMetal    float32
	accentColor   math3d.Vec4
	accentRough   float32
	accentMetal   float32
	glassColor    math3d.Vec4
	lightboxColor math3d.Vec4
	lightboxEmiss math3d.Vec3
	filmColor     math3d.Vec4
	filmEmiss     math3d.Vec3
}

func mxryResolvePalette(finish string, lit bool) mxryPalette {
	p := mxryPalette{
		frameColor:    math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
		frameRough:    0.34,
		frameMetal:    0.12,
		darkColor:     math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0},
		darkRough:     0.62,
		darkMetal:     0.22,
		metalColor:    math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0},
		metalRough:    0.24,
		metalMetal:    0.88,
		accentColor:   math3d.Vec4{X: 0.14, Y: 0.50, Z: 0.58, W: 1.0},
		accentRough:   0.46,
		accentMetal:   0.08,
		glassColor:    math3d.Vec4{X: 0.36, Y: 0.50, Z: 0.46, W: 0.65},
		lightboxColor: math3d.Vec4{X: 0.82, Y: 0.88, Z: 0.92, W: 1.0},
		filmColor:     math3d.Vec4{X: 0.06, Y: 0.15, Z: 0.26, W: 1.0},
	}

	switch finish {
	case "gray":
		p.frameColor = math3d.Vec4{X: 0.54, Y: 0.57, Z: 0.60, W: 1.0}
		p.frameRough = 0.44
		p.frameMetal = 0.22
		p.accentColor = math3d.Vec4{X: 0.24, Y: 0.40, Z: 0.54, W: 1.0}
	case "chrome":
		p.frameColor = math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0}
		p.frameRough = 0.18
		p.frameMetal = 0.85
		p.metalColor = math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0}
		p.metalRough = 0.14
		p.metalMetal = 0.95
		p.accentColor = math3d.Vec4{X: 0.58, Y: 0.18, Z: 0.16, W: 1.0}
	case "airport":
		p.frameColor = math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1.0}
		p.frameRough = 0.38
		p.frameMetal = 0.20
		p.accentColor = math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.10, W: 1.0}
	case "weathered":
		p.frameColor = math3d.Vec4{X: 0.68, Y: 0.69, Z: 0.63, W: 1.0}
		p.frameRough = 0.74
		p.frameMetal = 0.16
		p.darkColor = math3d.Vec4{X: 0.20, Y: 0.19, Z: 0.17, W: 1.0}
		p.darkRough = 0.82
		p.metalColor = math3d.Vec4{X: 0.56, Y: 0.55, Z: 0.51, W: 1.0}
		p.metalRough = 0.58
		p.metalMetal = 0.62
		p.accentColor = math3d.Vec4{X: 0.48, Y: 0.36, Z: 0.24, W: 1.0}
	}

	if lit {
		p.lightboxColor = math3d.Vec4{X: 0.92, Y: 0.97, Z: 1.0, W: 1.0}
		p.lightboxEmiss = math3d.Vec3{X: 0.86, Y: 0.94, Z: 1.0}
		p.filmEmiss = math3d.Vec3{X: 0.08, Y: 0.22, Z: 0.36}
	} else {
		p.lightboxColor = math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.70, W: 1.0}
	}

	return p
}

// mxryBuild constructs the procedural X-ray scene and report.
func mxryBuild(opts mxryOptions) (*scenemodel.Built, mxryReport, error) {
	rng := mxryNewRNG(opts.Seed)
	var b mxryBuilder

	switch opts.Preset {
	case "radiology":
		mxryBuildRadiology(&b, opts, rng)
	case "lightbox":
		mxryBuildLightbox(&b, opts, rng)
	case "mobile":
		mxryBuildMobile(&b, opts, rng)
	case "airport":
		mxryBuildAirport(&b, opts, rng)
	case "dental":
		mxryBuildDental(&b, opts, rng)
	case "vintage":
		mxryBuildVintage(&b, opts, rng)
	default:
		return nil, mxryReport{}, fmt.Errorf("gen mesh xray: unknown style %q", opts.Preset)
	}

	// Uniformly scale all vertices and ground cleanly on y=0.
	scale := float32(opts.Scale)
	minY := float32(math.Inf(1))
	for _, sub := range b.allSubmeshes() {
		for i := range sub.positions {
			sub.positions[i].X *= scale
			sub.positions[i].Y *= scale
			sub.positions[i].Z *= scale
			if sub.positions[i].Y < minY {
				minY = sub.positions[i].Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && minY != 0 {
		for _, sub := range b.allSubmeshes() {
			for i := range sub.positions {
				sub.positions[i].Y -= minY
			}
		}
	}

	pal := mxryResolvePalette(opts.Finish, opts.Lit)
	type mxrySlot struct {
		name      string
		sub       *mxrySubmesh
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []mxrySlot{
		{name: "xray_frame", sub: &b.frame, color: pal.frameColor, roughness: pal.frameRough, metallic: pal.frameMetal},
		{name: "xray_dark_lead", sub: &b.darkLead, color: pal.darkColor, roughness: pal.darkRough, metallic: pal.darkMetal},
		{name: "xray_metal", sub: &b.metal, color: pal.metalColor, roughness: pal.metalRough, metallic: pal.metalMetal},
		{name: "xray_lightbox", sub: &b.lightbox, color: pal.lightboxColor, roughness: 0.22, metallic: 0.04, emissive: pal.lightboxEmiss},
		{name: "xray_film", sub: &b.film, color: pal.filmColor, roughness: 0.18, metallic: 0.05, emissive: pal.filmEmiss},
		{name: "xray_glass", sub: &b.glass, color: pal.glassColor, roughness: 0.08, metallic: 0.12},
		{name: "xray_accent", sub: &b.accent, color: pal.accentColor, roughness: pal.accentRough, metallic: pal.accentMetal},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "xray_" + opts.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mxryReport{}, fmt.Errorf("gen mesh xray: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mxryReport{
		Preset:      opts.Preset,
		Finish:      opts.Finish,
		Scale:       opts.Scale,
		Lit:         opts.Lit,
		Films:       opts.Films,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mxryCleanVec3(bMin),
		BoundsMax:   mxryCleanVec3(bMax),
	}
	return built, rep, nil
}

func mxryWriteGLB(outPath string, opts mxryOptions) (mxryReport, error) {
	built, rep, err := mxryBuild(opts)
	if err != nil {
		return mxryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mxryReport{}, fmt.Errorf("gen mesh xray: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mxryReport{}, fmt.Errorf("gen mesh xray: mkdir: %w", err)
	}
	if err := mxryWriteFileAtomic(outPath, glbBytes); err != nil {
		return mxryReport{}, fmt.Errorf("gen mesh xray: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mxryWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshxray-*.tmp")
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
