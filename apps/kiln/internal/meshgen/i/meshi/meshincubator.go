package meshi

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mincPresetSpecimen = "specimen"
	mincPresetLab      = "lab"
	mincPresetHatchery = "hatchery"
	mincPresetNeonatal = "neonatal"
	mincPresetFarm     = "farm"
	mincPresetBroken   = "broken"

	mincColorCyan     = "cyan"
	mincColorGreen    = "green"
	mincColorAmber    = "amber"
	mincColorClinical = "clinical"
	mincColorWood     = "wood"

	mincDefaultPreset = mincPresetSpecimen
	mincDefaultScale  = 1.0
	mincDefaultGlow   = true
	mincDefaultEggs   = 4
	mincDefaultSeed   = int64(1)

	mincMinEggs = 1
	mincMaxEggs = 6
)

var MeshincubatorCommand = &clikit.Command{
	Name:    "meshincubator",
	Summary: "Generate procedural bio-lab, sci-fi specimen, hatchery, neonatal, farm, and breached incubator GLBs",
	Define:  mincDefine,
}

type mincOptions struct {
	preset string
	scale  float64
	glow   bool
	eggs   int
	color  string
	seed   int64
}

type mincReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Glow      bool       `json:"glow"`
	Eggs      int        `json:"eggs"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mincResult struct {
	clikit.Result
	mincReport
}

func mincDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		glow    bool
		eggs    int
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mincDefaultPreset, "incubator `style`: specimen, lab, hatchery, neonatal, farm, or broken; kiln gen mesh stasis is the full version of specimen")
	fs.Float64Var(&scale, "scale", mincDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&glow, "lit", mincDefaultGlow, "include emissive nutrient fluid, heat lamp, or LED telemetry readout")
	fs.IntVar(&eggs, "eggs", mincDefaultEggs, "number of `eggs` for hatchery and farm styles (1..6)")
	fs.StringVar(&color, "color", "", "material `color` theme: cyan, green, amber, clinical, or wood (empty uses style default)")
	fs.Int64Var(&seed, "seed", mincDefaultSeed, "deterministic PRNG `seed` for bubbles, egg tilt, and shard variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh incubator takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh incubator needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case mincPresetSpecimen, mincPresetLab, mincPresetHatchery, mincPresetNeonatal, mincPresetFarm, mincPresetBroken:
		default:
			return clikit.Usagef("-style must be specimen, lab, hatchery, neonatal, farm, or broken, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if eggs < mincMinEggs || eggs > mincMaxEggs {
			return clikit.Usagef("-eggs must be in [%d, %d], got %d", mincMinEggs, mincMaxEggs, eggs)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color == "" {
			color = mincDefaultColorForPreset(preset)
		}
		switch color {
		case mincColorCyan, mincColorGreen, mincColorAmber, mincColorClinical, mincColorWood:
		default:
			return clikit.Usagef("-color must be cyan, green, amber, clinical, or wood, got %q", color)
		}

		opts := mincOptions{
			preset: preset,
			scale:  scale,
			glow:   glow,
			eggs:   eggs,
			color:  color,
			seed:   seed,
		}

		rep, err := mincWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mincResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshincubator"},
			mincReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, glow=%t, eggs=%d, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Glow, rep.Eggs, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mincDefaultColorForPreset(preset string) string {
	switch preset {
	case mincPresetSpecimen:
		return mincColorCyan
	case mincPresetBroken:
		return mincColorGreen
	case mincPresetHatchery:
		return mincColorAmber
	case mincPresetLab, mincPresetNeonatal:
		return mincColorClinical
	case mincPresetFarm:
		return mincColorWood
	default:
		return mincColorCyan
	}
}

// --- Deterministic PRNG ---

type mincRNG struct {
	state uint64
}

func mincNewRNG(seed int64) *mincRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mincRNG{state: s}
}

func (r *mincRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mincRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mincRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// --- Mesh builder ---

type mincMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mincBuckets struct {
	shell    *mincMesh
	glass    *mincMesh
	fluid    *mincMesh
	hardware *mincMesh
	tray     *mincMesh
	specimen *mincMesh
}

func mincNewBuckets() mincBuckets {
	return mincBuckets{
		shell:    &mincMesh{},
		glass:    &mincMesh{},
		fluid:    &mincMesh{},
		hardware: &mincMesh{},
		tray:     &mincMesh{},
		specimen: &mincMesh{},
	}
}

func (b mincBuckets) all() []*mincMesh {
	return []*mincMesh{b.shell, b.glass, b.fluid, b.hardware, b.tray, b.specimen}
}

func (m *mincMesh) addVert(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, uv)
	return idx
}

func (m *mincMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mincMesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mincVec3 struct {
	x, y, z float64
}

func (v mincVec3) add(o mincVec3) mincVec3  { return mincVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mincVec3) sub(o mincVec3) mincVec3  { return mincVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mincVec3) scale(s float64) mincVec3 { return mincVec3{v.x * s, v.y * s, v.z * s} }
func (v mincVec3) dot(o mincVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mincVec3) cross(o mincVec3) mincVec3 {
	return mincVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mincVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mincVec3) norm() mincVec3 {
	l := v.len()
	if l < 1e-12 {
		return mincVec3{0, 1, 0}
	}
	return mincVec3{v.x / l, v.y / l, v.z / l}
}
func (v mincVec3) toF32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

func mincOrthonormalBasis(axis mincVec3) (mincVec3, mincVec3) {
	a := axis.norm()
	ref := mincVec3{0, 1, 0}
	if math.Abs(a.y) > 0.9 {
		ref = mincVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

// mincAddBox appends an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func mincAddBox(m *mincMesh, cx, cy, cz, sx, sy, sz float64) {
	mincAddOrientedBox(
		m,
		mincVec3{cx, cy, cz},
		mincVec3{1, 0, 0},
		mincVec3{0, 1, 0},
		mincVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5,
	)
}

// mincAddOrientedBox appends an oriented box defined by center, orthonormal axes, and half-extents.
func mincAddOrientedBox(m *mincMesh, center, ux, uy, uz mincVec3, hx, hy, hz float64) {
	type face struct {
		n, a, b mincVec3
		ha, hb  float64
		hn      float64
	}
	faces := []face{
		{uz, ux, uy, hx, hy, hz},
		{uz.scale(-1), ux.scale(-1), uy, hx, hy, hz},
		{ux, uz.scale(-1), uy, hz, hy, hx},
		{ux.scale(-1), uz, uy, hz, hy, hx},
		{uy, ux, uz.scale(-1), hx, hz, hy},
		{uy.scale(-1), ux, uz, hx, hz, hy},
	}
	for _, f := range faces {
		fc := center.add(f.n.scale(f.hn))
		da := f.a.scale(f.ha)
		db := f.b.scale(f.hb)
		nf := f.n.norm().toF32()
		v0 := m.addVert(fc.sub(da).sub(db).toF32(), nf, math3d.Vec2{X: 0, Y: 0})
		v1 := m.addVert(fc.add(da).sub(db).toF32(), nf, math3d.Vec2{X: 1, Y: 0})
		v2 := m.addVert(fc.add(da).add(db).toF32(), nf, math3d.Vec2{X: 1, Y: 1})
		v3 := m.addVert(fc.sub(da).add(db).toF32(), nf, math3d.Vec2{X: 0, Y: 1})
		m.addQuad(v0, v1, v2, v3)
	}
}

// mincAddCylinder appends a vertical frustum/cylinder from y0 to y0+h.
func mincAddCylinder(m *mincMesh, cx, y0, cz, r0, r1, h float64, segs int, capBot, capTop bool) {
	mincAddCylinderAxis(m, mincVec3{cx, y0, cz}, mincVec3{cx, y0 + h, cz}, r0, r1, segs, capBot, capTop)
}

// mincAddCylinderAxis appends a frustum/cylinder along segment p0->p1.
func mincAddCylinderAxis(m *mincMesh, p0, p1 mincVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mincOrthonormalBasis(dir)
	slope := (r0 - r1) / length

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		normal := radial.add(dir.scale(slope)).norm().toF32()

		q0 := p0.add(radial.scale(r0)).toF32()
		q1 := p1.add(radial.scale(r1)).toF32()
		m.addVert(q0, normal, math3d.Vec2{X: float32(t), Y: 0})
		m.addVert(q1, normal, math3d.Vec2{X: float32(t), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addQuad(i0, i2, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := dir.scale(-1).toF32()
		cIdx := m.addVert(p0.toF32(), n0, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			q := p0.add(radial.scale(r0)).toF32()
			m.addVert(q, n0, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := dir.toF32()
		cIdx := m.addVert(p1.toF32(), n1, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			q := p1.add(radial.scale(r1)).toF32()
			m.addVert(q, n1, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

type mincProfilePt struct {
	r, y float64
}

// mincAddLathe revolves a (r, y) profile around vertical axis (cx, *, cz).
func mincAddLathe(m *mincMesh, cx, cz float64, profile []mincProfilePt, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)

	for j := 0; j < rings; j++ {
		pt := profile[j]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		case j == rings-1:
			dr = profile[j].r - profile[j-1].r
			dy = profile[j].y - profile[j-1].y
		default:
			dr = profile[j+1].r - profile[j-1].r
			dy = profile[j+1].y - profile[j-1].y
		}
		// Outward normal in (r, y) plane for bottom-to-top profile is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-12 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}
		vCoord := float32(j) / float32(rings-1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := math3d.Vec3{
				X: float32(cx + pt.r*ca),
				Y: float32(pt.y),
				Z: float32(cz + pt.r*sa),
			}
			norm := math3d.Vec3{
				X: float32(nr * ca),
				Y: float32(ny),
				Z: float32(nr * sa),
			}
			m.addVert(pos, norm, math3d.Vec2{X: float32(t), Y: vCoord})
		}
	}

	for j := 0; j < rings-1; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			m.addQuad(a, d, c, b)
		}
	}
}

// mincAddSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func mincAddSphere(m *mincMesh, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 2 || segs < 3 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)

	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			pos := math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			}
			n := mincVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}.norm().toF32()
			m.addVert(pos, n, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			m.addQuad(a, b, c, d)
		}
	}
}

// mincAddEgg appends a sculpted ovoid creature/poultry egg with fuller base, tapered apex, and optional tilt.
func mincAddEgg(m *mincMesh, cx, cy, cz, radius, height, tiltX, tiltZ float64, rings, segs int) {
	if rings < 4 || segs < 6 {
		return
	}
	// Rotation matrix for tilt around X then Z.
	cxr, sxr := math.Cos(tiltX), math.Sin(tiltX)
	czr, szr := math.Cos(tiltZ), math.Sin(tiltZ)
	rot := func(v mincVec3) mincVec3 {
		// Rotate around X.
		y1 := v.y*cxr - v.z*sxr
		z1 := v.y*sxr + v.z*cxr
		x1 := v.x
		// Rotate around Z.
		x2 := x1*czr - y1*szr
		y2 := x1*szr + y1*czr
		return mincVec3{x2, y2, z1}
	}

	base := uint32(len(m.positions))
	stride := uint32(segs + 1)

	for j := 0; j <= rings; j++ {
		t := float64(j) / float64(rings) // 0=bottom, 1=top
		phi := (1.0 - t) * math.Pi       // pi at bottom, 0 at top
		y := (t - 0.5) * height
		// Asymmetric ovoid radius profile: slightly wider below equator, tapered near apex.
		taper := 1.0 - 0.24*(t-0.35)
		if taper < 0.55 {
			taper = 0.55
		}
		r := radius * math.Sin(phi) * taper

		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			local := mincVec3{r * ca, y, r * sa}
			// Approximate smooth outward normal.
			localN := mincVec3{
				math.Sin(phi) * ca / math.Max(radius, 1e-6),
				math.Cos(phi) / math.Max(height*0.5, 1e-6),
				math.Sin(phi) * sa / math.Max(radius, 1e-6),
			}.norm()
			world := rot(local).add(mincVec3{cx, cy, cz})
			worldN := rot(localN).norm()
			m.addVert(world.toF32(), worldN.toF32(), math3d.Vec2{X: float32(u), Y: float32(t)})
		}
	}

	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			m.addQuad(a, d, c, b)
		}
	}
}

// mincAddTube sweeps a circular cross-section along a polyline of 3D points.
func mincAddTube(m *mincMesh, pts []mincVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || segs < 3 || radius <= 1e-6 {
		return
	}
	base := uint32(len(m.positions))
	stride := uint32(segs + 1)

	tangents := make([]mincVec3, len(pts))
	for i := range pts {
		switch {
		case i == 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case i == len(pts)-1:
			tangents[i] = pts[i].sub(pts[i-1]).norm()
		default:
			tangents[i] = pts[i+1].sub(pts[i-1]).norm()
		}
	}

	u, v := mincOrthonormalBasis(tangents[0])
	for j, p := range pts {
		if j > 0 {
			// Parallel transport frame to avoid twist.
			t := tangents[j]
			u = u.sub(t.scale(u.dot(t)))
			if u.len() < 1e-6 {
				u, v = mincOrthonormalBasis(t)
			} else {
				u = u.norm()
				v = t.cross(u).norm()
			}
		}
		vCoord := float32(j) / float32(len(pts)-1)
		for i := 0; i <= segs; i++ {
			f := float64(i) / float64(segs)
			ang := f * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := u.scale(ca).add(v.scale(sa)).norm()
			pos := p.add(n.scale(radius))
			m.addVert(pos.toF32(), n.toF32(), math3d.Vec2{X: float32(f), Y: vCoord})
		}
	}

	for j := 0; j < len(pts)-1; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			m.addQuad(a, b, c, d)
		}
	}

	if capEnds {
		// Cap start.
		t0 := tangents[0]
		u0, v0 := mincOrthonormalBasis(t0)
		n0 := t0.scale(-1).toF32()
		c0 := m.addVert(pts[0].toF32(), n0, math3d.Vec2{X: 0.5, Y: 0.5})
		r0 := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			rad := u0.scale(math.Cos(ang)).add(v0.scale(math.Sin(ang)))
			m.addVert(pts[0].add(rad.scale(radius)).toF32(), n0, math3d.Vec2{X: 0.5, Y: 0.5})
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, r0+uint32(i+1), r0+uint32(i))
		}
		// Cap end.
		last := len(pts) - 1
		t1 := tangents[last]
		u1, v1 := mincOrthonormalBasis(t1)
		n1 := t1.toF32()
		c1 := m.addVert(pts[last].toF32(), n1, math3d.Vec2{X: 0.5, Y: 0.5})
		r1 := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			rad := u1.scale(math.Cos(ang)).add(v1.scale(math.Sin(ang)))
			m.addVert(pts[last].add(rad.scale(radius)).toF32(), n1, math3d.Vec2{X: 0.5, Y: 0.5})
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, r1+uint32(i), r1+uint32(i+1))
		}
	}
}

// mincAddRing appends a torus-like collar ring centered at center, oriented along axis.
func mincAddRing(m *mincMesh, center, axis mincVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	a := axis.norm()
	u, v := mincOrthonormalBasis(a)
	base := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)

	for i := 0; i <= majorSegs; i++ {
		fi := float64(i) / float64(majorSegs)
		theta := fi * 2.0 * math.Pi
		radial := u.scale(math.Cos(theta)).add(v.scale(math.Sin(theta)))
		ringCenter := center.add(radial.scale(majorR))
		for j := 0; j <= minorSegs; j++ {
			fj := float64(j) / float64(minorSegs)
			phi := fj * 2.0 * math.Pi
			n := radial.scale(math.Cos(phi)).add(a.scale(math.Sin(phi))).norm()
			pos := ringCenter.add(n.scale(minorR))
			m.addVert(pos.toF32(), n.toF32(), math3d.Vec2{X: float32(fi), Y: float32(fj)})
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			aIdx := base + uint32(i)*stride + uint32(j)
			bIdx := aIdx + 1
			cIdx := aIdx + stride + 1
			dIdx := aIdx + stride
			m.addQuad(aIdx, dIdx, cIdx, bIdx)
		}
	}
}

// mincAddShard appends a thin extruded triangular glass shard with valid front, back, and edge faces.
func mincAddShard(m *mincMesh, p0, p1, p2 mincVec3, thickness float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	off := n.scale(thickness * 0.5)
	f0, f1, f2 := p0.add(off), p1.add(off), p2.add(off)
	b0, b1, b2 := p0.sub(off), p1.sub(off), p2.sub(off)

	nf := n.toF32()
	nb := n.scale(-1).toF32()
	vf0 := m.addVert(f0.toF32(), nf, math3d.Vec2{X: 0, Y: 0})
	vf1 := m.addVert(f1.toF32(), nf, math3d.Vec2{X: 1, Y: 0})
	vf2 := m.addVert(f2.toF32(), nf, math3d.Vec2{X: 0.5, Y: 1})
	m.addTri(vf0, vf1, vf2)

	vb0 := m.addVert(b0.toF32(), nb, math3d.Vec2{X: 0, Y: 0})
	vb1 := m.addVert(b1.toF32(), nb, math3d.Vec2{X: 1, Y: 0})
	vb2 := m.addVert(b2.toF32(), nb, math3d.Vec2{X: 0.5, Y: 1})
	m.addTri(vb0, vb2, vb1)

	edges := [][4]mincVec3{
		{f0, f1, b1, b0},
		{f1, f2, b2, b1},
		{f2, f0, b0, b2},
	}
	for _, e := range edges {
		en := e[1].sub(e[0]).cross(e[3].sub(e[0])).norm().toF32()
		e0 := m.addVert(e[0].toF32(), en, math3d.Vec2{X: 0, Y: 0})
		e1 := m.addVert(e[1].toF32(), en, math3d.Vec2{X: 1, Y: 0})
		e2 := m.addVert(e[2].toF32(), en, math3d.Vec2{X: 1, Y: 1})
		e3 := m.addVert(e[3].toF32(), en, math3d.Vec2{X: 0, Y: 1})
		m.addQuad(e0, e1, e2, e3)
	}
}

// mincAddPuddle appends a flat organic pooled liquid blob on the floor.
func mincAddPuddle(m *mincMesh, cx, y, cz, rx, rz, height float64, segs int, rng *mincRNG) {
	if segs < 8 {
		segs = 8
	}
	radii := make([]float64, segs)
	phase1 := rng.rangeF(0, 2*math.Pi)
	phase2 := rng.rangeF(0, 2*math.Pi)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		wobble := 1.0 + 0.18*math.Sin(3*ang+phase1) + 0.12*math.Cos(5*ang+phase2)
		radii[i] = wobble
	}

	topY := y + height
	upN := math3d.Vec3{X: 0, Y: 1, Z: 0}
	downN := math3d.Vec3{X: 0, Y: -1, Z: 0}

	topCenter := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(topY), Z: float32(cz)}, upN, math3d.Vec2{X: 0.5, Y: 0.5})
	topRing := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		idx := i % segs
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + rx*radii[idx]*ca
		pz := cz + rz*radii[idx]*sa
		m.addVert(math3d.Vec3{X: float32(px), Y: float32(topY), Z: float32(pz)}, upN, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		m.addTri(topCenter, topRing+uint32(i+1), topRing+uint32(i))
	}

	botCenter := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)}, downN, math3d.Vec2{X: 0.5, Y: 0.5})
	botRing := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		idx := i % segs
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + rx*radii[idx]*ca
		pz := cz + rz*radii[idx]*sa
		m.addVert(math3d.Vec3{X: float32(px), Y: float32(y), Z: float32(pz)}, downN, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < segs; i++ {
		m.addTri(botCenter, botRing+uint32(i), botRing+uint32(i+1))
	}

	// Side bevel rim.
	rimBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		idx := i % segs
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + rx*radii[idx]*ca
		pz := cz + rz*radii[idx]*sa
		sn := math3d.Vec3{X: float32(ca), Y: 0.2, Z: float32(sa)}
		uCoord := float32(i) / float32(segs)
		m.addVert(math3d.Vec3{X: float32(px), Y: float32(y), Z: float32(pz)}, sn, math3d.Vec2{X: uCoord, Y: 0})
		m.addVert(math3d.Vec3{X: float32(px), Y: float32(topY), Z: float32(pz)}, sn, math3d.Vec2{X: uCoord, Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := rimBase + uint32(i*2)
		m.addQuad(i0, i0+1, i0+3, i0+2)
	}
}

// --- Material palette ---

type mincPalette struct {
	shellRGB     [3]float32
	shellRough   float32
	shellMetal   float32
	glassRGB     [3]float32
	glassAlpha   float32
	fluidRGB     [3]float32
	fluidAlpha   float32
	hardwareRGB  [3]float32
	trayRGB      [3]float32
	specimenRGB  [3]float32
	specimenRgh  float32
	emissiveGain float32
}

func mincResolvePalette(colorTheme, preset string, glow bool) mincPalette {
	p := mincPalette{
		shellRGB:     [3]float32{0.30, 0.35, 0.41},
		shellRough:   0.38,
		shellMetal:   0.72,
		glassRGB:     [3]float32{0.62, 0.88, 0.94},
		glassAlpha:   0.34,
		fluidRGB:     [3]float32{0.12, 0.88, 0.96},
		fluidAlpha:   0.78,
		hardwareRGB:  [3]float32{0.16, 0.19, 0.22},
		trayRGB:      [3]float32{0.72, 0.76, 0.80},
		specimenRGB:  [3]float32{0.78, 0.68, 0.56},
		specimenRgh:  0.52,
		emissiveGain: 0.0,
	}

	switch colorTheme {
	case mincColorCyan:
		p.shellRGB = [3]float32{0.28, 0.34, 0.40}
		p.shellRough = 0.36
		p.shellMetal = 0.76
		p.glassRGB = [3]float32{0.60, 0.88, 0.95}
		p.fluidRGB = [3]float32{0.10, 0.90, 0.98}
		p.specimenRGB = [3]float32{0.62, 0.76, 0.72}
	case mincColorGreen:
		p.shellRGB = [3]float32{0.25, 0.30, 0.29}
		p.shellRough = 0.42
		p.shellMetal = 0.68
		p.glassRGB = [3]float32{0.64, 0.90, 0.74}
		p.fluidRGB = [3]float32{0.18, 0.94, 0.36}
		p.specimenRGB = [3]float32{0.58, 0.72, 0.48}
	case mincColorAmber:
		p.shellRGB = [3]float32{0.34, 0.33, 0.30}
		p.shellRough = 0.40
		p.shellMetal = 0.65
		p.glassRGB = [3]float32{0.92, 0.86, 0.72}
		p.fluidRGB = [3]float32{0.98, 0.62, 0.14}
		p.specimenRGB = [3]float32{0.82, 0.74, 0.56}
	case mincColorClinical:
		p.shellRGB = [3]float32{0.88, 0.90, 0.92}
		p.shellRough = 0.30
		p.shellMetal = 0.15
		p.glassRGB = [3]float32{0.80, 0.91, 0.96}
		p.fluidRGB = [3]float32{0.18, 0.80, 0.95}
		p.hardwareRGB = [3]float32{0.26, 0.30, 0.34}
		p.trayRGB = [3]float32{0.76, 0.80, 0.84}
		p.specimenRGB = [3]float32{0.82, 0.48, 0.54}
	case mincColorWood:
		p.shellRGB = [3]float32{0.58, 0.38, 0.22}
		p.shellRough = 0.68
		p.shellMetal = 0.04
		p.glassRGB = [3]float32{0.86, 0.90, 0.88}
		p.fluidRGB = [3]float32{0.98, 0.72, 0.24}
		p.hardwareRGB = [3]float32{0.24, 0.21, 0.18}
		p.trayRGB = [3]float32{0.66, 0.58, 0.46}
		p.specimenRGB = [3]float32{0.90, 0.84, 0.72}
	}

	if preset == mincPresetNeonatal && colorTheme == mincColorClinical {
		p.specimenRGB = [3]float32{0.86, 0.90, 0.95}
	}
	if glow {
		p.emissiveGain = 1.65
		if preset == mincPresetBroken {
			p.emissiveGain = 1.15
		}
	}
	return p
}

// --- Preset builders ---

// mincBuildSpecimen builds a tall vertical cylindrical sci-fi glass containment/incubation tank.
func mincBuildSpecimen(cfg mincOptions, rng *mincRNG, b mincBuckets) {
	const (
		segs     = 28
		baseR    = 0.56
		glassR   = 0.42
		fluidR   = 0.385
		baseTopY = 0.38
		topCapY  = 1.92
		totalH   = 2.30
	)

	// Armored lower plinth base via lathe.
	baseProf := []mincProfilePt{
		{0.0, 0.0},
		{baseR, 0.0},
		{baseR, 0.08},
		{baseR * 0.92, 0.14},
		{baseR * 0.92, 0.24},
		{baseR * 0.84, 0.32},
		{baseR * 0.84, baseTopY},
		{0.0, baseTopY},
	}
	mincAddLathe(b.shell, 0, 0, baseProf, segs)

	// Four heavy radial stabilizer feet.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		ux := mincVec3{ca, 0, sa}
		uy := mincVec3{0, 1, 0}
		uz := mincVec3{-sa, 0, ca}
		center := mincVec3{ca * (baseR + 0.04), 0.07, sa * (baseR + 0.04)}
		mincAddOrientedBox(b.hardware, center, ux, uy, uz, 0.11, 0.07, 0.09)
	}

	// Lower and upper stainless gasket collars.
	mincAddRing(b.tray, mincVec3{0, baseTopY + 0.015, 0}, mincVec3{0, 1, 0}, glassR+0.015, 0.024, segs, 10)
	mincAddRing(b.tray, mincVec3{0, topCapY - 0.015, 0}, mincVec3{0, 1, 0}, glassR+0.015, 0.024, segs, 10)

	// Upper armored titanium endcap dome.
	topProf := []mincProfilePt{
		{0.0, topCapY},
		{baseR * 0.84, topCapY},
		{baseR * 0.84, topCapY + 0.08},
		{baseR * 0.90, topCapY + 0.13},
		{baseR * 0.90, topCapY + 0.21},
		{baseR * 0.72, topCapY + 0.30},
		{baseR * 0.45, totalH - 0.04},
		{baseR * 0.38, totalH},
		{0.0, totalH},
	}
	mincAddLathe(b.shell, 0, 0, topProf, segs)

	// Central clear glass cylinder.
	mincAddCylinder(b.glass, 0, baseTopY, 0, glassR, glassR, topCapY-baseTopY, segs, false, false)

	// Glowing nutrient fluid column inside glass.
	mincAddCylinder(b.fluid, 0, baseTopY+0.02, 0, fluidR, fluidR, (topCapY-baseTopY)-0.08, segs, true, true)

	// Interior specimen core (organic suspended pod + tendrils + lower pedestal).
	mincAddCylinder(b.tray, 0, baseTopY, 0, 0.16, 0.12, 0.10, 18, true, true)
	mincAddSphere(b.specimen, 0, 1.16, 0, 0.15, 0.28, 0.14, 14, 20)
	mincAddSphere(b.specimen, 0, 1.48, 0.02, 0.10, 0.11, 0.10, 10, 14)
	// Organic suspension tendrils connecting specimen core to top/bottom anchors.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + rng.rangeF(-0.2, 0.2)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := []mincVec3{
			{ca * 0.07, 1.38, sa * 0.07},
			{ca * 0.13, 1.56, sa * 0.13},
			{ca * 0.09, 1.74, sa * 0.09},
			{ca * 0.05, topCapY - 0.02, sa * 0.05},
		}
		mincAddTube(b.specimen, pts, 0.014, 8, true)
	}

	// Rising bubbles scattered inside fluid.
	for i := 0; i < 16; i++ {
		ang := rng.rangeF(0, 2.0*math.Pi)
		rad := rng.rangeF(0.14, fluidR-0.05)
		by := rng.rangeF(baseTopY+0.12, topCapY-0.14)
		br := rng.rangeF(0.012, 0.032)
		mincAddSphere(b.fluid, math.Cos(ang)*rad, by, math.Sin(ang)*rad, br, br*1.12, br, 8, 10)
	}

	// Four vertical structural armored rib columns around the glass.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		ux := mincVec3{ca, 0, sa}
		uy := mincVec3{0, 1, 0}
		uz := mincVec3{-sa, 0, ca}
		center := mincVec3{ca * (glassR + 0.045), (baseTopY + topCapY) * 0.5, sa * (glassR + 0.045)}
		mincAddOrientedBox(b.shell, center, ux, uy, uz, 0.032, (topCapY-baseTopY)*0.5+0.03, 0.028)
	}

	// Four external curved fluid umbilical hoses from top manifold to base sockets.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		if i == 0 {
			// Skip front (+Z is 90deg, +X is 0deg): place hoses at sides and rear.
			ang = 0.0
		}
		switch i {
		case 0:
			ang = 0.15
		case 1:
			ang = math.Pi - 0.15
		case 2:
			ang = math.Pi + 0.55
		case 3:
			ang = 2*math.Pi - 0.55
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := []mincVec3{
			{ca * 0.34, topCapY + 0.25, sa * 0.34},
			{ca * 0.58, topCapY + 0.12, sa * 0.58},
			{ca * 0.62, 1.22, sa * 0.62},
			{ca * 0.59, 0.52, sa * 0.59},
			{ca * 0.48, 0.22, sa * 0.48},
		}
		mincAddTube(b.hardware, pts, 0.024, 10, true)
	}

	// Side pressure gauge dial housing.
	mincAddCylinderAxis(b.hardware, mincVec3{baseR * 0.84, 0.30, 0.12}, mincVec3{baseR*0.84 + 0.07, 0.30, 0.12}, 0.055, 0.055, 14, true, true)
	mincAddCylinderAxis(b.fluid, mincVec3{baseR*0.84 + 0.068, 0.30, 0.12}, mincVec3{baseR*0.84 + 0.076, 0.30, 0.12}, 0.042, 0.042, 14, false, true)

	// Front telemetry console pedestal (+Z side).
	mincAddBox(b.shell, 0, 0.46, baseR+0.14, 0.34, 0.92, 0.18)
	// Angled readout screen head.
	tilt := 0.52
	ux := mincVec3{1, 0, 0}
	uy := mincVec3{0, math.Cos(tilt), -math.Sin(tilt)}
	uz := mincVec3{0, math.Sin(tilt), math.Cos(tilt)}
	headCenter := mincVec3{0, 0.96, baseR + 0.16}
	mincAddOrientedBox(b.hardware, headCenter, ux, uy, uz, 0.20, 0.13, 0.035)
	mincAddOrientedBox(b.fluid, headCenter.add(uz.scale(0.032)), ux, uy, uz, 0.16, 0.095, 0.008)
}

// mincBuildLab builds a modern stainless-and-white CO2 microbiology cell incubator cabinet.
func mincBuildLab(cfg mincOptions, rng *mincRNG, b mincBuckets) {
	const (
		w      = 0.72
		d      = 0.66
		h      = 1.28
		footH  = 0.05
		wallT  = 0.055
		headH  = 0.20
		chamY0 = footH + wallT
		chamY1 = h - headH
	)

	// Four rubber leveling feet grounded at y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mincAddCylinder(b.hardware, sx*(w*0.5-0.07), 0, sz*(d*0.5-0.07), 0.035, 0.03, footH, 12, true, true)
		}
	}

	// Outer cabinet shell walls forming an open-front chamber cavity.
	mincAddBox(b.shell, 0, footH+wallT*0.5, 0, w, wallT, d)                                // bottom slab
	mincAddBox(b.shell, 0, h-headH*0.5, 0, w, headH, d)                                    // top control header
	mincAddBox(b.shell, 0, (chamY0+chamY1)*0.5, -d*0.5+wallT*0.5, w, chamY1-chamY0, wallT) // back wall
	mincAddBox(b.shell, -w*0.5+wallT*0.5, (chamY0+chamY1)*0.5, 0, wallT, chamY1-chamY0, d) // left wall
	mincAddBox(b.shell, w*0.5-wallT*0.5, (chamY0+chamY1)*0.5, 0, wallT, chamY1-chamY0, d)  // right wall

	// Stainless interior chamber lining plate on back wall.
	innerW := w - 2*wallT - 0.02
	innerD := d - wallT - 0.08
	mincAddBox(b.tray, 0, (chamY0+chamY1)*0.5, -d*0.5+wallT+0.008, innerW, chamY1-chamY0-0.02, 0.012)

	// Three perforated stainless shelves with petri dishes.
	shelfYs := []float64{chamY0 + 0.18, chamY0 + 0.44, chamY0 + 0.70}
	for sIdx, sy := range shelfYs {
		mincAddBox(b.tray, 0, sy, -0.02, innerW, 0.016, innerD)
		// Perforation vent ribs along shelf front.
		for k := -2; k <= 2; k++ {
			mincAddBox(b.hardware, float64(k)*0.095, sy+0.009, 0.06, 0.045, 0.004, innerD*0.6)
		}
		// Petri dishes arranged on shelf.
		dishCount := 3
		if sIdx == 1 {
			dishCount = 4
		}
		for di := 0; di < dishCount; di++ {
			fx := (float64(di) - float64(dishCount-1)*0.5) * 0.135
			fz := rng.rangeF(-0.14, 0.12)
			r := 0.048
			// Glass dish wall & lid.
			mincAddCylinder(b.glass, fx, sy+0.008, fz, r, r, 0.018, 16, true, true)
			// Culture agar disk inside.
			if (di+sIdx)%2 == 0 {
				mincAddCylinder(b.specimen, fx, sy+0.010, fz, r*0.86, r*0.86, 0.008, 14, false, true)
			} else {
				mincAddCylinder(b.fluid, fx, sy+0.010, fz, r*0.86, r*0.86, 0.008, 14, false, true)
			}
		}
	}

	// Inner glass inspection door + stainless perimeter frame + latch handle.
	doorZ := d*0.5 - 0.02
	doorH := chamY1 - chamY0
	doorMidY := (chamY0 + chamY1) * 0.5
	mincAddBox(b.glass, 0, doorMidY, doorZ, innerW, doorH-0.04, 0.014)
	// Perimeter stainless frame strips.
	mincAddBox(b.tray, -innerW*0.5, doorMidY, doorZ, 0.024, doorH, 0.024)
	mincAddBox(b.tray, innerW*0.5, doorMidY, doorZ, 0.024, doorH, 0.024)
	mincAddBox(b.tray, 0, chamY0+0.012, doorZ, innerW+0.024, 0.024, 0.024)
	mincAddBox(b.tray, 0, chamY1-0.012, doorZ, innerW+0.024, 0.024, 0.024)
	// Right-side vertical door handle.
	mincAddBox(b.hardware, innerW*0.5-0.01, doorMidY, doorZ+0.036, 0.024, 0.22, 0.02)
	mincAddBox(b.hardware, innerW*0.5-0.01, doorMidY+0.085, doorZ+0.018, 0.02, 0.024, 0.028)
	mincAddBox(b.hardware, innerW*0.5-0.01, doorMidY-0.085, doorZ+0.018, 0.02, 0.024, 0.028)

	// Top header control panel: LED temperature/CO2 digital readout + buttons.
	headerY := h - headH*0.5
	mincAddBox(b.hardware, 0, headerY, d*0.5+0.008, w*0.78, headH*0.62, 0.022)
	mincAddBox(b.fluid, -0.09, headerY, d*0.5+0.020, 0.24, 0.075, 0.008)
	for i := 0; i < 3; i++ {
		mincAddCylinderAxis(b.tray,
			mincVec3{0.10 + float64(i)*0.055, headerY, d*0.5 + 0.016},
			mincVec3{0.10 + float64(i)*0.055, headerY, d*0.5 + 0.032},
			0.014, 0.014, 10, false, true,
		)
	}

	// Rear CO2 gas regulator canister & supply hose.
	mincAddCylinder(b.hardware, 0.22, 0.25, -d*0.5-0.07, 0.045, 0.045, 0.34, 14, true, true)
	hosePts := []mincVec3{
		{0.22, 0.59, -d*0.5 - 0.07},
		{0.22, 0.78, -d*0.5 - 0.12},
		{0.10, 0.88, -d*0.5 - 0.08},
		{0.06, 0.88, -d * 0.5},
	}
	mincAddTube(b.hardware, hosePts, 0.014, 8, true)
}

// mincBuildHatchery builds a Jurassic/sci-fi creature egg incubator table with transparent dome hood,
// heated nest cradle, 1..6 speckled ovoid eggs, and robotic articulated heat lamp.
func mincBuildHatchery(cfg mincOptions, rng *mincRNG, b mincBuckets) {
	const (
		tableW = 1.12
		tableD = 0.86
		deckY  = 0.78
		deckT  = 0.12
		domeR  = 0.36
	)

	// Four splayed steel legs grounded at y=0 with rubber feet.
	legX := tableW*0.5 - 0.10
	legZ := tableD*0.5 - 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bot := mincVec3{sx * (legX + 0.06), 0.02, sz * (legZ + 0.05)}
			top := mincVec3{sx * legX, deckY - deckT*0.5, sz * legZ}
			mincAddCylinder(b.hardware, bot.x, 0, bot.z, 0.04, 0.035, 0.025, 12, true, true)
			mincAddCylinderAxis(b.hardware, bot, top, 0.028, 0.028, 12, true, true)
		}
	}
	// Cross-braces between legs.
	mincAddCylinderAxis(b.hardware, mincVec3{-legX - 0.04, 0.24, -legZ - 0.03}, mincVec3{legX + 0.04, 0.24, -legZ - 0.03}, 0.018, 0.018, 10, true, true)
	mincAddCylinderAxis(b.hardware, mincVec3{-legX - 0.04, 0.24, legZ + 0.03}, mincVec3{legX + 0.04, 0.24, legZ + 0.03}, 0.018, 0.018, 10, true, true)
	mincAddCylinderAxis(b.hardware, mincVec3{-legX - 0.04, 0.24, -legZ - 0.03}, mincVec3{-legX - 0.04, 0.24, legZ + 0.03}, 0.018, 0.018, 10, true, true)
	mincAddCylinderAxis(b.hardware, mincVec3{legX + 0.04, 0.24, -legZ - 0.03}, mincVec3{legX + 0.04, 0.24, legZ + 0.03}, 0.018, 0.018, 10, true, true)

	// Chamfered laboratory table deck.
	mincAddBox(b.shell, 0, deckY, 0, tableW, deckT, tableD)
	mincAddBox(b.tray, 0, deckY+deckT*0.5+0.01, 0, tableW-0.06, 0.02, tableD-0.06)

	// Heated circular nest cradle & cushioned nest ring.
	cradleY := deckY + deckT*0.5 + 0.02
	mincAddCylinder(b.tray, 0, cradleY, 0.02, domeR+0.04, domeR+0.02, 0.05, 28, true, true)
	mincAddRing(b.specimen, mincVec3{0, cradleY + 0.055, 0.02}, mincVec3{0, 1, 0}, domeR*0.66, 0.045, 24, 10)
	// Subtle warm heating element ring under cradle.
	mincAddRing(b.fluid, mincVec3{0, cradleY + 0.048, 0.02}, mincVec3{0, 1, 0}, domeR*0.78, 0.012, 24, 8)

	// Speckled ovoid creature eggs (1..6) arranged in the heated nest cradle.
	eggCount := cfg.eggs
	for i := 0; i < eggCount; i++ {
		var ex, ez float64
		if eggCount == 1 {
			ex, ez = 0, 0.02
		} else {
			ringR := 0.14
			if eggCount >= 5 {
				ringR = 0.175
			}
			ang := float64(i)/float64(eggCount)*2.0*math.Pi + rng.rangeF(-0.18, 0.18)
			ex = math.Cos(ang) * ringR
			ez = 0.02 + math.Sin(ang)*ringR*0.86
		}
		eggR := rng.rangeF(0.052, 0.062)
		eggH := eggR * rng.rangeF(2.5, 2.8)
		tiltX := rng.rangeF(-0.22, 0.22)
		tiltZ := rng.rangeF(-0.22, 0.22)
		mincAddEgg(b.specimen, ex, cradleY+0.04+eggH*0.44, ez, eggR, eggH, tiltX, tiltZ, 12, 16)
	}

	// Transparent dome hood over the nest cradle.
	domeProf := make([]mincProfilePt, 0, 12)
	const domeRings = 11
	for j := 0; j <= domeRings; j++ {
		t := float64(j) / float64(domeRings)
		phi := t * math.Pi * 0.5
		r := domeR * math.Cos(phi)
		y := cradleY + 0.05 + domeR*0.88*math.Sin(phi)
		domeProf = append(domeProf, mincProfilePt{r: r, y: y})
	}
	mincAddLathe(b.glass, 0, 0.02, domeProf, 28)
	mincAddRing(b.hardware, mincVec3{0, cradleY + 0.05, 0.02}, mincVec3{0, 1, 0}, domeR, 0.016, 28, 8)

	// Robotic articulated heat lamp arm mounted at rear deck, arching over the dome.
	basePos := mincVec3{0, cradleY, -tableD*0.5 + 0.10}
	j1 := mincVec3{0, cradleY + 0.34, -tableD*0.5 + 0.06}
	j2 := mincVec3{0, cradleY + 0.62, -0.10}
	j3 := mincVec3{0, cradleY + 0.56, 0.02}
	mincAddCylinder(b.hardware, basePos.x, basePos.y, basePos.z, 0.065, 0.05, 0.06, 14, true, true)
	mincAddCylinderAxis(b.hardware, basePos.add(mincVec3{0, 0.04, 0}), j1, 0.024, 0.022, 12, true, true)
	mincAddSphere(b.tray, j1.x, j1.y, j1.z, 0.036, 0.036, 0.036, 8, 12)
	mincAddCylinderAxis(b.hardware, j1, j2, 0.020, 0.018, 12, true, true)
	mincAddSphere(b.tray, j2.x, j2.y, j2.z, 0.032, 0.032, 0.032, 8, 12)
	mincAddCylinderAxis(b.hardware, j2, j3, 0.016, 0.016, 10, true, true)
	// Parabolic heat lamp shade + emissive bulb.
	mincAddCylinder(b.shell, j3.x, j3.y-0.09, j3.z, 0.11, 0.032, 0.09, 18, false, true)
	mincAddSphere(b.fluid, j3.x, j3.y-0.075, j3.z, 0.055, 0.032, 0.055, 10, 14)

	// Front incubation status display panel on deck edge.
	mincAddBox(b.hardware, 0, deckY, tableD*0.5+0.015, 0.32, 0.08, 0.025)
	mincAddBox(b.fluid, -0.04, deckY, tableD*0.5+0.029, 0.18, 0.046, 0.008)
}

// mincBuildNeonatal builds a hospital NICU wheeled clear-acrylic infant incubator bassinet
// with arm access portholes and vitals monitor.
func mincBuildNeonatal(cfg mincOptions, rng *mincRNG, b mincBuckets) {
	const (
		cartW  = 0.96
		cartD  = 0.56
		wheelR = 0.055
		baseY  = 0.13
		bodyY0 = 0.62
		bodyY1 = 0.92
		hoodH  = 0.42
		hoodW  = 0.88
		hoodD  = 0.50
		portR  = 0.068
	)

	// Four hospital caster wheel assemblies grounded at y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			wx := sx * (cartW*0.5 - 0.09)
			wz := sz * (cartD*0.5 - 0.08)
			mincAddCylinderAxis(b.hardware, mincVec3{wx, wheelR, wz - 0.02}, mincVec3{wx, wheelR, wz + 0.02}, wheelR, wheelR, 16, true, true)
			mincAddCylinder(b.tray, wx, wheelR+0.03, wz, 0.018, 0.018, baseY-(wheelR+0.03), 10, true, true)
		}
	}

	// Lower cart frame + storage tray + central hydraulic lift column.
	mincAddBox(b.shell, 0, baseY+0.025, 0, cartW, 0.05, cartD)
	mincAddBox(b.tray, 0, baseY+0.055, 0, cartW-0.12, 0.015, cartD-0.10)
	mincAddCylinder(b.shell, 0, baseY+0.05, 0, 0.11, 0.10, bodyY0-(baseY+0.05), 18, true, true)

	// Main clinical cabinet body with recessed drawers and side push handles.
	mincAddBox(b.shell, 0, (bodyY0+bodyY1)*0.5, 0, cartW, bodyY1-bodyY0, cartD)
	// Front drawer faces & pulls.
	for _, sx := range []float64{-0.22, 0.22} {
		mincAddBox(b.tray, sx, (bodyY0+bodyY1)*0.5, cartD*0.5+0.008, 0.36, 0.16, 0.014)
		mincAddBox(b.hardware, sx, (bodyY0+bodyY1)*0.5+0.03, cartD*0.5+0.022, 0.12, 0.018, 0.016)
	}
	// Left & right ergonomic push handles.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (cartW*0.5 + 0.05)
		mincAddCylinderAxis(b.hardware, mincVec3{hx, bodyY1 - 0.06, -0.18}, mincVec3{hx, bodyY1 - 0.06, 0.18}, 0.014, 0.014, 10, true, true)
		mincAddCylinderAxis(b.hardware, mincVec3{sx * cartW * 0.5, bodyY1 - 0.06, -0.16}, mincVec3{hx, bodyY1 - 0.06, -0.16}, 0.012, 0.012, 8, true, true)
		mincAddCylinderAxis(b.hardware, mincVec3{sx * cartW * 0.5, bodyY1 - 0.06, 0.16}, mincVec3{hx, bodyY1 - 0.06, 0.16}, 0.012, 0.012, 8, true, true)
	}

	// Bassinet mattress tray & soft mattress pad inside hood.
	mincAddBox(b.tray, 0, bodyY1+0.02, 0, hoodW-0.06, 0.03, hoodD-0.06)
	mincAddBox(b.specimen, 0, bodyY1+0.055, 0, hoodW-0.12, 0.045, hoodD-0.12)

	// Clear acrylic bassinet hood (main wall + slightly tapered top canopy).
	hoodMidY := bodyY1 + hoodH*0.5
	mincAddBox(b.glass, 0, hoodMidY-0.03, 0, hoodW, hoodH-0.06, hoodD)
	mincAddBox(b.glass, 0, bodyY1+hoodH-0.025, 0, hoodW-0.08, 0.05, hoodD-0.08)
	// Base perimeter gasket trim.
	mincAddBox(b.tray, 0, bodyY1+0.008, 0, hoodW+0.02, 0.018, hoodD+0.02)

	// Four circular arm access portholes (2 front, 2 back) with iris collar rings.
	for _, sz := range []float64{-1, 1} {
		pz := sz * (hoodD*0.5 + 0.005)
		for _, px := range []float64{-0.22, 0.22} {
			mincAddRing(b.hardware, mincVec3{px, bodyY1 + 0.19, pz}, mincVec3{0, 0, 1}, portR, 0.014, 20, 8)
		}
	}

	// Side-mounted vitals monitor pole, monitor housing, glowing ECG display, and sensor hook.
	poleX := cartW*0.5 + 0.04
	poleZ := -cartD*0.5 + 0.08
	mincAddCylinder(b.tray, poleX, bodyY0+0.10, poleZ, 0.016, 0.016, 0.92, 12, true, true)
	// Monitor housing tilted slightly toward front-left.
	monCenter := mincVec3{poleX + 0.02, bodyY1 + 0.44, poleZ + 0.06}
	yaw := -0.35 + rng.rangeF(-0.04, 0.04)
	ux := mincVec3{math.Cos(yaw), 0, -math.Sin(yaw)}
	uy := mincVec3{0, 1, 0}
	uz := mincVec3{math.Sin(yaw), 0, math.Cos(yaw)}
	mincAddOrientedBox(b.shell, monCenter, ux, uy, uz, 0.14, 0.105, 0.035)
	mincAddOrientedBox(b.fluid, monCenter.add(uz.scale(0.034)), ux, uy, uz, 0.115, 0.082, 0.006)
}

// mincBuildFarm builds a rustic wooden/plastic poultry farm egg-turning cabinet incubator
// with viewing window, egg trays, thermostat chimney, and brooding lamp.
func mincBuildFarm(cfg mincOptions, rng *mincRNG, b mincBuckets) {
	const (
		w     = 0.76
		d     = 0.60
		legH  = 0.16
		bodyH = 0.72
		wallT = 0.045
		roofY = legH + bodyH
	)

	// Four sturdy wooden corner legs grounded at y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mincAddBox(b.shell, sx*(w*0.5-0.05), legH*0.5, sz*(d*0.5-0.05), 0.07, legH, 0.07)
		}
	}

	// Wooden cabinet walls (bottom, back, left, right, pitched overhang roof).
	bodyMidY := legH + bodyH*0.5
	mincAddBox(b.shell, 0, legH+wallT*0.5, 0, w, wallT, d)
	mincAddBox(b.shell, 0, bodyMidY, -d*0.5+wallT*0.5, w, bodyH, wallT)
	mincAddBox(b.shell, -w*0.5+wallT*0.5, bodyMidY, 0, wallT, bodyH, d)
	mincAddBox(b.shell, w*0.5-wallT*0.5, bodyMidY, 0, wallT, bodyH, d)
	mincAddBox(b.shell, 0, roofY+0.025, 0, w+0.08, 0.05, d+0.08)

	// Exterior corner battens for rustic planked silhouette.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mincAddBox(b.hardware, sx*(w*0.5+0.005), bodyMidY, sz*(d*0.5+0.005), 0.025, bodyH, 0.025)
		}
	}

	// Front framed door with recessed viewing window, strap hinges, and latch.
	doorZ := d*0.5 - 0.015
	winW := w - 0.20
	winH := bodyH - 0.20
	// Frame rails around window.
	mincAddBox(b.shell, 0, legH+0.05, doorZ, w-0.02, 0.10, 0.03)
	mincAddBox(b.shell, 0, roofY-0.05, doorZ, w-0.02, 0.10, 0.03)
	mincAddBox(b.shell, -(w*0.5 - 0.05), bodyMidY, doorZ, 0.10, winH, 0.03)
	mincAddBox(b.shell, w*0.5-0.05, bodyMidY, doorZ, 0.10, winH, 0.03)
	// Viewing glass pane.
	mincAddBox(b.glass, 0, bodyMidY, doorZ, winW, winH, 0.012)
	// Strap hinges on left and latch on right.
	for _, hy := range []float64{legH + 0.16, roofY - 0.16} {
		mincAddBox(b.hardware, -w*0.5+0.06, hy, doorZ+0.018, 0.12, 0.028, 0.012)
	}
	mincAddBox(b.hardware, w*0.5-0.05, bodyMidY, doorZ+0.022, 0.035, 0.09, 0.022)

	// Two-tier tilting egg-turning tray racks inside cabinet.
	trayYs := []float64{legH + 0.22, legH + 0.46}
	innerW := w - 2*wallT - 0.06
	innerD := d - 2*wallT - 0.08
	for _, ty := range trayYs {
		tilt := 0.14
		ux := mincVec3{math.Cos(tilt), math.Sin(tilt), 0}
		uy := mincVec3{-math.Sin(tilt), math.Cos(tilt), 0}
		uz := mincVec3{0, 0, 1}
		mincAddOrientedBox(b.tray, mincVec3{0, ty, 0}, ux, uy, uz, innerW*0.5, 0.014, innerD*0.5)
	}
	// Exterior side egg-turner crank handle.
	mincAddCylinderAxis(b.hardware, mincVec3{w * 0.5, legH + 0.34, 0}, mincVec3{w*0.5 + 0.07, legH + 0.34, 0}, 0.014, 0.014, 10, true, true)
	mincAddBox(b.hardware, w*0.5+0.07, legH+0.39, 0, 0.018, 0.11, 0.024)

	// Poultry eggs (1..6) distributed across the two turning trays.
	eggCount := cfg.eggs
	for i := 0; i < eggCount; i++ {
		tier := i % 2
		slot := i / 2
		perTier := (eggCount + 1 - tier) / 2
		fx := (float64(slot) - float64(perTier-1)*0.5) * 0.14
		fz := rng.rangeF(-0.08, 0.08)
		ey := trayYs[tier] + 0.045 + fx*math.Sin(0.14)
		mincAddEgg(b.specimen, fx, ey, fz, 0.032, 0.082, rng.rangeF(-0.12, 0.12), -0.14, 10, 12)
	}

	// Interior warm brooding bulb hanging from ceiling.
	mincAddCylinder(b.hardware, 0, roofY-0.06, -0.06, 0.022, 0.028, 0.06, 10, true, true)
	mincAddSphere(b.fluid, 0, roofY-0.095, -0.06, 0.042, 0.052, 0.042, 10, 14)

	// Top wafer thermostat vent chimney & analog dial.
	mincAddCylinder(b.hardware, -0.16, roofY+0.05, 0, 0.042, 0.036, 0.11, 14, true, true)
	mincAddCylinder(b.tray, -0.16, roofY+0.16, 0, 0.058, 0.058, 0.016, 14, true, true)
	mincAddCylinderAxis(b.hardware, mincVec3{0.16, roofY + 0.09, 0.12}, mincVec3{0.16, roofY + 0.09, 0.17}, 0.042, 0.042, 14, true, true)
}

// mincBuildBroken builds a shattered breached horror-lab specimen incubation cylinder
// with cracked jagged glass shards, buckled struts, dangling hoses, and leaking puddle.
func mincBuildBroken(cfg mincOptions, rng *mincRNG, b mincBuckets) {
	const (
		segs     = 26
		baseR    = 0.56
		glassR   = 0.42
		baseTopY = 0.38
		topCapY  = 1.88
		totalH   = 2.24
	)

	// Heavy armored lower plinth base.
	baseProf := []mincProfilePt{
		{0.0, 0.0},
		{baseR, 0.0},
		{baseR, 0.08},
		{baseR * 0.92, 0.14},
		{baseR * 0.92, 0.24},
		{baseR * 0.84, 0.32},
		{baseR * 0.84, baseTopY},
		{0.0, baseTopY},
	}
	mincAddLathe(b.shell, 0, 0, baseProf, segs)

	// Four radial feet.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		ux := mincVec3{ca, 0, sa}
		uy := mincVec3{0, 1, 0}
		uz := mincVec3{-sa, 0, ca}
		mincAddOrientedBox(b.hardware, mincVec3{ca * (baseR + 0.04), 0.07, sa * (baseR + 0.04)}, ux, uy, uz, 0.11, 0.07, 0.09)
	}

	// Lower and upper gasket collars.
	mincAddRing(b.tray, mincVec3{0, baseTopY + 0.015, 0}, mincVec3{0, 1, 0}, glassR+0.015, 0.024, segs, 10)
	mincAddRing(b.tray, mincVec3{0.04, topCapY - 0.015, -0.03}, mincVec3{0.08, 1, -0.05}, glassR+0.015, 0.024, segs, 10)

	// Slightly shifted armored top endcap.
	topProf := []mincProfilePt{
		{0.0, topCapY},
		{baseR * 0.84, topCapY},
		{baseR * 0.84, topCapY + 0.08},
		{baseR * 0.90, topCapY + 0.13},
		{baseR * 0.90, topCapY + 0.20},
		{baseR * 0.68, topCapY + 0.29},
		{baseR * 0.38, totalH},
		{0.0, totalH},
	}
	mincAddLathe(b.shell, 0.04, -0.03, topProf, segs)

	// Structural rib columns (two intact in back, two buckled/bent in front).
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBot := mincVec3{ca * (glassR + 0.045), baseTopY - 0.02, sa * (glassR + 0.045)}
		pTop := mincVec3{0.04 + ca*(glassR+0.045), topCapY + 0.02, -0.03 + sa*(glassR+0.045)}
		if sa > 0 {
			// Buckled front rib split into bent segments.
			mid := pBot.add(pTop).scale(0.5).add(mincVec3{ca * 0.10, -0.04, sa * 0.12})
			mincAddCylinderAxis(b.shell, pBot, mid, 0.026, 0.024, 8, true, true)
			mincAddCylinderAxis(b.shell, mid, pTop, 0.024, 0.026, 8, true, true)
		} else {
			mincAddCylinderAxis(b.shell, pBot, pTop, 0.028, 0.028, 8, true, true)
		}
	}

	// Jagged shattered glass shards protruding from lower collar and upper collar.
	for i := 0; i < 12; i++ {
		ang := float64(i)/12.0*2.0*math.Pi + rng.rangeF(-0.12, 0.12)
		da := 0.20
		p0 := mincVec3{math.Cos(ang-da) * glassR, baseTopY + 0.01, math.Sin(ang-da) * glassR}
		p1 := mincVec3{math.Cos(ang+da) * glassR, baseTopY + 0.01, math.Sin(ang+da) * glassR}
		tipH := rng.rangeF(0.22, 0.68)
		if math.Sin(ang) > 0.25 {
			// Wider breach gap in the front (+Z).
			tipH *= 0.45
		}
		p2 := mincVec3{math.Cos(ang) * (glassR + rng.rangeF(-0.02, 0.04)), baseTopY + tipH, math.Sin(ang) * (glassR + rng.rangeF(-0.02, 0.04))}
		mincAddShard(b.glass, p0, p1, p2, 0.016)
	}
	for i := 0; i < 9; i++ {
		ang := float64(i)/9.0*2.0*math.Pi + rng.rangeF(-0.15, 0.15)
		da := 0.22
		p0 := mincVec3{0.04 + math.Cos(ang-da)*glassR, topCapY - 0.01, -0.03 + math.Sin(ang-da)*glassR}
		p1 := mincVec3{0.04 + math.Cos(ang+da)*glassR, topCapY - 0.01, -0.03 + math.Sin(ang+da)*glassR}
		dropH := rng.rangeF(0.18, 0.55)
		p2 := mincVec3{0.04 + math.Cos(ang)*glassR, topCapY - dropH, -0.03 + math.Sin(ang)*glassR}
		mincAddShard(b.glass, p0, p2, p1, 0.016)
	}

	// Scattered broken glass shards on the floor around the breached front.
	for i := 0; i < 14; i++ {
		ang := rng.rangeF(-0.4, math.Pi+0.4)
		rad := rng.rangeF(baseR+0.12, baseR+0.68)
		cx := math.Cos(ang) * rad
		cz := math.Sin(ang) * rad
		sz := rng.rangeF(0.06, 0.15)
		rot := rng.rangeF(0, 2*math.Pi)
		p0 := mincVec3{cx, 0.008, cz}
		p1 := mincVec3{cx + math.Cos(rot)*sz, 0.008, cz + math.Sin(rot)*sz}
		p2 := mincVec3{cx + math.Cos(rot+1.1)*sz*0.8, 0.012, cz + math.Sin(rot+1.1)*sz*0.8}
		mincAddShard(b.glass, p0, p1, p2, 0.010)
	}

	// Severed dangling external umbilical hoses.
	for i := 0; i < 3; i++ {
		ang := float64(i)*1.9 + 0.35
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := []mincVec3{
			{0.04 + ca*0.36, topCapY + 0.20, -0.03 + sa*0.36},
			{ca * 0.58, topCapY - 0.05, sa * 0.58},
			{ca * 0.64, 1.15 + rng.rangeF(-0.15, 0.15), sa * 0.64},
			{ca * 0.56, 0.62 + rng.rangeF(-0.12, 0.12), sa * 0.56},
		}
		mincAddTube(b.hardware, pts, 0.022, 9, true)
	}

	// Residual glowing nutrient fluid pool inside the bottom rim + large leaking floor puddle.
	mincAddCylinder(b.fluid, 0, baseTopY+0.005, 0, glassR*0.92, glassR*0.92, 0.045, 22, false, true)
	mincAddPuddle(b.fluid, 0.08, 0.002, baseR+0.34, 0.62, 0.48, 0.012, 24, rng)
	mincAddPuddle(b.fluid, -0.32, 0.002, baseR+0.12, 0.24, 0.20, 0.010, 14, rng)

	// Displaced specimen debris chunks near the breach.
	mincAddSphere(b.specimen, 0.18, 0.045, baseR+0.26, 0.075, 0.045, 0.065, 8, 12)
	mincAddSphere(b.specimen, -0.08, 0.032, baseR+0.44, 0.052, 0.032, 0.048, 8, 10)

	// Damaged tilted front telemetry console.
	mincAddBox(b.shell, -0.36, 0.42, baseR+0.08, 0.30, 0.84, 0.16)
	mincAddBox(b.hardware, -0.36, 0.86, baseR+0.11, 0.34, 0.18, 0.05)
	mincAddBox(b.fluid, -0.39, 0.86, baseR+0.138, 0.14, 0.08, 0.008)
}

// --- Scene assembly & GLB export ---

func mincCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mincCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mincCleanFloat(v[0]), mincCleanFloat(v[1]), mincCleanFloat(v[2])}
}

func mincBuild(opts mincOptions) (*scenemodel.Built, mincReport, error) {
	rng := mincNewRNG(opts.seed)
	b := mincNewBuckets()

	switch opts.preset {
	case mincPresetSpecimen:
		mincBuildSpecimen(opts, rng, b)
	case mincPresetLab:
		mincBuildLab(opts, rng, b)
	case mincPresetHatchery:
		mincBuildHatchery(opts, rng, b)
	case mincPresetNeonatal:
		mincBuildNeonatal(opts, rng, b)
	case mincPresetFarm:
		mincBuildFarm(opts, rng, b)
	case mincPresetBroken:
		mincBuildBroken(opts, rng, b)
	default:
		return nil, mincReport{}, fmt.Errorf("gen mesh incubator: unknown style %q", opts.preset)
	}

	// Apply uniform scale and ground cleanly onto Y=0.
	scale := float32(opts.scale)
	minY := math.Inf(1)
	for _, m := range b.all() {
		for i := range m.positions {
			m.positions[i].X *= scale
			m.positions[i].Y *= scale
			m.positions[i].Z *= scale
			if float64(m.positions[i].Y) < minY {
				minY = float64(m.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shiftY := float32(minY)
		for _, m := range b.all() {
			for i := range m.positions {
				m.positions[i].Y -= shiftY
			}
		}
	}

	pal := mincResolvePalette(opts.color, opts.preset, opts.glow)
	fluidEmissive := math3d.Vec3{
		X: pal.fluidRGB[0] * pal.emissiveGain,
		Y: pal.fluidRGB[1] * pal.emissiveGain,
		Z: pal.fluidRGB[2] * pal.emissiveGain,
	}

	type spec struct {
		sub *mincMesh
		mat scenemodel.Material
	}
	specs := []spec{
		{
			sub: b.shell,
			mat: scenemodel.Material{
				Name:      "incubator_shell",
				BaseColor: math3d.Vec4{X: pal.shellRGB[0], Y: pal.shellRGB[1], Z: pal.shellRGB[2], W: 1.0},
				Roughness: pal.shellRough,
				Metallic:  pal.shellMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name:      "incubator_glass",
				BaseColor: math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: pal.glassAlpha},
				Roughness: 0.08,
				Metallic:  0.05,
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			sub: b.fluid,
			mat: scenemodel.Material{
				Name:      "incubator_fluid",
				BaseColor: math3d.Vec4{X: pal.fluidRGB[0], Y: pal.fluidRGB[1], Z: pal.fluidRGB[2], W: pal.fluidAlpha},
				Roughness: 0.16,
				Metallic:  0.02,
				AlphaMode: render3d.AlphaBlend,
				Emissive:  fluidEmissive,
			},
		},
		{
			sub: b.hardware,
			mat: scenemodel.Material{
				Name:      "incubator_hardware",
				BaseColor: math3d.Vec4{X: pal.hardwareRGB[0], Y: pal.hardwareRGB[1], Z: pal.hardwareRGB[2], W: 1.0},
				Roughness: 0.42,
				Metallic:  0.62,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.tray,
			mat: scenemodel.Material{
				Name:      "incubator_tray",
				BaseColor: math3d.Vec4{X: pal.trayRGB[0], Y: pal.trayRGB[1], Z: pal.trayRGB[2], W: 1.0},
				Roughness: 0.28,
				Metallic:  0.78,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.specimen,
			mat: scenemodel.Material{
				Name:      "incubator_specimen",
				BaseColor: math3d.Vec4{X: pal.specimenRGB[0], Y: pal.specimenRGB[1], Z: pal.specimenRGB[2], W: 1.0},
				Roughness: pal.specimenRgh,
				Metallic:  0.04,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("incubator")
	if err := root.AddChild(node); err != nil {
		return nil, mincReport{}, fmt.Errorf("gen mesh incubator: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"incubator": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "incubator",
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

	rep := mincReport{
		Preset:    opts.preset,
		Scale:     opts.scale,
		Glow:      opts.glow,
		Eggs:      opts.eggs,
		Color:     opts.color,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mincCleanVec3(bMin),
		BoundsMax: mincCleanVec3(bMax),
	}
	return built, rep, nil
}

func mincWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshincubator-*.tmp")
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

func mincWriteGLB(outPath string, opts mincOptions) (mincReport, error) {
	built, rep, err := mincBuild(opts)
	if err != nil {
		return mincReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mincReport{}, fmt.Errorf("gen mesh incubator: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mincReport{}, fmt.Errorf("gen mesh incubator: mkdir: %w", err)
	}
	if err := mincWriteFileAtomic(outPath, glbBytes); err != nil {
		return mincReport{}, fmt.Errorf("gen mesh incubator: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
