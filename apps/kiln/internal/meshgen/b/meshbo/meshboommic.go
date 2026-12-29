package meshbo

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
	mbmmcStyleStudio    = "studio"
	mbmmcStyleField     = "field"
	mbmmcStyleSoundCart = "soundcart"

	mbmmcDefaultStyle = mbmmcStyleStudio
	mbmmcDefaultAngle = 18.0
	mbmmcDefaultLit   = true
	mbmmcDefaultSeed  = int64(1)

	mbmmcMinDim   = 0.20
	mbmmcMaxDim   = 6.00
	mbmmcMinReach = 0.40
	mbmmcMaxReach = 6.00
	mbmmcMinAngle = -35.0
	mbmmcMaxAngle = 70.0
)

var MeshboommicCommand = &clikit.Command{
	Name:    "meshboommic",
	Summary: "Generate procedural film-set studio boom microphone stand, field recordist rig, and sound mixer cart GLBs",
	Define:  mbmmcDefine,
}

type mbmmcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Reach  float64
	Angle  float64
	Lit    bool
	Seed   int64
}

type mbmmcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Reach       float64    `json:"reach"`
	Angle       float64    `json:"angle"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"has_emissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"bounds_min"`
	BoundsMax   [3]float64 `json:"bounds_max"`
}

type mbmmcResult struct {
	clikit.Result
	mbmmcReport
}

func mbmmcStyleDefaults(style string) (width, depth, height, reach float64) {
	switch style {
	case mbmmcStyleField:
		return 0.82, 0.82, 1.70, 1.85
	case mbmmcStyleSoundCart:
		return 0.78, 0.62, 1.22, 1.65
	default:
		return 0.90, 0.90, 1.85, 2.30
	}
}

func mbmmcValidStyle(style string) bool {
	switch style {
	case mbmmcStyleStudio, mbmmcStyleField, mbmmcStyleSoundCart:
		return true
	default:
		return false
	}
}

func mbmmcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		reach   float64
		angle   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbmmcDefaultStyle, "boom mic rig `style`: studio, field, or soundcart")
	fs.Float64Var(&width, "width", 0, "base or cart `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "base or cart `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "stand column or cart `height` in meters (0 uses style default)")
	fs.Float64Var(&reach, "reach", 0, "telescoping boom extension `reach` in meters (0 uses style default)")
	fs.Float64Var(&angle, "angle", mbmmcDefaultAngle, "boom pole elevation `angle` in degrees [-35, 70]")
	fs.BoolVar(&lit, "lit", mbmmcDefaultLit, "enable emissive backlit VU meters, LCD display, and tally LEDs")
	fs.Int64Var(&seed, "seed", mbmmcDefaultSeed, "deterministic PRNG `seed` for windscreen fuzz, cable coil, and fader positions")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boommic takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boommic needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mbmmcValidStyle(style) {
			return clikit.Usagef("-style must be studio, field, or soundcart, got %q", style)
		}

		var widthSet, depthSet, heightSet, reachSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			case "reach":
				reachSet = true
			}
		})

		defW, defD, defH, defR := mbmmcStyleDefaults(style)
		if !widthSet {
			width = defW
		} else if math.IsNaN(width) || math.IsInf(width, 0) || width < mbmmcMinDim || width > mbmmcMaxDim {
			return clikit.Usagef("-width must be finite in [%.2f, %.2f], got %v", mbmmcMinDim, mbmmcMaxDim, width)
		}
		if !depthSet {
			depth = defD
		} else if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mbmmcMinDim || depth > mbmmcMaxDim {
			return clikit.Usagef("-depth must be finite in [%.2f, %.2f], got %v", mbmmcMinDim, mbmmcMaxDim, depth)
		}
		if !heightSet {
			height = defH
		} else if math.IsNaN(height) || math.IsInf(height, 0) || height < mbmmcMinDim || height > mbmmcMaxDim {
			return clikit.Usagef("-height must be finite in [%.2f, %.2f], got %v", mbmmcMinDim, mbmmcMaxDim, height)
		}
		if !reachSet {
			reach = defR
		} else if math.IsNaN(reach) || math.IsInf(reach, 0) || reach < mbmmcMinReach || reach > mbmmcMaxReach {
			return clikit.Usagef("-reach must be finite in [%.2f, %.2f], got %v", mbmmcMinReach, mbmmcMaxReach, reach)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < mbmmcMinAngle || angle > mbmmcMaxAngle {
			return clikit.Usagef("-angle must be finite in [%.0f, %.0f], got %v", mbmmcMinAngle, mbmmcMaxAngle, angle)
		}

		opts := mbmmcOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Reach:  reach,
			Angle:  angle,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mbmmcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbmmcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshboommic"},
			mbmmcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, reach=%.2f, angle=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Reach, rep.Angle, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mbmmcRNG is a deterministic xorshift64* PRNG for repeatable procedural detail.
type mbmmcRNG struct {
	state uint64
}

func mbmmcNewRNG(seed int64) *mbmmcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mbmmcRNG{state: s}
}

func (r *mbmmcRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbmmcRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mbmmcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mbmmcVec3 struct {
	x, y, z float64
}

func (v mbmmcVec3) add(o mbmmcVec3) mbmmcVec3 {
	return mbmmcVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mbmmcVec3) sub(o mbmmcVec3) mbmmcVec3 {
	return mbmmcVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mbmmcVec3) scale(s float64) mbmmcVec3 {
	return mbmmcVec3{v.x * s, v.y * s, v.z * s}
}

func (v mbmmcVec3) dot(o mbmmcVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mbmmcVec3) cross(o mbmmcVec3) mbmmcVec3 {
	return mbmmcVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mbmmcVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mbmmcVec3) norm() mbmmcVec3 {
	l := v.len()
	if l < 1e-12 {
		return mbmmcVec3{0, 1, 0}
	}
	inv := 1.0 / l
	return mbmmcVec3{v.x * inv, v.y * inv, v.z * inv}
}

func mbmmcRotateXYZ(v mbmmcVec3, rx, ry, rz float64) mbmmcVec3 {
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

func mbmmcCleanVec3(v [3]float64) [3]float64 {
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

// mbmmcSubmesh accumulates indexed triangles with unit normals and UVs.
type mbmmcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbmmcSubmesh) addVertex(p, n mbmmcVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbmmcSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbmmcSubmesh) addQuad(a, b, c, d mbmmcVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mbmmcSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mbmmcSubmesh) addRotBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	center := mbmmcVec3{cx, cy, cz}
	xf := func(x, y, z float64) mbmmcVec3 {
		return mbmmcRotateXYZ(mbmmcVec3{x, y, z}, rx, ry, rz).add(center)
	}
	// 8 corners
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	// Outward CCW faces
	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

func mbmmcOrthoBasis(dir mbmmcVec3) (mbmmcVec3, mbmmcVec3) {
	up := mbmmcVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		up = mbmmcVec3{1, 0, 0}
	}
	u := up.cross(dir).norm()
	v := dir.cross(u).norm()
	return u, v
}

// addCylinderBetween adds a closed frustum/cylinder from p0 to p1 with radii r0 and r1.
func (m *mbmmcSubmesh) addCylinderBetween(p0, p1 mbmmcVec3, r0, r1 float64, segs int) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-7 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	dir := axis.scale(1.0 / length)
	u, v := mbmmcOrthoBasis(dir)

	ring0 := make([]mbmmcVec3, segs)
	ring1 := make([]mbmmcVec3, segs)
	norms := make([]mbmmcVec3, segs)
	slope := (r0 - r1) / length

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.scale(ca).add(v.scale(sa))
		ring0[i] = p0.add(rad.scale(r0))
		ring1[i] = p1.add(rad.scale(r1))
		norms[i] = rad.add(dir.scale(slope)).norm()
	}

	// Side quads with smooth radial normals.
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i00 := m.addVertex(ring0[i], norms[i], u0, 0)
		i10 := m.addVertex(ring0[j], norms[j], u1, 0)
		i11 := m.addVertex(ring1[j], norms[j], u1, 1)
		i01 := m.addVertex(ring1[i], norms[i], u0, 1)
		m.addTri(i00, i10, i11)
		m.addTri(i00, i11, i01)
	}

	// Bottom cap (normal = -dir)
	if r0 > 1e-6 {
		nBot := dir.scale(-1)
		cBot := m.addVertex(p0, nBot, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring0[j], nBot, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			ib := m.addVertex(ring0[i], nBot, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			m.addTri(cBot, ia, ib)
		}
	}

	// Top cap (normal = +dir)
	if r1 > 1e-6 {
		nTop := dir
		cTop := m.addVertex(p1, nTop, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			ia := m.addVertex(ring1[i], nTop, 0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(segs)))
			ib := m.addVertex(ring1[j], nTop, 0.5+0.5*math.Cos(2*math.Pi*float64(j)/float64(segs)), 0.5+0.5*math.Sin(2*math.Pi*float64(j)/float64(segs)))
			m.addTri(cTop, ia, ib)
		}
	}
}

// addTubePath sweeps a circular tube along pts using parallel transport frames.
func (m *mbmmcSubmesh) addTubePath(pts []mbmmcVec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 {
		return
	}
	if segs < 5 {
		segs = 5
	}

	// Compute tangents per vertex.
	nPts := len(pts)
	tangents := make([]mbmmcVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mbmmcVec3
		if i == 0 {
			t = pts[1].sub(pts[0])
		} else if i == nPts-1 {
			t = pts[nPts-1].sub(pts[nPts-2])
		} else {
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	uVecs := make([]mbmmcVec3, nPts)
	vVecs := make([]mbmmcVec3, nPts)
	uVecs[0], vVecs[0] = mbmmcOrthoBasis(tangents[0])

	for i := 1; i < nPts; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		// Project previous U onto plane orthogonal to tCur.
		proj := uVecs[i-1].sub(tCur.scale(uVecs[i-1].dot(tCur)))
		if proj.len() < 1e-5 {
			uVecs[i], vVecs[i] = mbmmcOrthoBasis(tCur)
		} else {
			uVecs[i] = proj.norm()
			vVecs[i] = tCur.cross(uVecs[i]).norm()
			_ = tPrev
		}
	}

	rings := make([][]mbmmcVec3, nPts)
	norms := make([][]mbmmcVec3, nPts)
	for i := 0; i < nPts; i++ {
		rings[i] = make([]mbmmcVec3, segs)
		norms[i] = make([]mbmmcVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			rad := uVecs[i].scale(math.Cos(ang)).add(vVecs[i].scale(math.Sin(ang)))
			rings[i][s] = pts[i].add(rad.scale(radius))
			norms[i][s] = rad.norm()
		}
	}

	for i := 0; i < nPts-1; i++ {
		v0 := float64(i) / float64(nPts-1)
		v1 := float64(i+1) / float64(nPts-1)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			i00 := m.addVertex(rings[i][s], norms[i][s], u0, v0)
			i10 := m.addVertex(rings[i][sn], norms[i][sn], u1, v0)
			i11 := m.addVertex(rings[i+1][sn], norms[i+1][sn], u1, v1)
			i01 := m.addVertex(rings[i+1][s], norms[i+1][s], u0, v1)
			m.addTri(i00, i10, i11)
			m.addTri(i00, i11, i01)
		}
	}

	// End caps
	nStart := tangents[0].scale(-1)
	cStart := m.addVertex(pts[0], nStart, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		ia := m.addVertex(rings[0][sn], nStart, 0.5, 0.5)
		ib := m.addVertex(rings[0][s], nStart, 0.5, 0.5)
		m.addTri(cStart, ia, ib)
	}
	nEnd := tangents[nPts-1]
	cEnd := m.addVertex(pts[nPts-1], nEnd, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		ia := m.addVertex(rings[nPts-1][s], nEnd, 0.5, 0.5)
		ib := m.addVertex(rings[nPts-1][sn], nEnd, 0.5, 0.5)
		m.addTri(cEnd, ia, ib)
	}
}

// addCapsuleBetween creates an elongated windscreen capsule between p0 and p1
// with optional deterministic organic fur-tuft radial perturbation.
func (m *mbmmcSubmesh) addCapsuleBetween(p0, p1 mbmmcVec3, radius float64, segs, rings int, fuzzAmp float64, rng *mbmmcRNG) {
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-6 || radius <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if rings < 8 {
		rings = 8
	}
	dir := axis.scale(1.0 / length)
	u, v := mbmmcOrthoBasis(dir)

	// Build ring samples from pole 0 (p0 - dir*radius*0.85) to pole 1 (p1 + dir*radius*0.85).
	capLen := radius * 0.85
	grid := make([][]mbmmcVec3, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		var along, radScale float64
		if t < 0.25 {
			phi := (t / 0.25) * (math.Pi * 0.5)
			along = -capLen * math.Cos(phi)
			radScale = math.Sin(phi)
		} else if t > 0.75 {
			phi := ((t - 0.75) / 0.25) * (math.Pi * 0.5)
			along = length + capLen*math.Sin(phi)
			radScale = math.Cos(phi)
		} else {
			midT := (t - 0.25) / 0.5
			along = midT * length
			// Subtle organic swell in middle of blimp/deadcat.
			radScale = 1.0 + 0.04*math.Sin(midT*math.Pi)
		}
		center := p0.add(dir.scale(along))
		grid[r] = make([]mbmmcVec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			fuzz := 1.0
			if fuzzAmp > 0 && r > 0 && r < rings && rng != nil {
				fuzz = 1.0 + rng.rangeF(-fuzzAmp, fuzzAmp)
			}
			rr := radius * radScale * fuzz
			radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
			grid[r][s] = center.add(radial.scale(rr))
		}
	}

	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			a := grid[r][s]
			b := grid[r][sn]
			c := grid[r+1][sn]
			d := grid[r+1][s]
			if r == 0 {
				n := a.sub(b).cross(c.sub(b)).norm()
				if n.dot(dir.scale(-1)) < 0 {
					n = n.scale(-1)
				}
				ia := m.addVertex(a, n, u0, v0)
				ic := m.addVertex(c, n, u1, v1)
				id := m.addVertex(d, n, u0, v1)
				m.addTri(ia, ic, id)
			} else if r == rings-1 {
				n := b.sub(a).cross(c.sub(a)).norm()
				if n.dot(dir) < 0 {
					n = n.scale(-1)
				}
				ia := m.addVertex(a, n, u0, v0)
				ib := m.addVertex(b, n, u1, v0)
				ic := m.addVertex(c, n, u1, v1)
				m.addTri(ia, ib, ic)
			} else {
				m.addQuad(a, b, c, d, u0, v0, u1, v1)
			}
		}
	}
}

// mbmmcBuckets groups geometry by PBR material slot.
type mbmmcBuckets struct {
	carbon     mbmmcSubmesh
	aluminum   mbmmcSubmesh
	steel      mbmmcSubmesh
	rubber     mbmmcSubmesh
	windscreen mbmmcSubmesh
	brass      mbmmcSubmesh
	fabric     mbmmcSubmesh
	meterGlow  mbmmcSubmesh
	tallyLED   mbmmcSubmesh
}

func (b *mbmmcBuckets) all() []*mbmmcSubmesh {
	return []*mbmmcSubmesh{
		&b.carbon,
		&b.aluminum,
		&b.steel,
		&b.rubber,
		&b.windscreen,
		&b.brass,
		&b.fabric,
		&b.meterGlow,
		&b.tallyLED,
	}
}

// mbmmcAddCaster adds a rolling locking caster whose tire rests at baseY.
func mbmmcAddCaster(b *mbmmcBuckets, x, baseY, z, wheelR, wheelW, yaw float64) {
	cy := baseY + wheelR
	// Tire
	wDir := mbmmcVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
	p0 := mbmmcVec3{x, cy, z}.sub(wDir.scale(wheelW * 0.5))
	p1 := mbmmcVec3{x, cy, z}.add(wDir.scale(wheelW * 0.5))
	b.rubber.addCylinderBetween(p0, p1, wheelR, wheelR, 14)

	// Inner hub + axle
	pHub0 := mbmmcVec3{x, cy, z}.sub(wDir.scale(wheelW * 0.56))
	pHub1 := mbmmcVec3{x, cy, z}.add(wDir.scale(wheelW * 0.56))
	b.aluminum.addCylinderBetween(pHub0, pHub1, wheelR*0.46, wheelR*0.46, 10)
	b.brass.addCylinderBetween(
		mbmmcVec3{x, cy, z}.sub(wDir.scale(wheelW*0.72)),
		mbmmcVec3{x, cy, z}.add(wDir.scale(wheelW*0.72)),
		wheelR*0.18, wheelR*0.18, 8,
	)

	// Fork arms and swivel plate
	forkTopY := cy + wheelR*1.22
	sideOff := wheelW*0.5 + 0.008
	for _, sign := range []float64{-1, 1} {
		armBot := mbmmcVec3{x, cy, z}.add(wDir.scale(sign * sideOff))
		armTop := mbmmcVec3{x, forkTopY, z}.add(wDir.scale(sign * sideOff * 0.72))
		b.steel.addCylinderBetween(armBot, armTop, 0.007, 0.008, 6)
	}
	b.steel.addCylinderBetween(
		mbmmcVec3{x, forkTopY, z},
		mbmmcVec3{x, forkTopY + 0.018, z},
		wheelR*0.72, wheelR*0.72, 10,
	)

	// Brake lever tab sticking out behind caster
	fwd := mbmmcVec3{math.Cos(yaw), 0, math.Sin(yaw)}
	brakeStart := mbmmcVec3{x, forkTopY - 0.01, z}.sub(fwd.scale(wheelR * 0.45))
	brakeEnd := brakeStart.sub(fwd.scale(wheelR * 0.95)).add(mbmmcVec3{0, -wheelR * 0.35, 0})
	b.steel.addCylinderBetween(brakeStart, brakeEnd, 0.006, 0.008, 6)
}

// mbmmcAddHeadphones hangs a pair of closed-back studio headphones on a hook at (hx, hy, hz).
func mbmmcAddHeadphones(b *mbmmcBuckets, hx, hy, hz, facingYaw float64) {
	// Hook pin
	hookDir := mbmmcVec3{math.Cos(facingYaw), 0, math.Sin(facingYaw)}
	sideDir := mbmmcVec3{-math.Sin(facingYaw), 0, math.Cos(facingYaw)}
	b.steel.addCylinderBetween(
		mbmmcVec3{hx, hy, hz}.sub(hookDir.scale(0.03)),
		mbmmcVec3{hx, hy, hz}.add(hookDir.scale(0.055)),
		0.006, 0.006, 8,
	)
	b.brass.addCylinderBetween(
		mbmmcVec3{hx, hy, hz}.add(hookDir.scale(0.055)),
		mbmmcVec3{hx, hy + 0.016, hz}.add(hookDir.scale(0.062)),
		0.006, 0.007, 8,
	)

	// Headband arc hanging down from hook
	bandCenter := mbmmcVec3{hx, hy - 0.075, hz}.add(hookDir.scale(0.025))
	arcPts := make([]mbmmcVec3, 13)
	for i := 0; i < 13; i++ {
		t := float64(i) / 12.0
		ang := -math.Pi*0.18 + t*math.Pi*1.36
		pt := bandCenter.
			add(sideDir.scale(math.Cos(ang) * 0.072)).
			add(mbmmcVec3{0, math.Sin(ang) * 0.075, 0})
		arcPts[i] = pt
	}
	b.rubber.addTubePath(arcPts, 0.009, 8)

	// Earcups on left and right ends of headband
	for _, sign := range []float64{-1, 1} {
		cupCenter := bandCenter.add(sideDir.scale(sign * 0.068)).add(mbmmcVec3{0, -0.052, 0})
		// Yoke stem
		stemTop := bandCenter.add(sideDir.scale(sign * 0.072)).add(mbmmcVec3{0, -0.012, 0})
		b.aluminum.addCylinderBetween(stemTop, cupCenter, 0.005, 0.005, 6)
		// Outer shell
		shellOut := cupCenter.add(sideDir.scale(sign * 0.018))
		shellIn := cupCenter.sub(sideDir.scale(sign * 0.006))
		b.steel.addCylinderBetween(shellIn, shellOut, 0.038, 0.030, 12)
		// Ear cushion
		padIn := cupCenter.sub(sideDir.scale(sign * 0.022))
		b.rubber.addCylinderBetween(padIn, shellIn, 0.036, 0.039, 12)
	}
}

// mbmmcAddBoomAssembly builds the telescoping carbon boom pole, shock mount,
// fuzzy deadcat windscreen, optional rear counterweight, and coiled XLR cable.
func mbmmcAddBoomAssembly(b *mbmmcBuckets, pivot mbmmcVec3, reach, angleDeg float64, withCounterweight bool, cableAnchor mbmmcVec3, rng *mbmmcRNG) {
	rad := angleDeg * math.Pi / 180.0
	dir := mbmmcVec3{math.Cos(rad), math.Sin(rad), 0}.norm()
	upNorm := mbmmcVec3{-math.Sin(rad), math.Cos(rad), 0}.norm()
	sideZ := mbmmcVec3{0, 0, 1}

	// Pivot knuckle / cradle clamp
	b.steel.addCylinderBetween(
		pivot.sub(sideZ.scale(0.048)),
		pivot.add(sideZ.scale(0.048)),
		0.032, 0.032, 12,
	)
	// Tension locking knob on side of pivot
	b.brass.addCylinderBetween(
		pivot.add(sideZ.scale(0.048)),
		pivot.add(sideZ.scale(0.078)),
		0.014, 0.019, 10,
	)

	// Rear boom tail & optional counterweight
	rearLen := 0.34
	if withCounterweight {
		rearLen = math.Max(0.46, reach*0.26)
	}
	rearTip := pivot.sub(dir.scale(rearLen))
	b.carbon.addCylinderBetween(rearTip, pivot.add(dir.scale(0.08)), 0.017, 0.017, 12)

	if withCounterweight {
		cwStart := pivot.sub(dir.scale(rearLen * 0.58))
		cwEnd := pivot.sub(dir.scale(rearLen * 0.94))
		b.steel.addCylinderBetween(cwStart, cwEnd, 0.044, 0.044, 14)
		b.brass.addCylinderBetween(
			cwStart.add(dir.scale(0.012)),
			cwStart.sub(dir.scale(0.014)),
			0.028, 0.028, 12,
		)
	} else {
		// Rubber butt cap + rear XLR tail plug
		b.rubber.addCylinderBetween(rearTip.sub(dir.scale(0.035)), rearTip, 0.019, 0.018, 10)
		b.brass.addCylinderBetween(rearTip.sub(dir.scale(0.055)), rearTip.sub(dir.scale(0.035)), 0.011, 0.011, 8)
	}

	// 4 telescoping carbon-fiber boom stages with twist-lock collars
	stages := 4
	stageFrac := [4]float64{0.34, 0.26, 0.22, 0.18}
	stageRad := [4]float64{0.016, 0.0135, 0.011, 0.0088}
	curDist := 0.06
	for i := 0; i < stages; i++ {
		segLen := (reach - 0.06) * stageFrac[i]
		pStart := pivot.add(dir.scale(curDist))
		pEnd := pivot.add(dir.scale(curDist + segLen))
		b.carbon.addCylinderBetween(pStart, pEnd, stageRad[i], stageRad[i], 12)

		// Knurled twist-lock collar between telescoping stages
		if i < stages-1 {
			collarA := pEnd.sub(dir.scale(0.022))
			collarB := pEnd.add(dir.scale(0.022))
			b.rubber.addCylinderBetween(collarA, collarB, stageRad[i]+0.0045, stageRad[i]+0.0045, 12)
			b.brass.addCylinderBetween(
				pEnd.sub(dir.scale(0.005)),
				pEnd.add(dir.scale(0.005)),
				stageRad[i]+0.0052, stageRad[i]+0.0052, 12,
			)
		}
		curDist += segLen
	}

	tip := pivot.add(dir.scale(reach))

	// Swivel pistol-grip / shock-mount suspension assembly below boom tip
	mountDrop := mbmmcVec3{0, -0.075, 0}
	shockCenter := tip.add(mountDrop)
	// Brass thread adapter & swivel joint
	b.brass.addCylinderBetween(tip.sub(dir.scale(0.015)), tip.add(dir.scale(0.025)), 0.010, 0.010, 10)
	b.steel.addCylinderBetween(tip.add(dir.scale(0.012)), shockCenter.add(mbmmcVec3{0, 0.018, 0}), 0.011, 0.013, 10)
	b.brass.addCylinderBetween(
		tip.add(mbmmcVec3{0, -0.025, -0.022}),
		tip.add(mbmmcVec3{0, -0.025, 0.022}),
		0.009, 0.009, 8,
	)

	// Shock-mount lyre cradle (2 steel hoops + elastic rubber suspension bands)
	micAxis := mbmmcVec3{math.Cos(rad * 0.35), math.Sin(rad * 0.35), 0}.norm()
	for _, off := range []float64{-0.065, 0.065} {
		hoopCenter := shockCenter.add(micAxis.scale(off))
		b.steel.addCylinderBetween(
			hoopCenter.sub(micAxis.scale(0.008)),
			hoopCenter.add(micAxis.scale(0.008)),
			0.036, 0.036, 12,
		)
		// Elastic suspension bands
		b.rubber.addCylinderBetween(
			hoopCenter.add(mbmmcVec3{0, 0.032, 0.016}),
			hoopCenter.add(mbmmcVec3{0, -0.032, -0.016}),
			0.0035, 0.0035, 6,
		)
		b.rubber.addCylinderBetween(
			hoopCenter.add(mbmmcVec3{0, 0.032, -0.016}),
			hoopCenter.add(mbmmcVec3{0, -0.032, 0.016}),
			0.0035, 0.0035, 6,
		)
	}
	// Spine rail connecting shock mount hoops
	b.steel.addCylinderBetween(
		shockCenter.sub(micAxis.scale(0.085)).add(mbmmcVec3{0, 0.030, 0}),
		shockCenter.add(micAxis.scale(0.085)).add(mbmmcVec3{0, 0.030, 0}),
		0.008, 0.008, 8,
	)

	// Blimp / Fuzzy Deadcat Windscreen capsule
	blimpBack := shockCenter.sub(micAxis.scale(0.14))
	blimpFront := shockCenter.add(micAxis.scale(0.18))
	b.windscreen.addCapsuleBetween(blimpBack, blimpFront, 0.056, 16, 14, 0.07, rng)

	// Rear XLR plug exiting blimp
	xlrExit := blimpBack.sub(micAxis.scale(0.055))
	b.brass.addCylinderBetween(blimpBack.sub(micAxis.scale(0.03)), xlrExit, 0.009, 0.008, 8)

	// Coiled XLR cable wrapping along the boom pole and drooping down to cableAnchor
	coilPts := make([]mbmmcVec3, 0, 56)
	coilPts = append(coilPts, xlrExit)
	// Small service loop from blimp up to boom pole
	coilPts = append(coilPts, tip.add(mbmmcVec3{0, -0.025, 0.028}))

	turns := 7.0 + rng.rangeF(-0.5, 0.8)
	wrapSteps := 36
	for i := 0; i <= wrapSteps; i++ {
		t := float64(i) / float64(wrapSteps)
		dist := reach - 0.06 - t*(reach-0.12)
		ang := t * turns * 2.0 * math.Pi
		wrapR := 0.022 + 0.004*t
		pt := pivot.add(dir.scale(dist)).
			add(upNorm.scale(math.Cos(ang) * wrapR)).
			add(sideZ.scale(math.Sin(ang) * wrapR))
		coilPts = append(coilPts, pt)
	}

	// Catenary drop from pivot down to cableAnchor
	dropStart := pivot.add(mbmmcVec3{0, -0.02, 0.022})
	dropSteps := 14
	for i := 1; i <= dropSteps; i++ {
		t := float64(i) / float64(dropSteps)
		p := dropStart.scale(1.0 - t).add(cableAnchor.scale(t))
		sag := math.Sin(t*math.Pi) * (0.14 + rng.rangeF(0, 0.03))
		sway := math.Sin(t*math.Pi*2.0) * 0.025
		p.y -= sag
		p.z += sway
		coilPts = append(coilPts, p)
	}
	b.rubber.addTubePath(coilPts, 0.0052, 7)

	// XLR connector at cableAnchor
	b.brass.addCylinderBetween(
		cableAnchor.add(mbmmcVec3{0, 0.022, 0}),
		cableAnchor.sub(mbmmcVec3{0, 0.012, 0}),
		0.008, 0.008, 8,
	)
}

// mbmmcAddMixerDeck adds a brushed-metal audio mixer console with faders, rotary knobs,
// backlit VU/LCD screen, and tally LEDs.
func mbmmcAddMixerDeck(b *mbmmcBuckets, cx, cy, cz, w, d, h, slopeRad float64, channels int, rng *mbmmcRNG) {
	// Main enclosure
	b.steel.addRotBox(cx, cy, cz, w, h, d, slopeRad, 0, 0)
	// Brushed aluminum side cheeks
	for _, sign := range []float64{-1, 1} {
		b.aluminum.addRotBox(cx+sign*(w*0.5+0.008), cy+0.004, cz, 0.016, h+0.012, d+0.012, slopeRad, 0, 0)
	}

	// Helper to map local deck surface coordinates (lx, ly, lz) into world space
	deckPt := func(lx, ly, lz float64) mbmmcVec3 {
		return mbmmcRotateXYZ(mbmmcVec3{lx, ly, lz}, slopeRad, 0, 0).add(mbmmcVec3{cx, cy, cz})
	}
	topY := h * 0.5

	// Backlit VU / waveform LCD screen near rear of deck (-Z)
	scrW := w * 0.56
	scrD := d * 0.24
	scrZ := -d * 0.28
	scrCenter := deckPt(-w*0.14, topY+0.005, scrZ)
	b.steel.addRotBox(scrCenter.x, scrCenter.y, scrCenter.z, scrW+0.018, 0.010, scrD+0.016, slopeRad, 0, 0)
	scrGlow := deckPt(-w*0.14, topY+0.009, scrZ)
	b.meterGlow.addRotBox(scrGlow.x, scrGlow.y, scrGlow.z, scrW, 0.006, scrD, slopeRad, 0, 0)

	// Red REC / peak tally LED cluster on right rear of deck
	for i := 0; i < 3; i++ {
		ledPos := deckPt(w*0.24+float64(i)*0.036, topY+0.010, scrZ)
		b.tallyLED.addRotBox(ledPos.x, ledPos.y, ledPos.z, 0.016, 0.010, 0.016, slopeRad, 0, 0)
	}

	// Channel strips: fader tracks, fader caps, rotary EQ/gain knobs, and mini meter strips
	if channels < 2 {
		channels = 2
	}
	spanW := w * 0.84
	for c := 0; c < channels; c++ {
		t := 0.5
		if channels > 1 {
			t = float64(c) / float64(channels-1)
		}
		lx := -spanW*0.5 + t*spanW

		// Rotary gain knob row
		knobBase := deckPt(lx, topY+0.004, -d*0.04)
		knobTop := deckPt(lx, topY+0.022, -d*0.04)
		b.rubber.addCylinderBetween(knobBase, knobTop, 0.011, 0.009, 8)
		b.brass.addCylinderBetween(
			deckPt(lx, topY+0.018, -d*0.04),
			deckPt(lx, topY+0.024, -d*0.04),
			0.008, 0.008, 8,
		)

		// Channel backlit LED bar next to fader
		barPos := deckPt(lx+0.014, topY+0.006, d*0.18)
		b.meterGlow.addRotBox(barPos.x, barPos.y, barPos.z, 0.006, 0.005, d*0.22, slopeRad, 0, 0)

		// Fader slot track
		slotPos := deckPt(lx, topY+0.003, d*0.22)
		b.carbon.addRotBox(slotPos.x, slotPos.y, slotPos.z, 0.007, 0.005, d*0.30, slopeRad, 0, 0)

		// Fader cap at deterministic position
		faderZ := d*0.10 + rng.rangeF(0.0, d*0.24)
		capPos := deckPt(lx, topY+0.014, faderZ)
		b.aluminum.addRotBox(capPos.x, capPos.y, capPos.z, 0.016, 0.016, 0.026, slopeRad, 0, 0)
	}
}

// mbmmcBuildStudio constructs the heavy rolling studio boom stand style.
func mbmmcBuildStudio(b *mbmmcBuckets, opts mbmmcOptions, rng *mbmmcRNG) {
	baseR := math.Max(opts.Width, opts.Depth) * 0.5
	colH := opts.Height

	wheelR := 0.045
	wheelW := 0.026
	hubY := wheelR*2.25 + 0.032

	// Heavy cast-steel central spider hub
	b.steel.addCylinderBetween(
		mbmmcVec3{0, hubY - 0.03, 0},
		mbmmcVec3{0, hubY + 0.07, 0},
		0.095, 0.082, 14,
	)

	// 3 heavy radial legs with locking casters
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		dx, dz := math.Cos(ang), math.Sin(ang)
		footX, footZ := dx*baseR, dz*baseR
		mbmmcAddCaster(b, footX, 0, footZ, wheelR, wheelW, ang)

		// Main leg beam from spider hub to caster top
		b.steel.addCylinderBetween(
			mbmmcVec3{dx * 0.06, hubY + 0.015, dz * 0.06},
			mbmmcVec3{footX, hubY - 0.015, footZ},
			0.026, 0.022, 10,
		)
		// Diagonal gusset brace from column to leg
		b.aluminum.addCylinderBetween(
			mbmmcVec3{0, hubY + 0.30, 0},
			mbmmcVec3{footX * 0.72, hubY, footZ * 0.72},
			0.014, 0.014, 8,
		)
	}

	// Telescoping anodized aluminum vertical column (3 sections)
	sec1Top := hubY + (colH-hubY)*0.56
	sec2Top := hubY + (colH-hubY)*0.84
	b.aluminum.addCylinderBetween(mbmmcVec3{0, hubY + 0.06, 0}, mbmmcVec3{0, sec1Top, 0}, 0.034, 0.034, 14)
	b.aluminum.addCylinderBetween(mbmmcVec3{0, sec1Top, 0}, mbmmcVec3{0, sec2Top, 0}, 0.026, 0.026, 12)
	b.aluminum.addCylinderBetween(mbmmcVec3{0, sec2Top, 0}, mbmmcVec3{0, colH, 0}, 0.020, 0.020, 12)

	// Height-lock collars & geared crank housing
	for _, cy := range []float64{sec1Top, sec2Top} {
		b.steel.addCylinderBetween(mbmmcVec3{0, cy - 0.025, 0}, mbmmcVec3{0, cy + 0.025, 0}, 0.040, 0.040, 12)
		b.brass.addCylinderBetween(mbmmcVec3{0.032, cy, 0}, mbmmcVec3{0.072, cy, 0}, 0.010, 0.014, 8)
	}

	// Geared crank gearbox and side hand-crank on main column
	crankY := hubY + (colH-hubY)*0.48
	b.steel.addBox(0, crankY, 0.048, 0.085, 0.11, 0.075)
	b.aluminum.addCylinderBetween(mbmmcVec3{0, crankY, 0.082}, mbmmcVec3{0, crankY, 0.128}, 0.010, 0.010, 8)
	b.steel.addCylinderBetween(mbmmcVec3{0, crankY, 0.125}, mbmmcVec3{0, crankY - 0.095, 0.125}, 0.008, 0.008, 8)
	b.rubber.addCylinderBetween(mbmmcVec3{0, crankY - 0.095, 0.125}, mbmmcVec3{0, crankY - 0.095, 0.185}, 0.012, 0.011, 8)

	// Column-mounted compact preamp / intercom monitor box with VU meter & tally LED
	boxY := hubY + (colH-hubY)*0.64
	b.steel.addBox(-0.075, boxY, 0, 0.095, 0.14, 0.13)
	// Backlit VU bar on front of preamp box
	b.meterGlow.addBox(-0.125, boxY+0.022, 0, 0.008, 0.034, 0.088)
	// Red tally LED
	b.tallyLED.addBox(-0.125, boxY+0.052, 0.036, 0.010, 0.014, 0.014)
	// Volume knobs
	for _, kz := range []float64{-0.03, 0.03} {
		b.brass.addCylinderBetween(
			mbmmcVec3{-0.122, boxY - 0.032, kz},
			mbmmcVec3{-0.145, boxY - 0.032, kz},
			0.012, 0.011, 8,
		)
	}

	// Studio headphones hung on opposite side of column
	mbmmcAddHeadphones(b, 0.035, boxY+0.04, 0, 0)

	// Top tally beacon LED on boom pivot head
	pivot := mbmmcVec3{0, colH + 0.04, 0}
	b.tallyLED.addCylinderBetween(
		pivot.add(mbmmcVec3{0, 0.034, 0}),
		pivot.add(mbmmcVec3{0, 0.058, 0}),
		0.012, 0.010, 10,
	)

	// Telescoping boom arm + counterweight + windscreen + coiled XLR drop to preamp box
	cableAnchor := mbmmcVec3{-0.075, boxY + 0.072, 0.025}
	mbmmcAddBoomAssembly(b, pivot, opts.Reach, opts.Angle, true, cableAnchor, rng)
}

// mbmmcBuildField constructs the location sound recordist tripod/C-stand rig + slung field recorder bag.
func mbmmcBuildField(b *mbmmcBuckets, opts mbmmcOptions, rng *mbmmcRNG) {
	baseR := math.Max(opts.Width, opts.Depth) * 0.5
	colH := opts.Height

	collarY := 0.34
	spreaderY := 0.14

	// Central tripod collars
	b.steel.addCylinderBetween(mbmmcVec3{0, spreaderY - 0.02, 0}, mbmmcVec3{0, spreaderY + 0.025, 0}, 0.030, 0.030, 10)
	b.steel.addCylinderBetween(mbmmcVec3{0, collarY - 0.025, 0}, mbmmcVec3{0, collarY + 0.03, 0}, 0.034, 0.034, 10)
	b.brass.addCylinderBetween(mbmmcVec3{0.030, collarY, 0}, mbmmcVec3{0.068, collarY, 0}, 0.009, 0.013, 8)

	// 3 splayed aluminum tripod legs with rubber feet resting at y = 0
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/3.0
		dx, dz := math.Cos(ang), math.Sin(ang)
		foot := mbmmcVec3{dx * baseR, 0.022, dz * baseR}
		top := mbmmcVec3{dx * 0.025, collarY, dz * 0.025}
		b.aluminum.addCylinderBetween(foot, top, 0.013, 0.015, 10)

		// Rubber foot pad grounded at y = 0
		b.rubber.addCylinderBetween(
			mbmmcVec3{foot.x, 0, foot.z},
			mbmmcVec3{foot.x, 0.036, foot.z},
			0.024, 0.018, 10,
		)

		// Spreader strut
		midLeg := foot.scale(0.55).add(top.scale(0.45))
		b.steel.addCylinderBetween(mbmmcVec3{dx * 0.022, spreaderY, dz * 0.022}, midLeg, 0.008, 0.008, 8)
	}

	// Multi-section vertical aluminum riser column
	sec1Top := colH * 0.62
	b.aluminum.addCylinderBetween(mbmmcVec3{0, spreaderY, 0}, mbmmcVec3{0, sec1Top, 0}, 0.021, 0.021, 12)
	b.aluminum.addCylinderBetween(mbmmcVec3{0, sec1Top, 0}, mbmmcVec3{0, colH, 0}, 0.015, 0.015, 10)
	// Locking T-handle collar
	b.steel.addCylinderBetween(mbmmcVec3{0, sec1Top - 0.022, 0}, mbmmcVec3{0, sec1Top + 0.022, 0}, 0.027, 0.027, 10)
	b.brass.addCylinderBetween(mbmmcVec3{0.024, sec1Top, 0}, mbmmcVec3{0.062, sec1Top, 0}, 0.008, 0.012, 8)

	// Slung portable Cordura field recorder bag hanging on column side
	bagY := colH * 0.54
	bagX := -0.145
	// Mounting bracket & strap loop
	b.steel.addCylinderBetween(mbmmcVec3{0, bagY + 0.14, 0}, mbmmcVec3{bagX, bagY + 0.14, 0}, 0.010, 0.010, 8)
	b.fabric.addBox(bagX, bagY, 0, 0.19, 0.17, 0.24)
	// Front zippered pouch
	b.fabric.addBox(bagX, bagY-0.02, 0.125, 0.16, 0.11, 0.035)
	// Padded shoulder strap loop draped over top of bag
	strapPts := []mbmmcVec3{
		{bagX, bagY + 0.08, -0.11},
		{bagX + 0.02, bagY + 0.15, -0.05},
		{bagX + 0.03, bagY + 0.16, 0.0},
		{bagX + 0.02, bagY + 0.15, 0.05},
		{bagX, bagY + 0.08, 0.11},
	}
	b.fabric.addTubePath(strapPts, 0.012, 7)

	// Field recorder faceplate tucked on top of bag with backlit OLED VU screen, knobs & REC LED
	b.steel.addBox(bagX, bagY+0.088, 0, 0.165, 0.022, 0.20)
	b.meterGlow.addBox(bagX-0.02, bagY+0.101, -0.035, 0.085, 0.006, 0.075)
	b.tallyLED.addBox(bagX+0.048, bagY+0.102, -0.055, 0.014, 0.008, 0.014)
	for i := 0; i < 4; i++ {
		kz := -0.065 + float64(i)*0.043
		b.brass.addCylinderBetween(
			mbmmcVec3{bagX + 0.042, bagY + 0.098, kz},
			mbmmcVec3{bagX + 0.042, bagY + 0.120, kz},
			0.010, 0.009, 8,
		)
	}
	// Dual wireless receiver whip antennas protruding from recorder bag
	for _, az := range []float64{-0.07, 0.07} {
		b.brass.addCylinderBetween(
			mbmmcVec3{bagX - 0.065, bagY + 0.095, az},
			mbmmcVec3{bagX - 0.065, bagY + 0.118, az},
			0.007, 0.007, 8,
		)
		b.carbon.addCylinderBetween(
			mbmmcVec3{bagX - 0.065, bagY + 0.118, az},
			mbmmcVec3{bagX - 0.085, bagY + 0.34, az * 1.15},
			0.0035, 0.0022, 6,
		)
	}

	// Studio headphones hung on opposite side of riser
	mbmmcAddHeadphones(b, 0.022, bagY+0.06, 0, 0)

	// Boom pole cradle at top of stand + carbon boom pole + deadcat windscreen + coiled XLR drop
	pivot := mbmmcVec3{0, colH + 0.035, 0}
	cableAnchor := mbmmcVec3{bagX, bagY + 0.098, 0.065}
	mbmmcAddBoomAssembly(b, pivot, opts.Reach, opts.Angle, false, cableAnchor, rng)
}

// mbmmcBuildSoundCart constructs a full multi-tier film-set sound mixer cart with pneumatic wheels,
// rackmount gear, digital mixer deck, RF antenna mast, headphones, and mounted boom pole.
func mbmmcBuildSoundCart(b *mbmmcBuckets, opts mbmmcOptions, rng *mbmmcRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	hw := w * 0.5
	hd := d * 0.5

	// Large rear pneumatic wheels (-Z) and front swivel locking casters (+Z)
	rearWheelR := 0.13
	rearWheelW := 0.055
	frontWheelR := 0.052
	frontWheelW := 0.030

	baseY := 0.145

	for _, signX := range []float64{-1, 1} {
		// Rear pneumatic tire grounded at y = 0
		wx := signX * (hw + rearWheelW*0.55)
		p0 := mbmmcVec3{wx - rearWheelW*0.5, rearWheelR, -hd * 0.72}
		p1 := mbmmcVec3{wx + rearWheelW*0.5, rearWheelR, -hd * 0.72}
		b.rubber.addCylinderBetween(p0, p1, rearWheelR, rearWheelR, 18)
		// Rim hub
		b.aluminum.addCylinderBetween(
			mbmmcVec3{wx - rearWheelW*0.55, rearWheelR, -hd * 0.72},
			mbmmcVec3{wx + rearWheelW*0.55, rearWheelR, -hd * 0.72},
			rearWheelR*0.54, rearWheelR*0.54, 12,
		)
		// Front swivel locking caster grounded at y = 0
		mbmmcAddCaster(b, signX*(hw-0.06), 0, hd*0.72, frontWheelR, frontWheelW, 0)
	}
	// Rear steel axle
	b.steel.addCylinderBetween(
		mbmmcVec3{-(hw + rearWheelW), rearWheelR, -hd * 0.72},
		mbmmcVec3{hw + rearWheelW, rearWheelR, -hd * 0.72},
		0.012, 0.012, 10,
	)

	// Tubular anodized aluminum roll-cage corner posts
	postR := 0.018
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - 0.025)
			pz := sz * (hd - 0.025)
			topH := h
			if sz > 0 {
				topH = h * 0.88 // slightly lower front rail for ergonomic mixer access
			}
			b.aluminum.addCylinderBetween(mbmmcVec3{px, baseY, pz}, mbmmcVec3{px, topH, pz}, postR, postR, 10)
		}
	}

	// Horizontal perimeter rails & 3 tier shelves
	shelfYs := []float64{baseY, baseY + (h-baseY)*0.40, baseY + (h-baseY)*0.82}
	for _, sy := range shelfYs {
		b.steel.addBox(0, sy, 0, w-0.04, 0.024, d-0.04)
		// Side aluminum rail bars
		for _, sx := range []float64{-1, 1} {
			b.aluminum.addCylinderBetween(
				mbmmcVec3{sx * (hw - 0.025), sy, -(hd - 0.025)},
				mbmmcVec3{sx * (hw - 0.025), sy, hd - 0.025},
				0.013, 0.013, 8,
			)
		}
	}

	// Rear push handle bar curving behind -Z
	handleY := h * 0.90
	handlePts := []mbmmcVec3{
		{-(hw - 0.025), handleY, -(hd - 0.025)},
		{-(hw - 0.025), handleY + 0.02, -(hd + 0.11)},
		{hw - 0.025, handleY + 0.02, -(hd + 0.11)},
		{hw - 0.025, handleY, -(hd - 0.025)},
	}
	b.rubber.addTubePath(handlePts, 0.015, 8)

	// Bottom tier: Heavy battery/UPS brick & coiled spare cable pouch
	botY := shelfYs[0] + 0.012
	botH := (shelfYs[1] - shelfYs[0]) * 0.68
	b.steel.addBox(-w*0.18, botY+botH*0.5, 0, w*0.44, botH, d*0.72)
	b.tallyLED.addBox(-w*0.18+w*0.14, botY+botH*0.78, d*0.365, 0.018, 0.012, 0.008)
	b.fabric.addBox(w*0.22, botY+botH*0.42, 0, w*0.30, botH*0.84, d*0.64)

	// Middle tier: 19-inch rackmount wireless receiver & sliding drawer bay
	midY := shelfYs[1] + 0.012
	midH := (shelfYs[2] - shelfYs[1]) * 0.78
	b.steel.addBox(0, midY+midH*0.5, 0, w*0.86, midH, d*0.78)
	// Drawer pull handle on lower half
	b.aluminum.addCylinderBetween(
		mbmmcVec3{-w * 0.16, midY + midH*0.26, d*0.39 + 0.025},
		mbmmcVec3{w * 0.16, midY + midH*0.26, d*0.39 + 0.025},
		0.008, 0.008, 8,
	)
	// Wireless receiver backlit display strip & status LEDs on upper half
	b.meterGlow.addBox(-w*0.12, midY+midH*0.74, d*0.395, w*0.44, midH*0.18, 0.008)
	for i := 0; i < 4; i++ {
		lx := w*0.18 + float64(i)*0.042
		b.tallyLED.addBox(lx, midY+midH*0.74, d*0.396, 0.012, 0.012, 0.008)
	}

	// Top tier: Full multi-channel digital audio mixer console
	topShelfY := shelfYs[2] + 0.012
	mixerH := 0.075
	mbmmcAddMixerDeck(b, 0, topShelfY+mixerH*0.55, 0.02, w*0.84, d*0.76, mixerH, 0.22, 8, rng)

	// Rear telescoping RF antenna mast with dual directional shark-fin LPDA antennas
	mastX := -(hw - 0.03)
	mastZ := -(hd - 0.03)
	mastTopY := h + 0.72
	b.aluminum.addCylinderBetween(mbmmcVec3{mastX, h, mastZ}, mbmmcVec3{mastX, mastTopY, mastZ}, 0.013, 0.009, 10)
	// Crossbar for dual shark-fin antennas
	b.aluminum.addCylinderBetween(
		mbmmcVec3{mastX - 0.20, mastTopY - 0.04, mastZ},
		mbmmcVec3{mastX + 0.20, mastTopY - 0.04, mastZ},
		0.008, 0.008, 8,
	)
	for _, sign := range []float64{-1, 1} {
		fx := mastX + sign*0.19
		fy := mastTopY + 0.09
		b.carbon.addRotBox(fx, fy, mastZ, 0.012, 0.22, 0.16, 0, sign*0.26, 0)
		b.brass.addCylinderBetween(
			mbmmcVec3{fx, mastTopY - 0.04, mastZ},
			mbmmcVec3{fx, mastTopY, mastZ},
			0.010, 0.010, 8,
		)
	}

	// Studio headphones hung on left side rail
	mbmmcAddHeadphones(b, -(hw + 0.01), h*0.80, 0.04, math.Pi)

	// Side-mounted boom pole holder mast on right rear corner (+X, -Z)
	boomMastX := hw - 0.025
	boomMastZ := -(hd - 0.025)
	boomPivotY := h + 0.56
	b.aluminum.addCylinderBetween(
		mbmmcVec3{boomMastX, h, boomMastZ},
		mbmmcVec3{boomMastX, boomPivotY, boomMastZ},
		0.016, 0.014, 10,
	)
	b.brass.addCylinderBetween(
		mbmmcVec3{boomMastX, h + 0.02, boomMastZ},
		mbmmcVec3{boomMastX, h + 0.06, boomMastZ},
		0.022, 0.022, 10,
	)

	pivot := mbmmcVec3{boomMastX, boomPivotY + 0.03, boomMastZ}
	cableAnchor := mbmmcVec3{w * 0.34, topShelfY + 0.06, -d * 0.22}
	mbmmcAddBoomAssembly(b, pivot, opts.Reach, opts.Angle, false, cableAnchor, rng)
}

func mbmmcBuild(opts mbmmcOptions) (*scenemodel.Built, mbmmcReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbmmcDefaultStyle
	}
	if !mbmmcValidStyle(style) {
		return nil, mbmmcReport{}, fmt.Errorf("gen mesh boommic: unsupported style %q", opts.Style)
	}

	defW, defD, defH, defR := mbmmcStyleDefaults(style)
	if opts.Width <= 0 {
		opts.Width = defW
	}
	if opts.Depth <= 0 {
		opts.Depth = defD
	}
	if opts.Height <= 0 {
		opts.Height = defH
	}
	if opts.Reach <= 0 {
		opts.Reach = defR
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < mbmmcMinDim || opts.Width > mbmmcMaxDim {
		return nil, mbmmcReport{}, fmt.Errorf("gen mesh boommic: invalid width %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < mbmmcMinDim || opts.Depth > mbmmcMaxDim {
		return nil, mbmmcReport{}, fmt.Errorf("gen mesh boommic: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < mbmmcMinDim || opts.Height > mbmmcMaxDim {
		return nil, mbmmcReport{}, fmt.Errorf("gen mesh boommic: invalid height %v", opts.Height)
	}
	if math.IsNaN(opts.Reach) || math.IsInf(opts.Reach, 0) || opts.Reach < mbmmcMinReach || opts.Reach > mbmmcMaxReach {
		return nil, mbmmcReport{}, fmt.Errorf("gen mesh boommic: invalid reach %v", opts.Reach)
	}
	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) || opts.Angle < mbmmcMinAngle || opts.Angle > mbmmcMaxAngle {
		return nil, mbmmcReport{}, fmt.Errorf("gen mesh boommic: invalid angle %v", opts.Angle)
	}
	opts.Style = style

	rng := mbmmcNewRNG(opts.Seed)
	var b mbmmcBuckets

	switch style {
	case mbmmcStyleStudio:
		mbmmcBuildStudio(&b, opts, rng)
	case mbmmcStyleField:
		mbmmcBuildField(&b, opts, rng)
	case mbmmcStyleSoundCart:
		mbmmcBuildSoundCart(&b, opts, rng)
	}

	// Ground the entire assembly cleanly so minY == 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	meterColor := math3d.Vec4{X: 0.08, Y: 0.13, Z: 0.12, W: 1.0}
	meterEmissive := math3d.Vec3{}
	tallyColor := math3d.Vec4{X: 0.24, Y: 0.06, Z: 0.05, W: 1.0}
	tallyEmissive := math3d.Vec3{}
	if opts.Lit {
		meterColor = math3d.Vec4{X: 0.22, Y: 0.88, Z: 0.68, W: 1.0}
		meterEmissive = math3d.Vec3{X: 0.25, Y: 1.35, Z: 0.95}
		tallyColor = math3d.Vec4{X: 0.96, Y: 0.18, Z: 0.10, W: 1.0}
		tallyEmissive = math3d.Vec3{X: 1.80, Y: 0.22, Z: 0.12}
	}

	type mbmmcSlot struct {
		name      string
		sub       *mbmmcSubmesh
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []mbmmcSlot{
		{
			name:      "boommic_carbon",
			sub:       &b.carbon,
			color:     math3d.Vec4{X: 0.08, Y: 0.085, Z: 0.095, W: 1.0},
			roughness: 0.42,
			metallic:  0.18,
		},
		{
			name:      "boommic_aluminum",
			sub:       &b.aluminum,
			color:     math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.71, W: 1.0},
			roughness: 0.30,
			metallic:  0.86,
		},
		{
			name:      "boommic_steel",
			sub:       &b.steel,
			color:     math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
			roughness: 0.44,
			metallic:  0.72,
		},
		{
			name:      "boommic_rubber",
			sub:       &b.rubber,
			color:     math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
			roughness: 0.84,
			metallic:  0.02,
		},
		{
			name:      "boommic_windscreen",
			sub:       &b.windscreen,
			color:     math3d.Vec4{X: 0.46, Y: 0.45, Z: 0.44, W: 1.0},
			roughness: 0.96,
			metallic:  0.0,
		},
		{
			name:      "boommic_brass",
			sub:       &b.brass,
			color:     math3d.Vec4{X: 0.78, Y: 0.62, Z: 0.28, W: 1.0},
			roughness: 0.28,
			metallic:  0.88,
		},
		{
			name:      "boommic_fabric",
			sub:       &b.fabric,
			color:     math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.19, W: 1.0},
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "boommic_meter_glow",
			sub:       &b.meterGlow,
			color:     meterColor,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  meterEmissive,
		},
		{
			name:      "boommic_tally_led",
			sub:       &b.tallyLED,
			color:     tallyColor,
			roughness: 0.15,
			metallic:  0.05,
			emissive:  tallyEmissive,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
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
			MeshID:     id,
			MaterialID: id,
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

	nodeName := "boommic_" + opts.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mbmmcReport{}, fmt.Errorf("gen mesh boommic: build scene graph: %w", err)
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

	rep := mbmmcReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Reach:       opts.Reach,
		Angle:       opts.Angle,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mbmmcCleanVec3(bMin),
		BoundsMax:   mbmmcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbmmcWriteGLB(outPath string, opts mbmmcOptions) (mbmmcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbmmcReport{}, errors.New("gen mesh boommic: output path is required")
	}
	built, rep, err := mbmmcBuild(opts)
	if err != nil {
		return mbmmcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbmmcReport{}, fmt.Errorf("gen mesh boommic: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbmmcReport{}, fmt.Errorf("gen mesh boommic: mkdir: %w", err)
	}
	if err := mbmmcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbmmcReport{}, fmt.Errorf("gen mesh boommic: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mbmmcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-boommic-*.tmp")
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
