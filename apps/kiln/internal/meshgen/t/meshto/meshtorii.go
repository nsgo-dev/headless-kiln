package meshto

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
	mtorDefaultPreset = "myojin"
	mtorDefaultScale  = 1.0
	mtorDefaultCount  = 1
	mtorCorridorCount = 5
	mtorMinCount      = 1
	mtorMaxCount      = 6
	mtorDefaultSeed   = int64(1)
)

var MeshtoriiCommand = &clikit.Command{
	Name:    "meshtorii",
	Summary: "Generate procedural Japanese Shinto Torii gate landmark GLBs (myojin, shinmei, ryobu, stone, corridor, ruined)",
	Define:  mtorDefine,
}

type mtorReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Count     int        `json:"count"`
	Rope      bool       `json:"rope"`
	Lanterns  bool       `json:"lanterns"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtorResult struct {
	clikit.Result
	mtorReport
}

type mtorOptions struct {
	preset   string
	finish   string
	scale    float64
	count    int
	rope     bool
	lanterns bool
	seed     int64
}

func mtorDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		count    int
		rope     bool
		lanterns bool
		finish   string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtorDefaultPreset, "torii `style`: myojin, shinmei, ryobu, stone, corridor, or ruined")
	fs.Float64Var(&scale, "scale", mtorDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&count, "count", mtorDefaultCount, "number of sequential `gates` (1..6; corridor defaults to 5)")
	fs.BoolVar(&rope, "rope", true, "include braided shimenawa rope and white paper shide (shinmei defaults to false unless set)")
	fs.BoolVar(&lanterns, "lanterns", false, "include flanking stone toro lanterns (stone defaults to true unless set)")
	fs.StringVar(&finish, "finish", "", "material `finish`: vermilion, cedar, stone, mossy, or dark (default: style finish)")
	fs.Int64Var(&seed, "seed", mtorDefaultSeed, "deterministic PRNG `seed` for weathering and organic variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh torii takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh torii needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "myojin", "shinmei", "ryobu", "stone", "corridor", "ruined":
		default:
			return clikit.Usagef("-style must be myojin, shinmei, ryobu, stone, corridor, or ruined, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		countSet := false
		ropeSet := false
		lanternsSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "count":
				countSet = true
			case "rope":
				ropeSet = true
			case "lanterns":
				lanternsSet = true
			}
		})

		if !countSet && preset == "corridor" {
			count = mtorCorridorCount
		}
		if count < mtorMinCount || count > mtorMaxCount {
			return clikit.Usagef("-count must be in [%d, %d], got %d", mtorMinCount, mtorMaxCount, count)
		}
		if !ropeSet && preset == "shinmei" {
			rope = false
		}
		if !lanternsSet && preset == "stone" {
			lanterns = true
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = mtorDefaultFinishForPreset(preset)
		}
		switch finish {
		case "vermilion", "cedar", "stone", "mossy", "dark":
		default:
			return clikit.Usagef("-finish must be vermilion, cedar, stone, mossy, or dark, got %q", finish)
		}

		opts := mtorOptions{
			preset:   preset,
			finish:   finish,
			scale:    scale,
			count:    count,
			rope:     rope,
			lanterns: lanterns,
			seed:     seed,
		}

		rep, err := mtorWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtorResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtorii"},
			mtorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, count=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Count, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtorDefaultFinishForPreset(preset string) string {
	switch preset {
	case "shinmei":
		return "cedar"
	case "stone":
		return "stone"
	case "ruined":
		return "mossy"
	default:
		return "vermilion"
	}
}

type mtorRNG struct {
	state uint64
}

func mtorNewRNG(seed int64) *mtorRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mtorRNG{state: s}
}

func (r *mtorRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mtorRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mtorRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mtorVec3 struct {
	x, y, z float64
}

func (v mtorVec3) add(o mtorVec3) mtorVec3 { return mtorVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mtorVec3) sub(o mtorVec3) mtorVec3 { return mtorVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mtorVec3) mul(s float64) mtorVec3  { return mtorVec3{v.x * s, v.y * s, v.z * s} }

func (v mtorVec3) cross(o mtorVec3) mtorVec3 {
	return mtorVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mtorVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mtorVec3) norm() mtorVec3 {
	l := v.len()
	if l < 1e-12 {
		return mtorVec3{0, 1, 0}
	}
	return mtorVec3{v.x / l, v.y / l, v.z / l}
}

type mtorSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtorSubmesh) addVertex(pos, nrm mtorVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	n := nrm.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(pos.x), Y: float32(pos.y), Z: float32(pos.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtorSubmesh) addTri(a, b, c uint32) {
	if a == b || b == c || c == a {
		return
	}
	m.indices = append(m.indices, a, b, c)
}

func (m *mtorSubmesh) addQuad(p0, p1, p2, p3 mtorVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

// addBox appends an axis-aligned box centered at center with full extents (sx, sy, sz).
func (m *mtorSubmesh) addBox(center mtorVec3, sx, sy, sz float64) {
	m.addOrientedBox(center, sx, sy, sz, 0, 0, 0)
}

// addOrientedBox appends a box rotated by Euler angles (rx, ry, rz) in radians.
func (m *mtorSubmesh) addOrientedBox(center mtorVec3, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]mtorVec3{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	for i := range corners {
		corners[i] = mtorRotateEuler(corners[i], rx, ry, rz).add(center)
	}
	// Outward CCW faces.
	m.addQuad(corners[4], corners[5], corners[6], corners[7], 0, 0, sx, sy) // +Z
	m.addQuad(corners[1], corners[0], corners[3], corners[2], 0, 0, sx, sy) // -Z
	m.addQuad(corners[5], corners[1], corners[2], corners[6], 0, 0, sz, sy) // +X
	m.addQuad(corners[0], corners[4], corners[7], corners[3], 0, 0, sz, sy) // -X
	m.addQuad(corners[7], corners[6], corners[2], corners[3], 0, 0, sx, sz) // +Y
	m.addQuad(corners[0], corners[1], corners[5], corners[4], 0, 0, sx, sz) // -Y
}

// addFrustumSegment appends a tapered cylinder between p0 and p1 with radii r0 and r1.
func (m *mtorSubmesh) addFrustumSegment(p0, p1 mtorVec3, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-9 {
		return
	}
	dir := axis.mul(1.0 / length)
	ref := mtorVec3{0, 0, 1}
	if math.Abs(dir.z) > 0.92 {
		ref = mtorVec3{1, 0, 0}
	}
	uAxis := ref.cross(dir).norm()
	vAxis := dir.cross(uAxis).norm()

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := uAxis.mul(ca).add(vAxis.mul(sa))
		nrm := radial.add(dir.mul(slope)).norm()
		v0 := p0.add(radial.mul(r0))
		v1 := p1.add(radial.mul(r1))
		ring0[i] = m.addVertex(v0, nrm, t, 0)
		ring1[i] = m.addVertex(v1, nrm, t, length)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-6 {
		nDown := dir.mul(-1)
		cIdx := m.addVertex(p0, nDown, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p0.add(uAxis.mul(ca * r0)).add(vAxis.mul(sa * r0))
			capRing[i] = m.addVertex(pt, nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capRing[next], capRing[i])
		}
	}
	if capTop && r1 > 1e-6 {
		nUp := dir
		cIdx := m.addVertex(p1, nUp, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p1.add(uAxis.mul(ca * r1)).add(vAxis.mul(sa * r1))
			capRing[i] = m.addVertex(pt, nUp, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.addTri(cIdx, capRing[i], capRing[next])
		}
	}
}

// addSweptProfile lofts a closed 2D profile (in local YZ) along a series of 3D cross-section rings.
func (m *mtorSubmesh) addSweptProfile(rings [][]mtorVec3) {
	if len(rings) < 2 {
		return
	}
	profN := len(rings[0])
	if profN < 3 {
		return
	}

	// Side quads with flat per-quad normals for crisp architectural edges.
	for i := 0; i < len(rings)-1; i++ {
		rA := rings[i]
		rB := rings[i+1]
		u0 := float64(i) / float64(len(rings)-1)
		u1 := float64(i+1) / float64(len(rings)-1)
		for j := 0; j < profN; j++ {
			jn := (j + 1) % profN
			v0 := float64(j) / float64(profN)
			v1 := float64(j+1) / float64(profN)
			m.addQuad(rA[j], rB[j], rB[jn], rA[jn], u0, v0, u1, v1)
		}
	}

	// Cap start ring (facing outward -X).
	startRing := rings[0]
	var cStart mtorVec3
	for _, p := range startRing {
		cStart = cStart.add(p)
	}
	cStart = cStart.mul(1.0 / float64(profN))
	nStart := startRing[1].sub(startRing[0]).cross(startRing[2].sub(startRing[0])).norm()
	if nStart.x > 0 {
		nStart = nStart.mul(-1)
	}
	cSIdx := m.addVertex(cStart, nStart, 0.5, 0.5)
	sIdx := make([]uint32, profN)
	for j, p := range startRing {
		sIdx[j] = m.addVertex(p, nStart, float64(j)/float64(profN), 0)
	}
	for j := 0; j < profN; j++ {
		jn := (j + 1) % profN
		m.addTri(cSIdx, sIdx[j], sIdx[jn])
	}

	// Cap end ring (facing outward +X).
	endRing := rings[len(rings)-1]
	var cEnd mtorVec3
	for _, p := range endRing {
		cEnd = cEnd.add(p)
	}
	cEnd = cEnd.mul(1.0 / float64(profN))
	nEnd := endRing[1].sub(endRing[0]).cross(endRing[2].sub(endRing[0])).norm()
	if nEnd.x < 0 {
		nEnd = nEnd.mul(-1)
	}
	cEIdx := m.addVertex(cEnd, nEnd, 0.5, 0.5)
	eIdx := make([]uint32, profN)
	for j, p := range endRing {
		eIdx[j] = m.addVertex(p, nEnd, float64(j)/float64(profN), 1)
	}
	for j := 0; j < profN; j++ {
		jn := (j + 1) % profN
		m.addTri(cEIdx, eIdx[jn], eIdx[j])
	}
}

// addHipRoof adds a miniature Japanese hipped/pyramidal roof cap (for ryobu buttresses or stone lanterns).
func (m *mtorSubmesh) addHipRoof(center mtorVec3, baseW, baseD, ridgeW, height, eaveDrop float64) {
	hw, hd := baseW*0.5, baseD*0.5
	rw := ridgeW * 0.5
	yBase := center.y - eaveDrop
	yTop := center.y + height

	// Bottom perimeter (CCW viewed from above).
	b0 := mtorVec3{center.x - hw, yBase, center.z + hd}
	b1 := mtorVec3{center.x + hw, yBase, center.z + hd}
	b2 := mtorVec3{center.x + hw, yBase, center.z - hd}
	b3 := mtorVec3{center.x - hw, yBase, center.z - hd}
	// Ridge endpoints.
	rL := mtorVec3{center.x - rw, yTop, center.z}
	rR := mtorVec3{center.x + rw, yTop, center.z}

	// Front and back trapezoidal slopes.
	m.addQuad(b0, b1, rR, rL, 0, 0, 1, 1)
	m.addQuad(b2, b3, rL, rR, 0, 0, 1, 1)

	// Left and right triangular hip slopes.
	nR := b2.sub(b1).cross(rR.sub(b1)).norm()
	iB1 := m.addVertex(b1, nR, 0, 0)
	iB2 := m.addVertex(b2, nR, 1, 0)
	iRR := m.addVertex(rR, nR, 0.5, 1)
	m.addTri(iB1, iB2, iRR)

	nL := b0.sub(b3).cross(rL.sub(b3)).norm()
	iB3 := m.addVertex(b3, nL, 0, 0)
	iB0 := m.addVertex(b0, nL, 1, 0)
	iRL := m.addVertex(rL, nL, 0.5, 1)
	m.addTri(iB3, iB0, iRL)

	// Underside soffit.
	m.addQuad(b3, b2, b1, b0, 0, 0, 1, 1)
}

func mtorRotateEuler(v mtorVec3, rx, ry, rz float64) mtorVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mtorVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mtorVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mtorVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mtorMeshes struct {
	primary *mtorSubmesh
	cap     *mtorSubmesh
	plaque  *mtorSubmesh
	rope    *mtorSubmesh
	shide   *mtorSubmesh
	stone   *mtorSubmesh
	moss    *mtorSubmesh
	glow    *mtorSubmesh
}

func mtorNewMeshes() *mtorMeshes {
	return &mtorMeshes{
		primary: &mtorSubmesh{},
		cap:     &mtorSubmesh{},
		plaque:  &mtorSubmesh{},
		rope:    &mtorSubmesh{},
		shide:   &mtorSubmesh{},
		stone:   &mtorSubmesh{},
		moss:    &mtorSubmesh{},
		glow:    &mtorSubmesh{},
	}
}

func (ms *mtorMeshes) all() []*mtorSubmesh {
	return []*mtorSubmesh{ms.primary, ms.cap, ms.plaque, ms.rope, ms.shide, ms.stone, ms.moss, ms.glow}
}

type mtorGateSpec struct {
	halfSpan     float64 // half distance between pillar bases
	height       float64 // height to bottom of kasagi/shimaki
	pillarBaseR  float64
	pillarTopR   float64
	cantInward   float64 // inward lean of each pillar top in meters
	kasagiHalfW  float64 // half width of top lintel
	kasagiCurve  float64 // upward sori curve amplitude at tips (0 for straight shinmei)
	kasagiH      float64
	kasagiDepth  float64
	nukiRatio    float64 // fraction of height where nuki sits
	nukiProtrude float64 // how far nuki extends past pillars (0 for shinmei)
	nukiH        float64
	nukiDepth    float64
	hasNemaki    bool
	hasShimaki   bool
	hasCapBeam   bool
	hasPlaque    bool
	hasButtress  bool
	isStone      bool
	isRuined     bool
	pillarSegs   int
}

func mtorGateSpecForPreset(preset string) mtorGateSpec {
	switch preset {
	case "shinmei":
		return mtorGateSpec{
			halfSpan:     1.60,
			height:       4.25,
			pillarBaseR:  0.17,
			pillarTopR:   0.155,
			cantInward:   0.0,
			kasagiHalfW:  2.35,
			kasagiCurve:  0.0,
			kasagiH:      0.30,
			kasagiDepth:  0.34,
			nukiRatio:    0.79,
			nukiProtrude: 0.0,
			nukiH:        0.22,
			nukiDepth:    0.16,
			hasNemaki:    false,
			hasShimaki:   false,
			hasCapBeam:   false,
			hasPlaque:    false,
			hasButtress:  false,
			isStone:      false,
			isRuined:     false,
			pillarSegs:   16,
		}
	case "ryobu":
		return mtorGateSpec{
			halfSpan:     1.95,
			height:       5.10,
			pillarBaseR:  0.24,
			pillarTopR:   0.20,
			cantInward:   0.16,
			kasagiHalfW:  3.05,
			kasagiCurve:  0.48,
			kasagiH:      0.34,
			kasagiDepth:  0.52,
			nukiRatio:    0.75,
			nukiProtrude: 0.58,
			nukiH:        0.28,
			nukiDepth:    0.22,
			hasNemaki:    true,
			hasShimaki:   true,
			hasCapBeam:   true,
			hasPlaque:    true,
			hasButtress:  true,
			isStone:      false,
			isRuined:     false,
			pillarSegs:   18,
		}
	case "stone":
		return mtorGateSpec{
			halfSpan:     1.55,
			height:       3.95,
			pillarBaseR:  0.22,
			pillarTopR:   0.175,
			cantInward:   0.14,
			kasagiHalfW:  2.42,
			kasagiCurve:  0.30,
			kasagiH:      0.32,
			kasagiDepth:  0.44,
			nukiRatio:    0.76,
			nukiProtrude: 0.36,
			nukiH:        0.24,
			nukiDepth:    0.20,
			hasNemaki:    false,
			hasShimaki:   true,
			hasCapBeam:   false,
			hasPlaque:    true,
			hasButtress:  false,
			isStone:      true,
			isRuined:     false,
			pillarSegs:   14,
		}
	case "corridor":
		return mtorGateSpec{
			halfSpan:     1.18,
			height:       3.20,
			pillarBaseR:  0.14,
			pillarTopR:   0.12,
			cantInward:   0.08,
			kasagiHalfW:  1.88,
			kasagiCurve:  0.26,
			kasagiH:      0.22,
			kasagiDepth:  0.32,
			nukiRatio:    0.77,
			nukiProtrude: 0.32,
			nukiH:        0.18,
			nukiDepth:    0.14,
			hasNemaki:    true,
			hasShimaki:   true,
			hasCapBeam:   true,
			hasPlaque:    true,
			hasButtress:  false,
			isStone:      false,
			isRuined:     false,
			pillarSegs:   14,
		}
	case "ruined":
		return mtorGateSpec{
			halfSpan:     1.62,
			height:       4.20,
			pillarBaseR:  0.20,
			pillarTopR:   0.17,
			cantInward:   0.13,
			kasagiHalfW:  2.55,
			kasagiCurve:  0.36,
			kasagiH:      0.28,
			kasagiDepth:  0.42,
			nukiRatio:    0.76,
			nukiProtrude: 0.44,
			nukiH:        0.23,
			nukiDepth:    0.18,
			hasNemaki:    true,
			hasShimaki:   true,
			hasCapBeam:   true,
			hasPlaque:    true,
			hasButtress:  false,
			isStone:      true,
			isRuined:     true,
			pillarSegs:   14,
		}
	default: // myojin
		return mtorGateSpec{
			halfSpan:     1.65,
			height:       4.45,
			pillarBaseR:  0.19,
			pillarTopR:   0.16,
			cantInward:   0.14,
			kasagiHalfW:  2.68,
			kasagiCurve:  0.42,
			kasagiH:      0.28,
			kasagiDepth:  0.44,
			nukiRatio:    0.76,
			nukiProtrude: 0.48,
			nukiH:        0.24,
			nukiDepth:    0.18,
			hasNemaki:    true,
			hasShimaki:   true,
			hasCapBeam:   true,
			hasPlaque:    true,
			hasButtress:  false,
			isStone:      false,
			isRuined:     false,
			pillarSegs:   16,
		}
	}
}

func mtorBuild(opts mtorOptions) (*scenemodel.Built, mtorReport, error) {
	ms := mtorNewMeshes()
	rng := mtorNewRNG(opts.seed)
	spec := mtorGateSpecForPreset(opts.preset)

	spacing := 1.45
	if opts.preset != "corridor" {
		spacing = 2.65
	}

	// Build sequential gates along -Z (first gate at z=0).
	for i := 0; i < opts.count; i++ {
		zOff := -float64(i) * spacing
		// Rope on the front gate (and every gate if count <= 2, or front gate for long corridors).
		gateRope := opts.rope && (i == 0 || opts.preset != "corridor")
		mtorBuildSingleGate(ms, spec, opts, rng, zOff, gateRope)
	}

	// Stepped stone path for corridor or multi-gate rows.
	if opts.preset == "corridor" || opts.count > 1 {
		mtorBuildStonePath(ms, spec, rng, opts.count, spacing)
	}

	// Flanking stone toro lanterns in front of the entrance gate.
	if opts.lanterns {
		lx := spec.halfSpan + 1.15
		lz := 0.85
		if spec.hasButtress {
			lx += 0.35
			lz += 0.45
		}
		mtorBuildStoneLantern(ms, mtorVec3{-lx, 0, lz}, opts.preset == "ruined" || opts.preset == "stone")
		mtorBuildStoneLantern(ms, mtorVec3{+lx, 0, lz}, opts.preset == "ruined" || opts.preset == "stone")
	}

	// Ruined preset fallen rubble and moss scatter around the base.
	if opts.preset == "ruined" {
		mtorBuildRuinedDebris(ms, spec, rng, opts.rope)
	}

	// Apply uniform scale and ground cleanly at Y=0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for i := range sm.positions {
			sm.positions[i].X *= float32(opts.scale)
			sm.positions[i].Y *= float32(opts.scale)
			sm.positions[i].Z *= float32(opts.scale)
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		shift := float32(-minY)
		for _, sm := range ms.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mtorBuildMaterials(opts)
	type mtorGroup struct {
		mesh *mtorSubmesh
		mat  scenemodel.Material
	}
	groups := []mtorGroup{
		{ms.primary, mats[0]},
		{ms.cap, mats[1]},
		{ms.plaque, mats[2]},
		{ms.rope, mats[3]},
		{ms.shide, mats[4]},
		{ms.stone, mats[5]},
		{ms.moss, mats[6]},
		{ms.glow, mats[7]},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("torii")
	if err := root.AddChild(node); err != nil {
		return nil, mtorReport{}, fmt.Errorf("gen mesh torii: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"torii": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "torii",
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

	rep := mtorReport{
		Preset:    opts.preset,
		Finish:    opts.finish,
		Scale:     opts.scale,
		Count:     opts.count,
		Rope:      opts.rope,
		Lanterns:  opts.lanterns,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtorCleanVec3(bMin),
		BoundsMax: mtorCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtorBuildSingleGate(ms *mtorMeshes, spec mtorGateSpec, opts mtorOptions, rng *mtorRNG, zOff float64, withRope bool) {
	// Subtle deterministic jitter for ruined gate.
	ruinTilt := 0.0
	if spec.isRuined {
		ruinTilt = rng.rangeFloat(0.03, 0.07)
	}

	leftBase := mtorVec3{-spec.halfSpan, 0, zOff}
	rightBase := mtorVec3{+spec.halfSpan, 0, zOff}
	leftTop := mtorVec3{-spec.halfSpan + spec.cantInward, spec.height, zOff}
	rightTop := mtorVec3{+spec.halfSpan - spec.cantInward + ruinTilt, spec.height - ruinTilt*0.6, zOff}

	// 1. Stone footings (kamebara) & black nemaki pillar base collars.
	for idx, base := range []mtorVec3{leftBase, rightBase} {
		top := leftTop
		if idx == 1 {
			top = rightTop
		}
		dir := top.sub(base).norm()

		if spec.isStone {
			// Stepped square carved granite plinths.
			ms.stone.addBox(mtorVec3{base.x, 0.14, base.z}, spec.pillarBaseR*3.4, 0.28, spec.pillarBaseR*3.4)
			ms.stone.addBox(mtorVec3{base.x, 0.34, base.z}, spec.pillarBaseR*2.6, 0.16, spec.pillarBaseR*2.6)
		} else {
			// Grounded octagonal granite footing ring.
			ms.stone.addFrustumSegment(
				mtorVec3{base.x, 0, base.z},
				mtorVec3{base.x, 0.14, base.z},
				spec.pillarBaseR*1.58,
				spec.pillarBaseR*1.42,
				8, true, true,
			)
		}

		pillarStartY := 0.12
		if spec.hasNemaki {
			// Tapered matte-black nemaki base collar wrapping lower pillar.
			nemakiH := spec.height * 0.17
			p0 := base.add(dir.mul(0.10))
			p1 := base.add(dir.mul(0.10 + nemakiH))
			ms.cap.addFrustumSegment(p0, p1, spec.pillarBaseR*1.26, spec.pillarBaseR*1.08, spec.pillarSegs, true, true)
			// Decorative brass/black top band on nemaki.
			ms.cap.addFrustumSegment(p1, p1.add(dir.mul(0.05)), spec.pillarBaseR*1.12, spec.pillarBaseR*1.02, spec.pillarSegs, false, true)
			pillarStartY = 0.10 + nemakiH
		}

		// Main cylindrical inward-canting pillar (hashira).
		pStart := base.add(dir.mul(pillarStartY))
		tStart := pillarStartY / spec.height
		rStart := spec.pillarBaseR*(1-tStart) + spec.pillarTopR*tStart
		ms.primary.addFrustumSegment(pStart, top, rStart, spec.pillarTopR, spec.pillarSegs, true, true)

		// Top collar ring (daiwa) beneath shimaki/kasagi.
		if spec.hasShimaki {
			daiwaP0 := top.sub(dir.mul(0.14))
			ms.cap.addFrustumSegment(daiwaP0, top, spec.pillarTopR*1.18, spec.pillarTopR*1.22, spec.pillarSegs, true, true)
		}

		// Moss around pillar base for stone/ruined/mossy finish.
		if spec.isStone || spec.isRuined || opts.finish == "mossy" {
			ms.moss.addBox(mtorVec3{base.x + rng.rangeFloat(-0.08, 0.08), 0.30, base.z + spec.pillarBaseR*1.05}, spec.pillarBaseR*1.2, 0.08, 0.14)
		}
	}

	// 2. Lower tie beam (nuki) & wedges (kusabi).
	nukiY := spec.height * spec.nukiRatio
	leftAtNuki := leftBase.add(leftTop.sub(leftBase).mul(spec.nukiRatio))
	rightAtNuki := rightBase.add(rightTop.sub(rightBase).mul(spec.nukiRatio))
	nukiSpan := (rightAtNuki.x - leftAtNuki.x) + 2.0*spec.nukiProtrude
	nukiCenter := mtorVec3{(leftAtNuki.x + rightAtNuki.x) * 0.5, nukiY, zOff}
	ms.primary.addBox(nukiCenter, nukiSpan, spec.nukiH, spec.nukiDepth)

	// Wedges (kusabi) on each side of the pillar-nuki intersection.
	if spec.nukiProtrude > 0 {
		for _, pNuki := range []mtorVec3{leftAtNuki, rightAtNuki} {
			ms.cap.addBox(mtorVec3{pNuki.x, nukiY + spec.nukiH*0.56, zOff}, spec.pillarTopR*2.55, 0.07, spec.nukiDepth*1.18)
			ms.cap.addBox(mtorVec3{pNuki.x, nukiY - spec.nukiH*0.56, zOff}, spec.pillarTopR*2.35, 0.06, spec.nukiDepth*1.12)
		}
	}

	// 3. Upper lintel (kasagi + shimaki + black cap beam).
	if spec.kasagiCurve > 0 {
		mtorBuildCurvedKasagi(ms, spec, opts, rng, zOff, ruinTilt)
	} else {
		// Straight Shinmei cylindrical/octagonal kasagi log.
		pL := mtorVec3{-spec.kasagiHalfW, spec.height + spec.kasagiH*0.48, zOff}
		pR := mtorVec3{+spec.kasagiHalfW, spec.height + spec.kasagiH*0.48, zOff}
		ms.primary.addFrustumSegment(pL, pR, spec.kasagiH*0.52, spec.kasagiH*0.52, 12, true, true)
	}

	// 4. Central gakuzuka strut & gilded inscribed name plaque.
	if spec.hasPlaque {
		strutBot := nukiY + spec.nukiH*0.5
		strutTop := spec.height + 0.04
		strutH := strutTop - strutBot
		if strutH > 0.1 {
			strutCY := (strutBot + strutTop) * 0.5
			ms.primary.addBox(mtorVec3{0, strutCY, zOff}, 0.22, strutH, spec.nukiDepth*1.05)

			// Framed front plaque facing +Z.
			plaqueH := strutH * 0.86
			plaqueW := plaqueH * 0.68
			plaqueZ := zOff + spec.nukiDepth*0.62
			// Outer matte-black frame.
			ms.cap.addBox(mtorVec3{0, strutCY, plaqueZ}, plaqueW+0.09, plaqueH+0.09, 0.05)
			// Gilded inner tablet face.
			ms.plaque.addBox(mtorVec3{0, strutCY, plaqueZ + 0.025}, plaqueW, plaqueH, 0.03)
			// Subtle vertical relief calligraphy bars on the plaque.
			for k := -1; k <= 1; k++ {
				barY := strutCY + float64(k)*plaqueH*0.24
				ms.cap.addBox(mtorVec3{0, barY, plaqueZ + 0.045}, plaqueW*0.42, plaqueH*0.12, 0.015)
			}
		}
	}

	// 5. Ryobu (Miyajima) 4-legged side buttress posts with hipped miniature roofs.
	if spec.hasButtress {
		mtorBuildRyobuButtresses(ms, spec, leftBase, rightBase, zOff)
	}

	// 6. Braided shimenawa rope & zigzag white paper shide.
	if withRope {
		mtorBuildShimenawa(ms, spec, rng, leftAtNuki, rightAtNuki, nukiY-spec.nukiH*0.62, zOff)
	}
}

func mtorBuildCurvedKasagi(ms *mtorMeshes, spec mtorGateSpec, opts mtorOptions, rng *mtorRNG, zOff, ruinTilt float64) {
	const segs = 24
	baseY := spec.height

	// Shimaki (lower curved under-beam in primary material).
	if spec.hasShimaki {
		shimakiHalfW := spec.kasagiHalfW * 0.90
		rings := make([][]mtorVec3, segs+1)
		for i := 0; i <= segs; i++ {
			u := -1.0 + 2.0*float64(i)/float64(segs) // -1..+1
			x := u * shimakiHalfW
			lift := spec.kasagiCurve * 0.68 * u * u * math.Abs(u)
			tiltY := -ruinTilt * 0.25 * (u + 1.0)
			y0 := baseY + lift + tiltY
			h := spec.kasagiH * 0.56
			dBot := spec.kasagiDepth * 0.62
			dTop := spec.kasagiDepth * 0.74
			rings[i] = []mtorVec3{
				{x, y0, zOff - dBot*0.5},
				{x, y0, zOff + dBot*0.5},
				{x, y0 + h, zOff + dTop*0.5},
				{x, y0 + h, zOff - dTop*0.5},
			}
		}
		ms.primary.addSweptProfile(rings)
	}

	// Main kasagi body (pentagonal/trapezoidal upturned lintel).
	kasagiBaseY := baseY
	if spec.hasShimaki {
		kasagiBaseY += spec.kasagiH * 0.52
	}
	kasagiRings := make([][]mtorVec3, segs+1)
	capRings := make([][]mtorVec3, segs+1)
	for i := 0; i <= segs; i++ {
		u := -1.0 + 2.0*float64(i)/float64(segs)
		x := u * spec.kasagiHalfW
		// Authentic upward sweep (sori) concentrated toward the eaves.
		absU := math.Abs(u)
		lift := spec.kasagiCurve * (0.28*u*u + 0.72*u*u*absU)
		tiltY := -ruinTilt * 0.25 * (u + 1.0)
		// Slightly flared angled ends along X.
		endFlare := 0.0
		if absU > 0.88 {
			endFlare = (absU - 0.88) * 0.55 * math.Copysign(1, u)
		}
		y0 := kasagiBaseY + lift + tiltY
		h := spec.kasagiH * (0.95 + 0.18*absU)
		dBot := spec.kasagiDepth * 0.78
		dTop := spec.kasagiDepth * (1.02 + 0.12*absU)
		kasagiRings[i] = []mtorVec3{
			{x, y0, zOff - dBot*0.5},
			{x, y0, zOff + dBot*0.5},
			{x + endFlare, y0 + h, zOff + dTop*0.5},
			{x + endFlare, y0 + h, zOff - dTop*0.5},
		}

		// Matte-black cap beam crowning the kasagi (roof flashing ridge).
		capY0 := y0 + h
		capH := spec.kasagiH * 0.42
		capD := dTop * 1.10
		capRings[i] = []mtorVec3{
			{x + endFlare, capY0, zOff - capD*0.5},
			{x + endFlare, capY0, zOff + capD*0.5},
			{x + endFlare*1.12, capY0 + capH*0.55, zOff + capD*0.42},
			{x + endFlare*1.12, capY0 + capH, zOff},
			{x + endFlare*1.12, capY0 + capH*0.55, zOff - capD*0.42},
		}
	}

	ms.primary.addSweptProfile(kasagiRings)
	if spec.hasCapBeam {
		ms.cap.addSweptProfile(capRings)
	} else {
		ms.primary.addSweptProfile(capRings)
	}

	// Moss cushions draped along the top of the kasagi for stone/ruined/mossy presets.
	if spec.isStone || spec.isRuined || opts.finish == "mossy" {
		patches := 5
		if spec.isRuined {
			patches = 8
		}
		for p := 0; p < patches; p++ {
			u := rng.rangeFloat(-0.82, 0.82)
			x := u * spec.kasagiHalfW
			absU := math.Abs(u)
			lift := spec.kasagiCurve * (0.28*u*u + 0.72*u*u*absU)
			tiltY := -ruinTilt * 0.25 * (u + 1.0)
			yTop := kasagiBaseY + lift + tiltY + spec.kasagiH*(0.95+0.18*absU) + spec.kasagiH*0.36
			mw := rng.rangeFloat(0.28, 0.62)
			mh := rng.rangeFloat(0.06, 0.13)
			md := spec.kasagiDepth * rng.rangeFloat(0.75, 1.05)
			ms.moss.addBox(mtorVec3{x, yTop, zOff + rng.rangeFloat(-0.04, 0.04)}, mw, mh, md)
		}
	}
}

func mtorBuildRyobuButtresses(ms *mtorMeshes, spec mtorGateSpec, leftBase, rightBase mtorVec3, zOff float64) {
	buttressOffsetZ := 0.88
	buttressH := spec.height * 0.56
	buttressR := spec.pillarBaseR * 0.62

	for _, base := range []mtorVec3{leftBase, rightBase} {
		for _, dz := range []float64{-buttressOffsetZ, +buttressOffsetZ} {
			bPos := mtorVec3{base.x, 0, zOff + dz}
			bTop := mtorVec3{base.x, buttressH, zOff + dz}

			// Stone footing + black nemaki collar for each chigo-bashira buttress post.
			ms.stone.addFrustumSegment(bPos, mtorVec3{bPos.x, 0.12, bPos.z}, buttressR*1.55, buttressR*1.38, 8, true, true)
			ms.cap.addFrustumSegment(mtorVec3{bPos.x, 0.10, bPos.z}, mtorVec3{bPos.x, 0.52, bPos.z}, buttressR*1.22, buttressR*1.06, 12, true, true)
			ms.primary.addFrustumSegment(mtorVec3{bPos.x, 0.50, bPos.z}, bTop, buttressR, buttressR*0.92, 12, true, true)

			// Miniature hipped matte-black roof capping the buttress post.
			ms.cap.addHipRoof(mtorVec3{bTop.x, bTop.y + 0.04, bTop.z}, buttressR*4.4, buttressR*4.8, buttressR*1.4, 0.34, 0.06)
		}

		// Two horizontal tie-beams connecting front buttress -> main pillar -> back buttress.
		for _, yRatio := range []float64{0.26, 0.44} {
			ty := spec.height * yRatio
			ms.primary.addBox(mtorVec3{base.x, ty, zOff}, spec.pillarBaseR*0.75, 0.18, buttressOffsetZ*2.38)
		}
	}
}

func mtorBuildShimenawa(ms *mtorMeshes, spec mtorGateSpec, rng *mtorRNG, leftP, rightP mtorVec3, attachY, zOff float64) {
	const ropeSegs = 28
	const ringSegs = 10

	xL := leftP.x + spec.pillarTopR*0.95
	xR := rightP.x - spec.pillarTopR*0.95
	if xR <= xL+0.3 {
		return
	}
	sag := (xR - xL) * 0.11
	ropeZ := zOff + spec.nukiDepth*0.62

	// Precompute catenary centerline points.
	pts := make([]mtorVec3, ropeSegs+1)
	radii := make([]float64, ropeSegs+1)
	for i := 0; i <= ropeSegs; i++ {
		t := float64(i) / float64(ropeSegs) // 0..1
		u := t*2.0 - 1.0                    // -1..+1
		x := xL + (xR-xL)*t
		y := attachY - sag*(1.0-u*u)
		if spec.isRuined {
			// Asymmetric weathered sag.
			y -= 0.12 * t
		}
		pts[i] = mtorVec3{x, y, ropeZ}
		// Classic shimenawa profile: thick braided belly in center, tapering at ends.
		radii[i] = 0.032 + 0.068*math.Pow(math.Max(0, 1.0-u*u), 0.72)
	}

	// Build braided tube with helical twist modulation.
	vertRings := make([][]uint32, ropeSegs+1)
	for i := 0; i <= ropeSegs; i++ {
		var tangent mtorVec3
		if i == 0 {
			tangent = pts[1].sub(pts[0]).norm()
		} else if i == ropeSegs {
			tangent = pts[ropeSegs].sub(pts[ropeSegs-1]).norm()
		} else {
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}
		fwd := mtorVec3{0, 0, 1}
		up := tangent.cross(fwd).norm()
		if up.y < 0 {
			up = up.mul(-1)
		}
		side := up.cross(tangent).norm()

		ring := make([]uint32, ringSegs+1)
		twist := float64(i) * 0.85
		for j := 0; j <= ringSegs; j++ {
			ft := float64(j) / float64(ringSegs)
			ang := ft * 2.0 * math.Pi
			// 3-strand braid lobe modulation.
			rMod := radii[i] * (1.0 + 0.16*math.Sin(3.0*ang+twist))
			radial := side.mul(math.Cos(ang)).add(up.mul(math.Sin(ang)))
			pos := pts[i].add(radial.mul(rMod))
			ring[j] = ms.rope.addVertex(pos, radial, float64(i)/float64(ropeSegs)*4.0, ft)
		}
		vertRings[i] = ring
	}
	for i := 0; i < ropeSegs; i++ {
		for j := 0; j < ringSegs; j++ {
			ms.rope.addTri(vertRings[i][j], vertRings[i+1][j+1], vertRings[i+1][j])
			ms.rope.addTri(vertRings[i][j], vertRings[i][j+1], vertRings[i+1][j+1])
		}
	}

	// Hanging folded zigzag white paper shide streamers.
	shideTs := []float64{0.20, 0.38, 0.62, 0.80}
	if spec.isRuined {
		// Leave only 2 hanging shide; others lie fallen on the ground.
		shideTs = []float64{0.24, 0.72}
	}
	for idx, t := range shideTs {
		si := int(math.Round(t * float64(ropeSegs)))
		if si < 1 {
			si = 1
		}
		if si >= ropeSegs {
			si = ropeSegs - 1
		}
		anchor := pts[si]
		anchor.y -= radii[si] * 0.85
		yaw := rng.rangeFloat(-0.18, 0.18)
		mtorBuildShideStreamer(ms.shide, anchor, 0.38, 0.085, yaw, idx%2 == 0)
	}
}

func mtorBuildShideStreamer(sm *mtorSubmesh, top mtorVec3, length, width, yaw float64, flip bool) {
	// 4 alternating folded paper segments forming the classic zigzag shide lightning silhouette.
	segH := length / 4.0
	thick := 0.008
	dir := 1.0
	if flip {
		dir = -1.0
	}
	cur := top
	for s := 0; s < 4; s++ {
		tilt := dir * 0.34
		if s%2 == 1 {
			tilt = -tilt
		}
		segW := width * (0.85 + 0.10*float64(s))
		center := mtorVec3{
			x: cur.x + math.Sin(tilt)*segH*0.5,
			y: cur.y - segH*0.5,
			z: cur.z,
		}
		sm.addOrientedBox(center, segW, segH*1.08, thick, 0, yaw, tilt)
		cur = mtorVec3{
			x: cur.x + math.Sin(tilt)*segH*0.85,
			y: cur.y - segH*0.92,
			z: cur.z,
		}
	}
}

func mtorBuildStoneLantern(ms *mtorMeshes, base mtorVec3, mossy bool) {
	// Traditional Japanese stone toro lantern grounded at base.y = 0.
	// 1. Hexagonal plinth base (kiso).
	ms.stone.addFrustumSegment(base, mtorVec3{base.x, 0.16, base.z}, 0.36, 0.32, 6, true, true)
	ms.stone.addFrustumSegment(mtorVec3{base.x, 0.16, base.z}, mtorVec3{base.x, 0.28, base.z}, 0.26, 0.18, 6, false, true)

	// 2. Cylindrical carved shaft (sao).
	ms.stone.addFrustumSegment(mtorVec3{base.x, 0.28, base.z}, mtorVec3{base.x, 1.02, base.z}, 0.13, 0.115, 10, false, true)

	// 3. Flared middle platform (chudai).
	ms.stone.addFrustumSegment(mtorVec3{base.x, 1.02, base.z}, mtorVec3{base.x, 1.18, base.z}, 0.14, 0.28, 6, false, true)
	ms.stone.addFrustumSegment(mtorVec3{base.x, 1.18, base.z}, mtorVec3{base.x, 1.24, base.z}, 0.28, 0.28, 6, false, true)

	// 4. Open 4-post fire-box (hibukuro) with glowing inner candle core.
	fbBot := 1.24
	fbTop := 1.56
	postOff := 0.14
	for _, dx := range []float64{-postOff, +postOff} {
		for _, dz := range []float64{-postOff, +postOff} {
			ms.stone.addBox(mtorVec3{base.x + dx, (fbBot + fbTop) * 0.5, base.z + dz}, 0.055, fbTop-fbBot, 0.055)
		}
	}
	ms.glow.addBox(mtorVec3{base.x, (fbBot + fbTop) * 0.5, base.z}, 0.14, 0.20, 0.14)

	// 5. Flared hexagonal pagoda roof (kasa) + lotus finial (hoju).
	ms.stone.addFrustumSegment(mtorVec3{base.x, fbTop, base.z}, mtorVec3{base.x, fbTop + 0.07, base.z}, 0.44, 0.36, 6, true, false)
	ms.stone.addFrustumSegment(mtorVec3{base.x, fbTop + 0.07, base.z}, mtorVec3{base.x, fbTop + 0.28, base.z}, 0.36, 0.08, 6, false, true)
	ms.stone.addFrustumSegment(mtorVec3{base.x, fbTop + 0.28, base.z}, mtorVec3{base.x, fbTop + 0.42, base.z}, 0.09, 0.015, 8, false, true)

	if mossy {
		ms.moss.addBox(mtorVec3{base.x + 0.10, fbTop + 0.16, base.z + 0.08}, 0.18, 0.05, 0.16)
	}
}

func mtorBuildStonePath(ms *mtorMeshes, spec mtorGateSpec, rng *mtorRNG, count int, spacing float64) {
	pathW := spec.halfSpan * 1.65
	startZ := 0.95
	endZ := -float64(count-1)*spacing - 0.95
	totalLen := startZ - endZ
	slabCount := int(math.Max(4, math.Round(totalLen/0.68)))
	slabLen := totalLen / float64(slabCount)

	for i := 0; i < slabCount; i++ {
		cz := startZ - (float64(i)+0.5)*slabLen
		// Slight stone-stepped elevation rise along the shrine approach path.
		slabH := 0.08 + 0.015*float64(i%2)
		gap := 0.04
		ms.stone.addBox(mtorVec3{0, slabH * 0.5, cz}, pathW-rng.rangeFloat(0, 0.04), slabH, slabLen-gap)
		// Low flanking stone curb blocks.
		ms.stone.addBox(mtorVec3{-pathW*0.5 - 0.11, 0.07, cz}, 0.18, 0.14, slabLen-gap*0.5)
		ms.stone.addBox(mtorVec3{+pathW*0.5 + 0.11, 0.07, cz}, 0.18, 0.14, slabLen-gap*0.5)
	}
}

func mtorBuildRuinedDebris(ms *mtorMeshes, spec mtorGateSpec, rng *mtorRNG, withRope bool) {
	// Scattered cracked stone blocks around the base.
	for i := 0; i < 7; i++ {
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		x := side*(spec.halfSpan+rng.rangeFloat(-0.6, 0.8)) + rng.rangeFloat(-0.25, 0.25)
		z := rng.rangeFloat(-0.95, 1.05)
		sx := rng.rangeFloat(0.18, 0.42)
		sy := rng.rangeFloat(0.10, 0.24)
		sz := rng.rangeFloat(0.16, 0.36)
		yaw := rng.rangeFloat(0, math.Pi)
		ms.stone.addOrientedBox(mtorVec3{x, sy * 0.5, z}, sx, sy, sz, 0, yaw, rng.rangeFloat(-0.12, 0.12))
		if i%2 == 1 {
			ms.moss.addOrientedBox(mtorVec3{x, sy + 0.025, z}, sx*0.75, 0.05, sz*0.75, 0, yaw, 0)
		}
	}

	// Fallen white paper shide strips resting near the ground.
	if withRope {
		for i := 0; i < 3; i++ {
			x := rng.rangeFloat(-spec.halfSpan*0.65, spec.halfSpan*0.65)
			z := rng.rangeFloat(0.25, 0.95)
			yaw := rng.rangeFloat(0, math.Pi)
			ms.shide.addOrientedBox(mtorVec3{x, 0.012, z}, 0.12, 0.012, 0.22, 0, yaw, 0)
		}
	}
}

func mtorBuildMaterials(opts mtorOptions) [8]scenemodel.Material {
	var primColor [3]float32
	var primRough, primMetal float32
	capColor := [3]float32{0.11, 0.11, 0.13}
	capRough, capMetal := float32(0.48), float32(0.18)
	plaqueColor := [3]float32{0.79, 0.61, 0.24}
	plaqueRough, plaqueMetal := float32(0.32), float32(0.76)

	switch opts.finish {
	case "cedar":
		primColor = [3]float32{0.72, 0.56, 0.38}
		primRough, primMetal = 0.74, 0.02
		capColor = [3]float32{0.26, 0.22, 0.18}
		capRough, capMetal = 0.72, 0.04
		plaqueColor = [3]float32{0.56, 0.46, 0.28}
		plaqueRough, plaqueMetal = 0.54, 0.42
	case "stone":
		primColor = [3]float32{0.56, 0.55, 0.53}
		primRough, primMetal = 0.88, 0.02
		capColor = [3]float32{0.24, 0.25, 0.26}
		capRough, capMetal = 0.80, 0.05
		plaqueColor = [3]float32{0.58, 0.50, 0.32}
		plaqueRough, plaqueMetal = 0.58, 0.38
	case "mossy":
		primColor = [3]float32{0.43, 0.45, 0.39}
		primRough, primMetal = 0.90, 0.02
		capColor = [3]float32{0.21, 0.23, 0.21}
		capRough, capMetal = 0.82, 0.06
		plaqueColor = [3]float32{0.52, 0.46, 0.28}
		plaqueRough, plaqueMetal = 0.60, 0.36
	case "dark":
		primColor = [3]float32{0.20, 0.18, 0.17}
		primRough, primMetal = 0.62, 0.06
		capColor = [3]float32{0.09, 0.09, 0.10}
		capRough, capMetal = 0.42, 0.24
	default: // vermilion
		primColor = [3]float32{0.78, 0.17, 0.11}
		primRough, primMetal = 0.38, 0.04
	}

	return [8]scenemodel.Material{
		{
			Name:      "torii_primary",
			BaseColor: math3d.Vec4{X: primColor[0], Y: primColor[1], Z: primColor[2], W: 1},
			Roughness: primRough,
			Metallic:  primMetal,
		},
		{
			Name:      "torii_cap",
			BaseColor: math3d.Vec4{X: capColor[0], Y: capColor[1], Z: capColor[2], W: 1},
			Roughness: capRough,
			Metallic:  capMetal,
		},
		{
			Name:      "torii_plaque",
			BaseColor: math3d.Vec4{X: plaqueColor[0], Y: plaqueColor[1], Z: plaqueColor[2], W: 1},
			Roughness: plaqueRough,
			Metallic:  plaqueMetal,
		},
		{
			Name:      "torii_rope",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.60, Z: 0.39, W: 1},
			Roughness: 0.92,
			Metallic:  0.0,
		},
		{
			Name:      "torii_shide",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.94, Z: 0.91, W: 1},
			Roughness: 0.85,
			Metallic:  0.0,
		},
		{
			Name:      "torii_stone",
			BaseColor: math3d.Vec4{X: 0.52, Y: 0.51, Z: 0.49, W: 1},
			Roughness: 0.88,
			Metallic:  0.02,
		},
		{
			Name:      "torii_moss",
			BaseColor: math3d.Vec4{X: 0.27, Y: 0.37, Z: 0.21, W: 1},
			Roughness: 0.94,
			Metallic:  0.0,
		},
		{
			Name:      "torii_lantern_glow",
			BaseColor: math3d.Vec4{X: 1.0, Y: 0.75, Z: 0.40, W: 1},
			Emissive:  math3d.Vec3{X: 1.6, Y: 1.05, Z: 0.42},
			Roughness: 0.25,
			Metallic:  0.0,
		},
	}
}

func mtorCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtorWriteGLB(outPath string, opts mtorOptions) (mtorReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtorReport{}, errors.New("gen mesh torii: output path is required")
	}

	built, rep, err := mtorBuild(opts)
	if err != nil {
		return mtorReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtorReport{}, fmt.Errorf("gen mesh torii: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mtorReport{}, fmt.Errorf("gen mesh torii: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshtorii-*.tmp")
	if err != nil {
		return mtorReport{}, fmt.Errorf("gen mesh torii: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return mtorReport{}, fmt.Errorf("gen mesh torii: write %s: %w", outPath, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return mtorReport{}, fmt.Errorf("gen mesh torii: close %s: %w", outPath, err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return mtorReport{}, fmt.Errorf("gen mesh torii: rename %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
