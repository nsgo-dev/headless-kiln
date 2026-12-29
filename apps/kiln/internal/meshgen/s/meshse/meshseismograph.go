package meshse

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	msmghDefaultStyle  = "vintage"
	msmghDefaultTremor = 0.35
	msmghDefaultLit    = true
	msmghDefaultSeed   = int64(1)

	msmghMinTremor = 0.0
	msmghMaxTremor = 1.0
)

var MeshseismographCommand = &clikit.Command{
	Name:    "meshseismograph",
	Summary: "Generate procedural vintage rotating-drum seismograph, glass-cased observatory barograph, and field geophone station GLBs",
	Define:  msmghDefine,
}

type msmghOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tremor float64
	Lit    bool
	Seed   int64
}

type msmghReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Tremor      float64    `json:"tremor"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msmghResult struct {
	clikit.Result
	msmghReport
}

func msmghDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tremor  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msmghDefaultStyle, "seismograph `style`: vintage, cased, or field")
	fs.Float64Var(&width, "width", 0, "overall assembly `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall assembly `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall assembly `height` in meters (0 = style default)")
	fs.Float64Var(&tremor, "tremor", msmghDefaultTremor, "seismic tremor `amplitude` (0.0..1.0) controlling stylus deflection and waveform spikes")
	fs.BoolVar(&lit, "lit", msmghDefaultLit, "include emissive calibration lamp, status LEDs, or digital waveform display")
	fs.Int64Var(&seed, "seed", msmghDefaultSeed, "deterministic PRNG `seed` for seismogram waveform phase and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh seismograph takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh seismograph needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "vintage", "cased", "field":
		default:
			return clikit.Usagef("-style must be vintage, cased, or field, got %q", style)
		}

		var widthSet, depthSet, heightSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			}
		})

		if !msmghIsFinite(width) || (widthSet && width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !msmghIsFinite(depth) || (depthSet && depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !msmghIsFinite(height) || (heightSet && height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !msmghIsFinite(tremor) || tremor < msmghMinTremor || tremor > msmghMaxTremor {
			return clikit.Usagef("-tremor must be finite and in [%.1f, %.1f], got %v", msmghMinTremor, msmghMaxTremor, tremor)
		}

		opts := msmghOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tremor: tremor,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := msmghWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msmghResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshseismograph"},
			msmghReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, w=%.2f, d=%.2f, h=%.2f, tremor=%.2f, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tremor, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type msmghSlot int

const (
	msmghSlotWalnut msmghSlot = iota
	msmghSlotBrass
	msmghSlotCastIron
	msmghSlotChartPaper
	msmghSlotInkTrace
	msmghSlotFieldOrange
	msmghSlotSolarPanel
	msmghSlotGlass
	msmghSlotIndicator
	msmghSlotCount
)

type msmghVec3 struct {
	x, y, z float64
}

func msmghAdd3(a, b msmghVec3) msmghVec3         { return msmghVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msmghSub3(a, b msmghVec3) msmghVec3         { return msmghVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msmghMul3(a msmghVec3, s float64) msmghVec3 { return msmghVec3{a.x * s, a.y * s, a.z * s} }
func msmghDot3(a, b msmghVec3) float64           { return a.x*b.x + a.y*b.y + a.z*b.z }
func msmghCross3(a, b msmghVec3) msmghVec3 {
	return msmghVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func msmghLen3(a msmghVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func msmghNorm3(a msmghVec3) msmghVec3 {
	l := msmghLen3(a)
	if l < 1e-12 {
		return msmghVec3{0, 1, 0}
	}
	return msmghVec3{a.x / l, a.y / l, a.z / l}
}

type msmghSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msmghBuilder struct {
	subs [msmghSlotCount]msmghSubmesh
}

func (b *msmghBuilder) addVertex(slot msmghSlot, p, n msmghVec3, u, v float64) uint32 {
	sub := &b.subs[slot]
	idx := uint32(len(sub.positions))
	nn := msmghNorm3(n)
	sub.positions = append(sub.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	sub.normals = append(sub.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *msmghBuilder) addTri(slot msmghSlot, i0, i1, i2 uint32) {
	sub := &b.subs[slot]
	sub.indices = append(sub.indices, i0, i1, i2)
}

func (b *msmghBuilder) addQuad(slot msmghSlot, p00, p10, p11, p01, n msmghVec3) {
	i0 := b.addVertex(slot, p00, n, 0, 0)
	i1 := b.addVertex(slot, p10, n, 1, 0)
	i2 := b.addVertex(slot, p11, n, 1, 1)
	i3 := b.addVertex(slot, p01, n, 0, 1)
	b.addTri(slot, i0, i1, i2)
	b.addTri(slot, i0, i2, i3)
}

func (b *msmghBuilder) addBox(slot msmghSlot, center, size msmghVec3) {
	b.addOrientedBox(slot, center, size, msmghVec3{1, 0, 0}, msmghVec3{0, 1, 0}, msmghVec3{0, 0, 1})
}

func (b *msmghBuilder) addOrientedBox(slot msmghSlot, center, size, ax, ay, az msmghVec3) {
	ux := msmghNorm3(ax)
	uy := msmghNorm3(ay)
	uz := msmghNorm3(az)
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5

	pt := func(sx, sy, sz float64) msmghVec3 {
		return msmghAdd3(center,
			msmghAdd3(msmghMul3(ux, sx*hx),
				msmghAdd3(msmghMul3(uy, sy*hy), msmghMul3(uz, sz*hz))))
	}

	// +Z face
	b.addQuad(slot, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz)
	// -Z face
	b.addQuad(slot, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), msmghMul3(uz, -1))
	// +X face
	b.addQuad(slot, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux)
	// -X face
	b.addQuad(slot, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), msmghMul3(ux, -1))
	// +Y face
	b.addQuad(slot, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy)
	// -Y face
	b.addQuad(slot, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), msmghMul3(uy, -1))
}

func msmghOrthoBasis(axis msmghVec3) (msmghVec3, msmghVec3, msmghVec3) {
	t := msmghNorm3(axis)
	ref := msmghVec3{0, 1, 0}
	if math.Abs(msmghDot3(t, ref)) > 0.92 {
		ref = msmghVec3{1, 0, 0}
	}
	u := msmghNorm3(msmghCross3(ref, t))
	v := msmghNorm3(msmghCross3(t, u))
	return u, v, t
}

func (b *msmghBuilder) addCylinder(slot msmghSlot, p0, p1 msmghVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := msmghSub3(p1, p0)
	length := msmghLen3(axis)
	if length < 1e-9 {
		return
	}
	u, v, t := msmghOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := msmghAdd3(msmghMul3(u, ca), msmghMul3(v, sa))
		n := msmghNorm3(msmghAdd3(rad, msmghMul3(t, slope)))
		ring0[i] = b.addVertex(slot, msmghAdd3(p0, msmghMul3(rad, r0)), n, frac, 0)
		ring1[i] = b.addVertex(slot, msmghAdd3(p1, msmghMul3(rad, r1)), n, frac, 1)
	}
	for i := 0; i < segs; i++ {
		b.addTri(slot, ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(slot, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		n0 := msmghMul3(t, -1)
		c0 := b.addVertex(slot, p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msmghAdd3(msmghMul3(u, ca), msmghMul3(v, sa))
			capRing[i] = b.addVertex(slot, msmghAdd3(p0, msmghMul3(rad, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(slot, c0, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		c1 := b.addVertex(slot, p1, t, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := msmghAdd3(msmghMul3(u, ca), msmghMul3(v, sa))
			capRing[i] = b.addVertex(slot, msmghAdd3(p1, msmghMul3(rad, r1)), t, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(slot, c1, capRing[i], capRing[i+1])
		}
	}
}

func (b *msmghBuilder) addSphere(slot msmghSlot, center msmghVec3, rx, ry, rz float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 6 {
		rings = 6
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		vFrac := float64(r) / float64(rings)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uFrac := float64(s) / float64(segs)
			theta := uFrac * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			p := msmghVec3{
				x: center.x + nx*rx,
				y: center.y + ny*ry,
				z: center.z + nz*rz,
			}
			n := msmghNorm3(msmghVec3{
				x: nx / math.Max(rx, 1e-6),
				y: ny / math.Max(ry, 1e-6),
				z: nz / math.Max(rz, 1e-6),
			})
			row[s] = b.addVertex(slot, p, n, uFrac, vFrac)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i00 := grid[r][s]
			i10 := grid[r+1][s]
			i11 := grid[r+1][s+1]
			i01 := grid[r][s+1]
			if r > 0 {
				b.addTri(slot, i00, i01, i11)
			}
			if r < rings-1 {
				b.addTri(slot, i00, i11, i10)
			}
		}
	}
}

func (b *msmghBuilder) addTubePath(slot msmghSlot, rawPts []msmghVec3, radius float64, segs int, capEnds bool) {
	if len(rawPts) < 2 || radius <= 1e-9 {
		return
	}
	if segs < 5 {
		segs = 5
	}
	pts := make([]msmghVec3, 0, len(rawPts))
	pts = append(pts, rawPts[0])
	for i := 1; i < len(rawPts); i++ {
		if msmghLen3(msmghSub3(rawPts[i], pts[len(pts)-1])) > 1e-7 {
			pts = append(pts, rawPts[i])
		}
	}
	if len(pts) < 2 {
		return
	}

	nPts := len(pts)
	tangents := make([]msmghVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = msmghNorm3(msmghSub3(pts[1], pts[0]))
		case i == nPts-1:
			tangents[i] = msmghNorm3(msmghSub3(pts[nPts-1], pts[nPts-2]))
		default:
			t0 := msmghNorm3(msmghSub3(pts[i], pts[i-1]))
			t1 := msmghNorm3(msmghSub3(pts[i+1], pts[i]))
			sum := msmghAdd3(t0, t1)
			if msmghLen3(sum) < 1e-6 {
				tangents[i] = t1
			} else {
				tangents[i] = msmghNorm3(sum)
			}
		}
	}

	uVec, vVec, _ := msmghOrthoBasis(tangents[0])
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		t := tangents[i]
		if i > 0 {
			proj := msmghSub3(uVec, msmghMul3(t, msmghDot3(uVec, t)))
			if msmghLen3(proj) < 1e-5 {
				uVec, vVec, _ = msmghOrthoBasis(t)
			} else {
				uVec = msmghNorm3(proj)
				vVec = msmghNorm3(msmghCross3(t, uVec))
			}
		}
		vCoord := float64(i) / float64(nPts-1)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := uCoord * 2 * math.Pi
			rad := msmghAdd3(msmghMul3(uVec, math.Cos(ang)), msmghMul3(vVec, math.Sin(ang)))
			p := msmghAdd3(pts[i], msmghMul3(rad, radius))
			ring[s] = b.addVertex(slot, p, rad, uCoord, vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			b.addTri(slot, rings[i][s], rings[i][s+1], rings[i+1][s+1])
			b.addTri(slot, rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}

	if capEnds {
		// Start cap
		u0, v0, t0 := msmghOrthoBasis(tangents[0])
		nStart := msmghMul3(t0, -1)
		c0 := b.addVertex(slot, pts[0], nStart, 0.5, 0.5)
		cap0 := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			rad := msmghAdd3(msmghMul3(u0, math.Cos(ang)), msmghMul3(v0, math.Sin(ang)))
			cap0[s] = b.addVertex(slot, msmghAdd3(pts[0], msmghMul3(rad, radius)), nStart, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for s := 0; s < segs; s++ {
			b.addTri(slot, c0, cap0[s+1], cap0[s])
		}

		// End cap
		u1, v1, t1 := msmghOrthoBasis(tangents[nPts-1])
		c1 := b.addVertex(slot, pts[nPts-1], t1, 0.5, 0.5)
		cap1 := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			rad := msmghAdd3(msmghMul3(u1, math.Cos(ang)), msmghMul3(v1, math.Sin(ang)))
			cap1[s] = b.addVertex(slot, msmghAdd3(pts[nPts-1], msmghMul3(rad, radius)), t1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for s := 0; s < segs; s++ {
			b.addTri(slot, c1, cap1[s], cap1[s+1])
		}
	}
}

func (b *msmghBuilder) addHelixSpring(slot msmghSlot, p0, p1 msmghVec3, coilRadius, wireRadius float64, turns float64, stepsPerTurn int) {
	axis := msmghSub3(p1, p0)
	length := msmghLen3(axis)
	if length < 1e-6 || turns <= 0 {
		return
	}
	u, v, t := msmghOrthoBasis(axis)
	totalSteps := int(math.Ceil(turns * float64(stepsPerTurn)))
	if totalSteps < 16 {
		totalSteps = 16
	}
	pts := make([]msmghVec3, 0, totalSteps+3)
	pts = append(pts, p0)
	for i := 0; i <= totalSteps; i++ {
		frac := float64(i) / float64(totalSteps)
		ang := frac * turns * 2 * math.Pi
		// Taper coil radius smoothly at ends so wire meets anchor points cleanly.
		env := 1.0
		if frac < 0.08 {
			env = frac / 0.08
		} else if frac > 0.92 {
			env = (1.0 - frac) / 0.08
		}
		r := coilRadius * env
		center := msmghAdd3(p0, msmghMul3(t, frac*length))
		offset := msmghAdd3(msmghMul3(u, math.Cos(ang)*r), msmghMul3(v, math.Sin(ang)*r))
		pts = append(pts, msmghAdd3(center, offset))
	}
	pts = append(pts, p1)
	b.addTubePath(slot, pts, wireRadius, 6, true)
}

func msmghSeismicWave(theta, phase, tremor float64) float64 {
	// Realistic P-wave / S-wave seismic burst envelope modulated by tremor.
	baseNoise := 0.08 * math.Sin(theta*7.0+phase)
	burstCenter := math.Mod(phase*1.7, 2*math.Pi)
	d := math.Mod(theta-burstCenter+3*math.Pi, 2*math.Pi) - math.Pi
	env := math.Exp(-(d * d) / 0.42)
	spike := math.Sin(theta*23.0+phase*2.3)*0.65 + math.Sin(theta*37.0-phase)*0.35
	return baseNoise*(0.3+0.7*tremor) + tremor*env*spike
}

func msmghBuildVintage(b *msmghBuilder, opts msmghOptions, rng *msmghRNG) {
	phase := rng.float64() * 2 * math.Pi
	tremor := opts.Tremor

	// Leveling brass feet resting at y = 0.
	footY := 0.0
	footPadH := 0.012
	screwTopY := 0.042
	plinthBaseY := 0.036
	plinthW, plinthD, plinthH := 0.78, 0.44, 0.046
	plinthTopY := plinthBaseY + plinthH

	footOffsets := [4][2]float64{
		{-0.33, -0.17},
		{0.33, -0.17},
		{-0.33, 0.17},
		{0.33, 0.17},
	}
	for _, fo := range footOffsets {
		fx, fz := fo[0], fo[1]
		// Brass foot pad
		b.addCylinder(msmghSlotBrass, msmghVec3{fx, footY, fz}, msmghVec3{fx, footPadH, fz}, 0.028, 0.022, 16, true, true)
		// Threaded leveling stem
		b.addCylinder(msmghSlotBrass, msmghVec3{fx, footPadH, fz}, msmghVec3{fx, screwTopY, fz}, 0.010, 0.010, 12, false, false)
		// Knurled adjustment thumb wheel
		b.addCylinder(msmghSlotBrass, msmghVec3{fx, 0.018, fz}, msmghVec3{fx, 0.028, fz}, 0.024, 0.024, 16, true, true)
	}

	// Stepped polished walnut / mahogany lab plinth.
	b.addBox(msmghSlotWalnut, msmghVec3{0, plinthBaseY + plinthH*0.5, 0}, msmghVec3{plinthW, plinthH, plinthD})
	b.addBox(msmghSlotWalnut, msmghVec3{0, plinthTopY + 0.008, 0}, msmghVec3{plinthW - 0.032, 0.016, plinthD - 0.032})
	deckY := plinthTopY + 0.016

	// Recessed brass maker's plaque on front face of plinth.
	b.addBox(msmghSlotBrass, msmghVec3{0, plinthBaseY + plinthH*0.5, plinthD*0.5 + 0.003}, msmghVec3{0.14, 0.024, 0.005})
	b.addCylinder(msmghSlotCastIron, msmghVec3{-0.06, plinthBaseY + plinthH*0.5, plinthD*0.5 + 0.004}, msmghVec3{-0.06, plinthBaseY + plinthH*0.5, plinthD*0.5 + 0.007}, 0.0025, 0.0025, 8, false, true)
	b.addCylinder(msmghSlotCastIron, msmghVec3{0.06, plinthBaseY + plinthH*0.5, plinthD*0.5 + 0.004}, msmghVec3{0.06, plinthBaseY + plinthH*0.5, plinthD*0.5 + 0.007}, 0.0025, 0.0025, 8, false, true)

	// Cast-iron pendulum pedestal base on the left.
	pillarX := -0.27
	pillarZ := 0.0
	b.addBox(msmghSlotCastIron, msmghVec3{pillarX, deckY + 0.016, pillarZ}, msmghVec3{0.16, 0.032, 0.22})
	b.addCylinder(msmghSlotCastIron, msmghVec3{pillarX, deckY + 0.032, pillarZ}, msmghVec3{pillarX, deckY + 0.070, pillarZ}, 0.056, 0.042, 18, true, true)
	// Four cast-iron anchor bolts
	for _, bx := range []float64{-0.06, 0.06} {
		for _, bz := range []float64{-0.085, 0.085} {
			b.addCylinder(msmghSlotBrass, msmghVec3{pillarX + bx, deckY + 0.032, pillarZ + bz}, msmghVec3{pillarX + bx, deckY + 0.042, pillarZ + bz}, 0.008, 0.008, 8, false, true)
		}
	}

	// Machined brass main vertical pillar with decorative collars and finial.
	pillarTopY := deckY + 0.40
	b.addCylinder(msmghSlotBrass, msmghVec3{pillarX, deckY + 0.068, pillarZ}, msmghVec3{pillarX, pillarTopY, pillarZ}, 0.026, 0.020, 20, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{pillarX, deckY + 0.16, pillarZ}, msmghVec3{pillarX, deckY + 0.18, pillarZ}, 0.032, 0.032, 20, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{pillarX, pillarTopY - 0.025, pillarZ}, msmghVec3{pillarX, pillarTopY, pillarZ}, 0.030, 0.028, 20, true, true)
	b.addSphere(msmghSlotBrass, msmghVec3{pillarX, pillarTopY + 0.022, pillarZ}, 0.024, 0.024, 0.024, 16, 10)

	// Upper suspension bracket & lower knife-edge pivot saddle.
	upperAnchor := msmghVec3{pillarX + 0.055, pillarTopY - 0.012, pillarZ}
	b.addBox(msmghSlotCastIron, msmghVec3{pillarX + 0.032, pillarTopY - 0.012, pillarZ}, msmghVec3{0.072, 0.024, 0.034})
	lowerPivot := msmghVec3{pillarX + 0.036, deckY + 0.17, pillarZ}
	b.addBox(msmghSlotCastIron, msmghVec3{pillarX + 0.024, deckY + 0.17, pillarZ}, msmghVec3{0.052, 0.026, 0.044})

	// Suspended heavy brass cylindrical inertia mass (deflected subtly with tremor).
	deflectZ := (tremor - 0.15) * 0.045 * math.Sin(phase*1.3+0.8)
	massCenter := msmghVec3{-0.06, deckY + 0.185, deflectZ * 0.55}
	massTop := msmghVec3{massCenter.x, massCenter.y + 0.068, massCenter.z}
	massBot := msmghVec3{massCenter.x, massCenter.y - 0.068, massCenter.z}
	b.addCylinder(msmghSlotBrass, massBot, massTop, 0.056, 0.056, 24, true, true)
	// Turned brass weight bands & center iron clamp ring
	b.addCylinder(msmghSlotCastIron, msmghVec3{massCenter.x, massCenter.y - 0.014, massCenter.z}, msmghVec3{massCenter.x, massCenter.y + 0.014, massCenter.z}, 0.060, 0.060, 24, true, true)

	// Horizontal pendulum strut from lower pivot through inertia mass.
	b.addCylinder(msmghSlotBrass, lowerPivot, massCenter, 0.008, 0.008, 12, true, true)
	// Diagonal helical tension spring from upper pillar anchor to inertia weight top.
	b.addHelixSpring(msmghSlotBrass, upperAnchor, massTop, 0.015, 0.0028, 9.5, 12)
	// Secondary stabilizing tension wire
	b.addCylinder(msmghSlotCastIron, msmghVec3{pillarX + 0.045, pillarTopY - 0.032, pillarZ}, msmghVec3{massCenter.x - 0.042, massCenter.y + 0.048, massCenter.z}, 0.0025, 0.0025, 8, false, false)

	// Horizontal rotating chart-paper drum on the right half.
	drumY := deckY + 0.175
	drumX := 0.19
	drumLen := 0.25
	drumR := 0.088
	drumZ0 := -drumLen * 0.5
	drumZ1 := drumLen * 0.5

	// Cast-iron pillow block bearing stands fore and aft of the drum.
	for _, bz := range []float64{drumZ0 - 0.032, drumZ1 + 0.032} {
		b.addBox(msmghSlotCastIron, msmghVec3{drumX, deckY + 0.014, bz}, msmghVec3{0.12, 0.028, 0.042})
		b.addBox(msmghSlotCastIron, msmghVec3{drumX, deckY + 0.095, bz}, msmghVec3{0.036, 0.165, 0.028})
		b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumY, bz - 0.018}, msmghVec3{drumX, drumY, bz + 0.018}, 0.022, 0.022, 16, true, true)
	}
	// Drum central steel/brass drive axle
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumY, drumZ0 - 0.062}, msmghVec3{drumX, drumY, drumZ1 + 0.072}, 0.010, 0.010, 14, true, true)
	// Clockwork brass drive drum & winding key at rear (-Z) end
	b.addCylinder(msmghSlotCastIron, msmghVec3{drumX, drumY, drumZ0 - 0.072}, msmghVec3{drumX, drumY, drumZ0 - 0.044}, 0.048, 0.048, 20, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumY, drumZ0 - 0.082}, msmghVec3{drumX, drumY, drumZ0 - 0.072}, 0.034, 0.034, 18, true, true)
	// Winding key T-handle on front (+Z) axle end
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX - 0.026, drumY, drumZ1 + 0.072}, msmghVec3{drumX + 0.026, drumY, drumZ1 + 0.072}, 0.006, 0.006, 10, true, true)

	// Brass end flanges and ivory chart-paper recording cylinder.
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumY, drumZ0 - 0.008}, msmghVec3{drumX, drumY, drumZ0 + 0.004}, drumR+0.005, drumR+0.005, 28, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumY, drumZ1 - 0.004}, msmghVec3{drumX, drumY, drumZ1 + 0.008}, drumR+0.005, drumR+0.005, 28, true, true)
	b.addCylinder(msmghSlotChartPaper, msmghVec3{drumX, drumY, drumZ0 + 0.004}, msmghVec3{drumX, drumY, drumZ1 - 0.004}, drumR, drumR, 32, true, true)

	// Inked seismogram trace rings wrapped around the chart paper drum.
	numTraces := 5
	for ti := 0; ti < numTraces; ti++ {
		zBase := drumZ0 + 0.032 + float64(ti)*(drumLen-0.064)/float64(numTraces-1)
		tracePhase := phase + float64(ti)*1.17
		const steps = 64
		pts := make([]msmghVec3, 0, steps+1)
		for s := 0; s <= steps; s++ {
			theta := float64(s) / float64(steps) * 2 * math.Pi
			w := msmghSeismicWave(theta, tracePhase, tremor)
			zOff := w * (0.004 + 0.015*tremor)
			px := drumX + math.Cos(theta)*(drumR+0.0018)
			py := drumY + math.Sin(theta)*(drumR+0.0018)
			pts = append(pts, msmghVec3{px, py, zBase + zOff})
		}
		b.addTubePath(msmghSlotInkTrace, pts, 0.0016, 5, false)
	}

	// Delicate stylus arm extending from inertia weight to top of chart drum.
	stylusTipZ := deflectZ
	stylusTip := msmghVec3{drumX - 0.008, drumY + drumR + 0.004, stylusTipZ}
	stylusHinge := msmghVec3{massCenter.x + 0.048, massCenter.y + 0.032, massCenter.z}
	b.addCylinder(msmghSlotBrass, stylusHinge, stylusTip, 0.0042, 0.0018, 10, true, true)
	// Counterweight tail behind the inertia mass
	tailEnd := msmghVec3{massCenter.x - 0.095, massCenter.y + 0.032, massCenter.z - deflectZ*0.35}
	b.addCylinder(msmghSlotBrass, msmghVec3{massCenter.x - 0.048, massCenter.y + 0.032, massCenter.z}, tailEnd, 0.0038, 0.0035, 10, true, true)
	b.addSphere(msmghSlotBrass, tailEnd, 0.014, 0.014, 0.014, 12, 8)
	// Red capillary nib touching chart paper
	b.addCylinder(msmghSlotInkTrace, stylusTip, msmghVec3{drumX, drumY + drumR + 0.001, stylusTipZ}, 0.0028, 0.0012, 8, true, true)

	// Glass inkwell with red ink reservoir mounted near the drum.
	inkX, inkZ := 0.035, 0.14
	b.addCylinder(msmghSlotBrass, msmghVec3{inkX, deckY, inkZ}, msmghVec3{inkX, deckY + 0.012, inkZ}, 0.026, 0.024, 16, true, true)
	b.addCylinder(msmghSlotGlass, msmghVec3{inkX, deckY + 0.012, inkZ}, msmghVec3{inkX, deckY + 0.054, inkZ}, 0.022, 0.018, 16, true, true)
	b.addCylinder(msmghSlotInkTrace, msmghVec3{inkX, deckY + 0.015, inkZ}, msmghVec3{inkX, deckY + 0.040, inkZ}, 0.017, 0.015, 14, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{inkX, deckY + 0.054, inkZ}, msmghVec3{inkX, deckY + 0.064, inkZ}, 0.014, 0.012, 14, true, true)

	// Vintage hooded brass calibration lamp on rear-left corner of plinth.
	lampX, lampZ := -0.31, -0.145
	b.addCylinder(msmghSlotBrass, msmghVec3{lampX, deckY, lampZ}, msmghVec3{lampX, deckY + 0.018, lampZ}, 0.024, 0.018, 14, true, true)
	lampPts := []msmghVec3{
		{lampX, deckY + 0.018, lampZ},
		{lampX, deckY + 0.14, lampZ},
		{lampX + 0.025, deckY + 0.185, lampZ + 0.025},
		{lampX + 0.065, deckY + 0.195, lampZ + 0.055},
	}
	b.addTubePath(msmghSlotBrass, lampPts, 0.0055, 8, true)
	// Lamp shade hood
	b.addCylinder(msmghSlotCastIron, msmghVec3{lampX + 0.058, deckY + 0.200, lampZ + 0.048}, msmghVec3{lampX + 0.088, deckY + 0.175, lampZ + 0.078}, 0.014, 0.032, 16, true, false)
	// Emissive calibration bulb
	b.addSphere(msmghSlotIndicator, msmghVec3{lampX + 0.075, deckY + 0.184, lampZ + 0.066}, 0.015, 0.015, 0.015, 14, 10)
}

func msmghBuildCased(b *msmghBuilder, opts msmghOptions, rng *msmghRNG) {
	phase := rng.float64() * 2 * math.Pi
	tremor := opts.Tremor

	// Four brass bun feet resting at y = 0.
	baseW, baseD, baseH := 0.64, 0.42, 0.058
	footH := 0.024
	for _, fx := range []float64{-0.26, 0.26} {
		for _, fz := range []float64{-0.15, 0.15} {
			b.addCylinder(msmghSlotBrass, msmghVec3{fx, 0, fz}, msmghVec3{fx, 0.008, fz}, 0.026, 0.022, 16, true, true)
			b.addSphere(msmghSlotBrass, msmghVec3{fx, 0.016, fz}, 0.022, 0.012, 0.022, 14, 8)
		}
	}

	// Tiered walnut museum cabinet plinth.
	b.addBox(msmghSlotWalnut, msmghVec3{0, footH + baseH*0.5, 0}, msmghVec3{baseW, baseH, baseD})
	b.addBox(msmghSlotWalnut, msmghVec3{0, footH + baseH + 0.010, 0}, msmghVec3{baseW - 0.028, 0.020, baseD - 0.028})
	deckY := footH + baseH + 0.020

	// Recessed cast-iron instrument deck plate inside the glass hood.
	b.addBox(msmghSlotCastIron, msmghVec3{0, deckY + 0.006, 0}, msmghVec3{baseW - 0.08, 0.012, baseD - 0.08})
	plateY := deckY + 0.012

	// Front brass plaque & observatory jewel status indicator lamp.
	b.addBox(msmghSlotBrass, msmghVec3{0, footH + baseH*0.5, baseD*0.5 + 0.003}, msmghVec3{0.15, 0.024, 0.005})
	b.addCylinder(msmghSlotBrass, msmghVec3{0.16, footH + baseH*0.5, baseD * 0.5}, msmghVec3{0.16, footH + baseH*0.5, baseD*0.5 + 0.010}, 0.013, 0.011, 14, false, true)
	b.addSphere(msmghSlotIndicator, msmghVec3{0.16, footH + baseH*0.5, baseD*0.5 + 0.012}, 0.009, 0.009, 0.007, 12, 8)

	// Vertical clockwork paper chart drum on the right side.
	drumX, drumZ := 0.145, 0.0
	drumR := 0.086
	drumBotY := plateY + 0.042
	drumTopY := drumBotY + 0.285
	// Clockwork gear housing beneath drum
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, plateY, drumZ}, msmghVec3{drumX, drumBotY, drumZ}, 0.068, 0.064, 24, true, true)
	// Brass drum flanges & ivory paper cylinder
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumBotY, drumZ}, msmghVec3{drumX, drumBotY + 0.010, drumZ}, drumR+0.005, drumR+0.005, 28, true, true)
	b.addCylinder(msmghSlotChartPaper, msmghVec3{drumX, drumBotY + 0.010, drumZ}, msmghVec3{drumX, drumTopY - 0.010, drumZ}, drumR, drumR, 32, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumTopY - 0.010, drumZ}, msmghVec3{drumX, drumTopY, drumZ}, drumR+0.005, drumR+0.005, 28, true, true)
	// Top brass spindle & winding key
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX, drumTopY, drumZ}, msmghVec3{drumX, drumTopY + 0.046, drumZ}, 0.011, 0.009, 14, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{drumX - 0.026, drumTopY + 0.044, drumZ}, msmghVec3{drumX + 0.026, drumTopY + 0.044, drumZ}, 0.0055, 0.0055, 10, true, true)

	// Horizontal inked seismogram trace rings wrapped around the vertical drum.
	numBands := 6
	for bi := 0; bi < numBands; bi++ {
		yBase := drumBotY + 0.038 + float64(bi)*(drumTopY-drumBotY-0.076)/float64(numBands-1)
		bandPhase := phase + float64(bi)*1.31
		const steps = 64
		pts := make([]msmghVec3, 0, steps+1)
		for s := 0; s <= steps; s++ {
			theta := float64(s) / float64(steps) * 2 * math.Pi
			w := msmghSeismicWave(theta, bandPhase, tremor)
			yOff := w * (0.004 + 0.016*tremor)
			px := drumX + math.Cos(theta)*(drumR+0.0018)
			pz := drumZ + math.Sin(theta)*(drumR+0.0018)
			pts = append(pts, msmghVec3{px, yBase + yOff, pz})
		}
		b.addTubePath(msmghSlotInkTrace, pts, 0.0016, 5, false)
	}

	// Twin-axis brass damper cylinders & pendulum mechanism on the left side.
	mechX := -0.145
	// Twin oil/magnetic brass dashpot damper cylinders (fore and aft)
	for _, dz := range []float64{-0.088, 0.088} {
		b.addCylinder(msmghSlotCastIron, msmghVec3{mechX - 0.02, plateY, dz}, msmghVec3{mechX - 0.02, plateY + 0.020, dz}, 0.044, 0.040, 20, true, true)
		b.addCylinder(msmghSlotBrass, msmghVec3{mechX - 0.02, plateY + 0.020, dz}, msmghVec3{mechX - 0.02, plateY + 0.145, dz}, 0.036, 0.036, 20, true, true)
		b.addCylinder(msmghSlotCastIron, msmghVec3{mechX - 0.02, plateY + 0.145, dz}, msmghVec3{mechX - 0.02, plateY + 0.158, dz}, 0.039, 0.034, 20, true, true)
		// Damper plunger rod rising into linkage
		b.addCylinder(msmghSlotBrass, msmghVec3{mechX - 0.02, plateY + 0.158, dz}, msmghVec3{mechX - 0.02, plateY + 0.245, dz}, 0.007, 0.007, 10, false, true)
	}

	// Central machined brass pendulum tower & helical tension spring.
	b.addCylinder(msmghSlotBrass, msmghVec3{mechX, plateY, 0}, msmghVec3{mechX, plateY + 0.315, 0}, 0.020, 0.016, 18, true, true)
	b.addSphere(msmghSlotBrass, msmghVec3{mechX, plateY + 0.328, 0}, 0.020, 0.020, 0.020, 14, 10)
	b.addHelixSpring(msmghSlotBrass, msmghVec3{mechX, plateY + 0.295, 0}, msmghVec3{mechX + 0.055, plateY + 0.195, 0}, 0.013, 0.0024, 7.5, 10)

	// Dual counterbalanced stylus arms tracing onto the vertical chart drum.
	for idx, armY := range []float64{drumBotY + 0.10, drumBotY + 0.20} {
		deflectY := (tremor - 0.2) * 0.028 * math.Sin(phase+float64(idx)*1.9)
		pivot := msmghVec3{mechX + 0.022, armY, float64(idx*2-1) * 0.022}
		tip := msmghVec3{drumX - drumR - 0.002, armY + deflectY, float64(idx*2-1) * 0.018}
		b.addCylinder(msmghSlotBrass, pivot, tip, 0.004, 0.0018, 8, true, true)
		b.addCylinder(msmghSlotInkTrace, tip, msmghVec3{drumX - drumR + 0.001, armY + deflectY, float64(idx*2-1) * 0.018}, 0.0025, 0.0012, 8, true, true)
		// Rear brass balance weight
		rear := msmghVec3{mechX - 0.052, armY - deflectY*0.4, float64(idx*2-1) * 0.022}
		b.addCylinder(msmghSlotBrass, pivot, rear, 0.0038, 0.0035, 8, true, true)
		b.addSphere(msmghSlotBrass, rear, 0.011, 0.011, 0.011, 10, 8)
	}

	// Brass-framed translucent glass dust-cover cabinet enclosing the mechanism.
	hoodW, hoodD, hoodH := baseW-0.052, baseD-0.052, 0.435
	hoodBotY := deckY
	hoodTopY := deckY + hoodH
	hx, hz := hoodW*0.5, hoodD*0.5
	postR := 0.011

	// Four vertical brass corner posts
	for _, cx := range []float64{-hx, hx} {
		for _, cz := range []float64{-hz, hz} {
			b.addBox(msmghSlotBrass, msmghVec3{cx, hoodBotY + hoodH*0.5, cz}, msmghVec3{postR * 2, hoodH, postR * 2})
		}
	}
	// Top and bottom brass mitered frame rails
	for _, ry := range []float64{hoodBotY + postR, hoodTopY - postR} {
		b.addBox(msmghSlotBrass, msmghVec3{0, ry, hz}, msmghVec3{hoodW + postR*2, postR * 2, postR * 2})
		b.addBox(msmghSlotBrass, msmghVec3{0, ry, -hz}, msmghVec3{hoodW + postR*2, postR * 2, postR * 2})
		b.addBox(msmghSlotBrass, msmghVec3{hx, ry, 0}, msmghVec3{postR * 2, postR * 2, hoodD + postR*2})
		b.addBox(msmghSlotBrass, msmghVec3{-hx, ry, 0}, msmghVec3{postR * 2, postR * 2, hoodD + postR*2})
	}
	// Side brass carrying handles
	for _, sx := range []float64{-1, 1} {
		handleX := sx * (hx + postR)
		hPts := []msmghVec3{
			{handleX, hoodBotY + hoodH*0.54, -0.055},
			{handleX + sx*0.026, hoodBotY + hoodH*0.54, -0.055},
			{handleX + sx*0.026, hoodBotY + hoodH*0.54, 0.055},
			{handleX, hoodBotY + hoodH*0.54, 0.055},
		}
		b.addTubePath(msmghSlotBrass, hPts, 0.0055, 8, true)
	}

	// Translucent glass panels (front, back, left, right, top)
	glassThick := 0.004
	innerW := hoodW - postR*2
	innerD := hoodD - postR*2
	innerH := hoodH - postR*3
	midY := hoodBotY + postR + innerH*0.5
	b.addBox(msmghSlotGlass, msmghVec3{0, midY, hz}, msmghVec3{innerW, innerH, glassThick})
	b.addBox(msmghSlotGlass, msmghVec3{0, midY, -hz}, msmghVec3{innerW, innerH, glassThick})
	b.addBox(msmghSlotGlass, msmghVec3{hx, midY, 0}, msmghVec3{glassThick, innerH, innerD})
	b.addBox(msmghSlotGlass, msmghVec3{-hx, midY, 0}, msmghVec3{glassThick, innerH, innerD})
	b.addBox(msmghSlotGlass, msmghVec3{0, hoodTopY - postR*0.6, 0}, msmghVec3{innerW, glassThick, innerD})
}

func msmghBuildField(b *msmghBuilder, opts msmghOptions, rng *msmghRNG) {
	phase := rng.float64() * 2 * math.Pi
	tremor := opts.Tremor

	// Ground-coupled machined brass geophone spike & sensor canister centered at y = 0.
	b.addCylinder(msmghSlotBrass, msmghVec3{0, 0, 0}, msmghVec3{0, 0.018, 0}, 0.064, 0.058, 22, true, true)
	b.addCylinder(msmghSlotBrass, msmghVec3{0, 0.018, 0}, msmghVec3{0, 0.115, 0}, 0.048, 0.048, 22, true, true)
	b.addCylinder(msmghSlotCastIron, msmghVec3{0, 0.045, 0}, msmghVec3{0, 0.062, 0}, 0.052, 0.052, 22, true, true)
	b.addCylinder(msmghSlotCastIron, msmghVec3{0, 0.082, 0}, msmghVec3{0, 0.098, 0}, 0.052, 0.052, 22, true, true)
	// Top cable gland nut
	b.addCylinder(msmghSlotBrass, msmghVec3{0, 0.115, 0}, msmghVec3{0, 0.145, 0}, 0.018, 0.014, 14, true, true)

	// Rugged 3-legged geology monitoring tripod with ground shoes at y = 0.
	hubY := 0.56
	legFootR := 0.34
	hubR := 0.088
	b.addCylinder(msmghSlotCastIron, msmghVec3{0, hubY - 0.032, 0}, msmghVec3{0, hubY + 0.024, 0}, hubR, hubR*0.92, 20, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		foot := msmghVec3{ca * legFootR, 0.016, sa * legFootR}
		knee := msmghVec3{ca * (legFootR*0.52 + hubR*0.48), hubY * 0.50, sa * (legFootR*0.52 + hubR*0.48)}
		top := msmghVec3{ca * (hubR * 0.82), hubY - 0.012, sa * (hubR * 0.82)}

		// Ground foot shoe resting at y = 0
		b.addCylinder(msmghSlotCastIron, msmghVec3{foot.x, 0, foot.z}, msmghVec3{foot.x, 0.022, foot.z}, 0.036, 0.024, 14, true, true)
		// Lower telescopic leg tube
		b.addCylinder(msmghSlotCastIron, foot, knee, 0.015, 0.017, 12, true, true)
		// Brass locking collar at mid-leg
		b.addCylinder(msmghSlotBrass, msmghAdd3(knee, msmghMul3(msmghNorm3(msmghSub3(foot, top)), 0.022)), msmghAdd3(knee, msmghMul3(msmghNorm3(msmghSub3(top, foot)), 0.022)), 0.023, 0.023, 14, true, true)
		// Upper leg tube
		b.addCylinder(msmghSlotCastIron, knee, top, 0.020, 0.022, 12, true, true)
		// Cross-brace strut to central collar
		b.addCylinder(msmghSlotCastIron, knee, msmghVec3{0, hubY * 0.44, 0}, 0.008, 0.008, 10, true, true)
	}
	b.addCylinder(msmghSlotBrass, msmghVec3{0, hubY*0.44 - 0.022, 0}, msmghVec3{0, hubY*0.44 + 0.022, 0}, 0.028, 0.028, 14, true, true)

	// Coiled shielded geophone signal cable from buried sensor up into telemetry box.
	cablePts := []msmghVec3{
		{0, 0.140, 0},
		{0.035, 0.21, 0.025},
		{0.055, 0.30, -0.020},
		{0.020, 0.40, -0.045},
		{-0.030, 0.50, -0.025},
		{-0.045, hubY + 0.035, 0.010},
	}
	b.addTubePath(msmghSlotCastIron, cablePts, 0.0075, 8, true)

	// Weatherproof high-vis orange Pelican telemetry case mounted on tripod hub.
	caseW, caseH, caseD := 0.38, 0.24, 0.28
	caseBotY := hubY + 0.024
	caseCenterY := caseBotY + caseH*0.5
	caseTopY := caseBotY + caseH
	b.addBox(msmghSlotFieldOrange, msmghVec3{0, caseCenterY, 0}, msmghVec3{caseW, caseH, caseD})
	// Lid overhang & watertight gasket seam
	b.addBox(msmghSlotCastIron, msmghVec3{0, caseTopY - 0.044, 0}, msmghVec3{caseW + 0.012, 0.012, caseD + 0.012})
	b.addBox(msmghSlotFieldOrange, msmghVec3{0, caseTopY - 0.018, 0}, msmghVec3{caseW + 0.016, 0.038, caseD + 0.016})
	// Structural Pelican reinforcement ribs across top lid
	for _, rx := range []float64{-0.12, -0.04, 0.04, 0.12} {
		b.addBox(msmghSlotFieldOrange, msmghVec3{rx, caseTopY + 0.006, 0}, msmghVec3{0.022, 0.014, caseD - 0.02})
	}
	// Twin black compression latches & folding handle on the front (+Z) face
	for _, lx := range []float64{-0.115, 0.115} {
		b.addBox(msmghSlotCastIron, msmghVec3{lx, caseTopY - 0.044, caseD*0.5 + 0.014}, msmghVec3{0.034, 0.056, 0.018})
	}
	handlePts := []msmghVec3{
		{-0.065, caseBotY + 0.045, caseD * 0.5},
		{-0.065, caseBotY + 0.045, caseD*0.5 + 0.034},
		{0.065, caseBotY + 0.045, caseD*0.5 + 0.034},
		{0.065, caseBotY + 0.045, caseD * 0.5},
	}
	b.addTubePath(msmghSlotCastIron, handlePts, 0.008, 8, true)

	// Front recessed telemetry display panel with digital seismogram screen & glowing status LEDs.
	panelZ := caseD*0.5 + 0.004
	b.addBox(msmghSlotCastIron, msmghVec3{0, caseCenterY - 0.008, panelZ}, msmghVec3{0.25, 0.105, 0.010})
	// Dark glass screen recess
	screenW, screenH := 0.155, 0.074
	screenX := -0.036
	screenY := caseCenterY - 0.008
	b.addBox(msmghSlotSolarPanel, msmghVec3{screenX, screenY, panelZ + 0.004}, msmghVec3{screenW, screenH, 0.006})

	// Live digital waveform trace rendered across the screen (amplitude driven by tremor).
	const wavePts = 28
	wPts := make([]msmghVec3, 0, wavePts)
	for i := 0; i < wavePts; i++ {
		frac := float64(i) / float64(wavePts-1)
		theta := frac * 2 * math.Pi
		w := msmghSeismicWave(theta, phase, tremor)
		wx := screenX - screenW*0.44 + frac*screenW*0.88
		wy := screenY + w*(0.006+0.024*tremor)
		wPts = append(wPts, msmghVec3{wx, wy, panelZ + 0.009})
	}
	b.addTubePath(msmghSlotIndicator, wPts, 0.0022, 6, true)

	// Rotary calibration dial and 3 status LEDs on the right side of the front panel.
	dialX := 0.082
	b.addCylinder(msmghSlotBrass, msmghVec3{dialX, screenY - 0.016, panelZ + 0.004}, msmghVec3{dialX, screenY - 0.016, panelZ + 0.020}, 0.016, 0.014, 14, false, true)
	for li := 0; li < 3; li++ {
		lx := 0.062 + float64(li)*0.020
		ly := screenY + 0.022
		b.addCylinder(msmghSlotCastIron, msmghVec3{lx, ly, panelZ + 0.004}, msmghVec3{lx, ly, panelZ + 0.010}, 0.0065, 0.0065, 10, false, true)
		ledSlot := msmghSlotIndicator
		if li == 2 {
			ledSlot = msmghSlotInkTrace
		}
		b.addSphere(ledSlot, msmghVec3{lx, ly, panelZ + 0.012}, 0.005, 0.005, 0.005, 10, 8)
	}

	// Rear mast supporting tilted solar trickle panel and whip telemetry antenna.
	mastX, mastZ := -0.11, -caseD*0.5-0.025
	b.addBox(msmghSlotCastIron, msmghVec3{mastX, caseCenterY + 0.02, -caseD * 0.5}, msmghVec3{0.044, 0.085, 0.048})
	b.addCylinder(msmghSlotCastIron, msmghVec3{mastX, caseCenterY, mastZ}, msmghVec3{mastX, caseTopY + 0.22, mastZ}, 0.014, 0.014, 14, true, true)

	// Tilted solar trickle panel (32 degrees tilt toward +Z).
	tilt := 32.0 * math.Pi / 180.0
	ct, st := math.Cos(tilt), math.Sin(tilt)
	sAx := msmghVec3{1, 0, 0}
	sAy := msmghVec3{0, ct, st}  // normal pointing up & forward
	sAz := msmghVec3{0, -st, ct} // along panel slope
	panelCenter := msmghVec3{mastX + 0.06, caseTopY + 0.24, mastZ + 0.02}
	b.addOrientedBox(msmghSlotCastIron, panelCenter, msmghVec3{0.34, 0.016, 0.22}, sAx, sAy, sAz)
	cellCenter := msmghAdd3(panelCenter, msmghMul3(sAy, 0.008))
	b.addOrientedBox(msmghSlotSolarPanel, cellCenter, msmghVec3{0.31, 0.006, 0.19}, sAx, sAy, sAz)
	// Subtle silver/brass busbar grid lines across solar cells
	for _, gx := range []float64{-0.075, 0, 0.075} {
		barCenter := msmghAdd3(cellCenter, msmghAdd3(msmghMul3(sAx, gx), msmghMul3(sAy, 0.0035)))
		b.addOrientedBox(msmghSlotBrass, barCenter, msmghVec3{0.004, 0.002, 0.188}, sAx, sAy, sAz)
	}

	// Telemetry whip antenna rising on the right rear corner of the case.
	antX, antZ := 0.145, -caseD*0.5+0.032
	b.addCylinder(msmghSlotBrass, msmghVec3{antX, caseTopY, antZ}, msmghVec3{antX, caseTopY + 0.038, antZ}, 0.016, 0.013, 14, true, true)
	b.addHelixSpring(msmghSlotCastIron, msmghVec3{antX, caseTopY + 0.038, antZ}, msmghVec3{antX, caseTopY + 0.105, antZ}, 0.012, 0.0026, 5.5, 10)
	b.addCylinder(msmghSlotCastIron, msmghVec3{antX, caseTopY + 0.105, antZ}, msmghVec3{antX, caseTopY + 0.42, antZ}, 0.005, 0.0022, 10, true, true)
	b.addSphere(msmghSlotBrass, msmghVec3{antX, caseTopY + 0.425, antZ}, 0.0065, 0.0065, 0.0065, 10, 8)
}

func msmghBuild(opts msmghOptions) (*scenemodel.Built, msmghReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = msmghDefaultStyle
	}
	if opts.Tremor < msmghMinTremor || opts.Tremor > msmghMaxTremor || !msmghIsFinite(opts.Tremor) {
		return nil, msmghReport{}, fmt.Errorf("gen mesh seismograph: tremor out of range: %v", opts.Tremor)
	}

	b := &msmghBuilder{}
	rng := msmghNewRNG(opts.Seed)

	switch style {
	case "vintage":
		msmghBuildVintage(b, opts, rng)
	case "cased":
		msmghBuildCased(b, opts, rng)
	case "field":
		msmghBuildField(b, opts, rng)
	default:
		return nil, msmghReport{}, fmt.Errorf("gen mesh seismograph: unknown style %q", style)
	}

	bMin, bMax := b.bounds()
	natW := math.Max(bMax[0]-bMin[0], 1e-6)
	natH := math.Max(bMax[1]-bMin[1], 1e-6)
	natD := math.Max(bMax[2]-bMin[2], 1e-6)
	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / natW
	}
	if opts.Height > 0 {
		sy = opts.Height / natH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / natD
	}
	b.recenterAndScale(cx, bMin[1], cz, sx, sy, sz)

	materials := msmghMaterials(style, opts.Lit)
	parts := make([]scenemodel.Part, 0, msmghSlotCount)
	matNames := make([]string, 0, msmghSlotCount)
	hasEmissive := false

	for s := msmghSlot(0); s < msmghSlotCount; s++ {
		sub := &b.subs[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		mat := materials[s]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("seismograph_" + style)
	if err := root.AddChild(node); err != nil {
		return nil, msmghReport{}, fmt.Errorf("gen mesh seismograph: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"seismograph": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "seismograph",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	finalMin, finalMax := b.bounds()
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := msmghReport{
		Style:       style,
		Width:       msmghCleanZero(finalMax[0] - finalMin[0]),
		Depth:       msmghCleanZero(finalMax[2] - finalMin[2]),
		Height:      msmghCleanZero(finalMax[1] - finalMin[1]),
		Tremor:      opts.Tremor,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   msmghCleanVec3(finalMin),
		BoundsMax:   msmghCleanVec3(finalMax),
	}
	return built, rep, nil
}

func (b *msmghBuilder) bounds() ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVert := false
	for s := msmghSlot(0); s < msmghSlotCount; s++ {
		for _, v := range b.subs[s].positions {
			hasVert = true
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
	if !hasVert {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func (b *msmghBuilder) recenterAndScale(cx, minY, cz, sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for s := msmghSlot(0); s < msmghSlotCount; s++ {
		sub := &b.subs[s]
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nn := msmghNorm3(msmghVec3{
				x: float64(n.X) * invX,
				y: float64(n.Y) * invY,
				z: float64(n.Z) * invZ,
			})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
}

func msmghWriteGLB(outPath string, opts msmghOptions) (msmghReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msmghReport{}, errors.New("gen mesh seismograph: output path is required")
	}
	built, rep, err := msmghBuild(opts)
	if err != nil {
		return msmghReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msmghReport{}, fmt.Errorf("gen mesh seismograph: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msmghReport{}, fmt.Errorf("gen mesh seismograph: mkdir: %w", err)
	}
	if err := msmghWriteFileAtomic(outPath, glbBytes); err != nil {
		return msmghReport{}, fmt.Errorf("gen mesh seismograph: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func msmghMaterials(style string, lit bool) [msmghSlotCount]scenemodel.Material {
	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		lin := msmghMustHexLinear(hex)
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(lin[0]), Y: float32(lin[1]), Z: float32(lin[2]), W: 1},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	glassLin := msmghMustHexLinear("#d8ecf2")
	glassMat := scenemodel.Material{
		Name:        "seismograph_glass",
		BaseColor:   math3d.Vec4{X: float32(glassLin[0]), Y: float32(glassLin[1]), Z: float32(glassLin[2]), W: 0.26},
		Roughness:   0.08,
		Metallic:    0.05,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	indHex := "#ffae38"
	if style == "field" {
		indHex = "#24f096"
	}
	var indMat scenemodel.Material
	if lit {
		lin := msmghMustHexLinear(indHex)
		indMat = scenemodel.Material{
			Name:      "seismograph_indicator_lit",
			BaseColor: math3d.Vec4{X: float32(lin[0]), Y: float32(lin[1]), Z: float32(lin[2]), W: 1},
			Roughness: 0.16,
			Metallic:  0.05,
			Emissive:  math3d.Vec3{X: float32(lin[0]) * 2.2, Y: float32(lin[1]) * 2.2, Z: float32(lin[2]) * 2.2},
		}
	} else {
		indMat = makeMat("seismograph_indicator_off", "#2e3532", 0.35, 0.10)
	}

	return [msmghSlotCount]scenemodel.Material{
		msmghSlotWalnut:      makeMat("seismograph_walnut", "#4d2c1a", 0.36, 0.04),
		msmghSlotBrass:       makeMat("seismograph_brass", "#c99c42", 0.24, 0.92),
		msmghSlotCastIron:    makeMat("seismograph_cast_iron", "#23272c", 0.56, 0.72),
		msmghSlotChartPaper:  makeMat("seismograph_chart_paper", "#f0e8d4", 0.86, 0.0),
		msmghSlotInkTrace:    makeMat("seismograph_ink_trace", "#a61e22", 0.34, 0.06),
		msmghSlotFieldOrange: makeMat("seismograph_field_orange", "#d95816", 0.44, 0.08),
		msmghSlotSolarPanel:  makeMat("seismograph_solar_panel", "#18253d", 0.18, 0.65),
		msmghSlotGlass:       glassMat,
		msmghSlotIndicator:   indMat,
	}
}

type msmghRNG struct {
	state uint64
}

func msmghNewRNG(seed int64) *msmghRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msmghRNG{state: s}
}

func (r *msmghRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msmghRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func msmghIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msmghCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msmghCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msmghCleanZero(v[0]), msmghCleanZero(v[1]), msmghCleanZero(v[2])}
}

func msmghMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		msmghSRGBToLinear(float64(r) / 255.0),
		msmghSRGBToLinear(float64(g) / 255.0),
		msmghSRGBToLinear(float64(b) / 255.0),
	}
}

func msmghSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func msmghWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshseismograph-*.tmp")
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
