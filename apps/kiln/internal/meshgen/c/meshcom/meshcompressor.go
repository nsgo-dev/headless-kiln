package meshcom

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcompressorCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshcompressor",
	Summary: "Generate a procedural garage, vertical, pancake, towable, rotary-screw, twin-stack, belt-driven, or trailer air compressor GLB",
	Define:  mcprDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"horizontal", "horizontal"}, {"belt-vertical", "vertical"}, {"trailer", "trailer"}},
	Command: macmpCommand,
})

const (
	mcprPresetGarage    = "garage"
	mcprPresetVertical  = "vertical"
	mcprPresetPancake   = "pancake"
	mcprPresetTowable   = "towable"
	mcprPresetScrew     = "screw"
	mcprPresetTwinStack = "twinstack"

	mcprColorRed        = "red"
	mcprColorYellow     = "yellow"
	mcprColorBlue       = "blue"
	mcprColorIndustrial = "industrial"
	mcprColorRusted     = "rusted"

	mcprDefaultPreset = mcprPresetGarage
	mcprDefaultScale  = 1.0
	mcprMinScale      = 0.25
	mcprMaxScale      = 4.0
	mcprDefaultSeed   = int64(1)
	mcprNormalEps     = 1e-12
)

type mcprOptions struct {
	Preset string
	Scale  float64
	Hose   bool
	Gauges bool
	Color  string
	Seed   int64
}

type mcprReport struct {
	Output      string         `json:"output,omitempty"`
	Preset      string         `json:"preset"`
	Color       string         `json:"color"`
	Scale       float64        `json:"scale"`
	Hose        bool           `json:"hose"`
	Gauges      bool           `json:"gauges"`
	Seed        int64          `json:"seed"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mcprResult struct {
	clikit.Result
	mcprReport
}

func mcprDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		hose    bool
		gauges  bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mcprDefaultPreset, "compressor `style`: garage, vertical, pancake, towable, screw, or twinstack")
	fs.Float64Var(&scale, "scale", mcprDefaultScale, "overall uniform scale multiplier in [0.25, 4.0]")
	fs.BoolVar(&hose, "hose", true, "include coiled pneumatic air hose and handheld blowgun")
	fs.BoolVar(&gauges, "gauges", true, "include twin pressure dial gauges and regulator manifold")
	fs.StringVar(&color, "color", "", "tank/body finish `color`: red, yellow, blue, industrial, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", mcprDefaultSeed, "deterministic PRNG `seed` for subtle hose and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh compressor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh compressor needs -o <output.glb>")
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mcprMinScale || scale > mcprMaxScale {
			return clikit.Usagef("-scale must be finite and in [%g, %g], got %v", mcprMinScale, mcprMaxScale, scale)
		}

		opts := mcprOptions{
			Preset: preset,
			Scale:  scale,
			Hose:   hose,
			Gauges: gauges,
			Color:  color,
			Seed:   seed,
		}
		norm, err := mcprNormalizeOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mcprWriteGLB(outPath, norm)
		if err != nil {
			return err
		}

		doc := mcprResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcompressor"},
			mcprReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.3g, hose=%v, gauges=%v, seed=%d, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Hose, rep.Gauges, rep.Seed,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcprPresetDefaultColor(preset string) string {
	switch preset {
	case mcprPresetVertical:
		return mcprColorBlue
	case mcprPresetTowable:
		return mcprColorYellow
	case mcprPresetScrew:
		return mcprColorIndustrial
	default:
		return mcprColorRed
	}
}

func mcprNormalizeOptions(opts mcprOptions) (mcprOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcprDefaultPreset
	}
	switch preset {
	case mcprPresetGarage, mcprPresetVertical, mcprPresetPancake,
		mcprPresetTowable, mcprPresetScrew, mcprPresetTwinStack:
	default:
		return mcprOptions{}, fmt.Errorf("-style must be garage, vertical, pancake, towable, screw, or twinstack, got %q", opts.Preset)
	}

	sc := opts.Scale
	if math.IsNaN(sc) || math.IsInf(sc, 0) {
		return mcprOptions{}, fmt.Errorf("-scale must be finite, got %v", opts.Scale)
	}
	if sc == 0 {
		sc = mcprDefaultScale
	}
	if sc < mcprMinScale || sc > mcprMaxScale {
		return mcprOptions{}, fmt.Errorf("-scale must be in [%g, %g], got %v", mcprMinScale, mcprMaxScale, opts.Scale)
	}

	col := strings.ToLower(strings.TrimSpace(opts.Color))
	if col == "" {
		col = mcprPresetDefaultColor(preset)
	}
	switch col {
	case mcprColorRed, mcprColorYellow, mcprColorBlue, mcprColorIndustrial, mcprColorRusted:
	default:
		return mcprOptions{}, fmt.Errorf("-color must be red, yellow, blue, industrial, or rusted, got %q", opts.Color)
	}

	return mcprOptions{
		Preset: preset,
		Scale:  sc,
		Hose:   opts.Hose,
		Gauges: opts.Gauges,
		Color:  col,
		Seed:   opts.Seed,
	}, nil
}

// mcprMesh accumulates indexed triangle geometry for a single PBR material slot.
type mcprMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mcprBuilderSet struct {
	tank   mcprMesh // painted steel pressure tank, canopy, or cabinet
	iron   mcprMesh // black cast-iron finned pump head, motor, chassis, frame
	chrome mcprMesh // chrome belt guard, gauge bezels, handle bars, exhaust stack, louvers
	brass  mcprMesh // machined brass couplings, regulator valves, drain petcock, copper pipe
	rubber mcprMesh // rubber tires, vibration feet, handle grips
	hose   mcprMesh // bright coiled pneumatic air hose and safety accents
	dial   mcprMesh // gauge dial faces and digital HMI display face
}

func (bs *mcprBuilderSet) all() []*mcprMesh {
	return []*mcprMesh{&bs.tank, &bs.iron, &bs.chrome, &bs.brass, &bs.rubber, &bs.hose, &bs.dial}
}

type mcprMatSpec struct {
	name      string
	builder   *mcprMesh
	color     math3d.Vec4
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

func mcprSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mcprRGB(r, g, b float64) math3d.Vec4 {
	return math3d.Vec4{
		X: mcprSRGBToLinear(r),
		Y: mcprSRGBToLinear(g),
		Z: mcprSRGBToLinear(b),
		W: 1,
	}
}

func mcprTankMaterial(colorName string) (math3d.Vec4, float32, float32) {
	switch colorName {
	case mcprColorYellow:
		return mcprRGB(0.88, 0.67, 0.08), 0.28, 0.34
	case mcprColorBlue:
		return mcprRGB(0.11, 0.32, 0.64), 0.34, 0.32
	case mcprColorIndustrial:
		return mcprRGB(0.36, 0.41, 0.44), 0.42, 0.40
	case mcprColorRusted:
		return mcprRGB(0.45, 0.22, 0.13), 0.16, 0.82
	default: // red
		return mcprRGB(0.76, 0.11, 0.10), 0.32, 0.30
	}
}

func mcprHoseColor(colorName string) math3d.Vec4 {
	if colorName == mcprColorYellow {
		// Safety orange-red stands out cleanly against yellow canopies.
		return mcprRGB(0.95, 0.32, 0.06)
	}
	return mcprRGB(0.96, 0.42, 0.05)
}

func mcprVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mcprVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcprVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mcprVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcprVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcprVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcprVecNorm(a [3]float64) [3]float64 {
	l := mcprVecLen(a)
	if l < mcprNormalEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mcprOrthoBasis(axis [3]float64) (u, v, w [3]float64) {
	w = mcprVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mcprVecDot(w, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u = mcprVecNorm(mcprVecCross(ref, w))
	v = mcprVecCross(w, u)
	return u, v, w
}

func (m *mcprMesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(m.pos))
	nn := mcprVecNorm(n)
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcprMesh) addQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mcprVecSub(p1, p0)
	e2 := mcprVecSub(p3, p0)
	n := mcprVecCross(e1, e2)
	if mcprVecLen(n) < mcprNormalEps {
		return
	}
	uLen := mcprVecLen(e1) * uvScale
	vLen := mcprVecLen(e2) * uvScale
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uLen, 0)
	i2 := m.addVertex(p2, n, uLen, vLen)
	i3 := m.addVertex(p3, n, 0, vLen)
	m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)
}

// mcprAddBox adds an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func (m *mcprMesh) addBox(c [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	x0, x1 := c[0]-hx, c[0]+hx
	y0, y1 := c[1]-hy, c[1]+hy
	z0, z1 := c[2]-hz, c[2]+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 1)
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 1)
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1)
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 1)
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 1)
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 1)
}

// addOrientedBox adds a box centered at c with orthonormal axes (ax, ay, az) and full dimensions (sx, sy, sz).
func (m *mcprMesh) addOrientedBox(c, ax, ay, az [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	pt := func(fx, fy, fz float64) [3]float64 {
		return mcprVecAdd(c, mcprVecAdd(
			mcprVecScale(ax, fx*hx),
			mcprVecAdd(mcprVecScale(ay, fy*hy), mcprVecScale(az, fz*hz)),
		))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.addQuad(p001, p101, p111, p011, 1) // +az
	m.addQuad(p100, p000, p010, p110, 1) // -az
	m.addQuad(p101, p100, p110, p111, 1) // +ax
	m.addQuad(p000, p001, p011, p010, 1) // -ax
	m.addQuad(p011, p111, p110, p010, 1) // +ay
	m.addQuad(p000, p100, p101, p001, 1) // -ay
}

// addCylinder adds a tapered cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func (m *mcprMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mcprVecSub(p1, p0)
	length := mcprVecLen(axis)
	if length < mcprNormalEps || segs < 3 {
		return
	}
	if r0 < 0 {
		r0 = 0
	}
	if r1 < 0 {
		r1 = 0
	}
	if r0 <= 0 && r1 <= 0 {
		return
	}
	u, v, w := mcprOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcprVecAdd(mcprVecScale(u, ca), mcprVecScale(v, sa))
		nrm := mcprVecNorm(mcprVecAdd(radial, mcprVecScale(w, slope)))

		q0 := mcprVecAdd(p0, mcprVecScale(radial, r0))
		q1 := mcprVecAdd(p1, mcprVecScale(radial, r1))
		ring0[i] = m.addVertex(q0, nrm, frac, 0)
		ring1[i] = m.addVertex(q1, nrm, frac, length)
	}
	for i := 0; i < segs; i++ {
		if r0 > mcprNormalEps {
			m.idx = append(m.idx, ring0[i], ring0[i+1], ring1[i+1])
		}
		if r1 > mcprNormalEps {
			m.idx = append(m.idx, ring0[i], ring1[i+1], ring1[i])
		}
	}

	if cap0 && r0 > mcprNormalEps {
		negW := mcprVecScale(w, -1)
		ci := m.addVertex(p0, negW, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcprVecAdd(mcprVecScale(u, ca), mcprVecScale(v, sa))
			q := mcprVecAdd(p0, mcprVecScale(radial, r0))
			capVerts[i] = m.addVertex(q, negW, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.idx = append(m.idx, ci, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > mcprNormalEps {
		ci := m.addVertex(p1, w, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mcprVecAdd(mcprVecScale(u, ca), mcprVecScale(v, sa))
			q := mcprVecAdd(p1, mcprVecScale(radial, r1))
			capVerts[i] = m.addVertex(q, w, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.idx = append(m.idx, ci, capVerts[i], capVerts[i+1])
		}
	}
}

// addCapsule adds a pressure-tank cylinder from p0 to p1 with rounded ellipsoidal dome end caps.
func (m *mcprMesh) addCapsule(p0, p1 [3]float64, radius, domeDepth float64, segs, domeRings int) {
	axis := mcprVecSub(p1, p0)
	length := mcprVecLen(axis)
	if length < mcprNormalEps || radius <= 0 || segs < 6 || domeRings < 2 {
		return
	}
	u, v, w := mcprOrthoBasis(axis)

	// Main cylindrical barrel.
	m.addCylinder(p0, p1, radius, radius, segs, false, false)

	// Hemispherical / ellipsoidal end caps.
	addDome := func(center [3]float64, dir float64) {
		rings := make([][]uint32, domeRings+1)
		for r := 0; r <= domeRings; r++ {
			phi := (float64(r) / float64(domeRings)) * (math.Pi * 0.5)
			cosP := math.Cos(phi)
			sinP := math.Sin(phi)
			ringR := radius * cosP
			ringZ := domeDepth * sinP * dir
			rings[r] = make([]uint32, segs+1)
			for i := 0; i <= segs; i++ {
				frac := float64(i) / float64(segs)
				ang := frac * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				radial := mcprVecAdd(mcprVecScale(u, ca), mcprVecScale(v, sa))
				p := mcprVecAdd(center, mcprVecAdd(mcprVecScale(radial, ringR), mcprVecScale(w, ringZ)))
				n := mcprVecNorm(mcprVecAdd(mcprVecScale(radial, cosP/radius), mcprVecScale(w, (sinP*dir)/domeDepth)))
				rings[r][i] = m.addVertex(p, n, frac, float64(r)/float64(domeRings))
			}
		}
		for r := 0; r < domeRings; r++ {
			for i := 0; i < segs; i++ {
				a := rings[r][i]
				b := rings[r][i+1]
				c := rings[r+1][i+1]
				d := rings[r+1][i]
				if dir > 0 {
					m.idx = append(m.idx, a, b, c)
					if r < domeRings-1 {
						m.idx = append(m.idx, a, c, d)
					}
				} else {
					m.idx = append(m.idx, a, c, b)
					if r < domeRings-1 {
						m.idx = append(m.idx, a, d, c)
					}
				}
			}
		}
	}
	addDome(p0, -1)
	addDome(p1, 1)
}

// addTubePath sweeps a circular tube of radius r along a polyline with smooth parallel-transport frames.
func (m *mcprMesh) addTubePath(pts [][3]float64, r float64, radialSegs int, capEnds bool) {
	if len(pts) < 2 || r <= 0 || radialSegs < 4 {
		return
	}
	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var d [3]float64
		switch {
		case i == 0:
			d = mcprVecSub(pts[1], pts[0])
		case i == nPts-1:
			d = mcprVecSub(pts[nPts-1], pts[nPts-2])
		default:
			d = mcprVecSub(pts[i+1], pts[i-1])
		}
		if mcprVecLen(d) < mcprNormalEps {
			if i > 0 {
				d = tangents[i-1]
			} else {
				d = [3]float64{0, 1, 0}
			}
		}
		tangents[i] = mcprVecNorm(d)
	}

	u, v, _ := mcprOrthoBasis(tangents[0])
	rings := make([][]uint32, nPts)
	vCoord := 0.0
	for i := 0; i < nPts; i++ {
		if i > 0 {
			vCoord += mcprVecLen(mcprVecSub(pts[i], pts[i-1]))
			// Parallel transport u onto plane orthogonal to tangents[i].
			dot := mcprVecDot(u, tangents[i])
			uProj := mcprVecSub(u, mcprVecScale(tangents[i], dot))
			if mcprVecLen(uProj) < 1e-6 {
				u, v, _ = mcprOrthoBasis(tangents[i])
			} else {
				u = mcprVecNorm(uProj)
				v = mcprVecCross(tangents[i], u)
			}
		}
		rings[i] = make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			frac := float64(j) / float64(radialSegs)
			ang := frac * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := mcprVecAdd(mcprVecScale(u, ca), mcprVecScale(v, sa))
			pos := mcprVecAdd(pts[i], mcprVecScale(nrm, r))
			rings[i][j] = m.addVertex(pos, nrm, frac, vCoord)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			m.idx = append(m.idx, a, b, c, a, c, d)
		}
	}
	if capEnds {
		// Start cap
		n0 := mcprVecScale(tangents[0], -1)
		c0 := m.addVertex(pts[0], n0, 0.5, 0.5)
		for j := 0; j < radialSegs; j++ {
			m.idx = append(m.idx, c0, rings[0][j+1], rings[0][j])
		}
		// End cap
		n1 := tangents[nPts-1]
		c1 := m.addVertex(pts[nPts-1], n1, 0.5, 0.5)
		for j := 0; j < radialSegs; j++ {
			m.idx = append(m.idx, c1, rings[nPts-1][j], rings[nPts-1][j+1])
		}
	}
}

// mcprAddWheel builds a rubber tire with tread lugs and a metallic wheel hub/rim.
func mcprAddWheel(bs *mcprBuilderSet, center, axis [3]float64, radius, width float64, treads int) {
	u, v, w := mcprOrthoBasis(axis)
	halfW := width * 0.5
	p0 := mcprVecAdd(center, mcprVecScale(w, -halfW))
	p1 := mcprVecAdd(center, mcprVecScale(w, halfW))

	// Rubber tire carcass.
	bs.rubber.addCylinder(p0, p1, radius, radius, 20, true, true)

	// Tread lugs around circumference.
	if treads > 0 {
		lugH := radius * 0.055
		lugW := (2.0 * math.Pi * radius / float64(treads)) * 0.42
		for i := 0; i < treads; i++ {
			ang := float64(i) / float64(treads) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mcprVecAdd(mcprVecScale(u, ca), mcprVecScale(v, sa))
			tanDir := mcprVecAdd(mcprVecScale(u, -sa), mcprVecScale(v, ca))
			cLug := mcprVecAdd(center, mcprVecScale(radDir, radius+lugH*0.35))
			bs.rubber.addOrientedBox(cLug, radDir, tanDir, w, lugH, lugW, width*0.86)
		}
	}

	// Metallic wheel rim & center axle cap.
	rimR := radius * 0.54
	pRim0 := mcprVecAdd(center, mcprVecScale(w, -halfW*1.04))
	pRim1 := mcprVecAdd(center, mcprVecScale(w, halfW*1.04))
	bs.chrome.addCylinder(pRim0, pRim1, rimR, rimR, 14, true, true)

	hubR := radius * 0.22
	pHub0 := mcprVecAdd(center, mcprVecScale(w, -halfW*1.16))
	pHub1 := mcprVecAdd(center, mcprVecScale(w, halfW*1.16))
	bs.iron.addCylinder(pHub0, pHub1, hubR, hubR, 10, true, true)
}

// mcprAddFinnedCylinder builds a cast-iron compressor pump cylinder with stacked cooling fins.
func mcprAddFinnedCylinder(bs *mcprBuilderSet, base, axis [3]float64, radius, height float64, finCount int) {
	w := mcprVecNorm(axis)
	top := mcprVecAdd(base, mcprVecScale(w, height))
	bs.iron.addCylinder(base, top, radius, radius, 12, true, true)

	// Cylinder head cap (slightly wider).
	head0 := mcprVecAdd(base, mcprVecScale(w, height*0.86))
	head1 := mcprVecAdd(base, mcprVecScale(w, height*1.05))
	bs.iron.addCylinder(head0, head1, radius*1.18, radius*1.12, 12, true, true)

	// Stacked cooling fins.
	if finCount > 0 {
		finThick := (height * 0.72) / float64(finCount*2+1)
		for i := 0; i < finCount; i++ {
			t := height*0.12 + (float64(i)+0.5)*(height*0.72)/float64(finCount)
			f0 := mcprVecAdd(base, mcprVecScale(w, t-finThick*0.5))
			f1 := mcprVecAdd(base, mcprVecScale(w, t+finThick*0.5))
			bs.iron.addCylinder(f0, f1, radius*1.32, radius*1.32, 12, true, true)
		}
	}
}

// mcprAddMotorAndPump builds an electric motor, V-twin finned pump head, belt guard cage, and copper discharge line.
func mcprAddMotorAndPump(bs *mcprBuilderSet, deckCenter [3]float64, scale float64, rng *rand.Rand) {
	s := scale
	// Saddle / mounting plate on top of the tank.
	bs.iron.addBox([3]float64{deckCenter[0], deckCenter[1] + 0.012*s, deckCenter[2]}, 0.56*s, 0.024*s, 0.24*s)

	// Electric motor on the left (-X).
	motorY := deckCenter[1] + 0.12*s
	motorX := deckCenter[0] - 0.14*s
	bs.iron.addCylinder(
		[3]float64{motorX - 0.11*s, motorY, deckCenter[2]},
		[3]float64{motorX + 0.11*s, motorY, deckCenter[2]},
		0.095*s, 0.095*s, 16, true, true,
	)
	// Motor cooling ribs.
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2.0 * math.Pi
		ry := motorY + math.Sin(ang)*0.096*s
		rz := deckCenter[2] + math.Cos(ang)*0.096*s
		bs.iron.addBox([3]float64{motorX, ry, rz}, 0.18*s, 0.010*s, 0.010*s)
	}
	// Motor terminal junction box on top.
	bs.iron.addBox([3]float64{motorX - 0.02*s, motorY + 0.105*s, deckCenter[2]}, 0.075*s, 0.045*s, 0.065*s)
	// Motor mounting feet.
	bs.iron.addBox([3]float64{motorX, deckCenter[1] + 0.036*s, deckCenter[2]}, 0.16*s, 0.032*s, 0.14*s)

	// V-twin cast-iron pump head on the right (+X).
	pumpX := deckCenter[0] + 0.13*s
	crankY := deckCenter[1] + 0.085*s
	bs.iron.addBox([3]float64{pumpX, crankY, deckCenter[2]}, 0.14*s, 0.11*s, 0.13*s)

	// Two angled finned cylinders in V-twin layout.
	vAngle := 0.42 + (rng.Float64()-0.5)*0.04
	leftAxis := [3]float64{-math.Sin(vAngle), math.Cos(vAngle), 0}
	rightAxis := [3]float64{math.Sin(vAngle), math.Cos(vAngle), 0}
	cylBaseL := [3]float64{pumpX - 0.03*s, crankY + 0.035*s, deckCenter[2]}
	cylBaseR := [3]float64{pumpX + 0.03*s, crankY + 0.035*s, deckCenter[2]}
	mcprAddFinnedCylinder(bs, cylBaseL, leftAxis, 0.044*s, 0.14*s, 5)
	mcprAddFinnedCylinder(bs, cylBaseR, rightAxis, 0.044*s, 0.14*s, 5)

	// Dual cylindrical air intake filters on the cylinder heads.
	topL := mcprVecAdd(cylBaseL, mcprVecScale(leftAxis, 0.155*s))
	topR := mcprVecAdd(cylBaseR, mcprVecScale(rightAxis, 0.155*s))
	bs.iron.addCylinder(topL, mcprVecAdd(topL, [3]float64{0, 0.045 * s, 0}), 0.032*s, 0.032*s, 10, true, true)
	bs.iron.addCylinder(topR, mcprVecAdd(topR, [3]float64{0, 0.045 * s, 0}), 0.032*s, 0.032*s, 10, true, true)

	// Chrome belt guard cage on the back (-Z) connecting motor pulley and pump flywheel.
	guardZ := deckCenter[2] - 0.135*s
	bs.chrome.addCylinder(
		[3]float64{motorX, motorY, guardZ - 0.025*s},
		[3]float64{motorX, motorY, guardZ + 0.025*s},
		0.075*s, 0.075*s, 14, true, true,
	)
	bs.chrome.addCylinder(
		[3]float64{pumpX, crankY + 0.02*s, guardZ - 0.028*s},
		[3]float64{pumpX, crankY + 0.02*s, guardZ + 0.028*s},
		0.115*s, 0.115*s, 16, true, true,
	)
	// Connecting top and bottom belt guard shroud plates.
	midX := (motorX + pumpX) * 0.5
	midY := (motorY + crankY + 0.02*s) * 0.5
	spanX := pumpX - motorX
	bs.chrome.addBox([3]float64{midX, midY, guardZ}, spanX, 0.15*s, 0.048*s)

	// Brass/copper discharge tube routing from pump head down into tank check valve.
	dischargePts := [][3]float64{
		mcprVecAdd(cylBaseR, mcprVecScale(rightAxis, 0.12*s)),
		{pumpX + 0.12*s, crankY + 0.14*s, deckCenter[2] + 0.05*s},
		{pumpX + 0.14*s, deckCenter[1] + 0.03*s, deckCenter[2] + 0.06*s},
		{pumpX + 0.11*s, deckCenter[1] - 0.04*s, deckCenter[2] + 0.02*s},
	}
	bs.brass.addTubePath(dischargePts, 0.011*s, 8, true)
	// Brass check valve nut at tank entry.
	bs.brass.addCylinder(
		[3]float64{pumpX + 0.11*s, deckCenter[1] - 0.055*s, deckCenter[2] + 0.02*s},
		[3]float64{pumpX + 0.11*s, deckCenter[1] - 0.015*s, deckCenter[2] + 0.02*s},
		0.022*s, 0.022*s, 6, true, true,
	)
}

// mcprAddDialGauge adds a single round pressure dial gauge with brass stem, chrome bezel, white dial face, and needle.
func mcprAddDialGauge(bs *mcprBuilderSet, center, faceNormal [3]float64, radius float64, needleAngle float64) {
	u, v, w := mcprOrthoBasis(faceNormal)
	depth := radius * 0.45

	// Chrome cylindrical housing / bezel.
	back := mcprVecAdd(center, mcprVecScale(w, -depth))
	front := mcprVecAdd(center, mcprVecScale(w, depth*0.15))
	bs.chrome.addCylinder(back, front, radius, radius, 16, true, true)

	// Dial face disc slightly proud of bezel front.
	dial0 := mcprVecAdd(center, mcprVecScale(w, depth*0.14))
	dial1 := mcprVecAdd(center, mcprVecScale(w, depth*0.22))
	bs.dial.addCylinder(dial0, dial1, radius*0.84, radius*0.84, 16, false, true)

	// Gauge needle in dark iron.
	ca, sa := math.Cos(needleAngle), math.Sin(needleAngle)
	needleDir := mcprVecAdd(mcprVecScale(u, ca), mcprVecScale(v, sa))
	needleSide := mcprVecAdd(mcprVecScale(u, -sa), mcprVecScale(v, ca))
	needleCenter := mcprVecAdd(center, mcprVecAdd(mcprVecScale(w, depth*0.26), mcprVecScale(needleDir, radius*0.22)))
	bs.iron.addOrientedBox(needleCenter, needleDir, needleSide, w, radius*0.62, radius*0.09, radius*0.06)

	// Brass threaded stem at bottom (-Y in world or -v).
	stemEnd := mcprVecAdd(center, [3]float64{0, -radius * 1.45, 0})
	bs.brass.addCylinder(center, stemEnd, radius*0.24, radius*0.24, 8, true, true)
}

// mcprAddTwinGauges builds a brass regulator manifold block with twin pressure dial gauges, regulator knob, and quick-connect coupler.
func mcprAddTwinGauges(bs *mcprBuilderSet, origin, faceNormal [3]float64, scale float64, rng *rand.Rand) {
	s := scale
	u, _, w := mcprOrthoBasis(faceNormal)

	// Brass manifold block.
	bs.brass.addBox(origin, 0.14*s, 0.055*s, 0.065*s)
	// Central red/black pressure regulator adjustment knob on top.
	knobBase := [3]float64{origin[0], origin[1] + 0.028*s, origin[2]}
	knobTop := [3]float64{origin[0], origin[1] + 0.075*s, origin[2]}
	bs.rubber.addCylinder(knobBase, knobTop, 0.026*s, 0.022*s, 10, true, true)

	// Twin dial gauges flanking the regulator knob.
	gLeft := mcprVecAdd(origin, mcprVecAdd(mcprVecScale(u, -0.055*s), [3]float64{0, 0.075 * s, 0}))
	gRight := mcprVecAdd(origin, mcprVecAdd(mcprVecScale(u, 0.055*s), [3]float64{0, 0.075 * s, 0}))
	ang1 := 0.8 + (rng.Float64()-0.5)*0.6
	ang2 := 2.1 + (rng.Float64()-0.5)*0.6
	mcprAddDialGauge(bs, gLeft, w, 0.036*s, ang1)
	mcprAddDialGauge(bs, gRight, w, 0.036*s, ang2)

	// Brass quick-connect air outlet coupler protruding along faceNormal.
	coupler0 := mcprVecAdd(origin, mcprVecScale(w, 0.03*s))
	coupler1 := mcprVecAdd(origin, mcprVecScale(w, 0.085*s))
	bs.brass.addCylinder(coupler0, coupler1, 0.018*s, 0.014*s, 10, true, true)

	// Safety relief valve ring on opposite side.
	relief0 := mcprVecAdd(origin, mcprVecScale(u, 0.07*s))
	relief1 := mcprVecAdd(origin, mcprVecScale(u, 0.11*s))
	bs.brass.addCylinder(relief0, relief1, 0.011*s, 0.011*s, 8, true, true)
}

// mcprAddCoiledHose builds a bright coiled pneumatic air hose helix with brass end fittings and a handheld blowgun.
func mcprAddCoiledHose(bs *mcprBuilderSet, anchor [3]float64, scale float64, rng *rand.Rand) {
	s := scale
	coilR := 0.11 * s
	hoseR := 0.012 * s
	turns := 4.5
	samples := 72
	phase := rng.Float64() * 0.6

	pts := make([][3]float64, 0, samples+1)
	for i := 0; i <= samples; i++ {
		t := float64(i) / float64(samples)
		ang := phase + t*turns*2.0*math.Pi
		// Horizontal spiral resting beside the compressor, slightly overlapping.
		rMod := coilR * (0.86 + 0.22*math.Sin(t*math.Pi))
		x := anchor[0] + math.Cos(ang)*rMod
		y := anchor[1] + hoseR + t*0.085*s
		z := anchor[2] + math.Sin(ang)*rMod
		pts = append(pts, [3]float64{x, y, z})
	}
	bs.hose.addTubePath(pts, hoseR, 8, true)

	// Brass quick-connect ferrules on both ends of the coiled hose.
	startDir := mcprVecNorm(mcprVecSub(pts[1], pts[0]))
	bs.brass.addCylinder(
		mcprVecSub(pts[0], mcprVecScale(startDir, 0.025*s)),
		pts[0],
		hoseR*1.35, hoseR*1.35, 8, true, true,
	)

	endPt := pts[len(pts)-1]
	endDir := mcprVecNorm(mcprVecSub(pts[len(pts)-1], pts[len(pts)-2]))
	bs.brass.addCylinder(
		endPt,
		mcprVecAdd(endPt, mcprVecScale(endDir, 0.028*s)),
		hoseR*1.35, hoseR*1.35, 8, true, true,
	)

	// Handheld pneumatic blowgun attached at the hose end.
	gunBase := mcprVecAdd(endPt, mcprVecScale(endDir, 0.03*s))
	gunDir := mcprVecNorm([3]float64{endDir[0], 0.18, endDir[2]})
	gunU, gunV, gunW := mcprOrthoBasis(gunDir)
	// Pistol grip.
	gripCenter := mcprVecAdd(gunBase, mcprVecScale(gunV, -0.025*s))
	bs.rubber.addOrientedBox(gripCenter, gunU, gunV, gunW, 0.022*s, 0.065*s, 0.032*s)
	// Cast metal body.
	bodyCenter := mcprVecAdd(gunBase, mcprVecScale(gunW, 0.03*s))
	bs.chrome.addOrientedBox(bodyCenter, gunU, gunV, gunW, 0.024*s, 0.030*s, 0.085*s)
	// Slender brass air nozzle tip.
	noz0 := mcprVecAdd(gunBase, mcprVecScale(gunW, 0.07*s))
	noz1 := mcprVecAdd(gunBase, mcprVecScale(gunW, 0.16*s))
	bs.brass.addCylinder(noz0, noz1, 0.006*s, 0.004*s, 8, true, true)
}

// --- Preset 1: Garage horizontal wheeled air compressor ---
func mcprBuildGarage(bs *mcprBuilderSet, opts mcprOptions, rng *rand.Rand) {
	// Horizontal pressure tank along X axis.
	tankY := 0.34
	tankR := 0.19
	tankHalfLen := 0.34
	bs.tank.addCapsule(
		[3]float64{-tankHalfLen, tankY, 0},
		[3]float64{tankHalfLen, tankY, 0},
		tankR, 0.14, 24, 6,
	)
	// Circumferential weld seams.
	for _, wx := range []float64{-tankHalfLen + 0.01, tankHalfLen - 0.01} {
		bs.tank.addCylinder([3]float64{wx - 0.008, tankY, 0}, [3]float64{wx + 0.008, tankY, 0}, tankR*1.018, tankR*1.018, 24, false, false)
	}
	// Bottom brass drain petcock.
	bs.brass.addCylinder([3]float64{0, tankY - tankR - 0.04, 0}, [3]float64{0, tankY - tankR + 0.01, 0}, 0.014, 0.014, 8, true, true)

	// Twin rear rubber wheels at -X end.
	wheelX := -0.26
	wheelR := 0.135
	axleY := wheelR
	bs.iron.addCylinder([3]float64{wheelX, axleY, -0.27}, [3]float64{wheelX, axleY, 0.27}, 0.016, 0.016, 10, true, true)
	// Axle mounting brackets to tank.
	bs.iron.addBox([3]float64{wheelX, (axleY + tankY - tankR) * 0.5, -0.14}, 0.05, 0.10, 0.025)
	bs.iron.addBox([3]float64{wheelX, (axleY + tankY - tankR) * 0.5, 0.14}, 0.05, 0.10, 0.025)
	mcprAddWheel(bs, [3]float64{wheelX, axleY, -0.25}, [3]float64{0, 0, 1}, wheelR, 0.06, 14)
	mcprAddWheel(bs, [3]float64{wheelX, axleY, 0.25}, [3]float64{0, 0, 1}, wheelR, 0.06, 14)

	// Front support leg and rubber anti-vibration foot at +X end.
	footX := 0.26
	bs.iron.addBox([3]float64{footX, 0.10, 0}, 0.05, 0.14, 0.22)
	bs.rubber.addCylinder([3]float64{footX, 0, -0.09}, [3]float64{footX, 0.04, -0.09}, 0.032, 0.028, 10, true, true)
	bs.rubber.addCylinder([3]float64{footX, 0, 0.09}, [3]float64{footX, 0.04, 0.09}, 0.032, 0.028, 10, true, true)

	// Tubular chrome U-shaped pull handle extending from +X end.
	handlePts := [][3]float64{
		{tankHalfLen + 0.08, tankY + 0.04, -0.13},
		{tankHalfLen + 0.26, tankY + 0.12, -0.13},
		{tankHalfLen + 0.31, tankY + 0.34, -0.13},
		{tankHalfLen + 0.31, tankY + 0.34, 0.13},
		{tankHalfLen + 0.26, tankY + 0.12, 0.13},
		{tankHalfLen + 0.08, tankY + 0.04, 0.13},
	}
	bs.chrome.addTubePath(handlePts, 0.015, 8, true)
	// Rubber handle grip bar.
	bs.rubber.addCylinder(
		[3]float64{tankHalfLen + 0.31, tankY + 0.34, -0.095},
		[3]float64{tankHalfLen + 0.31, tankY + 0.34, 0.095},
		0.021, 0.021, 10, true, true,
	)

	// Top-mounted electric motor, V-twin finned pump head, and chrome belt guard.
	mcprAddMotorAndPump(bs, [3]float64{-0.02, tankY + tankR - 0.005, 0}, 1.0, rng)

	// Optional twin dial pressure gauges + regulator manifold on front (+Z) side of tank.
	if opts.Gauges {
		mcprAddTwinGauges(bs, [3]float64{0.22, tankY + 0.09, tankR + 0.045}, [3]float64{0, 0, 1}, 1.0, rng)
	}

	// Optional coiled orange air hose & blowgun resting beside the tank.
	if opts.Hose {
		mcprAddCoiledHose(bs, [3]float64{0.18, 0.0, 0.36}, 1.0, rng)
	}
}

// --- Preset 2: Tall vertical 80-gallon shop air compressor ---
func mcprBuildVertical(bs *mcprBuilderSet, opts mcprOptions, rng *rand.Rand) {
	tankR := 0.28
	tankBot := 0.24
	tankTop := 1.24

	// Upright cylindrical pressure vessel.
	bs.tank.addCapsule(
		[3]float64{0, tankBot, 0},
		[3]float64{0, tankTop, 0},
		tankR, 0.16, 26, 6,
	)
	// Circumferential weld seams.
	for _, wy := range []float64{tankBot + 0.02, tankTop - 0.02} {
		bs.tank.addCylinder([3]float64{0, wy - 0.009, 0}, [3]float64{0, wy + 0.009, 0}, tankR*1.016, tankR*1.016, 26, false, false)
	}

	// 3 heavy steel tripod legs with floor bolt pads & rubber vibration pads.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		legR := tankR * 0.86
		padR := tankR * 1.15
		pTop := [3]float64{ca * legR, tankBot + 0.05, sa * legR}
		pBot := [3]float64{ca * padR, 0.022, sa * padR}
		bs.iron.addCylinder(pBot, pTop, 0.032, 0.036, 8, true, true)
		bs.iron.addBox([3]float64{ca * padR, 0.026, sa * padR}, 0.11, 0.018, 0.11)
		bs.rubber.addBox([3]float64{ca * padR, 0.009, sa * padR}, 0.12, 0.018, 0.12)
	}
	// Bottom brass drain valve under tank.
	bs.brass.addCylinder([3]float64{0, tankBot - 0.16 - 0.04, 0}, [3]float64{0, tankBot - 0.15, 0}, 0.018, 0.018, 8, true, true)

	// Heavy top mounting deck welded above dome.
	deckY := tankTop + 0.16
	bs.iron.addBox([3]float64{0, deckY, 0}, 0.62, 0.032, 0.34)
	// Gusset support struts under deck.
	for _, sx := range []float64{-0.22, 0.22} {
		bs.iron.addCylinder([3]float64{sx, tankTop + 0.02, 0}, [3]float64{sx, deckY, 0}, 0.024, 0.024, 8, true, true)
	}

	// Top motor, V-twin pump head, and chrome belt guard.
	mcprAddMotorAndPump(bs, [3]float64{0, deckY + 0.016, 0}, 1.08, rng)

	// Side pressure switch box & wall-style regulator manifold.
	bs.iron.addBox([3]float64{tankR + 0.05, 0.96, 0.08}, 0.09, 0.12, 0.09)
	if opts.Gauges {
		mcprAddTwinGauges(bs, [3]float64{0.0, 0.96, tankR + 0.065}, [3]float64{0, 0, 1}, 1.1, rng)
		// Water trap / coalescing filter bowl hanging under regulator.
		bs.chrome.addCylinder([3]float64{0, 0.80, tankR + 0.065}, [3]float64{0, 0.92, tankR + 0.065}, 0.030, 0.032, 12, true, true)
	}

	// Side hose hanger hook + coiled pneumatic air hose.
	bs.chrome.addBox([3]float64{tankR + 0.05, 0.78, 0}, 0.10, 0.02, 0.04)
	if opts.Hose {
		mcprAddCoiledHose(bs, [3]float64{tankR + 0.18, 0.0, 0.14}, 1.1, rng)
	}
}

// --- Preset 3: Compact portable jobsite domed pancake compressor ---
func mcprBuildPancake(bs *mcprBuilderSet, opts mcprOptions, rng *rand.Rand) {
	tankR := 0.23
	tankH := 0.17
	baseY := 0.045

	// Wide low-profile pancake pressure tank (cylinder + rounded domed top and bottom).
	bs.tank.addCylinder([3]float64{0, baseY + 0.03, 0}, [3]float64{0, baseY + tankH - 0.03, 0}, tankR, tankR, 28, false, false)
	// Upper and lower tapered dome rings.
	bs.tank.addCylinder([3]float64{0, baseY + tankH - 0.03, 0}, [3]float64{0, baseY + tankH + 0.02, 0}, tankR, tankR*0.86, 28, false, false)
	bs.tank.addCylinder([3]float64{0, baseY + tankH + 0.02, 0}, [3]float64{0, baseY + tankH + 0.05, 0}, tankR*0.86, tankR*0.52, 28, false, true)
	bs.tank.addCylinder([3]float64{0, baseY, 0}, [3]float64{0, baseY + 0.03, 0}, tankR*0.88, tankR, 28, true, false)

	// 3 rubber isolation feet under pancake tank.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		fx := math.Cos(ang) * tankR * 0.72
		fz := math.Sin(ang) * tankR * 0.72
		bs.rubber.addCylinder([3]float64{fx, 0, fz}, [3]float64{fx, baseY + 0.01, fz}, 0.030, 0.024, 10, true, true)
	}
	// Bottom brass drain valve.
	bs.brass.addCylinder([3]float64{0, baseY - 0.025, 0}, [3]float64{0, baseY + 0.005, 0}, 0.012, 0.012, 8, true, true)

	// Top molded black shroud cowling housing the oil-free pump.
	shroudY := baseY + tankH + 0.115
	bs.iron.addBox([3]float64{0, shroudY, -0.015}, 0.25, 0.145, 0.22)
	// Cooling louver ribs on shroud sides.
	for i := -2; i <= 2; i++ {
		y := shroudY + float64(i)*0.022
		bs.chrome.addBox([3]float64{-0.128, y, -0.015}, 0.008, 0.008, 0.14)
		bs.chrome.addBox([3]float64{0.128, y, -0.015}, 0.008, 0.008, 0.14)
	}

	// Arched top carry handle with rubber grip.
	handlePts := [][3]float64{
		{-0.11, shroudY + 0.06, -0.015},
		{-0.11, shroudY + 0.145, -0.015},
		{0.11, shroudY + 0.145, -0.015},
		{0.11, shroudY + 0.06, -0.015},
	}
	bs.chrome.addTubePath(handlePts, 0.014, 8, true)
	bs.rubber.addCylinder(
		[3]float64{-0.075, shroudY + 0.145, -0.015},
		[3]float64{0.075, shroudY + 0.145, -0.015},
		0.020, 0.020, 10, true, true,
	)

	// Angled front control console with twin dial pressure gauges & dual brass couplers.
	if opts.Gauges {
		mcprAddTwinGauges(bs, [3]float64{0, shroudY - 0.015, 0.13}, [3]float64{0, 0.25, 0.96}, 0.85, rng)
		// Second quick-connect coupler for twin nailer hoses.
		bs.brass.addCylinder([3]float64{-0.05, shroudY - 0.035, 0.14}, [3]float64{-0.05, shroudY - 0.035, 0.19}, 0.014, 0.011, 8, true, true)
	}

	if opts.Hose {
		mcprAddCoiledHose(bs, [3]float64{0.28, 0.0, 0.20}, 0.85, rng)
	}
}

// --- Preset 4: Construction-site yellow diesel towable trailer compressor ---
func mcprBuildTowable(bs *mcprBuilderSet, opts mcprOptions, rng *rand.Rand) {
	// Heavy trailer chassis rails along X axis (front hitch at +X, rear manifold at -X).
	wheelR := 0.30
	axleY := wheelR
	frameY := axleY + 0.06

	bs.iron.addBox([3]float64{0.0, frameY, -0.44}, 1.65, 0.09, 0.07)
	bs.iron.addBox([3]float64{0.0, frameY, 0.44}, 1.65, 0.09, 0.07)
	bs.iron.addBox([3]float64{-0.78, frameY, 0}, 0.08, 0.09, 0.95)
	bs.iron.addBox([3]float64{0.78, frameY, 0}, 0.08, 0.09, 0.95)
	// Solid trailer axle.
	bs.iron.addCylinder([3]float64{0, axleY, -0.62}, [3]float64{0, axleY, 0.62}, 0.032, 0.032, 12, true, true)

	// Twin pneumatic trailer tires + mudguard fenders.
	mcprAddWheel(bs, [3]float64{0, axleY, -0.58}, [3]float64{0, 0, 1}, wheelR, 0.16, 18)
	mcprAddWheel(bs, [3]float64{0, axleY, 0.58}, [3]float64{0, 0, 1}, wheelR, 0.16, 18)
	for _, fz := range []float64{-0.58, 0.58} {
		bs.iron.addBox([3]float64{0, axleY + wheelR + 0.055, fz}, 0.68, 0.025, 0.20)
		bs.iron.addBox([3]float64{-0.33, axleY + wheelR - 0.05, fz}, 0.025, 0.22, 0.20)
		bs.iron.addBox([3]float64{0.33, axleY + wheelR - 0.05, fz}, 0.025, 0.22, 0.20)
	}

	// A-frame hitch tongue at +X with coupler and vertical jack stand resting on ground.
	bs.iron.addTubePath([][3]float64{{0.78, frameY, -0.38}, {1.62, frameY, 0}}, 0.035, 8, true)
	bs.iron.addTubePath([][3]float64{{0.78, frameY, 0.38}, {1.62, frameY, 0}}, 0.035, 8, true)
	// Tow ring / pintle eye at hitch tip.
	bs.chrome.addCylinder([3]float64{1.66, frameY - 0.02, 0}, [3]float64{1.66, frameY + 0.02, 0}, 0.055, 0.055, 12, true, true)
	// Front jack stand leg down to y=0.
	bs.iron.addCylinder([3]float64{1.35, 0.02, 0}, [3]float64{1.35, frameY + 0.18, 0}, 0.026, 0.026, 10, true, true)
	bs.iron.addBox([3]float64{1.35, 0.01, 0}, 0.14, 0.02, 0.14)
	bs.chrome.addCylinder([3]float64{1.35, frameY + 0.18, 0}, [3]float64{1.35, frameY + 0.18, 0.11}, 0.010, 0.010, 8, true, true)

	// Main painted louvered diesel engine canopy.
	canopyY := frameY + 0.44
	bs.tank.addBox([3]float64{-0.02, canopyY, 0}, 1.52, 0.78, 0.84)
	// Sloped beveled canopy roof cap.
	bs.tank.addBox([3]float64{-0.02, canopyY + 0.415, 0}, 1.44, 0.06, 0.76)

	// Side engine cooling louver panels on +Z and -Z canopy walls.
	for _, sz := range []float64{-0.425, 0.425} {
		for i := 0; i < 6; i++ {
			ly := canopyY - 0.16 + float64(i)*0.065
			bs.iron.addBox([3]float64{0.10, ly, sz}, 0.62, 0.020, 0.024)
		}
		// Side service hatch chrome handles.
		bs.chrome.addBox([3]float64{-0.38, canopyY + 0.02, sz * 1.015}, 0.12, 0.028, 0.022)
	}

	// Front radiator intake grille at +X.
	for i := 0; i < 7; i++ {
		ly := canopyY - 0.22 + float64(i)*0.072
		bs.iron.addBox([3]float64{0.745, ly, 0}, 0.025, 0.022, 0.56)
	}

	// Vertical chrome diesel exhaust stack with angled rain cap on roof.
	stackX, stackZ := 0.34, -0.22
	roofY := canopyY + 0.445
	bs.chrome.addCylinder([3]float64{stackX, roofY, stackZ}, [3]float64{stackX, roofY + 0.36, stackZ}, 0.036, 0.036, 12, true, true)
	bs.iron.addCylinder([3]float64{stackX, roofY + 0.36, stackZ}, [3]float64{stackX - 0.03, roofY + 0.40, stackZ}, 0.044, 0.040, 12, true, true)

	// Central steel lifting bail eye on canopy roof.
	bs.iron.addTubePath([][3]float64{
		{-0.08, roofY, 0},
		{-0.08, roofY + 0.12, 0},
		{0.08, roofY + 0.12, 0},
		{0.08, roofY, 0},
	}, 0.016, 8, true)

	// Rear multi-outlet brass air manifold at -X end.
	manX := -0.80
	manY := frameY + 0.14
	bs.brass.addCylinder([3]float64{manX, manY, -0.28}, [3]float64{manX, manY, 0.28}, 0.026, 0.026, 10, true, true)
	for _, vz := range []float64{-0.20, 0.0, 0.20} {
		bs.brass.addCylinder([3]float64{manX, manY, vz}, [3]float64{manX - 0.09, manY, vz}, 0.016, 0.013, 8, true, true)
		// Valve lever handle.
		bs.hose.addBox([3]float64{manX - 0.04, manY + 0.045, vz}, 0.014, 0.055, 0.018)
	}

	// Side recessed control & gauge panel on +Z rear corner.
	if opts.Gauges {
		bs.iron.addBox([3]float64{-0.52, canopyY + 0.04, 0.425}, 0.32, 0.22, 0.03)
		mcprAddTwinGauges(bs, [3]float64{-0.52, canopyY - 0.02, 0.445}, [3]float64{0, 0, 1}, 1.0, rng)
	}

	if opts.Hose {
		mcprAddCoiledHose(bs, [3]float64{-1.08, 0.0, 0.26}, 1.25, rng)
	}
}

// --- Preset 5: Modern boxy industrial rotary-screw factory cabinet ---
func mcprBuildScrew(bs *mcprBuilderSet, opts mcprOptions, rng *rand.Rand) {
	// Heavy base plinth with forklift tine pockets and rubber leveling feet.
	plinthH := 0.14
	bs.iron.addBox([3]float64{0, 0.02 + plinthH*0.5, 0}, 1.18, plinthH, 0.86)
	// Four corner rubber leveling pads resting on y=0.
	for _, sx := range []float64{-0.52, 0.52} {
		for _, sz := range []float64{-0.36, 0.36} {
			bs.rubber.addCylinder([3]float64{sx, 0, sz}, [3]float64{sx, 0.022, sz}, 0.042, 0.042, 10, true, true)
		}
	}
	// Recessed forklift pocket frames on front (+Z).
	for _, fx := range []float64{-0.30, 0.30} {
		bs.chrome.addBox([3]float64{fx, 0.02 + plinthH*0.5, 0.435}, 0.18, 0.075, 0.012)
	}

	// Main painted acoustic cabinet enclosure.
	cabH := 1.28
	cabY := 0.02 + plinthH + cabH*0.5
	bs.tank.addBox([3]float64{0, cabY, 0}, 1.16, cabH, 0.84)
	// Beveled top rim cap.
	bs.iron.addBox([3]float64{0, 0.02 + plinthH + cabH + 0.025, 0}, 1.18, 0.05, 0.86)

	// Top circular exhaust cooling fan duct & protective rim.
	roofY := 0.02 + plinthH + cabH + 0.05
	bs.iron.addCylinder([3]float64{0.20, roofY, 0}, [3]float64{0.20, roofY + 0.09, 0}, 0.26, 0.25, 22, true, true)
	bs.chrome.addCylinder([3]float64{0.20, roofY + 0.09, 0}, [3]float64{0.20, roofY + 0.105, 0}, 0.23, 0.23, 22, true, true)

	// Front left intake louver panel (+Z).
	for i := 0; i < 9; i++ {
		ly := 0.32 + float64(i)*0.075
		bs.iron.addBox([3]float64{-0.26, ly, 0.426}, 0.44, 0.024, 0.020)
	}
	// Right side intake louver panel (+X).
	for i := 0; i < 8; i++ {
		ly := 0.36 + float64(i)*0.075
		bs.iron.addBox([3]float64{0.586, ly, 0.0}, 0.020, 0.024, 0.56)
	}

	// Front right service access door seam & chrome twist latches.
	bs.chrome.addBox([3]float64{0.26, 0.62, 0.425}, 0.46, 0.72, 0.010)
	bs.iron.addBox([3]float64{0.44, 0.64, 0.435}, 0.028, 0.08, 0.024)

	// Digital HMI control panel on upper front right (+Z).
	panelX, panelY, panelZ := 0.26, 1.18, 0.428
	bs.iron.addBox([3]float64{panelX, panelY, panelZ}, 0.36, 0.24, 0.024)
	// Illuminated LCD readout face.
	bs.dial.addBox([3]float64{panelX - 0.04, panelY + 0.03, panelZ + 0.014}, 0.20, 0.11, 0.008)
	// Emergency stop mushroom button (bright safety orange/red accent).
	bs.brass.addCylinder([3]float64{panelX + 0.12, panelY - 0.04, panelZ + 0.01}, [3]float64{panelX + 0.12, panelY - 0.04, panelZ + 0.032}, 0.026, 0.026, 12, true, true)
	bs.hose.addCylinder([3]float64{panelX + 0.12, panelY - 0.04, panelZ + 0.032}, [3]float64{panelX + 0.12, panelY - 0.04, panelZ + 0.054}, 0.022, 0.026, 12, true, true)

	// Side brass discharge air pipe & moisture separator at -X.
	bs.brass.addCylinder([3]float64{-0.58, 0.62, 0.18}, [3]float64{-0.68, 0.62, 0.18}, 0.024, 0.024, 10, true, true)
	bs.brass.addCylinder([3]float64{-0.68, 0.48, 0.18}, [3]float64{-0.68, 0.66, 0.18}, 0.036, 0.036, 12, true, true)

	if opts.Gauges {
		mcprAddTwinGauges(bs, [3]float64{-0.26, 1.14, 0.44}, [3]float64{0, 0, 1}, 0.95, rng)
	}
	if opts.Hose {
		mcprAddCoiledHose(bs, [3]float64{-0.82, 0.0, 0.24}, 1.15, rng)
	}
}

// --- Preset 6: Contractor dual-cylinder horizontal wheelbarrow twin-stack compressor ---
func mcprBuildTwinStack(bs *mcprBuilderSet, opts mcprOptions, rng *rand.Rand) {
	// Dual parallel horizontal pressure tanks along X axis.
	tankY := 0.26
	tankR := 0.115
	tankHalfLen := 0.34
	for _, tz := range []float64{-0.135, 0.135} {
		bs.tank.addCapsule(
			[3]float64{-tankHalfLen, tankY, tz},
			[3]float64{tankHalfLen, tankY, tz},
			tankR, 0.085, 20, 5,
		)
		// Brass drain valve on bottom of each tank.
		bs.brass.addCylinder([3]float64{0, tankY - tankR - 0.03, tz}, [3]float64{0, tankY - tankR + 0.005, tz}, 0.011, 0.011, 8, true, true)
	}
	// Brass equalizer crossover pipe linking the two tanks.
	bs.brass.addCylinder([3]float64{0.22, tankY, -0.135}, [3]float64{0.22, tankY, 0.135}, 0.016, 0.016, 8, true, true)

	// Single front pneumatic wheelbarrow tire at +X.
	wheelR := 0.16
	wheelX := 0.50
	mcprAddWheel(bs, [3]float64{wheelX, wheelR, 0}, [3]float64{0, 0, 1}, wheelR, 0.085, 16)
	bs.iron.addCylinder([3]float64{wheelX, wheelR, -0.09}, [3]float64{wheelX, wheelR, 0.09}, 0.014, 0.014, 8, true, true)

	// Tubular roll-cage & wheelbarrow push-handle frame on both sides (-Z and +Z).
	for _, sz := range []float64{-0.27, 0.27} {
		// Lower side rail from rear stand leg forward to front wheel fork.
		bs.chrome.addTubePath([][3]float64{
			{-0.42, 0.03, sz * 0.85},
			{-0.42, tankY, sz},
			{0.34, tankY, sz},
			{wheelX, wheelR, sz * 0.32},
		}, 0.016, 8, true)
		// Rear rubber foot pad.
		bs.rubber.addCylinder([3]float64{-0.42, 0, sz * 0.85}, [3]float64{-0.42, 0.035, sz * 0.85}, 0.028, 0.024, 10, true, true)

		// Upper roll-cage hoop + rearward wheelbarrow handle.
		bs.chrome.addTubePath([][3]float64{
			{0.34, tankY, sz},
			{0.32, 0.72, sz},
			{-0.38, 0.72, sz},
			{-0.42, tankY, sz},
		}, 0.015, 8, true)

		// Rearward push handle bar with rubber grip.
		bs.chrome.addCylinder([3]float64{-0.38, 0.72, sz}, [3]float64{-0.68, 0.75, sz}, 0.015, 0.015, 8, true, true)
		bs.rubber.addCylinder([3]float64{-0.54, 0.736, sz}, [3]float64{-0.70, 0.752, sz}, 0.022, 0.022, 10, true, true)
	}
	// Crossbars tying left and right roll-cage hoops together.
	bs.chrome.addCylinder([3]float64{0.32, 0.72, -0.27}, [3]float64{0.32, 0.72, 0.27}, 0.015, 0.015, 8, true, true)
	bs.chrome.addCylinder([3]float64{-0.38, 0.72, -0.27}, [3]float64{-0.38, 0.72, 0.27}, 0.015, 0.015, 8, true, true)

	// Top motor and V-twin finned pump head mounted across the twin tanks.
	mcprAddMotorAndPump(bs, [3]float64{-0.02, tankY + tankR, 0}, 0.92, rng)

	if opts.Gauges {
		mcprAddTwinGauges(bs, [3]float64{0.22, tankY + tankR + 0.08, 0.27}, [3]float64{0, 0, 1}, 0.92, rng)
	}
	if opts.Hose {
		mcprAddCoiledHose(bs, [3]float64{-0.10, 0.0, 0.44}, 0.95, rng)
	}
}

func mcprComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && scenemesh.MikkTSpaceTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	if n == 0 || len(mesh.Normals) != n || len(mesh.UVs) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		uv0, uv1, uv2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(uv1.X - uv0.X)
		t1 := float64(uv1.Y - uv0.Y)
		s2 := float64(uv2.X - uv0.X)
		t2 := float64(uv2.Y - uv0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, idx := range []uint32{i0, i1, i2} {
			tan1[idx] = mcprVecAdd(tan1[idx], sdir)
			tan2[idx] = mcprVecAdd(tan2[idx], tdir)
		}
	}

	tangents := make([]math3d.Vec4, n)
	for i := 0; i < n; i++ {
		nrm := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		// Gram-Schmidt orthogonalize.
		dot := mcprVecDot(nrm, t)
		ortho := mcprVecSub(t, mcprVecScale(nrm, dot))
		if mcprVecLen(ortho) < 1e-8 {
			u, _, _ := mcprOrthoBasis(nrm)
			ortho = u
		} else {
			ortho = mcprVecNorm(ortho)
		}
		w := float32(1)
		if mcprVecDot(mcprVecCross(nrm, t), tan2[i]) < 0 {
			w = -1
		}
		tangents[i] = math3d.Vec4{
			X: float32(ortho[0]),
			Y: float32(ortho[1]),
			Z: float32(ortho[2]),
			W: w,
		}
	}
	mesh.Tangents = tangents
}

func mcprBuildScene(opts mcprOptions) (*scenemodel.Built, mcprReport, error) {
	cfg, err := mcprNormalizeOptions(opts)
	if err != nil {
		return nil, mcprReport{}, err
	}

	rng := rand.New(rand.NewSource(cfg.Seed))
	var bs mcprBuilderSet

	switch cfg.Preset {
	case mcprPresetGarage:
		mcprBuildGarage(&bs, cfg, rng)
	case mcprPresetVertical:
		mcprBuildVertical(&bs, cfg, rng)
	case mcprPresetPancake:
		mcprBuildPancake(&bs, cfg, rng)
	case mcprPresetTowable:
		mcprBuildTowable(&bs, cfg, rng)
	case mcprPresetScrew:
		mcprBuildScrew(&bs, cfg, rng)
	case mcprPresetTwinStack:
		mcprBuildTwinStack(&bs, cfg, rng)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, b := range bs.all() {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mcprReport{}, fmt.Errorf("gen mesh compressor: generated empty geometry for style %q", cfg.Preset)
	}
	sc := float32(cfg.Scale)
	yShift := float32(-minY)
	for _, b := range bs.all() {
		for i := range b.pos {
			b.pos[i].X *= sc
			b.pos[i].Y = (b.pos[i].Y + yShift) * sc
			b.pos[i].Z *= sc
		}
	}

	tankColor, tankMetal, tankRough := mcprTankMaterial(cfg.Color)
	specs := []mcprMatSpec{
		{
			name:      "tank_paint",
			builder:   &bs.tank,
			color:     tankColor,
			metallic:  tankMetal,
			roughness: tankRough,
		},
		{
			name:      "cast_iron",
			builder:   &bs.iron,
			color:     mcprRGB(0.14, 0.15, 0.17),
			metallic:  0.76,
			roughness: 0.54,
		},
		{
			name:      "chrome_steel",
			builder:   &bs.chrome,
			color:     mcprRGB(0.80, 0.82, 0.85),
			metallic:  0.92,
			roughness: 0.22,
		},
		{
			name:      "brass_fitting",
			builder:   &bs.brass,
			color:     mcprRGB(0.84, 0.66, 0.24),
			metallic:  0.88,
			roughness: 0.28,
		},
		{
			name:      "rubber_dark",
			builder:   &bs.rubber,
			color:     mcprRGB(0.11, 0.11, 0.12),
			metallic:  0.02,
			roughness: 0.88,
		},
		{
			name:      "hose_orange",
			builder:   &bs.hose,
			color:     mcprHoseColor(cfg.Color),
			metallic:  0.04,
			roughness: 0.46,
		},
		{
			name:      "gauge_face",
			builder:   &bs.dial,
			color:     mcprRGB(0.92, 0.93, 0.90),
			metallic:  0.05,
			roughness: 0.25,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string)
		totalVerts  int
		totalTris   int
		nextID      uint32
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for _, sp := range specs {
		if len(sp.builder.pos) == 0 || len(sp.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sp.builder.pos,
			Normals:   sp.builder.nrm,
			UVs:       sp.builder.uv,
			Indices:   sp.builder.idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mcprComputeTangents(&mesh)
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:      sp.name,
			BaseColor: sp.color,
			Metallic:  sp.metallic,
			Roughness: sp.roughness,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sp.name
		usedMats = append(usedMats, sp.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_compressor_" + cfg.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcprReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	rep := mcprReport{
		Preset:      cfg.Preset,
		Color:       cfg.Color,
		Scale:       cfg.Scale,
		Hose:        cfg.Hose,
		Gauges:      cfg.Gauges,
		Seed:        cfg.Seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, rep, nil
}

func mcprWriteGLB(outPath string, opts mcprOptions) (mcprReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return mcprReport{}, fmt.Errorf("gen mesh compressor: output path is empty")
	}
	built, rep, err := mcprBuildScene(opts)
	if err != nil {
		return mcprReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcprReport{}, fmt.Errorf("gen mesh compressor: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcprReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mcprReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}
