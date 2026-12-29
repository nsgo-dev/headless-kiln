package meshsp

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	msplDefaultPreset    = "studio"
	msplDefaultScale     = 1.0
	msplDefaultTilt      = 15.0
	msplDefaultLit       = true
	msplDefaultBarndoors = true
	msplDefaultSeed      = int64(1)
	msplMinTilt          = -45.0
	msplMaxTilt          = 75.0
)

var MeshspotlightCommand = &clikit.Command{
	Name:    "meshspotlight",
	Summary: "Generate procedural cinema spotlight, DMX moving-head, searchlight, worklight, follow-spot, and PAR-can rig GLBs",
	Define:  msplDefine,
}

type msplOptions struct {
	Preset    string
	Scale     float64
	Tilt      float64
	Lit       bool
	Barndoors bool
	Color     string
	Seed      int64
}

type msplReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Tilt      float64    `json:"tilt"`
	Lit       bool       `json:"lit"`
	Barndoors bool       `json:"barndoors"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msplResult struct {
	clikit.Result
	msplReport
}

func msplDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		tilt      float64
		lit       bool
		barndoors bool
		colorName string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", msplDefaultPreset, "spotlight `style`: studio, movinghead, searchlight, worklight, followspot, or parcan")
	fs.Float64Var(&scale, "scale", msplDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&tilt, "tilt", msplDefaultTilt, "lamp pitch `angle` in degrees (-45..75)")
	fs.BoolVar(&lit, "lit", msplDefaultLit, "include bright emissive lens and subtle volumetric light cone stub")
	fs.BoolVar(&barndoors, "barndoors", msplDefaultBarndoors, "include 4 hinged barn-door light flaps")
	fs.StringVar(&colorName, "color", "", "housing finish `color`: black, silver, yellow, olive, or chrome (empty uses style default)")
	fs.Int64Var(&seed, "seed", msplDefaultSeed, "deterministic PRNG `seed` for cable, shutter, and accent variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spotlight takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spotlight needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !msplValidPreset(presetNorm) {
			return clikit.Usagef("-style must be studio, movinghead, searchlight, worklight, followspot, or parcan, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < msplMinTilt || tilt > msplMaxTilt {
			return clikit.Usagef("-tilt must be finite and in [-45, 75], got %v", tilt)
		}

		colorNorm := strings.ToLower(strings.TrimSpace(colorName))
		if colorNorm != "" && !msplValidColor(colorNorm) {
			return clikit.Usagef("-color must be black, silver, yellow, olive, or chrome, got %q", colorName)
		}

		opts := msplOptions{
			Preset:    presetNorm,
			Scale:     scale,
			Tilt:      tilt,
			Lit:       lit,
			Barndoors: barndoors,
			Color:     colorNorm,
			Seed:      seed,
		}

		rep, err := msplWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msplResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshspotlight"},
			msplReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, tilt=%.1f, lit=%t, barndoors=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Tilt, rep.Lit, rep.Barndoors, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msplValidPreset(p string) bool {
	switch p {
	case "studio", "movinghead", "searchlight", "worklight", "followspot", "parcan":
		return true
	default:
		return false
	}
}

func msplValidColor(c string) bool {
	switch c {
	case "black", "silver", "yellow", "olive", "chrome":
		return true
	default:
		return false
	}
}

func msplPresetDefaultColor(preset string) string {
	switch preset {
	case "searchlight":
		return "olive"
	case "worklight":
		return "yellow"
	case "parcan":
		return "silver"
	default:
		return "black"
	}
}

// msplRNG is a deterministic xorshift64* PRNG for repeatable geometry variation.
type msplRNG struct {
	state uint64
}

func msplNewRNG(seed int64) *msplRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msplRNG{state: s}
}

func (r *msplRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *msplRNG) float64() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func (r *msplRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

// msplVec3 is a float64 3D vector for clean procedural geometry math.
type msplVec3 struct {
	x, y, z float64
}

func (v msplVec3) add(o msplVec3) msplVec3 { return msplVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v msplVec3) sub(o msplVec3) msplVec3 { return msplVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v msplVec3) scale(s float64) msplVec3 {
	return msplVec3{v.x * s, v.y * s, v.z * s}
}
func (v msplVec3) dot(o msplVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v msplVec3) cross(o msplVec3) msplVec3 {
	return msplVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v msplVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v msplVec3) norm() msplVec3 {
	l := v.length()
	if l < 1e-12 {
		return msplVec3{0, 1, 0}
	}
	return msplVec3{v.x / l, v.y / l, v.z / l}
}
func (v msplVec3) to32() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// msplFrame defines a local orthonormal right-handed coordinate frame.
type msplFrame struct {
	origin msplVec3
	x      msplVec3
	y      msplVec3
	z      msplVec3
}

func msplWorldFrame() msplFrame {
	return msplFrame{
		origin: msplVec3{0, 0, 0},
		x:      msplVec3{1, 0, 0},
		y:      msplVec3{0, 1, 0},
		z:      msplVec3{0, 0, 1},
	}
}

// msplPitchYawFrame builds a local frame at origin rotated by yaw (around Y) then pitch (tilt upward around local X).
func msplPitchYawFrame(origin msplVec3, tiltDeg, yawDeg float64) msplFrame {
	yaw := yawDeg * math.Pi / 180.0
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	// Base horizontal axes after yaw.
	fx := msplVec3{cy, 0, -sy}
	fy := msplVec3{0, 1, 0}
	fz := msplVec3{sy, 0, cy}

	pitch := tiltDeg * math.Pi / 180.0
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	// Positive pitch raises local +Z toward +Y and tilts local +Y backward toward -Z.
	nz := fz.scale(cp).add(fy.scale(sp)).norm()
	ny := fy.scale(cp).sub(fz.scale(sp)).norm()
	return msplFrame{
		origin: origin,
		x:      fx,
		y:      ny,
		z:      nz,
	}
}

func (f msplFrame) point(lx, ly, lz float64) msplVec3 {
	return f.origin.add(f.x.scale(lx)).add(f.y.scale(ly)).add(f.z.scale(lz))
}

func (f msplFrame) dir(lx, ly, lz float64) msplVec3 {
	return f.x.scale(lx).add(f.y.scale(ly)).add(f.z.scale(lz)).norm()
}

// msplSubmesh accumulates geometry for one material slot.
type msplSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *msplSubmesh) addVert(p, n msplVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p.to32())
	s.normals = append(s.normals, n.norm().to32())
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *msplSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *msplSubmesh) addQuadFlat(p0, p1, p2, p3 msplVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := s.addVert(p0, n, u0, v0)
	i1 := s.addVert(p1, n, u1, v0)
	i2 := s.addVert(p2, n, u1, v1)
	i3 := s.addVert(p3, n, u0, v1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *msplSubmesh) addBoxFrame(f msplFrame, center, size msplVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	pt := func(sx, sy, sz float64) msplVec3 {
		return f.point(center.x+sx*hx, center.y+sy*hy, center.z+sz*hz)
	}
	// +Z front
	s.addQuadFlat(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, 1, 1)
	// -Z back
	s.addQuadFlat(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, 1, 1)
	// +X right
	s.addQuadFlat(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, 1, 1)
	// -X left
	s.addQuadFlat(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, 1, 1)
	// +Y top
	s.addQuadFlat(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, 1, 1)
	// -Y bottom
	s.addQuadFlat(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, 1, 1)
}

func (s *msplSubmesh) addBox(center, size msplVec3) {
	s.addBoxFrame(msplWorldFrame(), center, size)
}

func msplOrthoBasis(axis msplVec3) (msplVec3, msplVec3) {
	ref := msplVec3{0, 1, 0}
	if math.Abs(axis.dot(ref)) > 0.92 {
		ref = msplVec3{1, 0, 0}
	}
	u := ref.cross(axis).norm()
	v := axis.cross(u).norm()
	return u, v
}

// addCylinder builds a frustum/cylinder from p0 (radius r0) to p1 (radius r1).
func (s *msplSubmesh) addCylinder(p0, p1 msplVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	diff := p1.sub(p0)
	length := diff.length()
	if length < 1e-8 {
		return
	}
	axis := diff.scale(1.0 / length)
	u, v := msplOrthoBasis(axis)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := u.scale(ca).add(v.scale(sa))
		n := radDir.add(axis.scale(slope)).norm()

		pos0 := p0.add(radDir.scale(r0))
		pos1 := p1.add(radDir.scale(r1))
		ring0[i] = s.addVert(pos0, n, t, 0)
		ring1[i] = s.addVert(pos1, n, t, 1)
	}

	for i := 0; i < segs; i++ {
		// Check winding: (radDir(i+1) - radDir(i)) x axis points outward, so (ring0[i], ring0[i+1], ring1[i+1]) faces outward.
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := axis.scale(-1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p0.add(u.scale(ca * r0)).add(v.scale(sa * r0))
			capVerts[i] = s.addVert(pos, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := axis
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := p1.add(u.scale(ca * r1)).add(v.scale(sa * r1))
			capVerts[i] = s.addVert(pos, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// addTube sweeps a circular cross-section along a polyline with smooth joins.
func (s *msplSubmesh) addTube(pts []msplVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	nPts := len(pts)
	tangents := make([]msplVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = pts[1].sub(pts[0]).norm()
		case i == nPts-1:
			tangents[i] = pts[nPts-1].sub(pts[nPts-2]).norm()
		default:
			tangents[i] = pts[i+1].sub(pts[i-1]).norm()
		}
	}

	u, v := msplOrthoBasis(tangents[0])
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		if i > 0 {
			// Parallel-transport frame along the polyline to avoid twist flips.
			t := tangents[i]
			u = u.sub(t.scale(u.dot(t)))
			if u.length() < 1e-6 {
				u, v = msplOrthoBasis(t)
			} else {
				u = u.norm()
				v = t.cross(u).norm()
			}
		}
		rings[i] = make([]uint32, segs+1)
		vf := float64(i) / float64(nPts-1)
		for j := 0; j <= segs; j++ {
			uf := float64(j) / float64(segs)
			ang := uf * 2.0 * math.Pi
			radDir := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
			rings[i][j] = s.addVert(pts[i].add(radDir.scale(radius)), radDir, uf, vf)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			s.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			s.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

// addSphere adds a UV sphere centered at c with radius r.
func (s *msplSubmesh) addSphere(c msplVec3, r float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := msplVec3{sp * ct, cp, sp * st}
			grid[i][j] = s.addVert(c.add(n.scale(r)), n, u, v)
		}
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			if i > 0 {
				s.addTri(grid[i][j], grid[i][j+1], grid[i+1][j])
			}
			if i < rings-1 {
				s.addTri(grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
			}
		}
	}
}

// addInnerWall builds the open wall addCylinder would, facing its axis instead of away from it.
func (s *msplSubmesh) addInnerWall(p0, p1 msplVec3, r0, r1 float64, segs int) {
	verts, tris := len(s.normals), len(s.indices)
	s.addCylinder(p0, p1, r0, r1, segs, false, false)
	for i := verts; i < len(s.normals); i++ {
		s.normals[i] = s.normals[i].Neg()
	}
	for i := tris; i+2 < len(s.indices); i += 3 {
		s.indices[i+1], s.indices[i+2] = s.indices[i+2], s.indices[i+1]
	}
}

// addFresnelLens builds a concentric stepped Fresnel lens disk facing +Z in frame f.
func (s *msplSubmesh) addFresnelLens(f msplFrame, zPos, radius, depth float64, rings, segs int) {
	if rings < 2 {
		rings = 2
	}
	if segs < 12 {
		segs = 12
	}
	// Center dome cap.
	rInner := radius / float64(rings)
	pCenter := f.point(0, 0, zPos+depth)
	pRing := f.point(0, 0, zPos+depth*0.4)
	s.addCylinder(pRing, pCenter, rInner, rInner*0.18, segs, false, true)

	// Stepped concentric prismatic rings.
	for r := 1; r < rings; r++ {
		r0 := radius * float64(r) / float64(rings)
		r1 := radius * float64(r+1) / float64(rings)
		stepBack := zPos + depth*0.12
		stepFront := zPos + depth*(0.85-0.12*float64(r)/float64(rings))
		// Inner riser step, seen from the lens axis.
		s.addInnerWall(f.point(0, 0, stepBack), f.point(0, 0, stepFront), r0, r0*1.01, segs)
		// Sloped outer prism face
		s.addCylinder(f.point(0, 0, stepFront), f.point(0, 0, stepBack), r0*1.01, r1, segs, false, false)
	}
	// Backing disk so the lens is solid from every viewing angle.
	s.addCylinder(f.point(0, 0, zPos), f.point(0, 0, zPos+depth*0.15), radius, radius, segs, true, true)
}

// addBarndoors builds 4 articulated hinged barn-door flaps around a front collar in frame f.
func (b *msplBuilder) addBarndoors(housing, hardware *msplSubmesh, f msplFrame, zBase, collarRadius, flapLen, flapThick float64, rng *msplRNG) {
	// Mounting ring collar.
	housing.addCylinder(f.point(0, 0, zBase-0.015), f.point(0, 0, zBase+0.015), collarRadius*1.04, collarRadius*1.04, 20, true, true)

	// 4 flaps: top (+Y), bottom (-Y), right (+X), left (-X).
	angles := [4]float64{0, math.Pi, math.Pi * 0.5, -math.Pi * 0.5}
	for i, a := range angles {
		ca, sa := math.Cos(a), math.Sin(a)
		// Outward radial direction in local XY plane, and tangent along the hinge edge.
		outDir := f.y.scale(ca).add(f.x.scale(sa)).norm()
		tanDir := f.x.scale(ca).sub(f.y.scale(sa)).norm()

		hingeCenter := f.point(0, 0, zBase+0.012).add(outDir.scale(collarRadius * 0.96))
		hingeW := collarRadius * 1.48
		outerW := hingeW * 1.38
		splayDeg := 34.0 + rng.rangeF(-4.0, 6.0)
		if i == 0 {
			splayDeg += 4.0 // top eyebrow flap slightly wider
		}
		splayRad := splayDeg * math.Pi / 180.0
		flapDir := f.z.scale(math.Cos(splayRad)).add(outDir.scale(math.Sin(splayRad))).norm()
		flapNormal := tanDir.cross(flapDir).norm()

		// Small hinge knuckle cylinder.
		h0 := hingeCenter.sub(tanDir.scale(hingeW * 0.36))
		h1 := hingeCenter.add(tanDir.scale(hingeW * 0.36))
		hardware.addCylinder(h0, h1, 0.008, 0.008, 8, true, true)

		// Trapezoidal thin-plate flap (front, back, and 4 edges).
		tipCenter := hingeCenter.add(flapDir.scale(flapLen))
		halfT := flapNormal.scale(flapThick * 0.5)

		bL := hingeCenter.sub(tanDir.scale(hingeW * 0.5))
		bR := hingeCenter.add(tanDir.scale(hingeW * 0.5))
		tL := tipCenter.sub(tanDir.scale(outerW * 0.5))
		tR := tipCenter.add(tanDir.scale(outerW * 0.5))

		// Front face (+halfT)
		housing.addQuadFlat(bL.add(halfT), bR.add(halfT), tR.add(halfT), tL.add(halfT), 0, 0, 1, 1)
		// Back face (-halfT)
		housing.addQuadFlat(bR.sub(halfT), bL.sub(halfT), tL.sub(halfT), tR.sub(halfT), 0, 0, 1, 1)
		// Outer tip edge
		housing.addQuadFlat(tL.add(halfT), tR.add(halfT), tR.sub(halfT), tL.sub(halfT), 0, 0, 1, 1)
		// Left edge
		housing.addQuadFlat(bL.sub(halfT), bL.add(halfT), tL.add(halfT), tL.sub(halfT), 0, 0, 1, 1)
		// Right edge
		housing.addQuadFlat(bR.add(halfT), bR.sub(halfT), tR.sub(halfT), tR.add(halfT), 0, 0, 1, 1)
		// Hinge base edge
		housing.addQuadFlat(bL.sub(halfT), bR.sub(halfT), bR.add(halfT), bL.add(halfT), 0, 0, 1, 1)
	}
}

// addBeamCone builds a subtle open volumetric light cone stub extending along +Z in frame f.
func (s *msplSubmesh) addBeamCone(f msplFrame, zStart, rStart, rEnd, length float64, segs int) {
	p0 := f.point(0, 0, zStart)
	p1 := f.point(0, 0, zStart+length)
	s.addCylinder(p0, p1, rStart, rEnd, segs, false, false)
}

type msplBuilder struct {
	housing      *msplSubmesh
	metal        *msplSubmesh
	darkHardware *msplSubmesh
	wire         *msplSubmesh
	lens         *msplSubmesh
	lensAlt      *msplSubmesh
	beam         *msplSubmesh
}

func msplNewBuilder() *msplBuilder {
	return &msplBuilder{
		housing:      &msplSubmesh{},
		metal:        &msplSubmesh{},
		darkHardware: &msplSubmesh{},
		wire:         &msplSubmesh{},
		lens:         &msplSubmesh{},
		lensAlt:      &msplSubmesh{},
		beam:         &msplSubmesh{},
	}
}

func (b *msplBuilder) allSubmeshes() []*msplSubmesh {
	return []*msplSubmesh{b.housing, b.metal, b.darkHardware, b.wire, b.lens, b.lensAlt, b.beam}
}

// addTripod builds a reusable folding telescoping 3-leg C-stand/lighting tripod grounded at Y=0.
func (b *msplBuilder) addTripod(cx, cz, legRadius, spiderY, topY, mastR float64, legYawOffset float64) {
	// 3 splayed tubular legs with rubber feet at Y=0.
	hub := msplVec3{cx, spiderY, cz}
	lowerCollar := msplVec3{cx, spiderY * 0.48, cz}
	b.darkHardware.addCylinder(msplVec3{cx, spiderY - 0.035, cz}, msplVec3{cx, spiderY + 0.035, cz}, mastR*1.65, mastR*1.65, 14, true, true)
	b.darkHardware.addCylinder(msplVec3{cx, lowerCollar.y - 0.028, cz}, msplVec3{cx, lowerCollar.y + 0.028, cz}, mastR*1.55, mastR*1.55, 14, true, true)

	for i := 0; i < 3; i++ {
		ang := legYawOffset + float64(i)*(2.0*math.Pi/3.0)
		dx, dz := math.Cos(ang), math.Sin(ang)
		foot := msplVec3{cx + dx*legRadius, 0.022, cz + dz*legRadius}
		legTop := msplVec3{cx + dx*mastR*1.2, spiderY, cz + dz*mastR*1.2}
		b.metal.addCylinder(legTop, foot, mastR*0.62, mastR*0.56, 12, true, true)

		// Rubber foot pad grounded at Y=0.
		b.darkHardware.addCylinder(msplVec3{foot.x, 0, foot.z}, msplVec3{foot.x, 0.036, foot.z}, mastR*0.95, mastR*0.80, 12, true, true)

		// Diagonal spreader strut from lower collar to leg midpoint.
		mid := legTop.scale(0.45).add(foot.scale(0.55))
		b.metal.addCylinder(lowerCollar, mid, mastR*0.38, mastR*0.38, 10, true, true)
	}

	// 3-stage telescoping chrome mast with locking collars and thumb screws.
	stage1Top := spiderY + (topY-spiderY)*0.45
	stage2Top := spiderY + (topY-spiderY)*0.78
	b.metal.addCylinder(msplVec3{cx, lowerCollar.y - 0.05, cz}, msplVec3{cx, stage1Top, cz}, mastR, mastR, 16, true, true)
	b.metal.addCylinder(msplVec3{cx, stage1Top, cz}, msplVec3{cx, stage2Top, cz}, mastR*0.82, mastR*0.82, 16, true, true)
	b.metal.addCylinder(msplVec3{cx, stage2Top, cz}, msplVec3{cx, topY, cz}, mastR*0.66, mastR*0.66, 14, true, true)

	for _, jointY := range []float64{stage1Top, stage2Top} {
		b.darkHardware.addCylinder(msplVec3{cx, jointY - 0.025, cz}, msplVec3{cx, jointY + 0.025, cz}, mastR*1.22, mastR*1.22, 14, true, true)
		// Thumb-screw locking knob sticking out to +X.
		b.darkHardware.addCylinder(msplVec3{cx + mastR*1.1, jointY, cz}, msplVec3{cx + mastR*2.2, jointY, cz}, 0.008, 0.008, 8, true, true)
		b.darkHardware.addCylinder(msplVec3{cx + mastR*2.1, jointY, cz}, msplVec3{cx + mastR*2.55, jointY, cz}, 0.018, 0.018, 10, true, true)
	}
	_ = hub
}

// addUYoke builds a brushed-steel U-yoke mounted at baseY with twin pivot arms rising to pivotY.
func (b *msplBuilder) addUYoke(cx, cz, baseY, pivotY, halfSpan, barW, barT float64) {
	// Spigot receiver collar.
	b.darkHardware.addCylinder(msplVec3{cx, baseY - 0.03, cz}, msplVec3{cx, baseY + 0.03, cz}, 0.028, 0.028, 14, true, true)
	// Horizontal crossbar.
	b.metal.addBox(msplVec3{cx, baseY + barT*0.5, cz}, msplVec3{halfSpan*2 + barT, barT, barW})
	// Left and right vertical arms.
	armH := pivotY - baseY
	for _, side := range []float64{-1, 1} {
		ax := cx + side*halfSpan
		b.metal.addBox(msplVec3{ax, baseY + armH*0.5, cz}, msplVec3{barT, armH, barW})
		// Pivot bolt + knurled tilt-locking knob on outer side.
		b.metal.addCylinder(msplVec3{ax - side*0.02, pivotY, cz}, msplVec3{ax + side*0.03, pivotY, cz}, 0.014, 0.014, 12, true, true)
		b.darkHardware.addCylinder(msplVec3{ax + side*0.025, pivotY, cz}, msplVec3{ax + side*0.065, pivotY, cz}, 0.028, 0.024, 14, true, true)
		// T-handle cross pin on locking knob.
		b.darkHardware.addCylinder(msplVec3{ax + side*0.052, pivotY - 0.042, cz}, msplVec3{ax + side*0.052, pivotY + 0.042, cz}, 0.009, 0.009, 8, true, true)
	}
}

// buildStudio builds a Hollywood Fresnel cinema spotlight on a telescoping tripod stand with sandbag and power cord.
func (b *msplBuilder) buildStudio(opts msplOptions, rng *msplRNG) {
	legYaw := rng.rangeF(-0.12, 0.12)
	b.addTripod(0, 0, 0.48, 0.56, 1.46, 0.024, legYaw)
	b.addUYoke(0, 0, 1.46, 1.76, 0.21, 0.038, 0.014)

	// Sandbag counterweight draped over leg 0 near its lower half.
	bagAng := legYaw
	bagDist := 0.27
	bagCenter := msplVec3{math.Cos(bagAng) * bagDist, 0.14, math.Sin(bagAng) * bagDist}
	bagDir := msplVec3{-math.Sin(bagAng), 0, math.Cos(bagAng)}
	for _, side := range []float64{-1, 1} {
		pouch := bagCenter.add(bagDir.scale(side * 0.085))
		b.darkHardware.addBox(msplVec3{pouch.x, 0.085, pouch.z}, msplVec3{0.13, 0.14, 0.11})
	}
	// Saddle strap bridging the two pouches over the leg.
	b.darkHardware.addBox(msplVec3{bagCenter.x, 0.155, bagCenter.z}, msplVec3{0.19, 0.025, 0.11})

	// Pivoting Fresnel lamp head.
	f := msplPitchYawFrame(msplVec3{0, 1.76, 0}, opts.Tilt, 0)
	bodyR := 0.155
	zBack, zFront := -0.19, 0.16

	// Main cylindrical lamp housing + tapered rear cap.
	b.housing.addCylinder(f.point(0, 0, zBack), f.point(0, 0, zFront), bodyR, bodyR*1.02, 24, true, true)
	b.housing.addCylinder(f.point(0, 0, zBack-0.045), f.point(0, 0, zBack), bodyR*0.76, bodyR, 24, true, false)

	// 6 raised circumferential cooling ribs.
	for i := 0; i < 6; i++ {
		zr := zBack + 0.04 + float64(i)*0.052
		b.housing.addCylinder(f.point(0, 0, zr-0.008), f.point(0, 0, zr+0.008), bodyR*1.08, bodyR*1.08, 24, true, true)
	}

	// Top louvered chimney vent cowl.
	b.housing.addBoxFrame(f, msplVec3{0, bodyR + 0.028, -0.02}, msplVec3{0.14, 0.048, 0.22})
	for i := -2; i <= 2; i++ {
		b.darkHardware.addBoxFrame(f, msplVec3{0, bodyR + 0.042, -0.02 + float64(i)*0.036}, msplVec3{0.15, 0.012, 0.016})
	}

	// Rear focus adjustment knob and grab loop handle.
	b.darkHardware.addCylinder(f.point(0, -0.04, zBack-0.045), f.point(0, -0.04, zBack-0.095), 0.028, 0.024, 14, true, true)
	b.metal.addTube([]msplVec3{
		f.point(-0.07, 0.04, zBack-0.04),
		f.point(-0.07, 0.04, zBack-0.11),
		f.point(0.07, 0.04, zBack-0.11),
		f.point(0.07, 0.04, zBack-0.04),
	}, 0.009, 8)
	// Rear power status LED.
	b.lensAlt.addSphere(f.point(0.065, -0.04, zBack-0.045), 0.011, 6, 8)

	// Front bezel ring & 4 gel-frame clip ears.
	b.metal.addCylinder(f.point(0, 0, zFront-0.006), f.point(0, 0, zFront+0.026), bodyR*1.06, bodyR*1.04, 24, true, true)
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ex, ey := math.Cos(a)*(bodyR*1.08), math.Sin(a)*(bodyR*1.08)
		b.metal.addBoxFrame(f, msplVec3{ex, ey, zFront + 0.018}, msplVec3{0.026, 0.026, 0.032})
	}

	// Glowing ringed Fresnel lens.
	b.lens.addFresnelLens(f, zFront+0.012, bodyR*0.86, 0.028, 4, 24)

	// Protective wire scrim crossbars in front of the lens.
	for _, off := range []float64{-0.06, 0, 0.06} {
		span := math.Sqrt(math.Max(0.0001, (bodyR*0.86)*(bodyR*0.86)-off*off))
		b.wire.addCylinder(f.point(-span, off, zFront+0.044), f.point(span, off, zFront+0.044), 0.003, 0.003, 6, true, true)
		b.wire.addCylinder(f.point(off, -span, zFront+0.044), f.point(off, span, zFront+0.044), 0.003, 0.003, 6, true, true)
	}

	if opts.Barndoors {
		b.addBarndoors(b.housing, b.metal, f, zFront+0.028, bodyR*1.03, 0.19, 0.006, rng)
	}
	if opts.Lit {
		b.beam.addBeamCone(f, zFront+0.045, bodyR*0.82, bodyR*2.05, 0.62, 24)
	}

	// Draped power cord from rear of head down the stand and coiled on the floor.
	pHead := f.point(0, -bodyR*0.65, zBack-0.03)
	cablePts := []msplVec3{
		pHead,
		{0.04, 1.48, -0.16},
		{0.05, 1.02, -0.09},
		{0.04, 0.54, -0.08},
		{0.10, 0.18, -0.16},
		{0.18, 0.014, -0.24},
		{0.28, 0.014, -0.18},
		{0.31, 0.014, -0.05},
		{0.22, 0.014, 0.04},
		{0.12, 0.014, -0.04},
	}
	b.darkHardware.addTube(cablePts, 0.0085, 8)
}

// buildMovingHead builds a concert/club robotic DMX moving-head spotlight fixture.
func (b *msplBuilder) buildMovingHead(opts msplOptions, rng *msplRNG) {
	// 4 rubber feet grounded at Y=0.
	for _, sx := range []float64{-0.145, 0.145} {
		for _, sz := range []float64{-0.115, 0.115} {
			b.darkHardware.addCylinder(msplVec3{sx, 0, sz}, msplVec3{sx, 0.022, sz}, 0.022, 0.018, 10, true, true)
		}
	}

	// Base DMX chassis box with bevelled top deck.
	b.housing.addBox(msplVec3{0, 0.092, 0}, msplVec3{0.36, 0.14, 0.30})
	b.housing.addBox(msplVec3{0, 0.168, 0}, msplVec3{0.32, 0.022, 0.26})

	// Side recessed carry handles.
	for _, side := range []float64{-1, 1} {
		b.metal.addTube([]msplVec3{
			{side * 0.18, 0.09, -0.07},
			{side * 0.215, 0.09, -0.055},
			{side * 0.215, 0.09, 0.055},
			{side * 0.18, 0.09, 0.07},
		}, 0.009, 8)
		// Side intake vent louvers.
		for k := -2; k <= 2; k++ {
			b.darkHardware.addBox(msplVec3{side * 0.182, 0.092 + float64(k)*0.018, 0}, msplVec3{0.008, 0.008, 0.14})
		}
	}

	// Front DMX LCD display & 4 tactile menu buttons.
	b.darkHardware.addBox(msplVec3{0, 0.105, 0.151}, msplVec3{0.14, 0.068, 0.008})
	b.lensAlt.addBox(msplVec3{0, 0.114, 0.156}, msplVec3{0.10, 0.036, 0.004})
	for i := 0; i < 4; i++ {
		bx := -0.045 + float64(i)*0.03
		b.metal.addCylinder(msplVec3{bx, 0.082, 0.152}, msplVec3{bx, 0.082, 0.161}, 0.006, 0.006, 8, true, true)
	}

	// Rear DMX XLR & power connectors.
	for _, px := range []float64{-0.08, -0.025, 0.035, 0.09} {
		b.metal.addCylinder(msplVec3{px, 0.092, -0.150}, msplVec3{px, 0.092, -0.166}, 0.014, 0.014, 10, true, true)
		b.darkHardware.addCylinder(msplVec3{px, 0.092, -0.165}, msplVec3{px, 0.092, -0.170}, 0.009, 0.009, 8, true, true)
	}

	// Rotating pan turret and sculpted robotic yoke arms.
	panYaw := rng.rangeF(-12.0, 12.0)
	yokeFrame := msplPitchYawFrame(msplVec3{0, 0.18, 0}, 0, panYaw)
	b.darkHardware.addCylinder(yokeFrame.point(0, 0, 0), yokeFrame.point(0, 0.045, 0), 0.115, 0.11, 20, true, true)
	b.housing.addBoxFrame(yokeFrame, msplVec3{0, 0.065, 0}, msplVec3{0.34, 0.045, 0.11})

	pivotY := 0.29 // local above yoke origin (world Y = 0.47)
	for _, side := range []float64{-1, 1} {
		b.housing.addBoxFrame(yokeFrame, msplVec3{side * 0.155, 0.175, 0}, msplVec3{0.052, 0.23, 0.095})
		// Sculpted upper rounded bearing cap.
		b.metal.addCylinder(
			yokeFrame.point(side*0.125, pivotY, 0),
			yokeFrame.point(side*0.188, pivotY, 0),
			0.046, 0.046, 16, true, true,
		)
		b.darkHardware.addCylinder(
			yokeFrame.point(side*0.188, pivotY, 0),
			yokeFrame.point(side*0.196, pivotY, 0),
			0.032, 0.028, 14, true, true,
		)
	}

	// Tilting robotic optical head.
	headOrigin := yokeFrame.point(0, pivotY, 0)
	f := msplPitchYawFrame(headOrigin, opts.Tilt, panYaw)
	b.housing.addBoxFrame(f, msplVec3{0, 0, -0.02}, msplVec3{0.21, 0.21, 0.28})
	// Tapered nose cone.
	b.housing.addCylinder(f.point(0, 0, 0.11), f.point(0, 0, 0.19), 0.115, 0.098, 20, true, true)
	// Rear cooling heatsink cap and fan guard.
	b.housing.addCylinder(f.point(0, 0, -0.195), f.point(0, 0, -0.155), 0.095, 0.112, 20, true, true)
	for i := -3; i <= 3; i++ {
		// Side cooling fins.
		b.darkHardware.addBoxFrame(f, msplVec3{0.108, float64(i) * 0.024, -0.05}, msplVec3{0.012, 0.010, 0.17})
		b.darkHardware.addBoxFrame(f, msplVec3{-0.108, float64(i) * 0.024, -0.05}, msplVec3{0.012, 0.010, 0.17})
		// Rear fan grille bars.
		b.wire.addBoxFrame(f, msplVec3{0, float64(i) * 0.022, -0.198}, msplVec3{0.14, 0.005, 0.006})
	}

	// Front brushed-metal bezel, halo accent ring, and glowing beam lens.
	b.metal.addCylinder(f.point(0, 0, 0.185), f.point(0, 0, 0.212), 0.102, 0.098, 24, true, true)
	b.lensAlt.addCylinder(f.point(0, 0, 0.206), f.point(0, 0, 0.214), 0.091, 0.088, 24, false, true)
	b.lens.addFresnelLens(f, 0.196, 0.076, 0.026, 3, 24)

	if opts.Barndoors {
		b.addBarndoors(b.housing, b.metal, f, 0.212, 0.098, 0.12, 0.005, rng)
	}
	if opts.Lit {
		b.beam.addBeamCone(f, 0.222, 0.074, 0.19, 0.72, 24)
	}
}

// buildSearchlight builds a massive 60-inch carbon-arc anti-aircraft searchlight turret.
func (b *msplBuilder) buildSearchlight(opts msplOptions, rng *msplRNG) {
	// Heavy wheeled/bolted steel chassis frame grounded at Y=0.
	wheelR := 0.17
	wheelW := 0.085
	axleY := wheelR
	for _, sx := range []float64{-0.64, 0.64} {
		for _, sz := range []float64{-0.56, 0.56} {
			// Rubber tire + steel wheel hub.
			b.darkHardware.addCylinder(msplVec3{sx - wheelW*0.5, axleY, sz}, msplVec3{sx + wheelW*0.5, axleY, sz}, wheelR, wheelR, 18, true, true)
			b.metal.addCylinder(msplVec3{sx - wheelW*0.56, axleY, sz}, msplVec3{sx + wheelW*0.56, axleY, sz}, wheelR*0.52, wheelR*0.52, 14, true, true)
			// Outrigger strut connecting wheel to chassis ring.
			b.housing.addCylinder(msplVec3{0, axleY + 0.08, 0}, msplVec3{sx, axleY, sz}, 0.055, 0.042, 10, true, true)
		}
	}

	// Heavy octagonal/cylindrical base ring and bolted turntable pedestal.
	b.housing.addCylinder(msplVec3{0, 0.20, 0}, msplVec3{0, 0.34, 0}, 0.68, 0.64, 16, true, true)
	b.metal.addCylinder(msplVec3{0, 0.34, 0}, msplVec3{0, 0.42, 0}, 0.54, 0.54, 24, true, true)
	// Bolted flange studs around the turntable ring.
	for i := 0; i < 12; i++ {
		a := float64(i) * (2.0 * math.Pi / 12.0)
		bx, bz := math.Cos(a)*0.50, math.Sin(a)*0.50
		b.darkHardware.addCylinder(msplVec3{bx, 0.42, bz}, msplVec3{bx, 0.445, bz}, 0.016, 0.016, 6, true, true)
	}

	// Heavy twin yoke turret arms rising to trunnion pivot at Y=1.42.
	pivotY := 1.42
	armSpan := 0.72
	b.housing.addBox(msplVec3{0, 0.48, 0}, msplVec3{armSpan*2 + 0.16, 0.12, 0.28})
	for _, side := range []float64{-1, 1} {
		// Tapered A-frame steel trunnion stanchion.
		b.housing.addCylinder(msplVec3{side * armSpan, 0.52, -0.10}, msplVec3{side * armSpan, pivotY, 0}, 0.068, 0.052, 10, true, true)
		b.housing.addCylinder(msplVec3{side * armSpan, 0.52, 0.10}, msplVec3{side * armSpan, pivotY, 0}, 0.068, 0.052, 10, true, true)
		// Trunnion bearing housing.
		b.metal.addCylinder(msplVec3{side * (armSpan - 0.09), pivotY, 0}, msplVec3{side * (armSpan + 0.09), pivotY, 0}, 0.105, 0.105, 16, true, true)
	}

	// Aiming handwheel on the right operator side (+X).
	hwX := armSpan + 0.15
	hwY := 1.08
	b.metal.addCylinder(msplVec3{armSpan, hwY, 0.12}, msplVec3{hwX, hwY, 0.12}, 0.022, 0.022, 10, true, true)
	// Handwheel rim built as a 16-segment closed tube ring in the YZ plane.
	rimR := 0.16
	rimPts := make([]msplVec3, 17)
	for i := 0; i <= 16; i++ {
		a := float64(i) * (2.0 * math.Pi / 16.0)
		rimPts[i] = msplVec3{hwX, hwY + math.Sin(a)*rimR, 0.12 + math.Cos(a)*rimR}
	}
	b.metal.addTube(rimPts, 0.014, 8)
	// 4 spokes + crank grip.
	for i := 0; i < 4; i++ {
		a := float64(i) * (math.Pi * 0.5)
		b.metal.addCylinder(msplVec3{hwX, hwY, 0.12}, msplVec3{hwX, hwY + math.Sin(a)*rimR, 0.12 + math.Cos(a)*rimR}, 0.010, 0.010, 8, true, true)
	}
	b.darkHardware.addCylinder(msplVec3{hwX, hwY + rimR, 0.12}, msplVec3{hwX + 0.075, hwY + rimR, 0.12}, 0.014, 0.014, 8, true, true)

	// Massive 60-inch carbon-arc searchlight drum (radius 0.58m).
	f := msplPitchYawFrame(msplVec3{0, pivotY, 0}, opts.Tilt, 0)
	drumR := 0.58
	zBack, zFront := -0.44, 0.36

	b.housing.addCylinder(f.point(0, 0, zBack), f.point(0, 0, zFront), drumR, drumR, 28, true, true)
	// Deep rear parabolic reflector dome & carbon-arc control housing.
	b.housing.addCylinder(f.point(0, 0, zBack-0.16), f.point(0, 0, zBack), drumR*0.66, drumR, 28, true, false)
	b.darkHardware.addBoxFrame(f, msplVec3{0, -0.06, zBack - 0.21}, msplVec3{0.28, 0.32, 0.14})
	// Top exhaust vent chimney stack.
	b.housing.addCylinder(f.point(0, drumR-0.02, -0.08), f.point(0, drumR+0.14, -0.08), 0.12, 0.13, 16, true, true)
	b.darkHardware.addCylinder(f.point(0, drumR+0.13, -0.08), f.point(0, drumR+0.18, -0.08), 0.16, 0.12, 16, true, true)

	// Reinforcing bands & side louvered cooling vents.
	for _, zb := range []float64{-0.34, -0.04, 0.26} {
		b.metal.addCylinder(f.point(0, 0, zb-0.018), f.point(0, 0, zb+0.018), drumR*1.03, drumR*1.03, 28, true, true)
	}
	for _, side := range []float64{-1, 1} {
		for k := -2; k <= 2; k++ {
			b.darkHardware.addBoxFrame(f, msplVec3{side * (drumR + 0.012), float64(k) * 0.065, -0.18}, msplVec3{0.025, 0.028, 0.22})
		}
	}

	// Heavy armored front bezel, glowing lens, and radial protective wire cage.
	b.metal.addCylinder(f.point(0, 0, zFront-0.01), f.point(0, 0, zFront+0.055), drumR*1.05, drumR*1.02, 28, true, true)
	b.lens.addFresnelLens(f, zFront+0.01, drumR*0.92, 0.055, 5, 28)
	b.lensAlt.addSphere(f.point(0, 0, zFront+0.075), 0.055, 8, 12) // central carbon-arc mirror cap

	// Radial wire guard spokes.
	for i := 0; i < 8; i++ {
		a := float64(i) * (math.Pi / 4.0)
		ex, ey := math.Cos(a)*drumR*0.95, math.Sin(a)*drumR*0.95
		b.wire.addCylinder(f.point(0, 0, zFront+0.075), f.point(ex, ey, zFront+0.055), 0.007, 0.007, 6, true, true)
	}

	if opts.Barndoors {
		b.addBarndoors(b.housing, b.metal, f, zFront+0.055, drumR*1.02, 0.34, 0.014, rng)
	}
	if opts.Lit {
		b.beam.addBeamCone(f, zFront+0.065, drumR*0.90, drumR*1.85, 1.15, 28)
	}
}

// buildWorklight builds a safety-yellow construction-site twin-head halogen floodlight on a tripod.
func (b *msplBuilder) buildWorklight(opts msplOptions, rng *msplRNG) {
	b.addTripod(0, 0, 0.50, 0.52, 1.50, 0.023, rng.rangeF(-0.1, 0.1))

	// Horizontal T-bar crossbar & foam carry handle.
	tbarY := 1.52
	b.housing.addBox(msplVec3{0, tbarY, 0}, msplVec3{0.58, 0.038, 0.038})
	b.darkHardware.addCylinder(msplVec3{-0.08, tbarY + 0.065, 0}, msplVec3{0.08, tbarY + 0.065, 0}, 0.016, 0.016, 10, true, true)
	b.metal.addCylinder(msplVec3{-0.075, tbarY + 0.015, 0}, msplVec3{-0.075, tbarY + 0.065, 0}, 0.008, 0.008, 8, true, true)
	b.metal.addCylinder(msplVec3{0.075, tbarY + 0.015, 0}, msplVec3{0.075, tbarY + 0.065, 0}, 0.008, 0.008, 8, true, true)

	// Twin independent halogen floodlight heads mounted at X = +-0.22.
	for idx, side := range []float64{-1, 1} {
		hx := side * 0.22
		headPivot := msplVec3{hx, tbarY + 0.155, 0}

		// Mounting stud & U-bracket cradle.
		b.metal.addCylinder(msplVec3{hx, tbarY + 0.015, 0}, msplVec3{hx, tbarY + 0.055, 0}, 0.012, 0.012, 10, true, true)
		b.darkHardware.addBox(msplVec3{hx, tbarY + 0.058, 0}, msplVec3{0.26, 0.012, 0.024})
		for _, bs := range []float64{-1, 1} {
			b.darkHardware.addBox(msplVec3{hx + bs*0.125, tbarY + 0.11, 0}, msplVec3{0.012, 0.11, 0.024})
			b.darkHardware.addCylinder(
				msplVec3{hx + bs*0.125, headPivot.y, 0},
				msplVec3{hx + bs*0.155, headPivot.y, 0},
				0.016, 0.014, 10, true, true,
			)
		}

		// Slight natural toe-out between left and right flood heads.
		yaw := side * (6.0 + rng.rangeF(0, 4.0))
		if idx == 1 {
			yaw = side * (6.0 + rng.rangeF(0, 4.0))
		}
		f := msplPitchYawFrame(headPivot, opts.Tilt, yaw)

		// Rectangular beveled die-cast halogen housing.
		b.housing.addBoxFrame(f, msplVec3{0, 0, -0.015}, msplVec3{0.23, 0.175, 0.13})
		// Deep rear cooling fins.
		for k := -3; k <= 3; k++ {
			b.housing.addBoxFrame(f, msplVec3{float64(k) * 0.03, 0, -0.095}, msplVec3{0.010, 0.15, 0.032})
		}
		// Front bezel frame & glowing recessed halogen glass.
		b.darkHardware.addBoxFrame(f, msplVec3{0, 0, 0.056}, msplVec3{0.24, 0.185, 0.018})
		b.lens.addBoxFrame(f, msplVec3{0, 0, 0.062}, msplVec3{0.20, 0.145, 0.010})
		// Linear halogen quartz bulb accent inside.
		b.lensAlt.addCylinder(f.point(-0.07, 0, 0.068), f.point(0.07, 0, 0.068), 0.008, 0.008, 8, true, true)

		// Protective steel wire grille across the front face.
		for gy := -2; gy <= 2; gy++ {
			yOff := float64(gy) * 0.032
			b.wire.addCylinder(f.point(-0.11, yOff, 0.076), f.point(0.11, yOff, 0.076), 0.0032, 0.0032, 6, true, true)
		}
		for gx := -2; gx <= 2; gx++ {
			xOff := float64(gx) * 0.048
			b.wire.addCylinder(f.point(xOff, -0.08, 0.079), f.point(xOff, 0.08, 0.079), 0.0032, 0.0032, 6, true, true)
		}

		if opts.Barndoors {
			b.addBarndoors(b.housing, b.metal, f, 0.066, 0.115, 0.11, 0.005, rng)
		}
		if opts.Lit {
			b.beam.addBeamCone(f, 0.082, 0.095, 0.28, 0.52, 20)
		}
	}

	// Heavy-duty black power cord coiled down from the crossbar.
	b.darkHardware.addTube([]msplVec3{
		{0.0, tbarY - 0.02, -0.02},
		{0.05, 1.15, -0.06},
		{-0.04, 0.72, -0.07},
		{0.05, 0.30, -0.09},
		{0.16, 0.014, -0.18},
		{0.26, 0.014, -0.10},
		{0.20, 0.014, 0.04},
	}, 0.008, 8)
}

// buildFollowSpot builds a long-barrel theater balcony follow-spot cannon on a wheeled tripod.
func (b *msplBuilder) buildFollowSpot(opts msplOptions, rng *msplRNG) {
	// Heavy castered 3-leg studio stand grounded at Y=0.
	legYaw := rng.rangeF(-0.1, 0.1)
	wheelR := 0.048
	for i := 0; i < 3; i++ {
		a := legYaw + float64(i)*(2.0*math.Pi/3.0)
		dx, dz := math.Cos(a), math.Sin(a)
		footX, footZ := dx*0.50, dz*0.50
		// Heavy leg strut from hub to caster fork.
		b.metal.addCylinder(msplVec3{dx * 0.04, 0.36, dz * 0.04}, msplVec3{footX, 0.11, footZ}, 0.026, 0.022, 12, true, true)
		// Caster fork & wheel grounded at Y=0.
		b.metal.addBox(msplVec3{footX, 0.085, footZ}, msplVec3{0.036, 0.055, 0.036})
		b.darkHardware.addCylinder(msplVec3{footX - 0.016, wheelR, footZ}, msplVec3{footX + 0.016, wheelR, footZ}, wheelR, wheelR, 14, true, true)
	}

	// Stout central column & heavy U-yoke.
	b.metal.addCylinder(msplVec3{0, 0.24, 0}, msplVec3{0, 1.26, 0}, 0.040, 0.034, 16, true, true)
	b.darkHardware.addCylinder(msplVec3{0, 0.32, 0}, msplVec3{0, 0.42, 0}, 0.058, 0.058, 16, true, true)
	b.addUYoke(0, 0, 1.26, 1.54, 0.22, 0.044, 0.018)

	// Long optical follow-spot cannon pivoted at (0, 1.54, 0).
	f := msplPitchYawFrame(msplVec3{0, 1.54, 0}, opts.Tilt, 0)

	// Rear lamp house (-0.54 .. -0.14).
	b.housing.addBoxFrame(f, msplVec3{0, 0, -0.34}, msplVec3{0.26, 0.26, 0.40})
	// Side cooling louver fins on rear lamp house.
	for _, side := range []float64{-1, 1} {
		for k := -2; k <= 2; k++ {
			b.darkHardware.addBoxFrame(f, msplVec3{side * 0.134, float64(k) * 0.038, -0.36}, msplVec3{0.010, 0.016, 0.26})
		}
	}
	// Rear operator grab handles (left & right).
	for _, side := range []float64{-1, 1} {
		b.metal.addTube([]msplVec3{
			f.point(side*0.13, 0.06, -0.44),
			f.point(side*0.19, 0.06, -0.46),
			f.point(side*0.19, -0.06, -0.46),
			f.point(side*0.13, -0.06, -0.44),
		}, 0.010, 8)
	}

	// Mid gate box (-0.14 .. +0.16) with 3 vertical iris/chopper/dimmer control levers on top.
	b.housing.addBoxFrame(f, msplVec3{0, 0, 0.01}, msplVec3{0.23, 0.23, 0.30})
	for idx, lz := range []float64{-0.07, 0.01, 0.09} {
		lx := -0.045 + float64(idx)*0.045
		b.darkHardware.addBoxFrame(f, msplVec3{lx, 0.118, lz}, msplVec3{0.022, 0.010, 0.055})
		b.metal.addCylinder(f.point(lx, 0.118, lz), f.point(lx, 0.225, lz), 0.007, 0.007, 8, true, true)
		b.darkHardware.addSphere(f.point(lx, 0.235, lz), 0.016, 8, 10)
	}

	// Stepped focusing lens barrel (+0.16 .. +0.62).
	b.housing.addCylinder(f.point(0, 0, 0.15), f.point(0, 0, 0.44), 0.115, 0.105, 22, true, true)
	b.metal.addCylinder(f.point(0, 0, 0.43), f.point(0, 0, 0.56), 0.096, 0.096, 22, true, true)
	b.housing.addCylinder(f.point(0, 0, 0.55), f.point(0, 0, 0.64), 0.106, 0.106, 22, true, true)

	// Color-gel magazine ("boomerang") carousel mounted on the front snout.
	b.darkHardware.addBoxFrame(f, msplVec3{0.115, 0.0, 0.59}, msplVec3{0.09, 0.22, 0.075})
	for k := 0; k < 4; k++ {
		gy := -0.075 + float64(k)*0.05
		b.lensAlt.addBoxFrame(f, msplVec3{0.165, gy, 0.59}, msplVec3{0.016, 0.036, 0.058})
	}

	// Glowing objective lens & front wire guard ring.
	b.lens.addFresnelLens(f, 0.625, 0.092, 0.024, 3, 22)
	b.wire.addCylinder(f.point(-0.09, 0, 0.655), f.point(0.09, 0, 0.655), 0.003, 0.003, 6, true, true)
	b.wire.addCylinder(f.point(0, -0.09, 0.655), f.point(0, 0.09, 0.655), 0.003, 0.003, 6, true, true)

	if opts.Barndoors {
		b.addBarndoors(b.housing, b.metal, f, 0.645, 0.105, 0.15, 0.005, rng)
	}
	if opts.Lit {
		b.beam.addBeamCone(f, 0.655, 0.090, 0.22, 0.85, 22)
	}
}

// buildParCan builds a concert stage truss-mounted array of 4 angled aluminum PAR-64 stage cans.
func (b *msplBuilder) buildParCan(opts msplOptions, rng *msplRNG) {
	// Twin grounded tripod lighting towers at X = +-1.15m.
	towerX := 1.15
	trussBotY := 2.02
	trussTopY := 2.22
	b.addTripod(-towerX, 0, 0.44, 0.54, trussBotY, 0.024, 0.2)
	b.addTripod(towerX, 0, 0.44, 0.54, trussBotY, 0.024, -0.2)

	// Horizontal triangular aluminum concert lighting truss spanning [-1.25, +1.25].
	span := 1.25
	chordR := 0.018
	cTop := [2]msplVec3{{-span, trussTopY, 0}, {span, trussTopY, 0}}
	cFront := [2]msplVec3{{-span, trussBotY, 0.10}, {span, trussBotY, 0.10}}
	cBack := [2]msplVec3{{-span, trussBotY, -0.10}, {span, trussBotY, -0.10}}
	b.metal.addCylinder(cTop[0], cTop[1], chordR, chordR, 12, true, true)
	b.metal.addCylinder(cFront[0], cFront[1], chordR, chordR, 12, true, true)
	b.metal.addCylinder(cBack[0], cBack[1], chordR, chordR, 12, true, true)

	// Zigzag diagonal truss lacing struts.
	bays := 10
	for i := 0; i < bays; i++ {
		x0 := -span + (2.0*span)*float64(i)/float64(bays)
		x1 := -span + (2.0*span)*float64(i+1)/float64(bays)
		// End vertical rings
		b.metal.addCylinder(msplVec3{x0, trussBotY, -0.10}, msplVec3{x0, trussBotY, 0.10}, 0.009, 0.009, 8, true, true)
		// Front & back diagonal lacing
		if i%2 == 0 {
			b.metal.addCylinder(msplVec3{x0, trussBotY, 0.10}, msplVec3{x1, trussTopY, 0}, 0.009, 0.009, 8, true, true)
			b.metal.addCylinder(msplVec3{x0, trussBotY, -0.10}, msplVec3{x1, trussTopY, 0}, 0.009, 0.009, 8, true, true)
		} else {
			b.metal.addCylinder(msplVec3{x0, trussTopY, 0}, msplVec3{x1, trussBotY, 0.10}, 0.009, 0.009, 8, true, true)
			b.metal.addCylinder(msplVec3{x0, trussTopY, 0}, msplVec3{x1, trussBotY, -0.10}, 0.009, 0.009, 8, true, true)
		}
	}
	b.metal.addCylinder(msplVec3{span, trussBotY, -0.10}, msplVec3{span, trussBotY, 0.10}, 0.009, 0.009, 8, true, true)

	// Power distribution trunk cable along top chord.
	b.darkHardware.addTube([]msplVec3{
		{-span, trussTopY + 0.02, -0.01},
		{0, trussTopY + 0.02, -0.01},
		{span, trussTopY + 0.02, -0.01},
		{towerX + 0.04, 1.20, -0.04},
		{towerX + 0.08, 0.40, -0.06},
		{towerX + 0.18, 0.012, -0.14},
	}, 0.009, 8)

	// 4 angled PAR-64 stage cans hung beneath the front lower truss chord.
	canXs := [4]float64{-0.82, -0.28, 0.28, 0.82}
	canYaws := [4]float64{-14.0, -5.0, 5.0, 14.0}
	for i, cx := range canXs {
		// C-clamp around lower front truss chord & hanging yoke.
		b.darkHardware.addBox(msplVec3{cx, trussBotY, 0.10}, msplVec3{0.042, 0.055, 0.055})
		canPivot := msplVec3{cx, trussBotY - 0.17, 0.10}
		b.metal.addBox(msplVec3{cx, trussBotY - 0.055, 0.10}, msplVec3{0.25, 0.014, 0.028})
		for _, side := range []float64{-1, 1} {
			b.metal.addBox(msplVec3{cx + side*0.12, trussBotY - 0.115, 0.10}, msplVec3{0.014, 0.13, 0.028})
			b.darkHardware.addCylinder(
				msplVec3{cx + side*0.115, canPivot.y, 0.10},
				msplVec3{cx + side*0.148, canPivot.y, 0.10},
				0.016, 0.014, 10, true, true,
			)
		}

		// Angled PAR-64 barrel.
		yaw := canYaws[i] + rng.rangeF(-2.5, 2.5)
		f := msplPitchYawFrame(canPivot, opts.Tilt, yaw)
		canR := 0.105

		// Long spun-aluminum PAR-64 cylinder + tapered rear cap.
		b.housing.addCylinder(f.point(0, 0, -0.17), f.point(0, 0, 0.17), canR, canR, 20, true, true)
		b.housing.addCylinder(f.point(0, 0, -0.23), f.point(0, 0, -0.17), canR*0.62, canR, 20, true, false)
		b.darkHardware.addCylinder(f.point(0, 0, -0.255), f.point(0, 0, -0.228), canR*0.42, canR*0.46, 12, true, true)

		// Front gel frame holder & clips.
		b.metal.addCylinder(f.point(0, 0, 0.165), f.point(0, 0, 0.185), canR*1.06, canR*1.06, 20, true, true)
		b.wire.addBoxFrame(f, msplVec3{0, canR * 1.07, 0.182}, msplVec3{0.045, 0.018, 0.022})

		// Alternate colored gel lenses between warm lens and accent gel slot.
		if i%2 == 0 {
			b.lens.addFresnelLens(f, 0.172, canR*0.92, 0.016, 3, 20)
		} else {
			b.lensAlt.addFresnelLens(f, 0.172, canR*0.92, 0.016, 3, 20)
		}

		// Power pigtail looping from rear cap up to the truss.
		b.darkHardware.addTube([]msplVec3{
			f.point(0, 0, -0.25),
			msplVec3{cx, trussBotY - 0.12, -0.12},
			msplVec3{cx, trussTopY, -0.02},
		}, 0.006, 6)

		if opts.Barndoors {
			b.addBarndoors(b.housing, b.metal, f, 0.186, canR*1.04, 0.13, 0.005, rng)
		}
		if opts.Lit {
			b.beam.addBeamCone(f, 0.192, canR*0.88, canR*1.95, 0.56, 20)
		}
	}
}

type msplMaterialSet struct {
	housing      scenemodel.Material
	metal        scenemodel.Material
	darkHardware scenemodel.Material
	wire         scenemodel.Material
	lens         scenemodel.Material
	lensAlt      scenemodel.Material
	beam         scenemodel.Material
}

func msplHousingFinish(colorName string) (math3d.Vec4, float32, float32) {
	switch colorName {
	case "silver":
		return math3d.Vec4{X: 0.66, Y: 0.68, Z: 0.71, W: 1}, 0.30, 0.82
	case "yellow":
		return math3d.Vec4{X: 0.86, Y: 0.64, Z: 0.04, W: 1}, 0.38, 0.14
	case "olive":
		return math3d.Vec4{X: 0.20, Y: 0.24, Z: 0.15, W: 1}, 0.68, 0.18
	case "chrome":
		return math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.87, W: 1}, 0.14, 0.95
	default: // black
		return math3d.Vec4{X: 0.055, Y: 0.058, Z: 0.064, W: 1}, 0.58, 0.22
	}
}

func msplMakeMaterials(preset, colorName string, lit bool) msplMaterialSet {
	hCol, hRough, hMetal := msplHousingFinish(colorName)

	// Lens and beam color palette per style.
	var lensBase math3d.Vec4
	var lensEmissive math3d.Vec3
	var altBase math3d.Vec4
	var altEmissive math3d.Vec3
	var beamCol math3d.Vec4
	var beamEmissive math3d.Vec3

	switch preset {
	case "movinghead":
		lensBase = math3d.Vec4{X: 0.72, Y: 0.90, Z: 1.0, W: 1}
		lensEmissive = math3d.Vec3{X: 1.4, Y: 2.2, Z: 3.4}
		altBase = math3d.Vec4{X: 0.12, Y: 0.78, Z: 0.96, W: 1}
		altEmissive = math3d.Vec3{X: 0.18, Y: 1.2, Z: 1.8}
		beamCol = math3d.Vec4{X: 0.55, Y: 0.82, Z: 1.0, W: 0.16}
		beamEmissive = math3d.Vec3{X: 0.35, Y: 0.62, Z: 0.95}
	case "searchlight":
		lensBase = math3d.Vec4{X: 0.92, Y: 0.96, Z: 1.0, W: 1}
		lensEmissive = math3d.Vec3{X: 2.6, Y: 2.8, Z: 3.2}
		altBase = math3d.Vec4{X: 0.75, Y: 0.78, Z: 0.80, W: 1}
		altEmissive = math3d.Vec3{X: 0.2, Y: 0.22, Z: 0.25}
		beamCol = math3d.Vec4{X: 0.88, Y: 0.94, Z: 1.0, W: 0.15}
		beamEmissive = math3d.Vec3{X: 0.55, Y: 0.62, Z: 0.75}
	case "parcan":
		lensBase = math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.24, W: 1}
		lensEmissive = math3d.Vec3{X: 2.8, Y: 1.6, Z: 0.35}
		altBase = math3d.Vec4{X: 0.86, Y: 0.18, Z: 0.68, W: 1}
		altEmissive = math3d.Vec3{X: 2.2, Y: 0.32, Z: 1.6}
		beamCol = math3d.Vec4{X: 1.0, Y: 0.76, Z: 0.45, W: 0.14}
		beamEmissive = math3d.Vec3{X: 0.65, Y: 0.42, Z: 0.24}
	case "followspot":
		lensBase = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.88, W: 1}
		lensEmissive = math3d.Vec3{X: 2.8, Y: 2.6, Z: 2.1}
		altBase = math3d.Vec4{X: 0.82, Y: 0.22, Z: 0.28, W: 1}
		altEmissive = math3d.Vec3{X: 0.45, Y: 0.10, Z: 0.12}
		beamCol = math3d.Vec4{X: 1.0, Y: 0.95, Z: 0.84, W: 0.15}
		beamEmissive = math3d.Vec3{X: 0.62, Y: 0.56, Z: 0.42}
	default: // studio, worklight
		lensBase = math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.72, W: 1}
		lensEmissive = math3d.Vec3{X: 3.0, Y: 2.3, Z: 1.4}
		altBase = math3d.Vec4{X: 0.95, Y: 0.35, Z: 0.10, W: 1}
		altEmissive = math3d.Vec3{X: 1.2, Y: 0.35, Z: 0.08}
		beamCol = math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.72, W: 0.15}
		beamEmissive = math3d.Vec3{X: 0.65, Y: 0.52, Z: 0.32}
	}

	if !lit {
		lensBase = math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.16, W: 1}
		lensEmissive = math3d.Vec3{}
		altEmissive = math3d.Vec3{}
		beamEmissive = math3d.Vec3{}
	}

	return msplMaterialSet{
		housing: scenemodel.Material{
			Name:      "spotlight_housing_" + colorName,
			BaseColor: hCol,
			Roughness: hRough,
			Metallic:  hMetal,
		},
		metal: scenemodel.Material{
			Name:      "spotlight_chrome_metal",
			BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1},
			Roughness: 0.24,
			Metallic:  0.88,
		},
		darkHardware: scenemodel.Material{
			Name:      "spotlight_rubber_hardware",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.085, Z: 0.09, W: 1},
			Roughness: 0.78,
			Metallic:  0.08,
		},
		wire: scenemodel.Material{
			Name:      "spotlight_wire_cage",
			BaseColor: math3d.Vec4{X: 0.56, Y: 0.58, Z: 0.62, W: 1},
			Roughness: 0.34,
			Metallic:  0.80,
		},
		lens: scenemodel.Material{
			Name:      "spotlight_lens",
			BaseColor: lensBase,
			Roughness: 0.10,
			Metallic:  0.08,
			Emissive:  lensEmissive,
		},
		lensAlt: scenemodel.Material{
			Name:      "spotlight_accent_gel",
			BaseColor: altBase,
			Roughness: 0.16,
			Metallic:  0.06,
			Emissive:  altEmissive,
		},
		beam: scenemodel.Material{
			Name:        "spotlight_beam_cone",
			BaseColor:   beamCol,
			Roughness:   0.92,
			Metallic:    0.0,
			Emissive:    beamEmissive,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
	}
}

// msplBuildScene constructs the multi-material procedural spotlight scene grounded at Y=0.
func msplBuildScene(opts msplOptions) (*scenemodel.Built, msplReport, error) {
	if !msplValidPreset(opts.Preset) {
		return nil, msplReport{}, fmt.Errorf("gen mesh spotlight: invalid style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, msplReport{}, fmt.Errorf("gen mesh spotlight: invalid scale %v", opts.Scale)
	}
	if math.IsNaN(opts.Tilt) || math.IsInf(opts.Tilt, 0) || opts.Tilt < msplMinTilt || opts.Tilt > msplMaxTilt {
		return nil, msplReport{}, fmt.Errorf("gen mesh spotlight: invalid tilt %v", opts.Tilt)
	}

	colorName := opts.Color
	if colorName == "" {
		colorName = msplPresetDefaultColor(opts.Preset)
	}
	if !msplValidColor(colorName) {
		return nil, msplReport{}, fmt.Errorf("gen mesh spotlight: invalid color %q", colorName)
	}

	rng := msplNewRNG(opts.Seed)
	b := msplNewBuilder()

	switch opts.Preset {
	case "studio":
		b.buildStudio(opts, rng)
	case "movinghead":
		b.buildMovingHead(opts, rng)
	case "searchlight":
		b.buildSearchlight(opts, rng)
	case "worklight":
		b.buildWorklight(opts, rng)
	case "followspot":
		b.buildFollowSpot(opts, rng)
	case "parcan":
		b.buildParCan(opts, rng)
	}

	// Ground mesh cleanly on Y=0 (based on solid structural submeshes, excluding the volumetric beam cone) and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range []*msplSubmesh{b.housing, b.metal, b.darkHardware, b.wire, b.lens, b.lensAlt} {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sc := float32(opts.Scale)
	yShift := float32(-minY)
	for _, sub := range b.allSubmeshes() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: p.X * sc,
				Y: (p.Y + yShift) * sc,
				Z: p.Z * sc,
			}
		}
	}

	mats := msplMakeMaterials(opts.Preset, colorName, opts.Lit)
	type msplPartEntry struct {
		sub *msplSubmesh
		mat scenemodel.Material
	}
	entries := []msplPartEntry{
		{b.housing, mats.housing},
		{b.metal, mats.metal},
		{b.darkHardware, mats.darkHardware},
		{b.wire, mats.wire},
		{b.lens, mats.lens},
		{b.lensAlt, mats.lensAlt},
		{b.beam, mats.beam},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spotlight")
	if err := root.AddChild(node); err != nil {
		return nil, msplReport{}, fmt.Errorf("gen mesh spotlight: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spotlight": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spotlight",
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

	rep := msplReport{
		Preset:    opts.Preset,
		Color:     colorName,
		Scale:     opts.Scale,
		Tilt:      opts.Tilt,
		Lit:       opts.Lit,
		Barndoors: opts.Barndoors,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msplCleanVec3(bMin),
		BoundsMax: msplCleanVec3(bMax),
	}
	return built, rep, nil
}

func msplCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = math.Round(v[i]*10000) / 10000
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func msplWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshspotlight-*.tmp")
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
	return os.Rename(tmpName, path)
}

func msplWriteGLB(outPath string, opts msplOptions) (msplReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msplReport{}, errors.New("gen mesh spotlight: output path is required")
	}
	built, rep, err := msplBuildScene(opts)
	if err != nil {
		return msplReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msplReport{}, fmt.Errorf("gen mesh spotlight: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msplReport{}, fmt.Errorf("gen mesh spotlight: mkdir: %w", err)
	}
	if err := msplWriteFileAtomic(outPath, glbBytes); err != nil {
		return msplReport{}, fmt.Errorf("gen mesh spotlight: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}
