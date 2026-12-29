package meshban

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
	mbdsDefaultStyle  = "victorian"
	mbdsDefaultWidth  = 8.0
	mbdsDefaultDepth  = 8.0
	mbdsDefaultHeight = 6.5
	mbdsDefaultSides  = 8
	mbdsMinSides      = 6
	mbdsMaxSides      = 12
	mbdsDefaultSteps  = 4
	mbdsMinSteps      = 2
	mbdsMaxSteps      = 8
	mbdsDefaultSeed   = int64(1)
)

var MeshbandstandCommand = &clikit.Command{
	Name:    "meshbandstand",
	Summary: "Generate procedural park music bandstand, acoustic concert bandshell, and seaside promenade pavilion GLBs (victorian, shell, seaside)",
	Define:  mbdsDefine,
}

type mbdsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sides  int
	Steps  int
	Lit    bool
	Seed   int64
}

type mbdsReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sides     int        `json:"sides"`
	Steps     int        `json:"steps"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbdsResult struct {
	clikit.Result
	mbdsReport
}

func mbdsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sides   int
		steps   int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mbdsDefaultStyle, "bandstand `style`: victorian, shell, or seaside; kiln gen mesh gazebo makes plain garden pavilions")
	fs.Float64Var(&width, "width", mbdsDefaultWidth, "overall bandstand `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mbdsDefaultDepth, "overall bandstand `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mbdsDefaultHeight, "overall bandstand `height` in meters (> 0)")
	fs.IntVar(&sides, "sides", mbdsDefaultSides, "number of polygon `sides` for victorian or seaside pavilion (6..12)")
	fs.IntVar(&steps, "steps", mbdsDefaultSteps, "number of front entry `steps` (2..8)")
	fs.BoolVar(&lit, "lit", true, "illuminate warm chandelier, stage footlights, and festoon concert lights")
	fs.Int64Var(&seed, "seed", mbdsDefaultSeed, "deterministic PRNG `seed` for subtle architectural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bandstand takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bandstand needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "victorian", "shell", "seaside":
		default:
			return clikit.Usagef("-style must be victorian, shell, or seaside, got %q", style)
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
		if sides < mbdsMinSides || sides > mbdsMaxSides {
			return clikit.Usagef("-sides must be in [%d, %d], got %d", mbdsMinSides, mbdsMaxSides, sides)
		}
		if steps < mbdsMinSteps || steps > mbdsMaxSteps {
			return clikit.Usagef("-steps must be in [%d, %d], got %d", mbdsMinSteps, mbdsMaxSteps, steps)
		}

		opts := mbdsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Sides:  sides,
			Steps:  steps,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mbdsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbdsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbandstand"},
			mbdsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, sides=%d, steps=%d, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sides, rep.Steps, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// Deterministic xorshift64* PRNG.
type mbdsRNG struct {
	state uint64
}

func mbdsNewRNG(seed int64) *mbdsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mbdsRNG{state: s}
}

func (r *mbdsRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mbdsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mbdsRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

// 3D vector helper.
type mbdsVec3 struct {
	x, y, z float64
}

func (v mbdsVec3) add(o mbdsVec3) mbdsVec3 { return mbdsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mbdsVec3) sub(o mbdsVec3) mbdsVec3 { return mbdsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mbdsVec3) mul(s float64) mbdsVec3  { return mbdsVec3{v.x * s, v.y * s, v.z * s} }
func (v mbdsVec3) dot(o mbdsVec3) float64  { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mbdsVec3) cross(o mbdsVec3) mbdsVec3 {
	return mbdsVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mbdsVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mbdsVec3) norm() mbdsVec3 {
	l := v.len()
	if l < 1e-12 {
		return mbdsVec3{0, 1, 0}
	}
	return mbdsVec3{v.x / l, v.y / l, v.z / l}
}

func (v mbdsVec3) toMath3d() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

// Submesh accumulator.
type mbdsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (sm *mbdsSubmesh) addVertex(p, n mbdsVec3, u, v float64) uint32 {
	idx := uint32(len(sm.positions))
	n = n.norm()
	sm.positions = append(sm.positions, p.toMath3d())
	sm.normals = append(sm.normals, n.toMath3d())
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (sm *mbdsSubmesh) addTri(a, b, c mbdsVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	ia := sm.addVertex(a, n, ua, va)
	ib := sm.addVertex(b, n, ub, vb)
	ic := sm.addVertex(c, n, uc, vc)
	sm.indices = append(sm.indices, ia, ib, ic)
}

func (sm *mbdsSubmesh) addQuad(a, b, c, d mbdsVec3, uScale, vScale float64) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() < 1e-12 {
		n = c.sub(a).cross(d.sub(a))
	}
	if n.len() < 1e-12 {
		return
	}
	n = n.norm()
	ia := sm.addVertex(a, n, 0, 0)
	ib := sm.addVertex(b, n, uScale, 0)
	ic := sm.addVertex(c, n, uScale, vScale)
	id := sm.addVertex(d, n, 0, vScale)
	sm.indices = append(sm.indices, ia, ib, ic, ia, ic, id)
}

func (sm *mbdsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	sm.addOrientedBox(mbdsVec3{cx, cy, cz}, mbdsVec3{1, 0, 0}, mbdsVec3{0, 1, 0}, mbdsVec3{0, 0, 1}, sx, sy, sz)
}

func (sm *mbdsSubmesh) addYawBox(cx, cy, cz, sx, sy, sz, yaw float64) {
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	right := mbdsVec3{cs, 0, -sn}
	up := mbdsVec3{0, 1, 0}
	fwd := mbdsVec3{sn, 0, cs}
	sm.addOrientedBox(mbdsVec3{cx, cy, cz}, right, up, fwd, sx, sy, sz)
}

func (sm *mbdsSubmesh) addOrientedBox(center, right, up, fwd mbdsVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rx := right.mul(hx)
	uy := up.mul(hy)
	fz := fwd.mul(hz)

	p000 := center.sub(rx).sub(uy).sub(fz)
	p100 := center.add(rx).sub(uy).sub(fz)
	p110 := center.add(rx).add(uy).sub(fz)
	p010 := center.sub(rx).add(uy).sub(fz)
	p001 := center.sub(rx).sub(uy).add(fz)
	p101 := center.add(rx).sub(uy).add(fz)
	p111 := center.add(rx).add(uy).add(fz)
	p011 := center.sub(rx).add(uy).add(fz)

	// +Z front
	sm.addQuad(p001, p101, p111, p011, sx, sy)
	// -Z back
	sm.addQuad(p100, p000, p010, p110, sx, sy)
	// +X right
	sm.addQuad(p101, p100, p110, p111, sz, sy)
	// -X left
	sm.addQuad(p000, p001, p011, p010, sz, sy)
	// +Y top
	sm.addQuad(p011, p111, p110, p010, sx, sz)
	// -Y bottom
	sm.addQuad(p000, p100, p101, p001, sx, sz)
}

// addCylinder adds a vertical tapered cylinder (frustum) with optional fluting.
func (sm *mbdsSubmesh) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, fluteAmp float64, fluteCount int, capBot, capTop bool) {
	if height <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	y1 := y0 + height
	ringBot := make([]mbdsVec3, segs+1)
	ringTop := make([]mbdsVec3, segs+1)
	radDir := make([]mbdsVec3, segs+1)

	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		flute := 1.0
		if fluteAmp > 0 && fluteCount > 0 {
			flute = 1.0 - fluteAmp*(0.5-0.5*math.Cos(float64(fluteCount)*ang))
		}
		rb := rBot * flute
		rt := rTop * flute
		ringBot[i] = mbdsVec3{cx + ca*rb, y0, cz + sa*rb}
		ringTop[i] = mbdsVec3{cx + ca*rt, y1, cz + sa*rt}
		radDir[i] = mbdsVec3{ca, 0, sa}
	}

	dr := rBot - rTop
	slopeLen := math.Hypot(height, dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		n0 := mbdsVec3{radDir[i].x * nr, ny, radDir[i].z * nr}.norm()
		n1 := mbdsVec3{radDir[i+1].x * nr, ny, radDir[i+1].z * nr}.norm()

		i0 := sm.addVertex(ringBot[i], n0, u0, 0)
		i1 := sm.addVertex(ringBot[i+1], n1, u1, 0)
		i2 := sm.addVertex(ringTop[i+1], n1, u1, height)
		i3 := sm.addVertex(ringTop[i], n0, u0, height)
		sm.indices = append(sm.indices, i0, i2, i1, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		cIdx := sm.addVertex(mbdsVec3{cx, y1, cz}, mbdsVec3{0, 1, 0}, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rim[i] = sm.addVertex(ringTop[i], mbdsVec3{0, 1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sm.indices = append(sm.indices, cIdx, rim[j], rim[i])
		}
	}
	if capBot && rBot > 1e-6 {
		cIdx := sm.addVertex(mbdsVec3{cx, y0, cz}, mbdsVec3{0, -1, 0}, 0.5, 0.5)
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rim[i] = sm.addVertex(ringBot[i], mbdsVec3{0, -1, 0}, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			sm.indices = append(sm.indices, cIdx, rim[i], rim[j])
		}
	}
}

// addPolyPrism adds a flat-shaded N-sided regular polygonal prism (aligned with angleOffset).
func (sm *mbdsSubmesh) addPolyPrism(cx, y0, cz, rxBot, rzBot, rxTop, rzTop, height float64, sides int, angleOffset float64, capBot, capTop bool) {
	if height <= 1e-6 || sides < 3 {
		return
	}
	y1 := y0 + height
	bot := make([]mbdsVec3, sides)
	top := make([]mbdsVec3, sides)
	for i := 0; i < sides; i++ {
		ang := angleOffset + 2.0*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = mbdsVec3{cx + ca*rxBot, y0, cz + sa*rzBot}
		top[i] = mbdsVec3{cx + ca*rxTop, y1, cz + sa*rzTop}
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		edgeLen := bot[j].sub(bot[i]).len()
		// Outward facing quad: bot[i] -> top[i] -> top[j] -> bot[j] (since CCW in XZ when viewed from +Y is +ang: ca, sa -> cross product points inward unless ordered carefully).
		// Check orientation: bot[i] at ang=0 (1,0,0), bot[j] at ang=+pi/4 (0.7,0,0.7).
		// b-a = (-0.3, 0, 0.7), c-a = (0, h, 0). (b-a) x (c-a) = (-0.7h, 0, -0.3h) -> inward!
		// So outward order is bot[j], bot[i], top[i], top[j].
		sm.addQuad(bot[j], bot[i], top[i], top[j], edgeLen, height)
	}
	if capTop {
		center := mbdsVec3{cx, y1, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			sm.addTri(center, top[j], top[i], 0.5, 0.5, 1, 0, 0, 0)
		}
	}
	if capBot {
		center := mbdsVec3{cx, y0, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			sm.addTri(center, bot[i], bot[j], 0.5, 0.5, 0, 0, 1, 0)
		}
	}
}

// addLathe revolves a 2D (r, y) profile around (cx, cz) with elliptical scale (scaleX, scaleZ).
func (sm *mbdsSubmesh) addLathe(cx, cz float64, profile [][2]float64, segs int, angleOffset, scaleX, scaleZ float64, smooth bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	// Compute v-coordinates along profile arc length.
	vCoords := make([]float64, rings)
	for k := 1; k < rings; k++ {
		dr := profile[k][0] - profile[k-1][0]
		dy := profile[k][1] - profile[k-1][1]
		vCoords[k] = vCoords[k-1] + math.Hypot(dr, dy)
	}

	if !smooth {
		for k := 0; k < rings-1; k++ {
			r0, y0 := profile[k][0], profile[k][1]
			r1, y1 := profile[k+1][0], profile[k+1][1]
			for i := 0; i < segs; i++ {
				a0 := angleOffset + 2.0*math.Pi*float64(i)/float64(segs)
				a1 := angleOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
				p00 := mbdsVec3{cx + math.Cos(a0)*r0*scaleX, y0, cz + math.Sin(a0)*r0*scaleZ}
				p10 := mbdsVec3{cx + math.Cos(a1)*r0*scaleX, y0, cz + math.Sin(a1)*r0*scaleZ}
				p11 := mbdsVec3{cx + math.Cos(a1)*r1*scaleX, y1, cz + math.Sin(a1)*r1*scaleZ}
				p01 := mbdsVec3{cx + math.Cos(a0)*r1*scaleX, y1, cz + math.Sin(a0)*r1*scaleZ}
				if r1 < 1e-6 && r0 > 1e-6 {
					sm.addTri(p10, p00, p01, 1, 0, 0, 0, 0.5, 1)
				} else if r0 < 1e-6 && r1 > 1e-6 {
					sm.addTri(p00, p01, p11, 0.5, 0, 0, 1, 1, 1)
				} else {
					sm.addQuad(p10, p00, p01, p11, 1, vCoords[k+1]-vCoords[k])
				}
			}
		}
		return
	}

	// Smooth normals along profile.
	profNormals := make([][2]float64, rings)
	for k := 0; k < rings; k++ {
		var dr, dy float64
		if k == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if k == rings-1 {
			dr = profile[k][0] - profile[k-1][0]
			dy = profile[k][1] - profile[k-1][1]
		} else {
			dr = profile[k+1][0] - profile[k-1][0]
			dy = profile[k+1][1] - profile[k-1][1]
		}
		// Outward normal for ascending y profile is (dy, -dr).
		l := math.Hypot(dy, dr)
		if l < 1e-12 {
			profNormals[k] = [2]float64{1, 0}
		} else {
			profNormals[k] = [2]float64{dy / l, -dr / l}
		}
	}

	grid := make([][]uint32, rings)
	for k := 0; k < rings; k++ {
		r, y := profile[k][0], profile[k][1]
		nr, ny := profNormals[k][0], profNormals[k][1]
		grid[k] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := angleOffset + 2.0*math.Pi*float64(i)/float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			p := mbdsVec3{cx + ca*r*scaleX, y, cz + sa*r*scaleZ}
			n := mbdsVec3{ca * nr / math.Max(scaleX, 0.1), ny, sa * nr / math.Max(scaleZ, 0.1)}.norm()
			u := float64(i) / float64(segs)
			grid[k][i] = sm.addVertex(p, n, u, vCoords[k])
		}
	}

	for k := 0; k < rings-1; k++ {
		for i := 0; i < segs; i++ {
			i00 := grid[k][i]
			i10 := grid[k][i+1]
			i11 := grid[k+1][i+1]
			i01 := grid[k+1][i]
			sm.indices = append(sm.indices, i10, i00, i01, i10, i01, i11)
		}
	}
}

func (sm *mbdsSubmesh) addSphere(cx, cy, cz, radius float64, rings, segs int) {
	if radius <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v // 0 at top (+Y), pi at bottom (-Y)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mbdsVec3{sp * ct, cp, sp * st}
			p := mbdsVec3{cx + n.x*radius, cy + n.y*radius, cz + n.z*radius}
			grid[r][s] = sm.addVertex(p, n, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i00 := grid[r][s]
			i10 := grid[r][s+1]
			i11 := grid[r+1][s+1]
			i01 := grid[r+1][s]
			if r > 0 {
				sm.indices = append(sm.indices, i00, i10, i11)
			}
			if r < rings-1 {
				sm.indices = append(sm.indices, i00, i11, i01)
			}
		}
	}
}

// addTube sweeps a circular tube of given radius along a polyline of 3D points.
func (sm *mbdsSubmesh) addTube(pts []mbdsVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-6 || segs < 3 {
		return
	}
	nPts := len(pts)
	rings := make([][]uint32, nPts)
	var prevN mbdsVec3
	vDist := 0.0

	for k := 0; k < nPts; k++ {
		if k > 0 {
			vDist += pts[k].sub(pts[k-1]).len()
		}
		var tang mbdsVec3
		if k == 0 {
			tang = pts[1].sub(pts[0]).norm()
		} else if k == nPts-1 {
			tang = pts[k].sub(pts[k-1]).norm()
		} else {
			tang = pts[k+1].sub(pts[k-1]).norm()
		}

		var normal mbdsVec3
		if k == 0 {
			ref := mbdsVec3{0, 1, 0}
			if math.Abs(tang.dot(ref)) > 0.9 {
				ref = mbdsVec3{1, 0, 0}
			}
			normal = tang.cross(ref).norm()
		} else {
			// Parallel transport to minimize twist.
			proj := prevN.sub(tang.mul(prevN.dot(tang)))
			if proj.len() < 1e-6 {
				ref := mbdsVec3{0, 1, 0}
				if math.Abs(tang.dot(ref)) > 0.9 {
					ref = mbdsVec3{1, 0, 0}
				}
				normal = tang.cross(ref).norm()
			} else {
				normal = proj.norm()
			}
		}
		prevN = normal
		binorm := tang.cross(normal).norm()

		rings[k] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := normal.mul(ca).add(binorm.mul(sa)).norm()
			p := pts[k].add(dir.mul(radius))
			rings[k][i] = sm.addVertex(p, dir, float64(i)/float64(segs), vDist)
		}
	}

	for k := 0; k < nPts-1; k++ {
		for i := 0; i < segs; i++ {
			a := rings[k][i]
			b := rings[k][i+1]
			c := rings[k+1][i+1]
			d := rings[k+1][i]
			sm.indices = append(sm.indices, a, b, c, a, c, d)
		}
	}

	if capEnds {
		t0 := pts[0].sub(pts[1]).norm()
		c0 := sm.addVertex(pts[0], t0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, c0, rings[0][i+1], rings[0][i])
		}
		t1 := pts[nPts-1].sub(pts[nPts-2]).norm()
		c1 := sm.addVertex(pts[nPts-1], t1, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, c1, rings[nPts-1][i], rings[nPts-1][i+1])
		}
	}
}

// addBeam creates a rectangular bar between two 3D points.
func (sm *mbdsSubmesh) addBeam(a, b mbdsVec3, width, thickness float64) {
	dir := b.sub(a)
	l := dir.len()
	if l < 1e-6 {
		return
	}
	fwd := dir.mul(1.0 / l)
	ref := mbdsVec3{0, 1, 0}
	if math.Abs(fwd.dot(ref)) > 0.92 {
		ref = mbdsVec3{1, 0, 0}
	}
	right := ref.cross(fwd).norm()
	up := fwd.cross(right).norm()
	center := a.add(b).mul(0.5)
	sm.addOrientedBox(center, right, up, fwd, width, thickness, l)
}

// Material buckets for the bandstand.
type mbdsMeshes struct {
	masonry *mbdsSubmesh
	iron    *mbdsSubmesh
	copper  *mbdsSubmesh
	deck    *mbdsSubmesh
	brass   *mbdsSubmesh
	plaster *mbdsSubmesh
	light   *mbdsSubmesh
}

func mbdsNewMeshes() *mbdsMeshes {
	return &mbdsMeshes{
		masonry: &mbdsSubmesh{},
		iron:    &mbdsSubmesh{},
		copper:  &mbdsSubmesh{},
		deck:    &mbdsSubmesh{},
		brass:   &mbdsSubmesh{},
		plaster: &mbdsSubmesh{},
		light:   &mbdsSubmesh{},
	}
}

func (m *mbdsMeshes) all() []*mbdsSubmesh {
	return []*mbdsSubmesh{m.masonry, m.iron, m.copper, m.deck, m.brass, m.plaster, m.light}
}

func mbdsBuildMaterials(opts mbdsOptions) [7]scenemodel.Material {
	var (
		masonryCol [3]float32
		masonryR   float32 = 0.86
		ironCol    [3]float32
		ironR      float32 = 0.34
		ironM      float32 = 0.82
		copperCol  [3]float32
		copperR    float32 = 0.42
		copperM    float32 = 0.56
		deckCol    [3]float32
		deckR      float32    = 0.52
		brassCol   [3]float32 = [3]float32{0.80, 0.62, 0.24}
		plasterCol [3]float32
		plasterR   float32 = 0.70
	)

	switch opts.Style {
	case "shell":
		// Art-Deco limestone, charcoal steel, slate-zinc outer shell, varnished maple stage, bright acoustic plaster.
		masonryCol = [3]float32{0.68, 0.66, 0.61}
		ironCol = [3]float32{0.18, 0.20, 0.23}
		copperCol = [3]float32{0.34, 0.39, 0.44}
		copperR, copperM = 0.46, 0.62
		deckCol = [3]float32{0.58, 0.40, 0.24}
		plasterCol = [3]float32{0.93, 0.91, 0.86}
		plasterR = 0.68
	case "seaside":
		// Coastal sandstone/concrete pier, crisp white-painted timber/iron, weathered slate-teal shingle roof, bleached boardwalk cedar, pale coastal glass/whitewash.
		masonryCol = [3]float32{0.64, 0.60, 0.52}
		ironCol = [3]float32{0.90, 0.92, 0.93}
		ironR, ironM = 0.48, 0.08
		copperCol = [3]float32{0.25, 0.42, 0.48}
		copperR, copperM = 0.62, 0.18
		deckCol = [3]float32{0.54, 0.41, 0.29}
		deckR = 0.64
		plasterCol = [3]float32{0.78, 0.88, 0.92}
		plasterR = 0.18
	default: // victorian
		// Heritage red-buff brick/stone plinth, dark heritage-green cast iron, verdigris patinated copper dome, dark oak stage, ivory plaster soffit.
		masonryCol = [3]float32{0.54, 0.34, 0.26}
		ironCol = [3]float32{0.12, 0.20, 0.16}
		copperCol = [3]float32{0.26, 0.50, 0.42}
		deckCol = [3]float32{0.44, 0.28, 0.17}
		plasterCol = [3]float32{0.91, 0.89, 0.83}
	}

	lightMat := scenemodel.Material{
		Name:      "bandstand_light",
		BaseColor: math3d.Vec4{X: 0.86, Y: 0.84, Z: 0.80, W: 1},
		Roughness: 0.28,
		Metallic:  0.0,
	}
	if opts.Lit {
		lightMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.88, Z: 0.62, W: 1}
		lightMat.Emissive = math3d.Vec3{X: 2.2, Y: 1.55, Z: 0.70}
		lightMat.Roughness = 0.16
	}

	return [7]scenemodel.Material{
		{
			Name:      "bandstand_masonry",
			BaseColor: math3d.Vec4{X: masonryCol[0], Y: masonryCol[1], Z: masonryCol[2], W: 1},
			Roughness: masonryR,
			Metallic:  0.02,
		},
		{
			Name:      "bandstand_iron",
			BaseColor: math3d.Vec4{X: ironCol[0], Y: ironCol[1], Z: ironCol[2], W: 1},
			Roughness: ironR,
			Metallic:  ironM,
		},
		{
			Name:        "bandstand_copper",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: copperCol[0], Y: copperCol[1], Z: copperCol[2], W: 1},
			Roughness:   copperR,
			Metallic:    copperM,
		},
		{
			Name:      "bandstand_deck",
			BaseColor: math3d.Vec4{X: deckCol[0], Y: deckCol[1], Z: deckCol[2], W: 1},
			Roughness: deckR,
			Metallic:  0.02,
		},
		{
			Name:      "bandstand_brass",
			BaseColor: math3d.Vec4{X: brassCol[0], Y: brassCol[1], Z: brassCol[2], W: 1},
			Roughness: 0.24,
			Metallic:  0.92,
		},
		{
			Name:      "bandstand_plaster",
			BaseColor: math3d.Vec4{X: plasterCol[0], Y: plasterCol[1], Z: plasterCol[2], W: 1},
			Roughness: plasterR,
			Metallic:  0.04,
		},
		lightMat,
	}
}

// mbdsBuildVictorian constructs an elevated octagonal (or N-sided) Victorian cast-iron & brick-plinth park bandstand.
func mbdsBuildVictorian(ms *mbdsMeshes, opts mbdsOptions, rng *mbdsRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	rMean := (rx + rz) * 0.5
	totalH := opts.Height
	sides := opts.Sides
	// Align a flat face toward +Z (front entry) by offsetting by pi/2 - pi/sides.
	angOff := math.Pi*0.5 - math.Pi/float64(sides)

	plinthH := totalH * 0.165
	colH := totalH * 0.435
	eaveY := plinthH + colH
	roofH := totalH * 0.285
	domeTopY := eaveY + roofH
	finialH := totalH - domeTopY

	// 1. Stepped brick/stone plinth base + main drum + projecting coping ledge.
	ms.masonry.addPolyPrism(0, 0, 0, rx*1.04, rz*1.04, rx*1.02, rz*1.02, plinthH*0.18, sides, angOff, true, true)
	ms.masonry.addPolyPrism(0, plinthH*0.18, 0, rx*0.98, rz*0.98, rx*0.97, rz*0.97, plinthH*0.68, sides, angOff, false, false)
	ms.masonry.addPolyPrism(0, plinthH*0.86, 0, rx*1.03, rz*1.03, rx*1.03, rz*1.03, plinthH*0.14, sides, angOff, true, true)

	// Recessed decorative pilasters on plinth corners.
	verts := make([]mbdsVec3, sides)
	for i := 0; i < sides; i++ {
		ang := angOff + 2.0*math.Pi*float64(i)/float64(sides)
		verts[i] = mbdsVec3{math.Cos(ang) * rx * 0.96, plinthH, math.Sin(ang) * rz * 0.96}
		ms.masonry.addYawBox(math.Cos(ang)*rx*0.99, plinthH*0.52, math.Sin(ang)*rz*0.99, 0.22, plinthH*0.68, 0.22, -ang)
	}

	// 2. Hardwood plank stage deck + central brass compass medallion.
	deckThick := 0.06
	ms.deck.addPolyPrism(0, plinthH, 0, rx*0.95, rz*0.95, rx*0.95, rz*0.95, deckThick, sides, angOff, false, true)
	deckY := plinthH + deckThick
	ms.brass.addCylinder(0, deckY, 0, rMean*0.11, rMean*0.10, 0.015, 16, 0, 0, false, true)

	// 3. Front stone entry steps on face 0 (+Z face: between verts[0] and verts[1]).
	pA := verts[0]
	pB := verts[1]
	faceMid := pA.add(pB).mul(0.5)
	faceEdge := pB.sub(pA)
	faceW := faceEdge.len()
	stepW := faceW * 0.72
	// Outward normal of face 0 is along +Z.
	outDir := mbdsVec3{0, 0, 1}
	rightDir := mbdsVec3{1, 0, 0}
	stepRun := math.Max(0.28, plinthH*0.24)
	nSteps := opts.Steps
	stepRise := plinthH / float64(nSteps)
	for s := 0; s < nSteps; s++ {
		h := plinthH - float64(s)*stepRise
		zOff := (float64(s) + 0.5) * stepRun
		c := mbdsVec3{faceMid.x, h * 0.5, faceMid.z + zOff}
		ms.masonry.addOrientedBox(c, rightDir, mbdsVec3{0, 1, 0}, outDir, stepW, h, stepRun*1.04)
		// Bullnose stone tread lip.
		lipC := mbdsVec3{faceMid.x, h - 0.02, faceMid.z + zOff + stepRun*0.52}
		ms.masonry.addOrientedBox(lipC, rightDir, mbdsVec3{0, 1, 0}, outDir, stepW+0.04, 0.045, 0.06)
	}
	// Flanking masonry cheek walls and brass entry handrail posts.
	totalRun := float64(nSteps) * stepRun
	for _, sign := range []float64{-1, 1} {
		xCheek := faceMid.x + sign*(stepW*0.5+0.13)
		for s := 0; s < nSteps; s++ {
			h := plinthH - float64(s)*stepRise + 0.12
			zOff := (float64(s) + 0.5) * stepRun
			ms.masonry.addBox(xCheek, h*0.5, faceMid.z+zOff, 0.24, h, stepRun*1.05)
		}
		// Newel post at bottom of stairs.
		botZ := faceMid.z + totalRun + 0.08
		ms.iron.addCylinder(xCheek, 0, botZ, 0.065, 0.055, 0.92, 10, 0, 0, true, true)
		ms.brass.addSphere(xCheek, 0.96, botZ, 0.07, 8, 10)
		// Sloped stair handrail.
		topPost := mbdsVec3{xCheek, deckY + 0.90, faceMid.z}
		botPost := mbdsVec3{xCheek, 0.88, botZ}
		ms.iron.addBeam(botPost, topPost, 0.055, 0.045)
	}

	// 4. Perimeter fluted cast-iron columns, ornate balustrades, and scrolled spandrel brackets.
	colRadius := math.Max(0.065, rMean*0.026)
	railH := math.Min(1.02, colH*0.36)
	colPos := make([]mbdsVec3, sides)
	for i := 0; i < sides; i++ {
		ang := angOff + 2.0*math.Pi*float64(i)/float64(sides)
		cx := math.Cos(ang) * rx * 0.90
		cz := math.Sin(ang) * rz * 0.90
		colPos[i] = mbdsVec3{cx, deckY, cz}

		// Column plinth base + torus molding.
		ms.iron.addYawBox(cx, deckY+0.14, cz, colRadius*3.0, 0.28, colRadius*3.0, -ang)
		ms.iron.addCylinder(cx, deckY+0.28, cz, colRadius*1.45, colRadius*1.05, 0.14, 12, 0, 0, true, true)
		// Slender fluted cast-iron shaft.
		shaftH := colH - 0.72
		ms.iron.addCylinder(cx, deckY+0.42, cz, colRadius, colRadius*0.86, shaftH, 16, 0.10, 8, false, false)
		// Necking ring + flared Corinthian-style capital + abacus block.
		capY := deckY + 0.42 + shaftH
		ms.brass.addCylinder(cx, capY-0.04, cz, colRadius*1.12, colRadius*1.12, 0.05, 12, 0, 0, true, true)
		ms.iron.addCylinder(cx, capY, cz, colRadius*0.92, colRadius*1.55, 0.22, 12, 0.08, 6, false, true)
		ms.iron.addYawBox(cx, capY+0.26, cz, colRadius*3.2, 0.08, colRadius*3.2, -ang)
	}

	// Balustrade railings on all sides except front entry (i == 0).
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		a := colPos[i]
		b := colPos[j]
		span := b.sub(a)
		spanLen := span.len()

		// Upper frieze beam + decorative valance apron under eaves on EVERY side.
		topA := mbdsVec3{a.x, eaveY - 0.08, a.z}
		topB := mbdsVec3{b.x, eaveY - 0.08, b.z}
		ms.iron.addBeam(topA, topB, 0.14, 0.16)

		// Scrolled spandrel arch bracket under each frieze span.
		archPts := make([]mbdsVec3, 13)
		for k := 0; k <= 12; k++ {
			t := float64(k) / 12.0
			p := a.add(span.mul(t))
			// Parabolic/elliptical arch rising toward center.
			archDrop := 0.56 * (1.0 - math.Sin(math.Pi*t)*0.78)
			archPts[k] = mbdsVec3{p.x, eaveY - 0.12 - archDrop, p.z}
		}
		ms.iron.addTube(archPts, 0.028, 8, true)
		// Decorative vertical scroll struts inside spandrel.
		for k := 1; k < 12; k += 2 {
			pTop := mbdsVec3{archPts[k].x, eaveY - 0.14, archPts[k].z}
			ms.iron.addBeam(archPts[k], pTop, 0.024, 0.024)
		}

		// Skip balustrade on the front entry face (i == 0).
		if i == 0 {
			continue
		}

		// Bottom & top molded balustrade rails.
		ms.iron.addBeam(mbdsVec3{a.x, deckY + 0.12, a.z}, mbdsVec3{b.x, deckY + 0.12, b.z}, 0.055, 0.05)
		ms.iron.addBeam(mbdsVec3{a.x, deckY + railH, a.z}, mbdsVec3{b.x, deckY + railH, b.z}, 0.075, 0.055)
		ms.brass.addBeam(mbdsVec3{a.x, deckY + railH + 0.035, a.z}, mbdsVec3{b.x, deckY + railH + 0.035, b.z}, 0.045, 0.022)

		// Turned wrought-iron balusters + central ornamental ring lattice.
		nBal := int(math.Max(5, math.Round(spanLen/0.24)))
		for k := 1; k < nBal; k++ {
			t := float64(k) / float64(nBal)
			p := a.add(span.mul(t))
			ms.iron.addCylinder(p.x, deckY+0.12, p.z, 0.018, 0.016, railH-0.12, 8, 0, 0, false, false)
			if k%2 == 0 {
				ms.brass.addSphere(p.x, deckY+0.12+(railH-0.12)*0.5, p.z, 0.032, 6, 8)
			}
		}
	}

	// 5. Flared pagoda patinated copper-patina domed roof + raised hip ribs + upper cupola drum.
	roofProfile := [][2]float64{
		{1.08, eaveY - 0.05},
		{1.02, eaveY + roofH*0.06},
		{0.92, eaveY + roofH*0.18},
		{0.78, eaveY + roofH*0.38},
		{0.62, eaveY + roofH*0.58},
		{0.44, eaveY + roofH*0.76},
		{0.26, eaveY + roofH*0.90},
		{0.14, domeTopY},
	}
	ms.copper.addLathe(0, 0, roofProfile, sides, angOff, rx, rz, false)

	// Raised standing-seam copper ribs along each polygon hip.
	for i := 0; i < sides; i++ {
		ang := angOff + 2.0*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ribPts := make([]mbdsVec3, len(roofProfile))
		for k, rp := range roofProfile {
			ribPts[k] = mbdsVec3{ca * rp[0] * rx, rp[1] + 0.025, sa * rp[0] * rz}
		}
		ms.copper.addTube(ribPts, 0.036, 6, true)
	}

	// Interior white-plaster coffered ceiling soffit.
	soffitProfile := [][2]float64{
		{0.10, domeTopY - roofH*0.26},
		{0.42, eaveY + roofH*0.42},
		{0.76, eaveY + roofH*0.18},
		{0.94, eaveY - 0.02},
	}
	ms.plaster.addLathe(0, 0, soffitProfile, sides, angOff, rx, rz, false)

	// Upper octagonal cupola collar drum at dome apex.
	ms.iron.addPolyPrism(0, domeTopY-0.06, 0, rx*0.15, rz*0.15, rx*0.13, rz*0.13, finialH*0.26, sides, angOff, true, true)
	ms.copper.addPolyPrism(0, domeTopY-0.06+finialH*0.26, 0, rx*0.16, rz*0.16, rx*0.03, rz*0.03, finialH*0.16, sides, angOff, true, true)

	// 6. Gilded burnished-brass weathervane finial.
	finBaseY := domeTopY - 0.06 + finialH*0.40
	vaneH := math.Max(0.45, finialH*0.60)
	ms.brass.addSphere(0, finBaseY+0.04, 0, 0.09, 8, 12)
	ms.brass.addCylinder(0, finBaseY+0.04, 0, 0.026, 0.012, vaneH, 10, 0, 0, false, true)
	ms.brass.addSphere(0, finBaseY+0.04+vaneH, 0, 0.045, 8, 10)
	// Cardinal cross-arms.
	armY := finBaseY + vaneH*0.48
	ms.brass.addBox(0, armY, 0, 0.56, 0.024, 0.024)
	ms.brass.addBox(0, armY, 0, 0.024, 0.024, 0.56)
	// Weathervane directional arrow rotated by seed.
	vaneYaw := rng.rangeFloat(0, 2.0*math.Pi)
	vaneY := finBaseY + vaneH*0.74
	ms.brass.addYawBox(0, vaneY, 0, 0.68, 0.03, 0.016, vaneYaw)
	// Arrow tail fin and pointer head.
	cs, sn := math.Cos(vaneYaw), math.Sin(vaneYaw)
	ms.brass.addYawBox(-cs*0.28, vaneY, sn*0.28, 0.18, 0.14, 0.018, vaneYaw)
	ms.brass.addYawBox(cs*0.30, vaneY, -sn*0.30, 0.12, 0.09, 0.022, vaneYaw)

	// 7. Hanging central globe chandelier.
	soffitTopY := domeTopY - roofH*0.26
	chandY := eaveY - 0.25
	chainLen := soffitTopY - chandY
	if chainLen > 0.1 {
		ms.brass.addCylinder(0, chandY, 0, 0.022, 0.022, chainLen, 8, 0, 0, true, true)
	}
	ms.brass.addCylinder(0, chandY-0.12, 0, 0.16, 0.08, 0.16, 12, 0, 0, true, true)
	ms.light.addSphere(0, chandY-0.22, 0, 0.15, 10, 14)
	// 6 radiating chandelier arms with frosted/glowing globes.
	nArms := 6
	armR := math.Min(0.75, rMean*0.22)
	for i := 0; i < nArms; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(nArms)
		p0 := mbdsVec3{math.Cos(a) * 0.10, chandY - 0.06, math.Sin(a) * 0.10}
		pMid := mbdsVec3{math.Cos(a) * armR * 0.6, chandY - 0.22, math.Sin(a) * armR * 0.6}
		pEnd := mbdsVec3{math.Cos(a) * armR, chandY - 0.08, math.Sin(a) * armR}
		ms.brass.addTube([]mbdsVec3{p0, pMid, pEnd}, 0.016, 6, true)
		ms.brass.addCylinder(pEnd.x, pEnd.y-0.02, pEnd.z, 0.045, 0.06, 0.04, 8, 0, 0, true, true)
		ms.light.addSphere(pEnd.x, pEnd.y+0.09, pEnd.z, 0.095, 8, 12)
	}

	// 8. Conductor's music stand (front-center) & 3 musician music stands in rear arc.
	mbdsAddMusicStand(ms, 0, deckY, rz*0.32, 0, 1.08, true)
	for k := -1; k <= 1; k++ {
		ang := -math.Pi*0.5 + float64(k)*0.62 + rng.rangeFloat(-0.04, 0.04)
		sx := math.Cos(ang) * rx * 0.44
		sz := math.Sin(ang) * rz * 0.44
		mbdsAddMusicStand(ms, sx, deckY, sz, -ang-math.Pi*0.5, 0.96, false)
	}
}

// mbdsBuildShell constructs an Art-Deco white-plaster curved concentric acoustic concert bandshell stage.
func mbdsBuildShell(ms *mbdsMeshes, opts mbdsOptions, rng *mbdsRNG) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	halfW := w * 0.5
	halfD := d * 0.5

	stageH := h * 0.16
	shellH := h - stageH
	deckThick := 0.07
	deckY := stageH + deckThick

	// 1. Broad terraced masonry foundation plinth & front stage apron.
	ms.masonry.addBox(0, stageH*0.5, 0, w*1.04, stageH, d*0.92)
	// Curved/beveled front stage apron extension (+Z).
	ms.masonry.addBox(0, stageH*0.46, halfD*0.52, w*0.86, stageH*0.92, d*0.26)
	// Dark iron stage front fascia strip.
	ms.iron.addBox(0, stageH-0.08, halfD*0.655, w*0.86, 0.16, 0.05)

	// Hardwood concert stage deck.
	ms.deck.addBox(0, stageH+deckThick*0.5, d*0.06, w*0.98, deckThick, d*0.86)
	ms.deck.addBox(0, stageH+deckThick*0.5, halfD*0.52, w*0.84, deckThick, d*0.24)

	// Front entry steps centered along +Z lip.
	nSteps := opts.Steps
	stepW := w * 0.34
	stepRun := math.Max(0.28, stageH*0.25)
	stepRise := stageH / float64(nSteps)
	frontZ := halfD * 0.65
	for s := 0; s < nSteps; s++ {
		sh := stageH - float64(s)*stepRise
		zOff := (float64(s) + 0.5) * stepRun
		ms.masonry.addBox(0, sh*0.5, frontZ+zOff, stepW, sh, stepRun*1.04)
	}

	// 2. Concentric stepped Art-Deco acoustic plaster shell rings (5 nested arches stepping back toward -Z).
	nRings := 5
	archSegs := 28
	shellFrontZ := halfD * 0.30
	shellBackZ := -halfD * 0.44
	ringStepZ := (shellFrontZ - shellBackZ) / float64(nRings)

	for r := 0; r < nRings; r++ {
		t := float64(r) / float64(nRings)
		zFront := shellFrontZ - float64(r)*ringStepZ
		zBack := zFront - ringStepZ*1.12
		// Each inner ring narrows in width and height.
		rxOuter := halfW * (0.96 - 0.14*t)
		ryOuter := shellH * (0.98 - 0.15*t)
		thick := math.Max(0.16, w*0.032)
		rxInner := rxOuter - thick
		ryInner := ryOuter - thick

		// Build semicircular arch ring extruding from zFront to zBack.
		for s := 0; s < archSegs; s++ {
			a0 := math.Pi * float64(s) / float64(archSegs)
			a1 := math.Pi * float64(s+1) / float64(archSegs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Outer & inner vertices at front and back.
			oF0 := mbdsVec3{c0 * rxOuter, deckY + s0*ryOuter, zFront}
			oF1 := mbdsVec3{c1 * rxOuter, deckY + s1*ryOuter, zFront}
			oB0 := mbdsVec3{c0 * rxOuter, deckY + s0*ryOuter, zBack}
			oB1 := mbdsVec3{c1 * rxOuter, deckY + s1*ryOuter, zBack}

			iF0 := mbdsVec3{c0 * rxInner, deckY + s0*ryInner, zFront}
			iF1 := mbdsVec3{c1 * rxInner, deckY + s1*ryInner, zFront}
			iB0 := mbdsVec3{c0 * rxInner, deckY + s0*ryInner, zBack}
			iB1 := mbdsVec3{c1 * rxInner, deckY + s1*ryInner, zBack}

			// Inner acoustic plaster vault (facing inward toward stage center).
			ms.plaster.addQuad(iF0, iF1, iB1, iB0, 0.5, ringStepZ)
			// Front Art-Deco lip face (facing +Z).
			ms.plaster.addQuad(oF0, oF1, iF1, iF0, 0.5, thick)
			// Outer metallic/slate shell cladding (facing outward).
			ms.copper.addQuad(oF1, oF0, oB0, oB1, 0.5, ringStepZ)
			// Rear face of ring (facing -Z).
			ms.copper.addQuad(iB0, iB1, oB1, oB0, 0.5, thick)
		}

		// Recessed warm indirect cove uplight strips tucked behind rings 0..3.
		if r < nRings-1 {
			covePts := make([]mbdsVec3, 17)
			for k := 0; k <= 16; k++ {
				a := 0.14*math.Pi + 0.72*math.Pi*float64(k)/16.0
				covePts[k] = mbdsVec3{math.Cos(a) * (rxInner - 0.05), deckY + math.Sin(a)*(ryInner-0.05), zBack + 0.08}
			}
			ms.light.addTube(covePts, 0.036, 6, true)
		}
	}

	// Rear acoustic apse wall closing the back of the smallest ring.
	backRX := halfW * (0.96 - 0.14*float64(nRings-1)/float64(nRings))
	backRY := shellH * (0.98 - 0.15*float64(nRings-1)/float64(nRings))
	backCenter := mbdsVec3{0, deckY, shellBackZ}
	for s := 0; s < archSegs; s++ {
		a0 := math.Pi * float64(s) / float64(archSegs)
		a1 := math.Pi * float64(s+1) / float64(archSegs)
		p0 := mbdsVec3{math.Cos(a0) * backRX, deckY + math.Sin(a0)*backRY, shellBackZ}
		p1 := mbdsVec3{math.Cos(a1) * backRX, deckY + math.Sin(a1)*backRY, shellBackZ}
		// Inner plaster wall facing +Z.
		ms.plaster.addTri(backCenter, p0, p1, 0.5, 0, 0, 1, 1, 1)
		// Outer rear cladding facing -Z.
		ms.copper.addTri(
			mbdsVec3{0, deckY, shellBackZ - 0.12},
			mbdsVec3{p1.x, p1.y, shellBackZ - 0.12},
			mbdsVec3{p0.x, p0.y, shellBackZ - 0.12},
			0.5, 0, 1, 1, 0, 1,
		)
	}

	// External structural back acoustic ribs along the rear dome exterior.
	for k := 1; k <= 5; k++ {
		a := math.Pi * float64(k) / 6.0
		ribPts := make([]mbdsVec3, nRings+1)
		for r := 0; r <= nRings; r++ {
			t := float64(r) / float64(nRings)
			rx := halfW * (0.98 - 0.14*t)
			ry := shellH * (1.00 - 0.15*t)
			z := shellFrontZ - float64(r)*ringStepZ
			ribPts[r] = mbdsVec3{math.Cos(a) * rx, deckY + math.Sin(a)*ry, z}
		}
		ms.iron.addTube(ribPts, 0.055, 6, true)
	}

	// 3. Flanking Art-Deco stepped pylons with brass speed-lines and globe sconces.
	for _, sign := range []float64{-1, 1} {
		px := sign * (halfW * 0.98)
		pz := shellFrontZ + 0.14
		pylonH := shellH * 0.44
		ms.plaster.addBox(px, deckY+pylonH*0.5, pz, 0.52, pylonH, 0.62)
		ms.plaster.addBox(px, deckY+pylonH+0.18, pz, 0.36, 0.36, 0.46)
		// Vertical brass speed-lines on front of pylon.
		for j := -1; j <= 1; j++ {
			ms.brass.addBox(px+float64(j)*0.11, deckY+pylonH*0.52, pz+0.32, 0.03, pylonH*0.82, 0.03)
		}
		// Sconce lantern globe on top of pylon.
		ms.brass.addCylinder(px, deckY+pylonH+0.36, pz, 0.11, 0.08, 0.08, 10, 0, 0, true, true)
		ms.light.addSphere(px, deckY+pylonH+0.54, pz, 0.14, 8, 12)
	}

	// 4. Front stage footlight trough with hooded brass housings and glowing warm bulbs.
	troughZ := frontZ - 0.14
	ms.iron.addBox(0, deckY+0.045, troughZ, w*0.76, 0.09, 0.18)
	nFootlights := 9
	for i := 0; i < nFootlights; i++ {
		t := float64(i)/float64(nFootlights-1) - 0.5
		fx := t * w * 0.68
		ms.brass.addBox(fx, deckY+0.10, troughZ+0.03, 0.14, 0.09, 0.10)
		ms.light.addSphere(fx, deckY+0.095, troughZ-0.02, 0.052, 6, 8)
	}

	// 5. Rear orchestra riser tiers + conductor's podium & music stand.
	ms.deck.addBox(0, deckY+0.12, -halfD*0.18, w*0.58, 0.24, d*0.26)
	ms.deck.addBox(0, deckY+0.30, -halfD*0.28, w*0.44, 0.16, d*0.16)
	// Conductor's podium & stand.
	ms.deck.addBox(0, deckY+0.09, halfD*0.30, 1.10, 0.18, 0.90)
	ms.brass.addBox(0, deckY+0.185, halfD*0.30, 1.12, 0.015, 0.92)
	mbdsAddMusicStand(ms, 0, deckY+0.18, halfD*0.22+rng.rangeFloat(-0.02, 0.02), math.Pi, 1.05, true)
}

// mbdsBuildSeaside constructs a coastal boardwalk timber-and-glass open-air promenade band pavilion.
func mbdsBuildSeaside(ms *mbdsMeshes, opts mbdsOptions, rng *mbdsRNG) {
	rx := opts.Width * 0.5
	rz := opts.Depth * 0.5
	totalH := opts.Height
	sides := opts.Sides
	angOff := math.Pi*0.5 - math.Pi/float64(sides)

	pierH := totalH * 0.15
	colH := totalH * 0.44
	eaveY := pierH + colH
	roofH := totalH * 0.27
	cupolaBaseY := eaveY + roofH
	cupolaH := totalH - cupolaBaseY

	// 1. Coastal pier foundation pilings, masonry base footings, and boardwalk timber deck.
	ms.masonry.addPolyPrism(0, 0, 0, rx*0.92, rz*0.92, rx*0.90, rz*0.90, pierH*0.22, sides, angOff, true, true)
	for i := 0; i < sides; i++ {
		ang := angOff + 2.0*math.Pi*float64(i)/float64(sides)
		px := math.Cos(ang) * rx * 0.90
		pz := math.Sin(ang) * rz * 0.90
		ms.masonry.addCylinder(px, 0, pz, 0.22, 0.19, pierH*0.35, 10, 0, 0, true, true)
		ms.deck.addCylinder(px, pierH*0.35, pz, 0.15, 0.15, pierH*0.65, 10, 0, 0, false, true)
	}
	// Timber cross-beams under boardwalk deck.
	ms.deck.addBox(0, pierH*0.78, 0, rx*1.72, 0.16, 0.18)
	ms.deck.addBox(0, pierH*0.78, 0, 0.18, 0.16, rz*1.72)

	// Boardwalk plank deck.
	deckThick := 0.08
	ms.deck.addPolyPrism(0, pierH, 0, rx*1.02, rz*1.02, rx*1.02, rz*1.02, deckThick, sides, angOff, true, true)
	deckY := pierH + deckThick

	// Front boardwalk entry steps (+Z).
	v0 := mbdsVec3{math.Cos(angOff) * rx * 0.98, deckY, math.Sin(angOff) * rz * 0.98}
	v1 := mbdsVec3{math.Cos(angOff+2*math.Pi/float64(sides)) * rx * 0.98, deckY, math.Sin(angOff+2*math.Pi/float64(sides)) * rz * 0.98}
	faceMid := v0.add(v1).mul(0.5)
	stepW := v1.sub(v0).len() * 0.78
	nSteps := opts.Steps
	stepRun := math.Max(0.28, pierH*0.26)
	stepRise := deckY / float64(nSteps)
	for s := 0; s < nSteps; s++ {
		sh := deckY - float64(s)*stepRise
		zOff := (float64(s) + 0.5) * stepRun
		ms.deck.addBox(faceMid.x, sh-0.035, faceMid.z+zOff, stepW, 0.07, stepRun*1.06)
		// Timber stringer supports underneath.
		ms.deck.addBox(faceMid.x-stepW*0.42, (sh-0.07)*0.5, faceMid.z+zOff, 0.10, sh-0.07, stepRun*0.95)
		ms.deck.addBox(faceMid.x+stepW*0.42, (sh-0.07)*0.5, faceMid.z+zOff, 0.10, sh-0.07, stepRun*0.95)
	}

	// Flanking brass bollard promenade lamps at the foot of the entry stairs.
	totalRun := float64(nSteps) * stepRun
	for _, sign := range []float64{-1, 1} {
		bx := faceMid.x + sign*(stepW*0.5+0.24)
		bz := faceMid.z + totalRun + 0.18
		ms.masonry.addCylinder(bx, 0, bz, 0.16, 0.14, 0.16, 10, 0, 0, true, true)
		ms.iron.addCylinder(bx, 0.16, bz, 0.07, 0.06, 0.90, 10, 0, 0, true, true)
		ms.brass.addCylinder(bx, 1.06, bz, 0.09, 0.08, 0.06, 10, 0, 0, true, true)
		ms.light.addSphere(bx, 1.22, bz, 0.11, 8, 12)
		ms.brass.addCylinder(bx, 1.32, bz, 0.12, 0.02, 0.08, 10, 0, 0, true, true)
	}

	// 2. Crisp white-painted coastal timber perimeter posts, knee-walls, and rear sea-breeze glass windbreak panels.
	postPos := make([]mbdsVec3, sides)
	railH := math.Min(0.96, colH*0.34)
	for i := 0; i < sides; i++ {
		ang := angOff + 2.0*math.Pi*float64(i)/float64(sides)
		px := math.Cos(ang) * rx * 0.92
		pz := math.Sin(ang) * rz * 0.92
		postPos[i] = mbdsVec3{px, deckY, pz}

		// Square coastal timber column with molded base & diagonal knee-brace brackets.
		ms.iron.addYawBox(px, deckY+0.12, pz, 0.22, 0.24, 0.22, -ang)
		ms.iron.addYawBox(px, deckY+colH*0.5, pz, 0.15, colH, 0.15, -ang)
		ms.iron.addYawBox(px, eaveY-0.08, pz, 0.24, 0.12, 0.24, -ang)
	}

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		a := postPos[i]
		b := postPos[j]
		span := b.sub(a)
		mid := a.add(b).mul(0.5)
		spanLen := span.len()

		// Eave beam + scalloped timber valance along eaves.
		ms.iron.addBeam(mbdsVec3{a.x, eaveY - 0.08, a.z}, mbdsVec3{b.x, eaveY - 0.08, b.z}, 0.14, 0.16)
		// Diagonal timber knee-braces at each post top.
		braceA := a.add(span.mul(0.18))
		braceB := b.sub(span.mul(0.18))
		ms.iron.addBeam(mbdsVec3{a.x, eaveY - 0.56, a.z}, mbdsVec3{braceA.x, eaveY - 0.10, braceA.z}, 0.07, 0.07)
		ms.iron.addBeam(mbdsVec3{b.x, eaveY - 0.56, b.z}, mbdsVec3{braceB.x, eaveY - 0.10, braceB.z}, 0.07, 0.07)

		// Scalloped coastal eave pendants.
		nScallops := int(math.Max(6, math.Round(spanLen/0.30)))
		for k := 0; k < nScallops; k++ {
			t := (float64(k) + 0.5) / float64(nScallops)
			p := a.add(span.mul(t))
			ms.iron.addCylinder(p.x, eaveY-0.26, p.z, 0.015, 0.07, 0.14, 6, 0, 0, true, true)
		}

		// Warm festoon string lights draped in catenary curve along every eave bay.
		nPts := 11
		catPts := make([]mbdsVec3, nPts)
		sag := math.Min(0.42, spanLen*0.14)
		for k := 0; k < nPts; k++ {
			t := float64(k) / float64(nPts-1)
			p := a.add(span.mul(t))
			drop := 4.0 * sag * t * (1.0 - t)
			catPts[k] = mbdsVec3{p.x, eaveY - 0.22 - drop, p.z}
			if k > 0 && k < nPts-1 && k%2 == 1 {
				ms.light.addSphere(catPts[k].x, catPts[k].y-0.065, catPts[k].z, 0.055, 6, 8)
				ms.brass.addCylinder(catPts[k].x, catPts[k].y-0.025, catPts[k].z, 0.016, 0.014, 0.03, 6, 0, 0, true, true)
			}
		}
		ms.brass.addTube(catPts, 0.010, 5, false)

		// Front entry bay stays completely open.
		if i == 0 {
			continue
		}

		// Lower coastal wainscot knee-wall & handrail.
		yaw := math.Atan2(-span.z, span.x)
		ms.iron.addYawBox(mid.x, deckY+railH*0.5, mid.z, spanLen-0.16, railH, 0.07, yaw)
		ms.deck.addYawBox(mid.x, deckY+railH+0.03, mid.z, spanLen-0.10, 0.06, 0.12, yaw)

		// Rear half bays (mid.z < 0) get sea-breeze glass windbreak panels with timber mullions.
		if mid.z < 0.05 {
			glassH := colH - railH - 0.36
			glassCY := deckY + railH + 0.06 + glassH*0.5
			ms.plaster.addYawBox(mid.x, glassCY, mid.z, spanLen-0.22, glassH, 0.028, yaw)
			// Vertical timber mullion divider & top transom rail.
			ms.iron.addYawBox(mid.x, glassCY, mid.z, 0.06, glassH, 0.06, yaw)
			ms.iron.addBeam(mbdsVec3{a.x, deckY + railH + 0.06 + glassH, a.z}, mbdsVec3{b.x, deckY + railH + 0.06 + glassH, b.z}, 0.07, 0.06)
		}
	}

	// 3. Sweeping flared hipped coastal shingle roof with exposed timber rafters & ventilated cupola.
	roofProfile := [][2]float64{
		{1.14, eaveY - 0.08},
		{1.04, eaveY + roofH*0.14},
		{0.82, eaveY + roofH*0.44},
		{0.54, eaveY + roofH*0.74},
		{0.24, cupolaBaseY},
	}
	ms.copper.addLathe(0, 0, roofProfile, sides, angOff, rx, rz, false)

	// Exposed coastal timber rafters radiating from central hub to each post.
	hubY := cupolaBaseY - 0.12
	for i := 0; i < sides; i++ {
		p := postPos[i]
		ms.deck.addBeam(mbdsVec3{0, hubY, 0}, mbdsVec3{p.x, eaveY - 0.06, p.z}, 0.09, 0.12)
		// Radial interior festoon light strand from hub to post.
		radPts := make([]mbdsVec3, 7)
		for k := 0; k < 7; k++ {
			t := float64(k) / 6.0
			x := p.x * t
			z := p.z * t
			y := hubY*(1-t) + (eaveY-0.24)*t - 0.22*4*t*(1-t)
			radPts[k] = mbdsVec3{x, y, z}
			if k == 2 || k == 4 {
				ms.light.addSphere(x, y-0.06, z, 0.052, 6, 8)
			}
		}
		ms.brass.addTube(radPts, 0.009, 5, false)
	}

	// Ventilated rooftop clerestory cupola + brass nautical finial.
	ms.iron.addPolyPrism(0, cupolaBaseY-0.04, 0, rx*0.24, rz*0.24, rx*0.22, rz*0.22, cupolaH*0.42, sides, angOff, true, true)
	ms.copper.addPolyPrism(0, cupolaBaseY-0.04+cupolaH*0.42, 0, rx*0.28, rz*0.28, rx*0.03, rz*0.03, cupolaH*0.30, sides, angOff, true, true)
	finY := cupolaBaseY - 0.04 + cupolaH*0.72
	ms.brass.addCylinder(0, finY, 0, 0.028, 0.012, cupolaH*0.28, 10, 0, 0, false, true)
	ms.brass.addSphere(0, finY+cupolaH*0.28, 0, 0.06, 8, 10)

	// 4. Coastal stage riser & conductor's music stand.
	ms.deck.addBox(0, deckY+0.09, -rz*0.18, rx*0.78, 0.18, rz*0.46)
	mbdsAddMusicStand(ms, rng.rangeFloat(-0.04, 0.04), deckY, rz*0.30, 0, 1.04, true)
}

// mbdsAddMusicStand places a classic tripod brass-and-wood concert music stand.
func mbdsAddMusicStand(ms *mbdsMeshes, x, y, z, yaw, standH float64, ornate bool) {
	// Tripod feet.
	for i := 0; i < 3; i++ {
		a := yaw + 2.0*math.Pi*float64(i)/3.0
		pTop := mbdsVec3{x, y + 0.14, z}
		pFoot := mbdsVec3{x + math.Cos(a)*0.22, y + 0.02, z + math.Sin(a)*0.22}
		ms.iron.addBeam(pFoot, pTop, 0.024, 0.024)
	}
	// Vertical telescoping stem.
	ms.iron.addCylinder(x, y+0.12, z, 0.020, 0.014, standH-0.12, 8, 0, 0, true, true)
	// Angled hardwood/brass music desk.
	cs, sn := math.Cos(yaw), math.Sin(yaw)
	right := mbdsVec3{cs, 0, -sn}
	tilt := 0.52 // ~30 degrees from vertical
	fwd := mbdsVec3{sn * math.Cos(tilt), math.Sin(tilt), cs * math.Cos(tilt)}.norm()
	up := fwd.cross(right).norm()
	deskCenter := mbdsVec3{x, y + standH, z}
	deskW := 0.48
	if ornate {
		deskW = 0.56
	}
	ms.deck.addOrientedBox(deskCenter, right, up, fwd, deskW, 0.34, 0.022)
	// Lower sheet-music lip.
	lipPos := deskCenter.sub(up.mul(0.16)).add(fwd.mul(0.032))
	ms.brass.addOrientedBox(lipPos, right, up, fwd, deskW+0.02, 0.024, 0.055)
	if ornate {
		// Brass lyre ornament at top of conductor's stand.
		ms.brass.addSphere(x, y+standH+0.19, z, 0.032, 6, 8)
	}
}

func mbdsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbdsBuild(opts mbdsOptions) (*scenemodel.Built, mbdsReport, error) {
	rng := mbdsNewRNG(opts.Seed)
	ms := mbdsNewMeshes()

	switch opts.Style {
	case "victorian":
		mbdsBuildVictorian(ms, opts, rng)
	case "shell":
		mbdsBuildShell(ms, opts, rng)
	case "seaside":
		mbdsBuildSeaside(ms, opts, rng)
	default:
		return nil, mbdsReport{}, fmt.Errorf("gen mesh bandstand: unknown style %q", opts.Style)
	}

	// Ground the entire assembly so BoundsMin.Y == 0.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range ms.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	mats := mbdsBuildMaterials(opts)
	type mbdsGroup struct {
		mesh *mbdsSubmesh
		mat  scenemodel.Material
	}
	groups := []mbdsGroup{
		{ms.masonry, mats[0]},
		{ms.iron, mats[1]},
		{ms.copper, mats[2]},
		{ms.deck, mats[3]},
		{ms.brass, mats[4]},
		{ms.plaster, mats[5]},
		{ms.light, mats[6]},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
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
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bandstand")
	if err := root.AddChild(node); err != nil {
		return nil, mbdsReport{}, fmt.Errorf("gen mesh bandstand: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bandstand": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bandstand",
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

	rep := mbdsReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Sides:     opts.Sides,
		Steps:     opts.Steps,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mbdsCleanVec3(bMin),
		BoundsMax: mbdsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbdsWriteGLB(outPath string, opts mbdsOptions) (mbdsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbdsReport{}, errors.New("gen mesh bandstand: output path is required")
	}

	built, rep, err := mbdsBuild(opts)
	if err != nil {
		return mbdsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbdsReport{}, fmt.Errorf("gen mesh bandstand: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mbdsReport{}, fmt.Errorf("gen mesh bandstand: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshbandstand-*.tmp")
	if err != nil {
		return mbdsReport{}, fmt.Errorf("gen mesh bandstand: temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return mbdsReport{}, fmt.Errorf("gen mesh bandstand: write %s: %w", outPath, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return mbdsReport{}, fmt.Errorf("gen mesh bandstand: close %s: %w", outPath, err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return mbdsReport{}, fmt.Errorf("gen mesh bandstand: rename %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}
