package meshda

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
	mdrtDefaultPreset   = "cabinet"
	mdrtDefaultWood     = "oak"
	mdrtDefaultScale    = 1.0
	mdrtDefaultDarts    = 3
	mdrtDefaultDoors    = 125.0
	mdrtDefaultSurround = true
	mdrtDefaultSeed     = int64(1)

	mdrtMinScale = 0.1
	mdrtMaxScale = 20.0
	mdrtMinDarts = 0
	mdrtMaxDarts = 9
	mdrtMinDoors = 0.0
	mdrtMaxDoors = 170.0
)

var MeshdartboardCommand = &clikit.Command{
	Name:    "meshdartboard",
	Summary: "Generate procedural pub dartboard cabinet, tournament bristle board, electronic arcade dart machine, and stuck darts GLBs",
	Define:  mdrtDefine,
}

type mdrtOptions struct {
	Preset   string
	Scale    float64
	Darts    int
	Doors    float64
	Surround bool
	Wood     string
	Seed     int64
}

type mdrtReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Wood      string     `json:"wood"`
	Scale     float64    `json:"scale"`
	Darts     int        `json:"darts"`
	Doors     float64    `json:"doors"`
	Surround  bool       `json:"surround"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdrtResult struct {
	clikit.Result
	mdrtReport
}

func mdrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		darts    int
		doors    float64
		surround bool
		wood     string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mdrtDefaultPreset, "dartboard `style`: cabinet, tournament, electronic, pubwall, target, or stand")
	fs.Float64Var(&scale, "scale", mdrtDefaultScale, "uniform model `scale` factor (0.1..20.0)")
	fs.IntVar(&darts, "darts", mdrtDefaultDarts, "number of `darts` embedded in the board (0..9)")
	fs.Float64Var(&doors, "doors", mdrtDefaultDoors, "cabinet door open `angle` in degrees (0..170)")
	fs.BoolVar(&surround, "surround", mdrtDefaultSurround, "include foam catch ring and LED halo surround")
	fs.StringVar(&wood, "wood", mdrtDefaultWood, "cabinet and frame `wood` finish: oak, walnut, mahogany, or painted")
	fs.Int64Var(&seed, "seed", mdrtDefaultSeed, "deterministic PRNG `seed` for dart placement and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dartboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dartboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cabinet", "tournament", "electronic", "pubwall", "target", "stand":
		default:
			return clikit.Usagef("-style must be cabinet, tournament, electronic, pubwall, target, or stand, got %q", preset)
		}

		wood = strings.ToLower(strings.TrimSpace(wood))
		switch wood {
		case "oak", "walnut", "mahogany", "painted":
		default:
			return clikit.Usagef("-wood must be oak, walnut, mahogany, or painted, got %q", wood)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mdrtMinScale || scale > mdrtMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mdrtMinScale, mdrtMaxScale, scale)
		}
		if darts < mdrtMinDarts || darts > mdrtMaxDarts {
			return clikit.Usagef("-darts must be in [%d, %d], got %d", mdrtMinDarts, mdrtMaxDarts, darts)
		}
		if math.IsNaN(doors) || math.IsInf(doors, 0) || doors < mdrtMinDoors || doors > mdrtMaxDoors {
			return clikit.Usagef("-doors must be finite and in [%.0f, %.0f], got %v", mdrtMinDoors, mdrtMaxDoors, doors)
		}

		opts := mdrtOptions{
			Preset:   preset,
			Scale:    scale,
			Darts:    darts,
			Doors:    doors,
			Surround: surround,
			Wood:     wood,
			Seed:     seed,
		}

		rep, err := mdrtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdartboard"},
			mdrtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, wood=%s, darts=%d, doors=%.0f, surround=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Wood, rep.Darts, rep.Doors, rep.Surround, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mdrtVec3 is a 64-bit 3D vector for deterministic mesh construction.
type mdrtVec3 struct {
	x, y, z float64
}

func mdrtAdd(a, b mdrtVec3) mdrtVec3           { return mdrtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mdrtSub(a, b mdrtVec3) mdrtVec3           { return mdrtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mdrtScale(a mdrtVec3, s float64) mdrtVec3 { return mdrtVec3{a.x * s, a.y * s, a.z * s} }

func mdrtCross(a, b mdrtVec3) mdrtVec3 {
	return mdrtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdrtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdrtUnit(a mdrtVec3) mdrtVec3 {
	nx, ny, nz := mdrtNormalize3(a.x, a.y, a.z)
	return mdrtVec3{nx, ny, nz}
}

func mdrtOrthoBasis(axis mdrtVec3) (mdrtVec3, mdrtVec3, mdrtVec3) {
	w := mdrtUnit(axis)
	ref := mdrtVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdrtVec3{1, 0, 0}
	}
	u := mdrtUnit(mdrtCross(ref, w))
	v := mdrtUnit(mdrtCross(w, u))
	return u, v, w
}

// mdrtRNG is a deterministic splitmix64 PRNG.
type mdrtRNG struct {
	state uint64
}

func mdrtNewRNG(seed int64) *mdrtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdrtRNG{state: s}
}

func (r *mdrtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrtRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mdrtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// mdrtSubmesh accumulates indexed triangles with unit normals and UVs.
type mdrtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdrtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdrtNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdrtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdrtSubmesh) addQuad(a, b, c, d, n mdrtVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mdrtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	mdrtAddOrientedBox(m, mdrtVec3{cx, cy, cz},
		mdrtVec3{1, 0, 0}, mdrtVec3{0, 1, 0}, mdrtVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5)
}

func mdrtAddOrientedBox(m *mdrtSubmesh, center, rx, ry, rz mdrtVec3, hx, hy, hz float64) {
	vx := mdrtScale(rx, hx)
	vy := mdrtScale(ry, hy)
	vz := mdrtScale(rz, hz)

	p := func(sx, sy, sz float64) mdrtVec3 {
		return mdrtAdd(center, mdrtAdd(mdrtScale(vx, sx), mdrtAdd(mdrtScale(vy, sy), mdrtScale(vz, sz))))
	}

	// +Z front
	m.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), rz, 0, 0, 1, 1)
	// -Z back
	m.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), mdrtScale(rz, -1), 0, 0, 1, 1)
	// +X right
	m.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), rx, 0, 0, 1, 1)
	// -X left
	m.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), mdrtScale(rx, -1), 0, 0, 1, 1)
	// +Y top
	m.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1), ry, 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), mdrtScale(ry, -1), 0, 0, 1, 1)
}

func mdrtAddCylinder(m *mdrtSubmesh, a, b mdrtVec3, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mdrtSub(b, a)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	u, v, w := mdrtOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mdrtAdd(mdrtScale(u, ca), mdrtScale(v, sa))
		n := mdrtUnit(mdrtAdd(radial, mdrtScale(w, slope)))

		p0 := mdrtAdd(a, mdrtScale(radial, r0))
		p1 := mdrtAdd(b, mdrtScale(radial, r1))
		m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, t, 0)
		m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addTri(i0, i2, i3)
		m.addTri(i0, i3, i1)
	}

	if capA && r0 > 1e-7 {
		nA := mdrtScale(w, -1)
		cIdx := m.addVertex(a.x, a.y, a.z, nA.x, nA.y, nA.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mdrtAdd(a, mdrtScale(mdrtAdd(mdrtScale(u, ca), mdrtScale(v, sa)), r0))
			m.addVertex(p.x, p.y, p.z, nA.x, nA.y, nA.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}

	if capB && r1 > 1e-7 {
		cIdx := m.addVertex(b.x, b.y, b.z, w.x, w.y, w.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mdrtAdd(b, mdrtScale(mdrtAdd(mdrtScale(u, ca), mdrtScale(v, sa)), r1))
			m.addVertex(p.x, p.y, p.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func mdrtAddTorusXY(m *mdrtSubmesh, cx, cy, cz, majorR, tubeR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	stride := minorSegs + 1
	baseIdx := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + tubeR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + tubeR*sp
			nx := cp * ct
			ny := cp * st
			nz := sp
			m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i*stride+j)
			b := baseIdx + uint32((i+1)*stride+j)
			c := baseIdx + uint32((i+1)*stride+j+1)
			d := baseIdx + uint32(i*stride+j+1)
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

// mdrtAddRingSectorXY adds a front-facing (+Z) annular wedge with subtle relief at zFront.
func mdrtAddRingSectorXY(m *mdrtSubmesh, cx, cy, zBack, zFront, rInner, rOuter, ang0, ang1 float64, arcSegs int) {
	if arcSegs < 1 {
		arcSegs = 1
	}
	for i := 0; i < arcSegs; i++ {
		t0 := float64(i) / float64(arcSegs)
		t1 := float64(i+1) / float64(arcSegs)
		a0 := ang0 + (ang1-ang0)*t0
		a1 := ang0 + (ang1-ang0)*t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pIn0 := mdrtVec3{cx + rInner*c0, cy + rInner*s0, zFront}
		pOut0 := mdrtVec3{cx + rOuter*c0, cy + rOuter*s0, zFront}
		pOut1 := mdrtVec3{cx + rOuter*c1, cy + rOuter*s1, zFront}
		pIn1 := mdrtVec3{cx + rInner*c1, cy + rInner*s1, zFront}

		// Front face (+Z)
		m.addQuad(pIn0, pOut0, pOut1, pIn1, mdrtVec3{0, 0, 1}, t0, 0, t1, 1)

		// Outer rim wall if thick
		if zFront-zBack > 1e-5 {
			bOut0 := mdrtVec3{cx + rOuter*c0, cy + rOuter*s0, zBack}
			bOut1 := mdrtVec3{cx + rOuter*c1, cy + rOuter*s1, zBack}
			nOut := mdrtUnit(mdrtVec3{c0 + c1, s0 + s1, 0})
			m.addQuad(pOut0, bOut0, bOut1, pOut1, nOut, t1, 0, t0, 1)
		}
	}
}

// mdrtMats holds all semantic material submeshes for the dartboard scene.
type mdrtMats struct {
	sisalBlack  *mdrtSubmesh
	sisalCream  *mdrtSubmesh
	sisalRed    *mdrtSubmesh
	sisalGreen  *mdrtSubmesh
	wireSteel   *mdrtSubmesh
	brass       *mdrtSubmesh
	wood        *mdrtSubmesh
	chalkboard  *mdrtSubmesh
	foamDark    *mdrtSubmesh
	accent      *mdrtSubmesh
	ledEmissive *mdrtSubmesh
}

func mdrtNewMats() *mdrtMats {
	return &mdrtMats{
		sisalBlack:  &mdrtSubmesh{},
		sisalCream:  &mdrtSubmesh{},
		sisalRed:    &mdrtSubmesh{},
		sisalGreen:  &mdrtSubmesh{},
		wireSteel:   &mdrtSubmesh{},
		brass:       &mdrtSubmesh{},
		wood:        &mdrtSubmesh{},
		chalkboard:  &mdrtSubmesh{},
		foamDark:    &mdrtSubmesh{},
		accent:      &mdrtSubmesh{},
		ledEmissive: &mdrtSubmesh{},
	}
}

func mdrtWoodMaterial(wood string) scenemodel.Material {
	switch wood {
	case "walnut":
		return scenemodel.Material{
			Name:      "wood_walnut",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.14, Z: 0.08, W: 1},
			Roughness: 0.44,
			Metallic:  0.02,
		}
	case "mahogany":
		return scenemodel.Material{
			Name:      "wood_mahogany",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.11, Z: 0.07, W: 1},
			Roughness: 0.38,
			Metallic:  0.03,
		}
	case "painted":
		return scenemodel.Material{
			Name:      "wood_painted",
			BaseColor: math3d.Vec4{X: 0.14, Y: 0.21, Z: 0.19, W: 1},
			Roughness: 0.48,
			Metallic:  0.04,
		}
	default: // oak
		return scenemodel.Material{
			Name:      "wood_oak",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.32, Z: 0.17, W: 1},
			Roughness: 0.50,
			Metallic:  0.02,
		}
	}
}

// mdrtAddBristleBoard constructs a regulation 20-sector sisal bristle dartboard centered at (cx, cy) with back at zBack.
// Returns the Z coordinate of the front playing face.
func mdrtAddBristleBoard(mats *mdrtMats, cx, cy, zBack float64) float64 {
	const (
		boardR      = 0.225
		boardDepth  = 0.038
		rInnerBull  = 0.007
		rOuterBull  = 0.017
		rTrebleIn   = 0.097
		rTrebleOut  = 0.107
		rDoubleIn   = 0.160
		rDoubleOut  = 0.170
		rNumberRing = 0.198
	)
	zFace := zBack + boardDepth

	// Solid black sisal backing drum.
	mdrtAddCylinder(mats.sisalBlack,
		mdrtVec3{cx, cy, zBack},
		mdrtVec3{cx, cy, zFace},
		boardR, boardR, 40, true, true)

	// Metallic steel retention band around outer circumference.
	mdrtAddCylinder(mats.wireSteel,
		mdrtVec3{cx, cy, zBack + 0.004},
		mdrtVec3{cx, cy, zFace - 0.003},
		boardR+0.002, boardR+0.002, 40, false, false)

	// 20 radial sectors; sector 0 (20-bed) centered at +Y (pi/2).
	zBed := zFace + 0.0012
	sectorStep := 2 * math.Pi / 20.0
	for i := 0; i < 20; i++ {
		aCenter := math.Pi*0.5 - float64(i)*sectorStep
		a0 := aCenter - sectorStep*0.5
		a1 := aCenter + sectorStep*0.5

		singleMat := mats.sisalBlack
		ringMat := mats.sisalRed
		if i%2 == 1 {
			singleMat = mats.sisalCream
			ringMat = mats.sisalGreen
		}

		mdrtAddRingSectorXY(singleMat, cx, cy, zFace, zBed, rOuterBull, rTrebleIn, a0, a1, 2)
		mdrtAddRingSectorXY(ringMat, cx, cy, zFace, zBed+0.0003, rTrebleIn, rTrebleOut, a0, a1, 2)
		mdrtAddRingSectorXY(singleMat, cx, cy, zFace, zBed, rTrebleOut, rDoubleIn, a0, a1, 2)
		mdrtAddRingSectorXY(ringMat, cx, cy, zFace, zBed+0.0003, rDoubleIn, rDoubleOut, a0, a1, 2)
	}

	// Outer bull (green) and inner bullseye (red).
	mdrtAddRingSectorXY(mats.sisalGreen, cx, cy, zFace, zBed+0.0005, rInnerBull, rOuterBull, 0, 2*math.Pi, 24)
	mdrtAddCylinder(mats.sisalRed,
		mdrtVec3{cx, cy, zFace},
		mdrtVec3{cx, cy, zBed + 0.0009},
		rInnerBull, rInnerBull, 16, false, true)

	// Steel wire spider: 6 concentric rings + 20 radial divider wires.
	zWire := zBed + 0.0016
	wireR := 0.0011
	for _, rr := range []float64{rInnerBull, rOuterBull, rTrebleIn, rTrebleOut, rDoubleIn, rDoubleOut} {
		segs := 40
		if rr < 0.025 {
			segs = 20
		}
		mdrtAddTorusXY(mats.wireSteel, cx, cy, zWire, rr, wireR, segs, 6)
	}
	for i := 0; i < 20; i++ {
		ang := math.Pi*0.5 - (float64(i)+0.5)*sectorStep
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mdrtVec3{cx + rOuterBull*ca, cy + rOuterBull*sa, zWire}
		p1 := mdrtVec3{cx + rDoubleOut*ca, cy + rDoubleOut*sa, zWire}
		mdrtAddCylinder(mats.wireSteel, p0, p1, wireR, wireR, 5, false, false)
	}

	// Outer number wire ring with 4 mounting clips and 20 raised number lugs.
	zNum := zFace + 0.007
	mdrtAddTorusXY(mats.wireSteel, cx, cy, zNum, rNumberRing, 0.0018, 40, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mdrtVec3{cx + (rNumberRing-0.004)*ca, cy + (rNumberRing-0.004)*sa, zFace}
		p1 := mdrtVec3{cx + (rNumberRing+0.004)*ca, cy + (rNumberRing+0.004)*sa, zNum + 0.002}
		mdrtAddCylinder(mats.wireSteel, p0, p1, 0.0022, 0.0022, 6, false, true)
	}
	for i := 0; i < 20; i++ {
		ang := math.Pi*0.5 - float64(i)*sectorStep
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + rNumberRing*ca
		py := cy + rNumberRing*sa
		mats.sisalCream.addBox(px, py, zNum+0.002, 0.011, 0.014, 0.0025)
	}

	return zBed
}

// mdrtAddTargetBoard constructs a vintage concentric cork/archery bullseye dartboard with hardwood frame.
func mdrtAddTargetBoard(mats *mdrtMats, cx, cy, zBack float64) float64 {
	const (
		boardR     = 0.235
		boardDepth = 0.036
	)
	zFace := zBack + boardDepth

	// Cork/sisal backing drum.
	mdrtAddCylinder(mats.sisalCream,
		mdrtVec3{cx, cy, zBack},
		mdrtVec3{cx, cy, zFace},
		boardR, boardR, 36, true, true)

	// Concentric vintage target rings.
	zRing := zFace + 0.0014
	rings := []struct {
		rIn  float64
		rOut float64
		sub  *mdrtSubmesh
	}{
		{0.022, 0.058, mats.sisalRed},
		{0.058, 0.098, mats.accent},
		{0.098, 0.142, mats.sisalCream},
		{0.142, 0.184, mats.sisalBlack},
		{0.184, 0.215, mats.sisalCream},
	}
	for _, rg := range rings {
		mdrtAddRingSectorXY(rg.sub, cx, cy, zFace, zRing, rg.rIn, rg.rOut, 0, 2*math.Pi, 32)
		mdrtAddTorusXY(mats.wireSteel, cx, cy, zRing+0.0012, rg.rOut, 0.0012, 32, 6)
	}
	// Gold brass bullseye center.
	mdrtAddCylinder(mats.brass,
		mdrtVec3{cx, cy, zFace},
		mdrtVec3{cx, cy, zRing + 0.0015},
		0.022, 0.022, 20, false, true)
	mdrtAddTorusXY(mats.wireSteel, cx, cy, zRing+0.0016, 0.022, 0.0012, 20, 6)

	// Turned octagonal hardwood frame around the target.
	frameR := boardR + 0.036
	mdrtAddTorusXY(mats.wood, cx, cy, zBack+boardDepth*0.55, frameR-0.012, 0.026, 24, 10)
	// Four brass corner accent brackets & top hanging ring.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := cx + (frameR-0.006)*ca
		py := cy + (frameR-0.006)*sa
		mats.brass.addBox(px, py, zFace+0.006, 0.026, 0.026, 0.012)
	}
	mdrtAddTorusXY(mats.brass, cx, cy+frameR+0.018, zBack+boardDepth*0.5, 0.018, 0.004, 16, 6)

	return zRing
}

// mdrtAddSurround adds a matte foam catch ring and a 360-degree LED halo light ring.
func mdrtAddSurround(mats *mdrtMats, cx, cy, zBack float64, withLED bool) {
	const (
		innerR = 0.224
		outerR = 0.340
		depth  = 0.044
	)
	// Matte foam catch ring built as a thick annular ring with beveled front.
	mdrtAddRingSectorXY(mats.foamDark, cx, cy, zBack, zBack+depth, innerR, outerR, 0, 2*math.Pi, 40)
	mdrtAddTorusXY(mats.foamDark, cx, cy, zBack+depth*0.5, (innerR+outerR)*0.5, (outerR-innerR)*0.48, 40, 10)

	if !withLED {
		return
	}
	// Brushed steel LED halo ring supported by 4 standoff arms.
	haloR := outerR + 0.018
	zHalo := zBack + depth + 0.055
	mdrtAddTorusXY(mats.foamDark, cx, cy, zHalo, haloR, 0.011, 44, 8)
	mdrtAddTorusXY(mats.ledEmissive, cx, cy, zHalo-0.004, haloR-0.009, 0.0055, 44, 6)

	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mdrtVec3{cx + (outerR-0.01)*ca, cy + (outerR-0.01)*sa, zBack + depth*0.6}
		p1 := mdrtVec3{cx + haloR*ca, cy + haloR*sa, zHalo}
		mdrtAddCylinder(mats.wireSteel, p0, p1, 0.005, 0.005, 8, true, true)
	}
}

// mdrtAddDart adds a single steel-tip dart embedded at (tipX, tipY, tipZ) pointing along -dir.
func mdrtAddDart(mats *mdrtMats, tip, outDir mdrtVec3, useBrassBarrel bool, flightSub *mdrtSubmesh) {
	u, v, w := mdrtOrthoBasis(outDir)

	// Steel needle tip (0 .. 0.024 m from board face).
	pTipIn := mdrtAdd(tip, mdrtScale(w, -0.004))
	pTipOut := mdrtAdd(tip, mdrtScale(w, 0.024))
	mdrtAddCylinder(mats.wireSteel, pTipIn, pTipOut, 0.0008, 0.0014, 8, false, true)

	// Knurled barrel (0.024 .. 0.074 m).
	barrelSub := mats.wireSteel
	if useBrassBarrel {
		barrelSub = mats.brass
	}
	pB0 := pTipOut
	pB1 := mdrtAdd(tip, mdrtScale(w, 0.036))
	pB2 := mdrtAdd(tip, mdrtScale(w, 0.062))
	pB3 := mdrtAdd(tip, mdrtScale(w, 0.074))
	mdrtAddCylinder(barrelSub, pB0, pB1, 0.0020, 0.0042, 10, true, false)
	mdrtAddCylinder(barrelSub, pB1, pB2, 0.0042, 0.0038, 10, false, false)
	mdrtAddCylinder(barrelSub, pB2, pB3, 0.0038, 0.0026, 10, false, true)

	// Tapered nylon shaft (0.074 .. 0.116 m).
	pS1 := mdrtAdd(tip, mdrtScale(w, 0.116))
	mdrtAddCylinder(mats.foamDark, pB3, pS1, 0.0024, 0.0018, 8, false, true)

	// Cruciform 4-fin flight (0.106 .. 0.150 m).
	flightCenter := mdrtAdd(tip, mdrtScale(w, 0.128))
	mdrtAddOrientedBox(flightSub, flightCenter, u, v, w, 0.021, 0.0011, 0.022)
	mdrtAddOrientedBox(flightSub, flightCenter, v, u, w, 0.021, 0.0011, 0.022)
}

// mdrtAddEmbeddedDarts places count darts deterministically across realistic scoring zones.
func mdrtAddEmbeddedDarts(mats *mdrtMats, rng *mdrtRNG, cx, cy, zFace float64, count int) {
	if count <= 0 {
		return
	}
	// Curated target zones: treble 20, bullseye, double 16, treble 19, outer single, etc.
	targets := [][2]float64{
		{0.000, 0.102},   // T20
		{0.004, 0.003},   // Bullseye
		{-0.012, 0.099},  // T20 cluster
		{-0.155, -0.052}, // D16
		{0.032, -0.097},  // T19
		{0.088, 0.064},   // Single 18
		{-0.068, 0.074},  // Single 5
		{0.096, -0.030},  // T13
		{-0.094, -0.045}, // T7
	}
	flightPalette := []*mdrtSubmesh{mats.accent, mats.sisalRed, mats.sisalGreen}

	for i := 0; i < count; i++ {
		base := targets[i%len(targets)]
		jx := rng.rangeF(-0.009, 0.009)
		jy := rng.rangeF(-0.009, 0.009)
		tx := cx + base[0] + jx
		ty := cy + base[1] + jy

		// Subtle realistic upward/sideways entry tilt.
		yaw := rng.rangeF(-0.12, 0.12)
		pitch := rng.rangeF(0.05, 0.16)
		dir := mdrtUnit(mdrtVec3{math.Sin(yaw), math.Sin(pitch), math.Cos(yaw) * math.Cos(pitch)})
		mdrtAddDart(mats, mdrtVec3{tx, ty, zFace}, dir, i%2 == 0, flightPalette[i%len(flightPalette)])
	}
}

// mdrtAddCabinetDoor builds one hinged cabinet door with exterior frame, interior slate chalkboard, chalk ledge, hinges, and knob.
// side = -1 for left door (hinged at hingeX), +1 for right door.
func mdrtAddCabinetDoor(mats *mdrtMats, hingeX, cy, hingeZ, doorW, doorH, doorT, openDeg float64, side float64) {
	// Angle 0 = closed (door extends inward toward center x=0); openDeg swings outward toward +Z and away from center.
	// Local door X runs from hinge outward along the door width:
	// For left door (side=-1): closed direction is +X; swinging open rotates around +Y by -openRad (so +X -> +Z -> -X).
	// For right door (side=+1): closed direction is -X; swinging open rotates around +Y by +openRad (so -X -> +Z -> +X).
	rad := openDeg * math.Pi / 180.0
	ca, sa := math.Cos(rad), math.Sin(rad)

	var dirW, dirOut mdrtVec3
	if side < 0 {
		// Left door
		dirW = mdrtVec3{ca, 0, sa}
		dirOut = mdrtVec3{-sa, 0, ca} // exterior normal when closed is +Z
	} else {
		// Right door
		dirW = mdrtVec3{-ca, 0, sa}
		dirOut = mdrtVec3{sa, 0, ca}
	}
	dirUp := mdrtVec3{0, 1, 0}

	// Door center offset from hinge.
	cDoor := mdrtAdd(mdrtVec3{hingeX, cy, hingeZ},
		mdrtAdd(mdrtScale(dirW, doorW*0.5), mdrtScale(dirOut, doorT*0.5)))

	// Main door slab.
	mdrtAddOrientedBox(mats.wood, cDoor, dirW, dirUp, dirOut, doorW*0.5, doorH*0.5, doorT*0.5)

	// Exterior raised perimeter frame stiles and rails.
	frameW := 0.036
	frameD := 0.008
	extZ := doorT*0.5 + frameD*0.5
	// Top & bottom rails
	for _, sy := range []float64{-1, 1} {
		p := mdrtAdd(cDoor, mdrtAdd(mdrtScale(dirUp, sy*(doorH*0.5-frameW*0.5)), mdrtScale(dirOut, extZ)))
		mdrtAddOrientedBox(mats.wood, p, dirW, dirUp, dirOut, doorW*0.5, frameW*0.5, frameD*0.5)
	}
	// Left & right stiles
	for _, sx := range []float64{-1, 1} {
		p := mdrtAdd(cDoor, mdrtAdd(mdrtScale(dirW, sx*(doorW*0.5-frameW*0.5)), mdrtScale(dirOut, extZ)))
		mdrtAddOrientedBox(mats.wood, p, dirW, dirUp, dirOut, frameW*0.5, doorH*0.5-frameW, frameD*0.5)
	}

	// Interior slate chalkboard scoreboard (on -dirOut face).
	chalkW := doorW - 0.052
	chalkH := doorH - 0.110
	chalkCenter := mdrtAdd(cDoor, mdrtAdd(mdrtScale(dirUp, 0.015), mdrtScale(dirOut, -(doorT*0.5+0.003))))
	mdrtAddOrientedBox(mats.chalkboard, chalkCenter, dirW, dirUp, dirOut, chalkW*0.5, chalkH*0.5, 0.003)

	// Chalkboard scoring divider lines (cricket / 501 header + column line).
	headerLine := mdrtAdd(chalkCenter, mdrtAdd(mdrtScale(dirUp, chalkH*0.35), mdrtScale(dirOut, -0.0038)))
	mdrtAddOrientedBox(mats.sisalCream, headerLine, dirW, dirUp, dirOut, chalkW*0.44, 0.003, 0.0012)
	colLine := mdrtAdd(chalkCenter, mdrtScale(dirOut, -0.0038))
	mdrtAddOrientedBox(mats.sisalCream, colLine, dirW, dirUp, dirOut, 0.0025, chalkH*0.44, 0.0012)

	// Interior chalk ledge & 2 chalk sticks at bottom of door.
	ledgeCenter := mdrtAdd(cDoor, mdrtAdd(mdrtScale(dirUp, -doorH*0.5+0.032), mdrtScale(dirOut, -(doorT*0.5+0.015))))
	mdrtAddOrientedBox(mats.wood, ledgeCenter, dirW, dirUp, dirOut, chalkW*0.46, 0.008, 0.015)
	for _, cxOff := range []float64{-0.032, 0.025} {
		c0 := mdrtAdd(ledgeCenter, mdrtAdd(mdrtScale(dirW, cxOff-0.018), mdrtScale(dirUp, 0.012)))
		c1 := mdrtAdd(ledgeCenter, mdrtAdd(mdrtScale(dirW, cxOff+0.018), mdrtScale(dirUp, 0.012)))
		mdrtAddCylinder(mats.sisalCream, c0, c1, 0.004, 0.004, 6, true, true)
	}

	// Brushed brass barrel hinges on outer edge.
	for _, hy := range []float64{-doorH * 0.34, doorH * 0.34} {
		h0 := mdrtVec3{hingeX, cy + hy - 0.022, hingeZ}
		h1 := mdrtVec3{hingeX, cy + hy + 0.022, hingeZ}
		mdrtAddCylinder(mats.brass, h0, h1, 0.006, 0.006, 8, true, true)
	}

	// Exterior brass pull knob near inner door edge.
	knobBase := mdrtAdd(cDoor, mdrtAdd(mdrtScale(dirW, doorW*0.5-0.028), mdrtScale(dirOut, doorT*0.5+0.008)))
	knobTip := mdrtAdd(knobBase, mdrtScale(dirOut, 0.018))
	mdrtAddCylinder(mats.brass, knobBase, knobTip, 0.004, 0.010, 10, true, true)
}

// mdrtAddCabinet constructs the wooden dartboard cabinet, hinged doors, bristle board, and optional surround/LED bar.
func mdrtAddCabinet(mats *mdrtMats, rng *mdrtRNG, cx, cy, zBack float64, opts mdrtOptions) {
	const (
		cabW  = 0.58
		cabH  = 0.66
		cabD  = 0.095
		wallT = 0.022
		doorT = 0.022
	)
	// Back panel + dark felt/baize interior liner.
	mats.wood.addBox(cx, cy, zBack+0.010, cabW, cabH, 0.020)
	mats.foamDark.addBox(cx, cy, zBack+0.022, cabW-wallT*2, cabH-wallT*2, 0.005)

	// Side walls, top, bottom carcass.
	mats.wood.addBox(cx-cabW*0.5+wallT*0.5, cy, zBack+cabD*0.5, wallT, cabH, cabD)
	mats.wood.addBox(cx+cabW*0.5-wallT*0.5, cy, zBack+cabD*0.5, wallT, cabH, cabD)
	mats.wood.addBox(cx, cy+cabH*0.5-wallT*0.5, zBack+cabD*0.5, cabW, wallT, cabD)
	mats.wood.addBox(cx, cy-cabH*0.5+wallT*0.5, zBack+cabD*0.5, cabW, wallT, cabD)

	// Crown molding header and bottom plinth trim.
	mats.wood.addBox(cx, cy+cabH*0.5+0.016, zBack+cabD*0.5+0.012, cabW+0.050, 0.032, cabD+0.028)
	mats.wood.addBox(cx, cy-cabH*0.5-0.014, zBack+cabD*0.5+0.008, cabW+0.034, 0.028, cabD+0.018)

	// Lower dart holder strip inside bottom of cabinet.
	mats.wood.addBox(cx, cy-cabH*0.5+0.040, zBack+cabD*0.62, cabW*0.65, 0.020, 0.036)

	// Bristle dartboard centered inside cabinet.
	zFace := mdrtAddBristleBoard(mats, cx, cy+0.015, zBack+0.025)

	// Optional interior LED halo / catch liner ring when -surround is enabled.
	if opts.Surround {
		mdrtAddTorusXY(mats.foamDark, cx, cy+0.015, zBack+0.050, 0.246, 0.022, 36, 8)
		// Subtle warm LED light bar tucked under the cabinet top lip.
		mats.ledEmissive.addBox(cx, cy+cabH*0.5-wallT-0.006, zBack+cabD-0.014, cabW*0.68, 0.010, 0.014)
	}

	// Hinged doors.
	doorW := cabW * 0.5
	mdrtAddCabinetDoor(mats, cx-cabW*0.5, cy, zBack+cabD, doorW, cabH, doorT, opts.Doors, -1)
	mdrtAddCabinetDoor(mats, cx+cabW*0.5, cy, zBack+cabD, doorW, cabH, doorT, opts.Doors, 1)

	// Stuck darts.
	mdrtAddEmbeddedDarts(mats, rng, cx, cy+0.015, zFace, opts.Darts)
}

// mdrtBuildElectronic builds a standing barcade electronic soft-tip dart machine with throw-line laser and oche mat.
func mdrtBuildElectronic(mats *mdrtMats, rng *mdrtRNG, opts mdrtOptions) {
	const (
		cabW   = 0.62
		cabD   = 0.46
		boardY = 1.73
	)
	// Base plinth & tall arcade cabinet body.
	mats.foamDark.addBox(0, 0.04, 0, cabW+0.04, 0.08, cabD+0.06)
	mats.wood.addBox(0, 1.04, -0.02, cabW, 1.94, cabD)

	// Side cheek panels with bevel trim.
	for _, sx := range []float64{-1, 1} {
		mats.foamDark.addBox(sx*(cabW*0.5+0.012), 1.06, 0.0, 0.024, 2.02, cabD+0.04)
	}

	// Upper marquee hood & scoreboard LED display (y = 2.02..2.22).
	mats.foamDark.addBox(0, 2.11, 0.04, cabW+0.04, 0.22, cabD+0.12)
	mats.chalkboard.addBox(0, 2.10, cabD*0.5+0.095, cabW-0.08, 0.14, 0.016)
	// Emissive LED score digits / player bars on marquee.
	for i := -2; i <= 2; i++ {
		mats.ledEmissive.addBox(float64(i)*0.10, 2.11, cabD*0.5+0.106, 0.065, 0.048, 0.008)
	}
	// Top illuminated barcade header strip.
	mats.accent.addBox(0, 2.19, cabD*0.5+0.098, cabW-0.06, 0.026, 0.014)

	// Recessed board bay surround frame at regulation height (1.73m).
	zFront := cabD*0.5 - 0.015
	mats.foamDark.addBox(0, boardY, zFront-0.01, cabW-0.04, 0.56, 0.04)
	zFace := mdrtAddBristleBoard(mats, 0, boardY, zFront)
	if opts.Surround {
		mdrtAddTorusXY(mats.ledEmissive, 0, boardY, zFront+0.036, 0.244, 0.009, 40, 8)
		mdrtAddTorusXY(mats.foamDark, 0, boardY, zFront+0.026, 0.262, 0.018, 40, 8)
	}

	// Sloped control button deck at waist height (y = 0.96).
	deckCenter := mdrtVec3{0, 0.96, cabD*0.5 + 0.08}
	mdrtAddOrientedBox(mats.foamDark, deckCenter,
		mdrtVec3{1, 0, 0}, mdrtUnit(mdrtVec3{0, 0.92, 0.39}), mdrtUnit(mdrtVec3{0, -0.39, 0.92}),
		cabW*0.48, 0.045, 0.12)
	// Arcade push buttons across the deck.
	btnColors := []*mdrtSubmesh{mats.sisalRed, mats.sisalGreen, mats.accent, mats.brass, mats.sisalRed}
	for i, bSub := range btnColors {
		bx := -0.18 + float64(i)*0.09
		p0 := mdrtVec3{bx, 0.995, cabD*0.5 + 0.09}
		p1 := mdrtVec3{bx, 1.015, cabD*0.5 + 0.10}
		mdrtAddCylinder(bSub, p0, p1, 0.018, 0.016, 10, false, true)
	}

	// Lower coin door & speaker vents.
	mats.wireSteel.addBox(0, 0.56, cabD*0.5-0.01, 0.22, 0.28, 0.025)
	mats.brass.addBox(-0.04, 0.60, cabD*0.5+0.008, 0.032, 0.048, 0.012)
	mats.brass.addBox(0.04, 0.60, cabD*0.5+0.008, 0.032, 0.048, 0.012)

	// Throw-line laser projector housing near bottom front + floor oche mat.
	mats.foamDark.addBox(0, 0.18, cabD*0.5+0.025, 0.18, 0.055, 0.055)
	mats.ledEmissive.addBox(0, 0.18, cabD*0.5+0.056, 0.09, 0.014, 0.008)
	// Slim rubber oche throw mat extending forward along +Z on y=0.
	mats.foamDark.addBox(0, 0.006, cabD*0.5+0.55, 0.56, 0.012, 1.05)
	mats.brass.addBox(0, 0.014, cabD*0.5+1.02, 0.52, 0.008, 0.035)

	// Stuck soft-tip darts.
	mdrtAddEmbeddedDarts(mats, rng, 0, boardY, zFace, opts.Darts)
}

// mdrtBuildPubWall builds a pub wall station: wood wainscoting backplate, cabinet, overhead brass lamp, chalkboard, and dart rack.
func mdrtBuildPubWall(mats *mdrtMats, rng *mdrtRNG, opts mdrtOptions) {
	// Wainscoting wood-paneled wall backplate (grounded at y=0).
	wallW := 1.48
	wallH := 1.18
	mats.wood.addBox(0, wallH*0.5, -0.025, wallW, wallH, 0.035)
	// Decorative horizontal rail trims.
	mats.wood.addBox(0, wallH-0.025, -0.002, wallW+0.03, 0.045, 0.022)
	mats.wood.addBox(0, 0.030, -0.002, wallW+0.03, 0.060, 0.026)

	// Main dartboard cabinet centered slightly left of middle to balance side chalkboard.
	cabX := -0.18
	cabY := 0.52
	mdrtAddCabinet(mats, rng, cabX, cabY, 0.0, opts)

	// Overhead gooseneck brushed-brass pub lamp above the cabinet.
	lampBaseY := cabY + 0.42
	mdrtAddCylinder(mats.brass,
		mdrtVec3{cabX, lampBaseY, -0.005},
		mdrtVec3{cabX, lampBaseY, 0.022},
		0.042, 0.034, 16, true, true)
	// Curved lamp arm via 3 connected brass segments.
	pA := mdrtVec3{cabX, lampBaseY, 0.020}
	pB := mdrtVec3{cabX, lampBaseY + 0.08, 0.16}
	pC := mdrtVec3{cabX, lampBaseY + 0.06, 0.28}
	pD := mdrtVec3{cabX, lampBaseY - 0.01, 0.30}
	mdrtAddCylinder(mats.brass, pA, pB, 0.009, 0.009, 10, true, true)
	mdrtAddCylinder(mats.brass, pB, pC, 0.009, 0.009, 10, true, true)
	mdrtAddCylinder(mats.brass, pC, pD, 0.009, 0.009, 10, true, true)
	// Flared brass shade + warm emissive bulb.
	mdrtAddCylinder(mats.brass,
		pD,
		mdrtVec3{cabX, lampBaseY - 0.09, 0.26},
		0.022, 0.095, 18, true, false)
	mdrtAddCylinder(mats.ledEmissive,
		mdrtVec3{cabX, lampBaseY - 0.04, 0.28},
		mdrtVec3{cabX, lampBaseY - 0.085, 0.265},
		0.018, 0.026, 12, true, true)

	// Side-mounted framed pub chalkboard on the right.
	sbX := 0.46
	sbY := 0.64
	mats.wood.addBox(sbX, sbY, 0.010, 0.38, 0.52, 0.022)
	mats.chalkboard.addBox(sbX, sbY, 0.022, 0.33, 0.47, 0.008)
	mats.sisalCream.addBox(sbX, sbY+0.17, 0.027, 0.28, 0.006, 0.003)
	mats.sisalCream.addBox(sbX, sbY-0.02, 0.027, 0.005, 0.34, 0.003)
	mats.wood.addBox(sbX, sbY-0.255, 0.032, 0.36, 0.018, 0.036)

	// Wall-mounted hardwood dart holder rack below the chalkboard with 3 spare vertical darts.
	rackY := 0.24
	mats.wood.addBox(sbX, rackY, 0.025, 0.30, 0.040, 0.055)
	for i := -1; i <= 1; i++ {
		dx := sbX + float64(i)*0.075
		mdrtAddDart(mats, mdrtVec3{dx, rackY + 0.015, 0.036}, mdrtVec3{0, 1, 0}, i%2 == 0, mats.accent)
	}
}

// mdrtBuildStand builds a portable tripod dartboard stand with surround ring, accessory tray, and darts.
func mdrtBuildStand(mats *mdrtMats, rng *mdrtRNG, opts mdrtOptions) {
	const (
		hubY   = 0.62
		boardY = 1.73
		legR   = 0.46
	)
	// Three splayed steel tripod legs with matte rubber feet touching y=0.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := mdrtVec3{legR * ca, 0.025, legR * sa}
		hub := mdrtVec3{0.02 * ca, hubY, 0.02 * sa}
		mdrtAddCylinder(mats.wireSteel, foot, hub, 0.016, 0.018, 10, true, true)
		// Rubber foot pad resting on y=0.
		mdrtAddCylinder(mats.foamDark,
			mdrtVec3{legR * ca, 0.0, legR * sa},
			mdrtVec3{legR * ca, 0.035, legR * sa},
			0.024, 0.020, 10, true, true)
		// Stabilizer strut from lower hub to leg mid-point.
		midLeg := mdrtAdd(mdrtScale(foot, 0.55), mdrtScale(hub, 0.45))
		mdrtAddCylinder(mats.wireSteel, mdrtVec3{0, 0.24, 0}, midLeg, 0.009, 0.009, 8, true, true)
	}

	// Central telescoping steel column + locking collars.
	mdrtAddCylinder(mats.wireSteel, mdrtVec3{0, 0.22, 0}, mdrtVec3{0, 1.12, 0}, 0.024, 0.024, 14, true, true)
	mdrtAddCylinder(mats.wireSteel, mdrtVec3{0, 1.12, 0}, mdrtVec3{0, boardY, 0}, 0.018, 0.018, 14, true, true)
	// Locking collar sleeves & brass thumbscrew knobs.
	for _, cy := range []float64{0.24, hubY, 1.12} {
		mdrtAddCylinder(mats.foamDark, mdrtVec3{0, cy - 0.028, 0}, mdrtVec3{0, cy + 0.028, 0}, 0.032, 0.032, 12, true, true)
		mdrtAddCylinder(mats.brass, mdrtVec3{0.026, cy, 0}, mdrtVec3{0.056, cy, 0}, 0.007, 0.012, 8, true, true)
	}

	// Clamp-on accessory tray on center pole.
	mats.foamDark.addBox(0, 1.02, 0.095, 0.18, 0.016, 0.12)
	mats.wireSteel.addBox(0, 1.02, 0.032, 0.04, 0.028, 0.06)

	// Mounting plate & tournament bristle board.
	mats.foamDark.addBox(0, boardY, 0.018, 0.16, 0.18, 0.028)
	zFace := mdrtAddBristleBoard(mats, 0, boardY, 0.032)
	if opts.Surround {
		mdrtAddSurround(mats, 0, boardY, 0.028, true)
	}
	mdrtAddEmbeddedDarts(mats, rng, 0, boardY, zFace, opts.Darts)
}

func mdrtBuildScene(opts mdrtOptions) (*scenemodel.Built, mdrtReport, error) {
	mats := mdrtNewMats()
	rng := mdrtNewRNG(opts.Seed)

	switch opts.Preset {
	case "cabinet":
		mdrtAddCabinet(mats, rng, 0, 0.35, 0.0, opts)
	case "tournament":
		zFace := mdrtAddBristleBoard(mats, 0, 0.36, 0.0)
		// Rear steel mounting bracket.
		mats.wireSteel.addBox(0, 0.36, -0.010, 0.09, 0.12, 0.020)
		if opts.Surround {
			mdrtAddSurround(mats, 0, 0.36, -0.004, true)
		}
		mdrtAddEmbeddedDarts(mats, rng, 0, 0.36, zFace, opts.Darts)
	case "electronic":
		mdrtBuildElectronic(mats, rng, opts)
	case "pubwall":
		mdrtBuildPubWall(mats, rng, opts)
	case "target":
		zFace := mdrtAddTargetBoard(mats, 0, 0.36, 0.0)
		if opts.Surround {
			mdrtAddSurround(mats, 0, 0.36, -0.004, false)
		}
		mdrtAddEmbeddedDarts(mats, rng, 0, 0.36, zFace, opts.Darts)
	case "stand":
		mdrtBuildStand(mats, rng, opts)
	default:
		return nil, mdrtReport{}, fmt.Errorf("gen mesh dartboard: unsupported style %q", opts.Preset)
	}

	matDefs := []struct {
		sub *mdrtSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.sisalBlack,
			mat: scenemodel.Material{
				Name:      "sisal_black",
				BaseColor: math3d.Vec4{X: 0.07, Y: 0.07, Z: 0.08, W: 1},
				Roughness: 0.88,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.sisalCream,
			mat: scenemodel.Material{
				Name:      "sisal_cream",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.80, Z: 0.66, W: 1},
				Roughness: 0.86,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.sisalRed,
			mat: scenemodel.Material{
				Name:      "sisal_red",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.10, Z: 0.10, W: 1},
				Roughness: 0.84,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.sisalGreen,
			mat: scenemodel.Material{
				Name:      "sisal_green",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.42, Z: 0.17, W: 1},
				Roughness: 0.84,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.wireSteel,
			mat: scenemodel.Material{
				Name:        "wire_steel",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1},
				Roughness:   0.25,
				Metallic:    0.92,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "brass_hardware",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.64, Z: 0.26, W: 1},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.wood,
			mat: mdrtWoodMaterial(opts.Wood),
		},
		{
			sub: mats.chalkboard,
			mat: scenemodel.Material{
				Name:      "chalkboard_slate",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.13, Z: 0.12, W: 1},
				Roughness: 0.82,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.foamDark,
			mat: scenemodel.Material{
				Name:        "foam_surround",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1},
				Roughness:   0.78,
				Metallic:    0.04,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "dart_flight_accent",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.36, Z: 0.76, W: 1},
				Roughness: 0.35,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.ledEmissive,
			mat: scenemodel.Material{
				Name:      "led_emissive",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.80, W: 1},
				Emissive:  math3d.Vec3{X: 1.6, Y: 1.45, Z: 1.15},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, def := range matDefs {
		for _, v := range def.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		minY = 0
	}

	scale := float32(opts.Scale)
	yShift := float32(-minY)
	for _, def := range matDefs {
		for i := range def.sub.positions {
			p := def.sub.positions[i]
			def.sub.positions[i] = math3d.Vec3{
				X: p.X * scale,
				Y: (p.Y + yShift) * scale,
				Z: p.Z * scale,
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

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
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		for _, v := range def.sub.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dartboard")
	if err := root.AddChild(node); err != nil {
		return nil, mdrtReport{}, fmt.Errorf("gen mesh dartboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dartboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dartboard",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mdrtReport{
		Preset:    opts.Preset,
		Wood:      opts.Wood,
		Scale:     opts.Scale,
		Darts:     opts.Darts,
		Doors:     opts.Doors,
		Surround:  opts.Surround,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdrtCleanVec3(bMin),
		BoundsMax: mdrtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdrtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mdrtWriteGLB(outPath string, opts mdrtOptions) (mdrtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdrtReport{}, errors.New("gen mesh dartboard: output path is required")
	}
	built, rep, err := mdrtBuildScene(opts)
	if err != nil {
		return mdrtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdrtReport{}, fmt.Errorf("gen mesh dartboard: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdrtReport{}, fmt.Errorf("gen mesh dartboard: mkdir: %w", err)
	}
	if err := mdrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdrtReport{}, fmt.Errorf("gen mesh dartboard: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdartboard-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
