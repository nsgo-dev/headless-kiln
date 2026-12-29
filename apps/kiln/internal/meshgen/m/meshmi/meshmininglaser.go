package meshmi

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
	mmlsDefaultStyle     = "rig"
	mmlsDefaultBeamColor = "orange"
	mmlsDefaultElevation = 12.0
	mmlsDefaultYaw       = 0.0
	mmlsDefaultSegments  = 16
	mmlsDefaultSeed      = int64(1)

	mmlsMinElevation = -25.0
	mmlsMaxElevation = 65.0
	mmlsMinYaw       = -180.0
	mmlsMaxYaw       = 180.0
	mmlsMinSegments  = 8
	mmlsMaxSegments  = 48
)

var MeshmininglaserCommand = &clikit.Command{
	Name:    "meshmininglaser",
	Summary: "Generate procedural sci-fi mining laser drill rig, tripod beam cutter, and orbital turret extractor GLBs",
	Define:  mmlsDefine,
}

type mmlsOptions struct {
	Style     string
	Width     float64
	Depth     float64
	Height    float64
	Elevation float64
	Yaw       float64
	Beam      bool
	BeamColor string
	Segments  int
	Seed      int64
}

type mmlsReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	BeamColor   string     `json:"beamColor"`
	Beam        bool       `json:"beam"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Elevation   float64    `json:"elevation"`
	Yaw         float64    `json:"yaw"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmlsResult struct {
	clikit.Result
	mmlsReport
}

func mmlsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		elevation float64
		yaw       float64
		beam      bool
		beamColor string
		segments  int
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmlsDefaultStyle, "mining laser `style`: rig, tripod, or turret")
	fs.Float64Var(&width, "width", 0, "overall assembly `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall assembly `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall assembly `height` in meters (0 = style default)")
	fs.Float64Var(&elevation, "elev", mmlsDefaultElevation, "emitter barrel elevation `degrees` (-25..65)")
	fs.Float64Var(&yaw, "yaw", mmlsDefaultYaw, "gimbal or turret azimuth `degrees` (-180..180)")
	fs.BoolVar(&beam, "beam", false, "include active emissive mining laser beam core")
	fs.StringVar(&beamColor, "beam-color", mmlsDefaultBeamColor, "emissive lens and beam `color`: orange, cyan, amber, or violet")
	fs.IntVar(&segments, "segments", mmlsDefaultSegments, "radial cylinder and lens tessellation `segments` (8..48)")
	fs.Int64Var(&seed, "seed", mmlsDefaultSeed, "deterministic PRNG `seed` for panel, bolt, and fin variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mininglaser takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mininglaser needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "rig", "tripod", "turret":
		default:
			return clikit.Usagef("-style must be rig, tripod, or turret, got %q", style)
		}

		beamColor = strings.ToLower(strings.TrimSpace(beamColor))
		switch beamColor {
		case "orange", "cyan", "amber", "violet":
		default:
			return clikit.Usagef("-beam-color must be orange, cyan, amber, or violet, got %q", beamColor)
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

		if !mmlsIsFinite(width) || (widthSet && width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mmlsIsFinite(depth) || (depthSet && depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mmlsIsFinite(height) || (heightSet && height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !mmlsIsFinite(elevation) || elevation < mmlsMinElevation || elevation > mmlsMaxElevation {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mmlsMinElevation, mmlsMaxElevation, elevation)
		}
		if !mmlsIsFinite(yaw) || yaw < mmlsMinYaw || yaw > mmlsMaxYaw {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", mmlsMinYaw, mmlsMaxYaw, yaw)
		}
		if segments < mmlsMinSegments || segments > mmlsMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mmlsMinSegments, mmlsMaxSegments, segments)
		}

		opts := mmlsOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Elevation: elevation,
			Yaw:       yaw,
			Beam:      beam,
			BeamColor: beamColor,
			Segments:  segments,
			Seed:      seed,
		}

		rep, err := mmlsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmlsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmininglaser"},
			mmlsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, w=%.2f, d=%.2f, h=%.2f, elev=%.1f, yaw=%.1f, beam=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elevation, rep.Yaw,
				rep.Beam, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mmlsSlot int

const (
	mmlsSlotHazardYellow mmlsSlot = iota
	mmlsSlotDarkSteel
	mmlsSlotBrushedMetal
	mmlsSlotCopperCoil
	mmlsSlotRubberCable
	mmlsSlotEmitterGlow
	mmlsSlotBeaconGlow
	mmlsSlotCount
)

type mmlsVec3 struct {
	x, y, z float64
}

func mmlsAdd3(a, b mmlsVec3) mmlsVec3         { return mmlsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mmlsSub3(a, b mmlsVec3) mmlsVec3         { return mmlsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mmlsMul3(a mmlsVec3, s float64) mmlsVec3 { return mmlsVec3{a.x * s, a.y * s, a.z * s} }
func mmlsDot3(a, b mmlsVec3) float64          { return a.x*b.x + a.y*b.y + a.z*b.z }
func mmlsCross3(a, b mmlsVec3) mmlsVec3 {
	return mmlsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func mmlsLen3(a mmlsVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}
func mmlsNorm3(a mmlsVec3) mmlsVec3 {
	l := mmlsLen3(a)
	if l <= 1e-12 {
		return mmlsVec3{0, 1, 0}
	}
	return mmlsVec3{a.x / l, a.y / l, a.z / l}
}

// mmlsFrame represents a rigid local coordinate frame (origin + orthonormal axes).
type mmlsFrame struct {
	origin mmlsVec3
	right  mmlsVec3
	up     mmlsVec3
	fwd    mmlsVec3
}

func mmlsIdentityFrame() mmlsFrame {
	return mmlsFrame{
		origin: mmlsVec3{0, 0, 0},
		right:  mmlsVec3{1, 0, 0},
		up:     mmlsVec3{0, 1, 0},
		fwd:    mmlsVec3{0, 0, 1},
	}
}

func mmlsYawPitchFrame(origin mmlsVec3, yawRad, pitchRad float64) mmlsFrame {
	// Yaw around +Y, then pitch upward around local right axis (negative X rotation elevates +Z toward +Y).
	cy, sy := math.Cos(yawRad), math.Sin(yawRad)
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	right := mmlsVec3{cy, 0, -sy}
	fwdYaw := mmlsVec3{sy, 0, cy}
	upYaw := mmlsVec3{0, 1, 0}
	fwd := mmlsAdd3(mmlsMul3(fwdYaw, cp), mmlsMul3(upYaw, sp))
	up := mmlsAdd3(mmlsMul3(upYaw, cp), mmlsMul3(fwdYaw, -sp))
	return mmlsFrame{
		origin: origin,
		right:  mmlsNorm3(right),
		up:     mmlsNorm3(up),
		fwd:    mmlsNorm3(fwd),
	}
}

func (f mmlsFrame) point(x, y, z float64) mmlsVec3 {
	return mmlsVec3{
		x: f.origin.x + f.right.x*x + f.up.x*y + f.fwd.x*z,
		y: f.origin.y + f.right.y*x + f.up.y*y + f.fwd.y*z,
		z: f.origin.z + f.right.z*x + f.up.z*y + f.fwd.z*z,
	}
}

func (f mmlsFrame) dir(x, y, z float64) mmlsVec3 {
	return mmlsVec3{
		x: f.right.x*x + f.up.x*y + f.fwd.x*z,
		y: f.right.y*x + f.up.y*y + f.fwd.y*z,
		z: f.right.z*x + f.up.z*y + f.fwd.z*z,
	}
}

func (f mmlsFrame) subFrame(lx, ly, lz, yawRad, pitchRad float64) mmlsFrame {
	o := f.point(lx, ly, lz)
	cy, sy := math.Cos(yawRad), math.Sin(yawRad)
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	r1 := mmlsAdd3(mmlsMul3(f.right, cy), mmlsMul3(f.fwd, -sy))
	f1 := mmlsAdd3(mmlsMul3(f.right, sy), mmlsMul3(f.fwd, cy))
	u1 := f.up
	f2 := mmlsAdd3(mmlsMul3(f1, cp), mmlsMul3(u1, sp))
	u2 := mmlsAdd3(mmlsMul3(u1, cp), mmlsMul3(f1, -sp))
	return mmlsFrame{
		origin: o,
		right:  mmlsNorm3(r1),
		up:     mmlsNorm3(u2),
		fwd:    mmlsNorm3(f2),
	}
}

type mmlsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mmlsSubmesh) addVertex(p, n mmlsVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := mmlsNorm3(n)
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mmlsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mmlsSubmesh) addFlatQuad(p0, p1, p2, p3 mmlsVec3) {
	n := mmlsNorm3(mmlsCross3(mmlsSub3(p1, p0), mmlsSub3(p2, p0)))
	uLen := mmlsLen3(mmlsSub3(p1, p0))
	vLen := mmlsLen3(mmlsSub3(p3, p0))
	if uLen < 1e-6 {
		uLen = 1
	}
	if vLen < 1e-6 {
		vLen = 1
	}
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uLen, 0)
	i2 := s.addVertex(p2, n, uLen, vLen)
	i3 := s.addVertex(p3, n, 0, vLen)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func (s *mmlsSubmesh) addFlatTri(p0, p1, p2 mmlsVec3) {
	n := mmlsNorm3(mmlsCross3(mmlsSub3(p1, p0), mmlsSub3(p2, p0)))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 0.5, 1)
	s.addTri(i0, i1, i2)
}

type mmlsBuilder struct {
	subs [mmlsSlotCount]mmlsSubmesh
	segs int
	rng  *mmlsRNG
}

func mmlsNewBuilder(segs int, seed int64) *mmlsBuilder {
	return &mmlsBuilder{
		segs: segs,
		rng:  mmlsNewRNG(seed),
	}
}

func (b *mmlsBuilder) addBoxFrame(slot mmlsSlot, f mmlsFrame, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(dx, dy, dz float64) mmlsVec3 {
		return f.point(cx+dx, cy+dy, cz+dz)
	}
	sub := &b.subs[slot]
	// +X
	sub.addFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz))
	// -X
	sub.addFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz))
	// +Y
	sub.addFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz))
	// -Y
	sub.addFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz))
	// +Z
	sub.addFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz))
	// -Z
	sub.addFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz))
}

// addTaperedBoxFrame adds a frustum-like box whose top (+Y) face can be narrower than the bottom (-Y) face.
func (b *mmlsBuilder) addTaperedBoxFrame(slot mmlsSlot, f mmlsFrame, cx, cy, cz, botSX, botSZ, topSX, topSZ, sy float64) {
	bhx, bhz := botSX*0.5, botSZ*0.5
	thx, thz := topSX*0.5, topSZ*0.5
	hy := sy * 0.5
	pt := func(dx, dy, dz float64) mmlsVec3 {
		return f.point(cx+dx, cy+dy, cz+dz)
	}
	b00 := pt(-bhx, -hy, -bhz)
	b10 := pt(bhx, -hy, -bhz)
	b11 := pt(bhx, -hy, bhz)
	b01 := pt(-bhx, -hy, bhz)

	t00 := pt(-thx, hy, -thz)
	t10 := pt(thx, hy, -thz)
	t11 := pt(thx, hy, thz)
	t01 := pt(-thx, hy, thz)

	sub := &b.subs[slot]
	sub.addFlatQuad(b11, b10, t10, t11) // +X
	sub.addFlatQuad(b00, b01, t01, t00) // -X
	sub.addFlatQuad(t01, t11, t10, t00) // +Y
	sub.addFlatQuad(b00, b10, b11, b01) // -Y
	sub.addFlatQuad(b01, b11, t11, t01) // +Z
	sub.addFlatQuad(b10, b00, t00, t10) // -Z
}

// addFrustum adds a cylinder or frustum between world points a and b.
func (b *mmlsBuilder) addFrustum(slot mmlsSlot, a, bp mmlsVec3, r0, r1 float64, segs int, capA, capB bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mmlsSub3(bp, a)
	length := mmlsLen3(axis)
	if length <= 1e-9 {
		return
	}
	u := mmlsMul3(axis, 1.0/length)
	ref := mmlsVec3{0, 1, 0}
	if math.Abs(mmlsDot3(u, ref)) > 0.92 {
		ref = mmlsVec3{1, 0, 0}
	}
	t := mmlsNorm3(mmlsCross3(ref, u))
	bt := mmlsCross3(u, t)

	sub := &b.subs[slot]
	slope := (r0 - r1) / length

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmlsAdd3(mmlsMul3(t, ca), mmlsMul3(bt, sa))
		n := mmlsNorm3(mmlsAdd3(rad, mmlsMul3(u, slope)))
		pa := mmlsAdd3(a, mmlsMul3(rad, r0))
		pb := mmlsAdd3(bp, mmlsMul3(rad, r1))
		ringA[i] = sub.addVertex(pa, n, frac, 0)
		ringB[i] = sub.addVertex(pb, n, frac, length)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ringA[i], ringA[i+1], ringB[i+1])
		sub.addTri(ringA[i], ringB[i+1], ringB[i])
	}

	if capA && r0 > 1e-7 {
		nA := mmlsMul3(u, -1)
		cIdx := sub.addVertex(a, nA, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mmlsAdd3(mmlsMul3(t, ca), mmlsMul3(bt, sa))
			p := mmlsAdd3(a, mmlsMul3(rad, r0))
			capRing[i] = sub.addVertex(p, nA, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.addTri(cIdx, capRing[next], capRing[i])
		}
	}

	if capB && r1 > 1e-7 {
		cIdx := sub.addVertex(bp, u, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mmlsAdd3(mmlsMul3(t, ca), mmlsMul3(bt, sa))
			p := mmlsAdd3(bp, mmlsMul3(rad, r1))
			capRing[i] = sub.addVertex(p, u, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.addTri(cIdx, capRing[i], capRing[next])
		}
	}
}

// addHollowRing adds a thick-walled cylindrical ring (outer wall, inner wall, front and back annular faces) between a and b.
func (b *mmlsBuilder) addHollowRing(slot mmlsSlot, a, bp mmlsVec3, rInner, rOuter float64, segs int) {
	if segs < 6 || rOuter <= rInner+1e-6 {
		return
	}
	axis := mmlsSub3(bp, a)
	length := mmlsLen3(axis)
	if length <= 1e-9 {
		return
	}
	u := mmlsMul3(axis, 1.0/length)
	ref := mmlsVec3{0, 1, 0}
	if math.Abs(mmlsDot3(u, ref)) > 0.92 {
		ref = mmlsVec3{1, 0, 0}
	}
	t := mmlsNorm3(mmlsCross3(ref, u))
	bt := mmlsCross3(u, t)

	sub := &b.subs[slot]
	// Outer surface
	outA := make([]uint32, segs+1)
	outB := make([]uint32, segs+1)
	inA := make([]uint32, segs+1)
	inB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		rad := mmlsAdd3(mmlsMul3(t, math.Cos(ang)), mmlsMul3(bt, math.Sin(ang)))
		negRad := mmlsMul3(rad, -1)
		outA[i] = sub.addVertex(mmlsAdd3(a, mmlsMul3(rad, rOuter)), rad, frac, 0)
		outB[i] = sub.addVertex(mmlsAdd3(bp, mmlsMul3(rad, rOuter)), rad, frac, length)
		inA[i] = sub.addVertex(mmlsAdd3(a, mmlsMul3(rad, rInner)), negRad, frac, 0)
		inB[i] = sub.addVertex(mmlsAdd3(bp, mmlsMul3(rad, rInner)), negRad, frac, length)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(outA[i], outA[i+1], outB[i+1])
		sub.addTri(outA[i], outB[i+1], outB[i])
		// Inner wall faces inward
		sub.addTri(inA[i], inB[i+1], inA[i+1])
		sub.addTri(inA[i], inB[i], inB[i+1])
	}

	// End annular caps
	nA := mmlsMul3(u, -1)
	for i := 0; i < segs; i++ {
		ang0 := float64(i) / float64(segs) * 2.0 * math.Pi
		ang1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
		r0 := mmlsAdd3(mmlsMul3(t, math.Cos(ang0)), mmlsMul3(bt, math.Sin(ang0)))
		r1 := mmlsAdd3(mmlsMul3(t, math.Cos(ang1)), mmlsMul3(bt, math.Sin(ang1)))

		// Back cap (normal -u)
		ai0 := sub.addVertex(mmlsAdd3(a, mmlsMul3(r0, rInner)), nA, 0, 0)
		ao0 := sub.addVertex(mmlsAdd3(a, mmlsMul3(r0, rOuter)), nA, 1, 0)
		ao1 := sub.addVertex(mmlsAdd3(a, mmlsMul3(r1, rOuter)), nA, 1, 1)
		ai1 := sub.addVertex(mmlsAdd3(a, mmlsMul3(r1, rInner)), nA, 0, 1)
		sub.addTri(ai0, ao1, ao0)
		sub.addTri(ai0, ai1, ao1)

		// Front cap (normal +u)
		bi0 := sub.addVertex(mmlsAdd3(bp, mmlsMul3(r0, rInner)), u, 0, 0)
		bo0 := sub.addVertex(mmlsAdd3(bp, mmlsMul3(r0, rOuter)), u, 1, 0)
		bo1 := sub.addVertex(mmlsAdd3(bp, mmlsMul3(r1, rOuter)), u, 1, 1)
		bi1 := sub.addVertex(mmlsAdd3(bp, mmlsMul3(r1, rInner)), u, 0, 1)
		sub.addTri(bi0, bo0, bo1)
		sub.addTri(bi0, bo1, bi1)
	}
}

// addSphere adds a UV sphere centered at c with radius r.
func (b *mmlsBuilder) addSphere(slot mmlsSlot, c mmlsVec3, r float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	sub := &b.subs[slot]
	grid := make([][]uint32, rings+1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			nx := cp * math.Cos(theta)
			ny := sp
			nz := cp * math.Sin(theta)
			n := mmlsVec3{nx, ny, nz}
			p := mmlsAdd3(c, mmlsMul3(n, r))
			row[i] = sub.addVertex(p, n, u, v)
		}
		grid[j] = row
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			p00 := grid[j][i]
			p10 := grid[j][i+1]
			p11 := grid[j+1][i+1]
			p01 := grid[j+1][i]
			if j > 0 {
				sub.addTri(p00, p01, p10)
			}
			if j < rings-1 {
				sub.addTri(p10, p01, p11)
			}
		}
	}
}

// addCrystalCore adds a faceted double-pyramid bipyramid crystal along local +Z of frame f.
func (b *mmlsBuilder) addCrystalCore(slot mmlsSlot, f mmlsFrame, cz, radius, halfLen float64, facets int) {
	if facets < 5 {
		facets = 6
	}
	sub := &b.subs[slot]
	frontTip := f.point(0, 0, cz+halfLen)
	backTip := f.point(0, 0, cz-halfLen)
	ring := make([]mmlsVec3, facets)
	for i := 0; i < facets; i++ {
		ang := float64(i) / float64(facets) * 2.0 * math.Pi
		ring[i] = f.point(radius*math.Cos(ang), radius*math.Sin(ang), cz)
	}
	for i := 0; i < facets; i++ {
		next := (i + 1) % facets
		sub.addFlatTri(ring[i], ring[next], frontTip)
		sub.addFlatTri(ring[next], ring[i], backTip)
	}
}

// addCable adds a smooth multi-segment cylindrical cable along a cubic Bezier curve.
func (b *mmlsBuilder) addCable(slot mmlsSlot, p0, p1, p2, p3 mmlsVec3, radius float64, steps, radialSegs int) {
	if steps < 4 {
		steps = 4
	}
	if radialSegs < 6 {
		radialSegs = 6
	}
	pts := make([]mmlsVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1.0 - t
		pts[i] = mmlsVec3{
			x: u*u*u*p0.x + 3*u*u*t*p1.x + 3*u*t*t*p2.x + t*t*t*p3.x,
			y: u*u*u*p0.y + 3*u*u*t*p1.y + 3*u*t*t*p2.y + t*t*t*p3.y,
			z: u*u*u*p0.z + 3*u*u*t*p1.z + 3*u*t*t*p2.z + t*t*t*p3.z,
		}
	}
	for i := 0; i < steps; i++ {
		b.addFrustum(slot, pts[i], pts[i+1], radius, radius, radialSegs, i == 0, i == steps-1)
	}
}

// addActiveBeam adds a glowing laser core + outer plasma sheath projecting forward from the muzzle.
func (b *mmlsBuilder) addActiveBeam(f mmlsFrame, startZ, beamLen, coreRadius float64) {
	a := f.point(0, 0, startZ)
	bp := f.point(0, 0, startZ+beamLen)
	b.addFrustum(mmlsSlotEmitterGlow, a, bp, coreRadius, coreRadius*0.55, b.segs, true, true)
	// Focus flare ring right at muzzle aperture.
	b.addFrustum(mmlsSlotEmitterGlow, f.point(0, 0, startZ-0.02), f.point(0, 0, startZ+0.12), coreRadius*2.1, coreRadius*1.05, b.segs, false, false)
}

// buildRig builds a heavy quarry mining laser tower on industrial skids/wheels with articulated gimbal,
// triple focusing lens barrel, rear power capacitor banks, heat sink fins, and warning beacon.
func (b *mmlsBuilder) buildRig(opts mmlsOptions) {
	world := mmlsIdentityFrame()
	segs := b.segs

	// 1. Twin heavy crawler skids + 4 ribbed industrial wheels resting on y = 0.
	wheelR := 0.38
	wheelW := 0.28
	skidY := 0.44
	for _, sx := range []float64{-1.18, 1.18} {
		// Lower skid runner bar
		b.addBoxFrame(mmlsSlotDarkSteel, world, sx, skidY, 0.0, 0.34, 0.26, 3.60)
		// Industrial yellow side skirt guard
		b.addBoxFrame(mmlsSlotHazardYellow, world, sx+mmlsSign(sx)*0.12, skidY+0.18, 0.0, 0.14, 0.22, 3.10)
		// Front & rear angled tow bumpers
		b.addBoxFrame(mmlsSlotDarkSteel, world, sx, skidY-0.04, 1.88, 0.30, 0.22, 0.24)
		b.addBoxFrame(mmlsSlotDarkSteel, world, sx, skidY-0.04, -1.88, 0.30, 0.22, 0.24)

		// Front and rear heavy wheels along each skid
		for _, wz := range []float64{-1.22, 1.22} {
			inPt := world.point(sx-wheelW*0.5, wheelR, wz)
			outPt := world.point(sx+wheelW*0.5, wheelR, wz)
			b.addFrustum(mmlsSlotRubberCable, inPt, outPt, wheelR, wheelR, segs, true, true)
			// Metallic wheel rim & hub cap
			rimIn := world.point(sx-wheelW*0.54, wheelR, wz)
			rimOut := world.point(sx+wheelW*0.54, wheelR, wz)
			b.addFrustum(mmlsSlotBrushedMetal, rimIn, rimOut, wheelR*0.52, wheelR*0.52, segs, true, true)
			hubIn := world.point(sx-wheelW*0.60, wheelR, wz)
			hubOut := world.point(sx+wheelW*0.60, wheelR, wz)
			b.addFrustum(mmlsSlotHazardYellow, hubIn, hubOut, wheelR*0.24, wheelR*0.24, 8, true, true)
		}

		// 4 deployable hydraulic outrigger stabilizer jacks anchored on y = 0.
		for _, jz := range []float64{-1.62, 1.62} {
			ox := sx + mmlsSign(sx)*0.34
			// Outrigger arm bracket
			b.addBoxFrame(mmlsSlotHazardYellow, world, sx+mmlsSign(sx)*0.22, skidY+0.12, jz, 0.34, 0.16, 0.22)
			// Hydraulic cylinder sleeve
			b.addFrustum(mmlsSlotDarkSteel, world.point(ox, 0.26, jz), world.point(ox, skidY+0.26, jz), 0.085, 0.085, 10, true, true)
			// Brushed piston rod
			b.addFrustum(mmlsSlotBrushedMetal, world.point(ox, 0.06, jz), world.point(ox, 0.30, jz), 0.05, 0.05, 10, false, false)
			// Ground footpad at y = 0
			b.addBoxFrame(mmlsSlotDarkSteel, world, ox, 0.04, jz, 0.32, 0.08, 0.32)
		}
	}

	// Cross-chassis axles & structural I-beam deck frame.
	for _, az := range []float64{-1.22, 0.0, 1.22} {
		b.addFrustum(mmlsSlotDarkSteel, world.point(-1.18, wheelR, az), world.point(1.18, wheelR, az), 0.10, 0.10, 10, false, false)
	}
	b.addBoxFrame(mmlsSlotDarkSteel, world, 0, 0.72, 0.0, 2.30, 0.24, 3.45)
	b.addTaperedBoxFrame(mmlsSlotHazardYellow, world, 0, 0.96, -0.05, 2.24, 3.25, 2.04, 3.00, 0.28)

	// Side handrail safety cage along deck edges.
	for _, sx := range []float64{-1.02, 1.02} {
		for _, pz := range []float64{-1.45, -0.55, 0.55, 1.35} {
			b.addFrustum(mmlsSlotHazardYellow, world.point(sx, 1.08, pz), world.point(sx, 1.62, pz), 0.025, 0.025, 8, false, true)
		}
		b.addFrustum(mmlsSlotHazardYellow, world.point(sx, 1.60, -1.45), world.point(sx, 1.60, 1.35), 0.024, 0.024, 8, true, true)
		b.addFrustum(mmlsSlotHazardYellow, world.point(sx, 1.34, -1.45), world.point(sx, 1.34, 1.35), 0.020, 0.020, 8, true, true)
	}

	// 2. Rear power capacitor banks & transformer housing.
	b.addBoxFrame(mmlsSlotDarkSteel, world, 0, 1.56, -1.16, 1.76, 0.92, 0.96)
	b.addBoxFrame(mmlsSlotHazardYellow, world, 0, 2.06, -1.16, 1.68, 0.14, 0.90)
	// Twin vertical high-voltage cylindrical capacitor drums + copper busbar coils.
	for _, cx := range []float64{-0.52, 0.52} {
		b.addFrustum(mmlsSlotDarkSteel, world.point(cx, 1.12, -1.18), world.point(cx, 2.48, -1.18), 0.30, 0.30, segs, true, true)
		for k := 0; k < 4; k++ {
			ry := 1.34 + float64(k)*0.28
			b.addFrustum(mmlsSlotCopperCoil, world.point(cx, ry, -1.18), world.point(cx, ry+0.09, -1.18), 0.33, 0.33, segs, true, true)
		}
		// Top porcelain/metallic insulator terminal
		b.addFrustum(mmlsSlotBrushedMetal, world.point(cx, 2.48, -1.18), world.point(cx, 2.72, -1.18), 0.12, 0.07, 10, true, true)
		// Glowing power charge strip on rear face
		b.addBoxFrame(mmlsSlotEmitterGlow, world, cx, 1.68, -1.66, 0.12, 0.52, 0.04)
	}
	// Rear horizontal busbar linking both capacitors
	b.addFrustum(mmlsSlotCopperCoil, world.point(-0.52, 2.62, -1.18), world.point(0.52, 2.62, -1.18), 0.045, 0.045, 8, true, true)

	// Side operator control console box on +X deck side.
	b.addBoxFrame(mmlsSlotDarkSteel, world, 0.96, 1.36, 0.78, 0.28, 0.52, 0.44)
	b.addBoxFrame(mmlsSlotEmitterGlow, world, 1.11, 1.44, 0.78, 0.03, 0.22, 0.30)

	// Top safety warning beacon mast on rear-left corner.
	mastX, mastZ := -0.78, -1.42
	b.addFrustum(mmlsSlotDarkSteel, world.point(mastX, 2.08, mastZ), world.point(mastX, 3.24, mastZ), 0.042, 0.032, 8, true, true)
	b.addFrustum(mmlsSlotBrushedMetal, world.point(mastX, 3.24, mastZ), world.point(mastX, 3.34, mastZ), 0.10, 0.09, 10, true, true)
	b.addSphere(mmlsSlotBeaconGlow, world.point(mastX, 3.44, mastZ), 0.11, 12, 8)

	// 3. Slewing turret pedestal & articulated elevation gimbal (yawed by opts.Yaw).
	yawRad := opts.Yaw * math.Pi / 180.0
	pitchRad := opts.Elevation * math.Pi / 180.0

	pedestalCenter := mmlsVec3{0, 1.10, 0.30}
	b.addFrustum(mmlsSlotDarkSteel, mmlsVec3{0, 1.08, 0.30}, mmlsVec3{0, 1.34, 0.30}, 0.86, 0.80, segs, true, true)
	b.addFrustum(mmlsSlotBrushedMetal, mmlsVec3{0, 1.34, 0.30}, mmlsVec3{0, 1.44, 0.30}, 0.76, 0.76, segs, true, true)

	gimbalBase := mmlsYawPitchFrame(mmlsVec3{0, 1.44, 0.30}, yawRad, 0)
	// Turntable base plate
	b.addFrustum(mmlsSlotHazardYellow, gimbalBase.point(0, 0, 0), gimbalBase.point(0, 0.16, 0), 0.74, 0.70, segs, true, true)
	// U-shaped elevation gimbal arms
	for _, gx := range []float64{-0.62, 0.62} {
		b.addTaperedBoxFrame(mmlsSlotHazardYellow, gimbalBase, gx, 0.64, -0.04, 0.22, 0.56, 0.18, 0.38, 1.00)
		// Trunnion bearing caps
		b.addFrustum(mmlsSlotBrushedMetal,
			gimbalBase.point(gx-0.14, 1.02, 0),
			gimbalBase.point(gx+0.14, 1.02, 0),
			0.18, 0.18, 12, true, true)
	}

	// Umbilical power cables arcing from rear capacitor banks to gimbal base.
	for _, cx := range []float64{-0.52, 0.52} {
		p0 := world.point(cx, 2.36, -0.92)
		p1 := world.point(cx*0.95, 2.55, -0.35)
		p2 := gimbalBase.point(cx*0.72, 0.88, -0.42)
		p3 := gimbalBase.point(cx*0.58, 0.52, -0.18)
		b.addCable(mmlsSlotRubberCable, p0, p1, p2, p3, 0.048, 10, 8)
	}

	// 4. Articulated Laser Cannon Barrel (pitched by opts.Elevation).
	barrelFrame := gimbalBase.subFrame(0, 1.02, 0, 0, pitchRad)

	// Heavy armored breech housing
	b.addBoxFrame(mmlsSlotDarkSteel, barrelFrame, 0, 0, -0.25, 0.94, 0.76, 1.35)
	b.addTaperedBoxFrame(mmlsSlotHazardYellow, barrelFrame, 0, 0.44, -0.22, 0.88, 1.24, 0.66, 0.96, 0.20)
	// Rear breech cooling exhaust cap
	b.addFrustum(mmlsSlotBrushedMetal, barrelFrame.point(0, 0, -0.92), barrelFrame.point(0, 0, -1.14), 0.30, 0.24, segs, true, true)

	// Side heat-sink radiator fin arrays (seeded slight fin count variation 6..8).
	finCount := 6 + int(b.rng.nextUint64()%3)
	for _, side := range []float64{-1.0, 1.0} {
		// Twin recoil hydraulic pistons along upper barrel flanks
		b.addFrustum(mmlsSlotDarkSteel, barrelFrame.point(side*0.42, 0.26, -0.78), barrelFrame.point(side*0.42, 0.26, 0.42), 0.075, 0.075, 10, true, true)
		b.addFrustum(mmlsSlotBrushedMetal, barrelFrame.point(side*0.42, 0.26, 0.42), barrelFrame.point(side*0.42, 0.26, 1.18), 0.048, 0.048, 10, true, true)
		// Heat sink fins along sides of breech
		for fi := 0; fi < finCount; fi++ {
			fz := -0.72 + float64(fi)*(0.96/float64(finCount-1))
			b.addBoxFrame(mmlsSlotBrushedMetal, barrelFrame, side*0.54, -0.04, fz, 0.16, 0.48, 0.045)
		}
	}

	// Main heavy cylindrical barrel core
	b.addFrustum(mmlsSlotDarkSteel, barrelFrame.point(0, 0, 0.40), barrelFrame.point(0, 0, 2.35), 0.34, 0.26, segs, true, true)

	// Triple copper induction accelerator coils wrapping the barrel
	for _, cz := range []float64{0.68, 1.16, 1.64} {
		b.addHollowRing(mmlsSlotCopperCoil, barrelFrame.point(0, 0, cz), barrelFrame.point(0, 0, cz+0.22), 0.28, 0.40, segs)
		// Structural retention clamps around each coil
		for ci := 0; ci < 4; ci++ {
			ang := float64(ci)*math.Pi*0.5 + math.Pi*0.25
			b.addBoxFrame(mmlsSlotHazardYellow, barrelFrame, 0.38*math.Cos(ang), 0.38*math.Sin(ang), cz+0.11, 0.09, 0.09, 0.26)
		}
	}

	// Triple stepped focusing lens muzzle shroud
	b.addHollowRing(mmlsSlotHazardYellow, barrelFrame.point(0, 0, 1.98), barrelFrame.point(0, 0, 2.28), 0.22, 0.36, segs)
	b.addHollowRing(mmlsSlotDarkSteel, barrelFrame.point(0, 0, 2.28), barrelFrame.point(0, 0, 2.52), 0.19, 0.32, segs)
	b.addHollowRing(mmlsSlotBrushedMetal, barrelFrame.point(0, 0, 2.52), barrelFrame.point(0, 0, 2.66), 0.16, 0.27, segs)

	// Glowing triple-ring focusing lens aperture inside muzzle
	b.addFrustum(mmlsSlotEmitterGlow, barrelFrame.point(0, 0, 2.34), barrelFrame.point(0, 0, 2.56), 0.18, 0.14, segs, true, true)
	b.addHollowRing(mmlsSlotEmitterGlow, barrelFrame.point(0, 0, 2.58), barrelFrame.point(0, 0, 2.64), 0.15, 0.19, segs)

	// Side glowing plasma status bars along forward barrel
	for _, side := range []float64{-1.0, 1.0} {
		b.addBoxFrame(mmlsSlotEmitterGlow, barrelFrame, side*0.35, 0.0, 1.18, 0.03, 0.07, 1.10)
	}

	// Optional active laser beam
	if opts.Beam {
		b.addActiveBeam(barrelFrame, 2.64, 2.8, 0.09)
	}

	_ = pedestalCenter
}

// buildTripod builds a portable expedition tripod mining cutter with 3 anchored hydraulic legs,
// swivel yoke, twin-rail plasma emitter, and tethered umbilical battery canister.
func (b *mmlsBuilder) buildTripod(opts mmlsOptions) {
	world := mmlsIdentityFrame()
	segs := b.segs

	hubY := 1.06
	legSpreadR := 0.86

	// 1. 3 splayed hydraulic tripod legs (120 deg apart) with anchored foot pads on y = 0.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)

		topPt := world.point(ca*0.18, hubY-0.06, sa*0.18)
		midPt := world.point(ca*0.54, hubY*0.52, sa*0.54)
		footPt := world.point(ca*legSpreadR, 0.07, sa*legSpreadR)

		// Upper heavy hydraulic leg sleeve (hazard yellow)
		b.addFrustum(mmlsSlotHazardYellow, topPt, midPt, 0.052, 0.048, 10, true, true)
		// Locking collar ring at mid-joint
		collarA := mmlsAdd3(midPt, mmlsMul3(mmlsNorm3(mmlsSub3(topPt, midPt)), 0.05))
		collarB := mmlsAdd3(midPt, mmlsMul3(mmlsNorm3(mmlsSub3(footPt, midPt)), 0.05))
		b.addFrustum(mmlsSlotDarkSteel, collarA, collarB, 0.064, 0.064, 10, true, true)
		// Lower telescoping brushed-metal piston strut
		b.addFrustum(mmlsSlotBrushedMetal, midPt, footPt, 0.034, 0.030, 10, false, true)
		// Articulated wide foot pad resting at y = 0
		b.addFrustum(mmlsSlotDarkSteel, world.point(ca*legSpreadR, 0.0, sa*legSpreadR), world.point(ca*legSpreadR, 0.06, sa*legSpreadR), 0.14, 0.11, 8, true, true)
		// Rubber grip rim under pad
		b.addFrustum(mmlsSlotRubberCable, world.point(ca*legSpreadR, 0.0, sa*legSpreadR), world.point(ca*legSpreadR, 0.025, sa*legSpreadR), 0.148, 0.145, 8, true, true)
		// Diagonal stabilizer brace from central lower collar to leg midpoint
		b.addFrustum(mmlsSlotDarkSteel, world.point(0, 0.56, 0), midPt, 0.020, 0.020, 8, false, false)
	}

	// Central tripod hub column & leveling ring
	b.addFrustum(mmlsSlotDarkSteel, world.point(0, 0.50, 0), world.point(0, hubY+0.04, 0), 0.09, 0.12, 10, true, true)
	b.addFrustum(mmlsSlotHazardYellow, world.point(0, hubY-0.12, 0), world.point(0, hubY+0.06, 0), 0.22, 0.20, 6, true, true)
	b.addFrustum(mmlsSlotBrushedMetal, world.point(0, hubY+0.06, 0), world.point(0, hubY+0.14, 0), 0.16, 0.16, segs, true, true)

	// 2. Swivel Yoke (yawed by opts.Yaw).
	yawRad := opts.Yaw * math.Pi / 180.0
	pitchRad := opts.Elevation * math.Pi / 180.0
	yokeFrame := mmlsYawPitchFrame(mmlsVec3{0, hubY + 0.14, 0}, yawRad, 0)

	b.addBoxFrame(mmlsSlotDarkSteel, yokeFrame, 0, 0.04, 0, 0.44, 0.08, 0.22)
	for _, yx := range []float64{-0.20, 0.20} {
		b.addBoxFrame(mmlsSlotHazardYellow, yokeFrame, yx, 0.18, 0, 0.06, 0.28, 0.16)
		b.addFrustum(mmlsSlotBrushedMetal, yokeFrame.point(yx-0.05, 0.28, 0), yokeFrame.point(yx+0.05, 0.28, 0), 0.065, 0.065, 10, true, true)
	}

	// 3. Twin-Rail Plasma Cutter Emitter (pitched by opts.Elevation).
	cutterFrame := yokeFrame.subFrame(0, 0.28, 0, 0, pitchRad)

	// Main breech core & yellow armored side cowlings
	b.addBoxFrame(mmlsSlotDarkSteel, cutterFrame, 0, 0, -0.14, 0.30, 0.26, 0.64)
	for _, sx := range []float64{-0.17, 0.17} {
		b.addBoxFrame(mmlsSlotHazardYellow, cutterFrame, sx, 0.01, -0.06, 0.06, 0.22, 0.56)
		// Cooling vent slats on side cowlings
		for vi := 0; vi < 5; vi++ {
			vz := -0.24 + float64(vi)*0.09
			b.addBoxFrame(mmlsSlotDarkSteel, cutterFrame, sx+mmlsSign(sx)*0.032, 0.01, vz, 0.015, 0.14, 0.035)
		}
	}

	// Dual rear operator handles & guard bar
	for _, hx := range []float64{-0.16, 0.16} {
		b.addFrustum(mmlsSlotRubberCable, cutterFrame.point(hx, -0.12, -0.52), cutterFrame.point(hx, 0.10, -0.56), 0.026, 0.026, 8, true, true)
		b.addFrustum(mmlsSlotBrushedMetal, cutterFrame.point(hx, 0.08, -0.45), cutterFrame.point(hx, 0.08, -0.56), 0.018, 0.018, 8, false, false)
		b.addFrustum(mmlsSlotBrushedMetal, cutterFrame.point(hx, -0.10, -0.45), cutterFrame.point(hx, -0.10, -0.52), 0.018, 0.018, 8, false, false)
	}

	// Twin parallel brushed-metal plasma guide rails (upper and lower)
	for _, ry := range []float64{-0.11, 0.11} {
		b.addBoxFrame(mmlsSlotBrushedMetal, cutterFrame, 0, ry, 0.54, 0.14, 0.045, 0.92)
		b.addBoxFrame(mmlsSlotDarkSteel, cutterFrame, 0, ry+mmlsSign(ry)*0.032, 0.42, 0.18, 0.028, 0.62)
	}

	// Suspended copper induction focusing coils between twin rails
	for _, cz := range []float64{0.26, 0.48, 0.70} {
		b.addHollowRing(mmlsSlotCopperCoil, cutterFrame.point(0, 0, cz), cutterFrame.point(0, 0, cz+0.09), 0.055, 0.105, segs)
	}

	// Central glowing plasma emitter core & muzzle nozzle
	b.addFrustum(mmlsSlotEmitterGlow, cutterFrame.point(0, 0, 0.16), cutterFrame.point(0, 0, 0.88), 0.048, 0.036, segs, true, true)
	b.addHollowRing(mmlsSlotHazardYellow, cutterFrame.point(0, 0, 0.84), cutterFrame.point(0, 0, 0.98), 0.052, 0.115, segs)
	b.addFrustum(mmlsSlotEmitterGlow, cutterFrame.point(0, 0, 0.92), cutterFrame.point(0, 0, 0.99), 0.050, 0.042, segs, true, true)

	// Compact top sighting rangefinder & status beacon pod
	b.addBoxFrame(mmlsSlotDarkSteel, cutterFrame, 0, 0.21, -0.08, 0.12, 0.10, 0.26)
	b.addSphere(mmlsSlotBeaconGlow, cutterFrame.point(0, 0.28, -0.16), 0.038, 10, 6)

	// 4. Grounded Umbilical Battery Canister beside tripod + curved rubber power cable.
	// Deterministic slight angular offset from seed.
	batAng := -0.45 + (b.rng.float64()-0.5)*0.25
	batX := 0.56 * math.Cos(batAng)
	batZ := -0.58 + 0.18*math.Sin(batAng)
	b.addFrustum(mmlsSlotDarkSteel, world.point(batX, 0.0, batZ), world.point(batX, 0.52, batZ), 0.18, 0.18, segs, true, true)
	b.addHollowRing(mmlsSlotHazardYellow, world.point(batX, 0.08, batZ), world.point(batX, 0.44, batZ), 0.175, 0.195, segs)
	// Copper terminal ring & carry handle on top of canister
	b.addFrustum(mmlsSlotCopperCoil, world.point(batX, 0.52, batZ), world.point(batX, 0.58, batZ), 0.11, 0.09, 12, true, true)
	b.addFrustum(mmlsSlotBrushedMetal, world.point(batX-0.12, 0.52, batZ), world.point(batX-0.12, 0.64, batZ), 0.015, 0.015, 8, false, true)
	b.addFrustum(mmlsSlotBrushedMetal, world.point(batX+0.12, 0.52, batZ), world.point(batX+0.12, 0.64, batZ), 0.015, 0.015, 8, false, true)
	b.addFrustum(mmlsSlotBrushedMetal, world.point(batX-0.12, 0.64, batZ), world.point(batX+0.12, 0.64, batZ), 0.016, 0.016, 8, true, true)
	// Charge level emissive indicator bar
	b.addBoxFrame(mmlsSlotEmitterGlow, world, batX, 0.28, batZ+0.195, 0.05, 0.24, 0.02)

	// Umbilical power cable looping from battery top to cutter breech underside
	c0 := world.point(batX, 0.56, batZ)
	c1 := world.point(batX*0.75, 0.88, batZ*0.65)
	c2 := cutterFrame.point(0.10, -0.26, -0.36)
	c3 := cutterFrame.point(0.0, -0.12, -0.30)
	b.addCable(mmlsSlotRubberCable, c0, c1, c2, c3, 0.028, 12, 8)

	if opts.Beam {
		b.addActiveBeam(cutterFrame, 0.98, 2.2, 0.042)
	}
}

// buildTurret builds an orbital asteroid barge turret-mounted heavy beam extractor with armored turret ring,
// dual cooling radiators, central crystalline emitter aperture, and recoil dampers.
func (b *mmlsBuilder) buildTurret(opts mmlsOptions) {
	world := mmlsIdentityFrame()
	segs := b.segs

	// 1. Armored deck mounting flange & slewing gear ring resting on y = 0.
	b.addFrustum(mmlsSlotDarkSteel, world.point(0, 0.0, 0), world.point(0, 0.22, 0), 1.62, 1.54, segs, true, true)
	b.addHollowRing(mmlsSlotHazardYellow, world.point(0, 0.22, 0), world.point(0, 0.36, 0), 1.24, 1.48, segs)
	// Perimeter anchor bolts around mounting flange
	boltCount := 12
	for i := 0; i < boltCount; i++ {
		ang := float64(i) / float64(boltCount) * 2.0 * math.Pi
		bx, bz := 1.46*math.Cos(ang), 1.46*math.Sin(ang)
		b.addFrustum(mmlsSlotBrushedMetal, world.point(bx, 0.20, bz), world.point(bx, 0.30, bz), 0.055, 0.055, 6, true, true)
	}
	// Recessed slewing gear collar
	b.addFrustum(mmlsSlotBrushedMetal, world.point(0, 0.36, 0), world.point(0, 0.54, 0), 1.26, 1.22, segs, true, true)

	// 2. Rotating Armored Turret Bustle (yawed by opts.Yaw).
	yawRad := opts.Yaw * math.Pi / 180.0
	pitchRad := opts.Elevation * math.Pi / 180.0
	turretFrame := mmlsYawPitchFrame(mmlsVec3{0, 0.54, 0}, yawRad, 0)

	// Main turret hull & sloped industrial-yellow armor cheeks
	b.addTaperedBoxFrame(mmlsSlotDarkSteel, turretFrame, 0, 0.44, -0.18, 2.24, 2.28, 1.88, 1.84, 0.88)
	for _, side := range []float64{-1.0, 1.0} {
		b.addTaperedBoxFrame(mmlsSlotHazardYellow, turretFrame, side*1.04, 0.42, -0.10, 0.36, 1.82, 0.22, 1.48, 0.72)
	}
	// Top armored turret hatch roof
	b.addTaperedBoxFrame(mmlsSlotHazardYellow, turretFrame, 0, 0.96, -0.34, 1.62, 1.42, 1.30, 1.12, 0.18)

	// Rear counterweight power core + glowing plasma coolant conduit
	b.addBoxFrame(mmlsSlotDarkSteel, turretFrame, 0, 0.52, -1.42, 1.56, 0.68, 0.64)
	b.addFrustum(mmlsSlotCopperCoil, turretFrame.point(-0.62, 0.52, -1.74), turretFrame.point(0.62, 0.52, -1.74), 0.14, 0.14, 12, true, true)
	b.addBoxFrame(mmlsSlotEmitterGlow, turretFrame, 0, 0.52, -1.76, 0.84, 0.16, 0.05)

	// Dual angled thermal cooling radiator wings flanking the turret rear
	finRows := 6 + int(b.rng.nextUint64()%3)
	for _, side := range []float64{-1.0, 1.0} {
		wingFrame := turretFrame.subFrame(side*1.24, 0.66, -0.62, side*0.28, 0.18)
		// Radiator outer frame & copper coolant manifold pipes
		b.addBoxFrame(mmlsSlotDarkSteel, wingFrame, side*0.36, 0, 0, 0.76, 0.12, 1.12)
		b.addFrustum(mmlsSlotCopperCoil, wingFrame.point(0, 0.06, -0.48), wingFrame.point(side*0.72, 0.06, -0.48), 0.045, 0.045, 8, true, true)
		b.addFrustum(mmlsSlotCopperCoil, wingFrame.point(0, 0.06, 0.48), wingFrame.point(side*0.72, 0.06, 0.48), 0.045, 0.045, 8, true, true)
		// Multi-fin thermal louvers
		for fi := 0; fi < finRows; fi++ {
			fz := -0.42 + float64(fi)*(0.84/float64(finRows-1))
			b.addBoxFrame(mmlsSlotBrushedMetal, wingFrame, side*0.36, 0.02, fz, 0.64, 0.18, 0.032)
		}
	}

	// Dorsal sensor & warning beacon mast
	b.addFrustum(mmlsSlotDarkSteel, turretFrame.point(-0.48, 1.04, -0.62), turretFrame.point(-0.48, 1.62, -0.62), 0.05, 0.038, 8, true, true)
	b.addSphere(mmlsSlotBeaconGlow, turretFrame.point(-0.48, 1.72, -0.62), 0.095, 12, 8)
	b.addBoxFrame(mmlsSlotDarkSteel, turretFrame, 0.46, 1.18, -0.48, 0.34, 0.24, 0.34)
	b.addFrustum(mmlsSlotEmitterGlow, turretFrame.point(0.46, 1.18, -0.31), turretFrame.point(0.46, 1.18, -0.26), 0.08, 0.07, 10, true, true)

	// 3. Central Heavy Crystalline Beam Extractor Barrel (pitched by opts.Elevation).
	barrelFrame := turretFrame.subFrame(0, 0.62, 0.52, 0, pitchRad)

	// Trunnion mantlet collar
	b.addFrustum(mmlsSlotBrushedMetal, barrelFrame.point(-0.88, 0, 0), barrelFrame.point(0.88, 0, 0), 0.24, 0.24, 12, true, true)

	// Faceted hexagonal armored barrel shroud
	b.addFrustum(mmlsSlotDarkSteel, barrelFrame.point(0, 0, -0.28), barrelFrame.point(0, 0, 1.72), 0.52, 0.44, 6, true, true)
	b.addBoxFrame(mmlsSlotHazardYellow, barrelFrame, 0, 0.44, 0.42, 0.44, 0.16, 1.24)
	b.addBoxFrame(mmlsSlotHazardYellow, barrelFrame, 0, -0.44, 0.42, 0.44, 0.16, 1.24)

	// Dual heavy side hydraulic recoil dampers & elevation actuators
	for _, side := range []float64{-1.0, 1.0} {
		b.addFrustum(mmlsSlotDarkSteel, barrelFrame.point(side*0.64, -0.06, -0.24), barrelFrame.point(side*0.64, -0.06, 0.88), 0.12, 0.12, 12, true, true)
		b.addFrustum(mmlsSlotBrushedMetal, barrelFrame.point(side*0.64, -0.06, 0.88), barrelFrame.point(side*0.64, -0.06, 1.62), 0.072, 0.072, 12, true, true)
		// Damper front yoke bracket
		b.addBoxFrame(mmlsSlotHazardYellow, barrelFrame, side*0.52, -0.06, 1.56, 0.26, 0.22, 0.14)
		// Heavy rubber hydraulic hose loop
		h0 := turretFrame.point(side*0.86, 0.42, 0.16)
		h1 := turretFrame.point(side*1.04, 0.68, 0.48)
		h2 := barrelFrame.point(side*0.74, 0.08, 0.36)
		h3 := barrelFrame.point(side*0.64, -0.04, 0.22)
		b.addCable(mmlsSlotRubberCable, h0, h1, h2, h3, 0.042, 10, 8)
	}

	// Triple copper magnetic containment rings along emitter barrel
	for _, cz := range []float64{0.34, 0.84, 1.34} {
		b.addHollowRing(mmlsSlotCopperCoil, barrelFrame.point(0, 0, cz), barrelFrame.point(0, 0, cz+0.18), 0.42, 0.56, segs)
	}

	// 4 radially spaced focusing prongs framing the recessed crystalline emitter aperture
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBase := barrelFrame.point(ca*0.38, sa*0.38, 1.66)
		pTip := barrelFrame.point(ca*0.28, sa*0.28, 2.34)
		b.addFrustum(mmlsSlotHazardYellow, pBase, pTip, 0.11, 0.065, 6, true, true)
		// Copper emitter tip on each prong
		pCoil := barrelFrame.point(ca*0.24, sa*0.24, 2.42)
		b.addFrustum(mmlsSlotCopperCoil, pTip, pCoil, 0.058, 0.032, 6, true, true)
	}

	// Recessed glowing crystalline emitter aperture + inner lens collar
	b.addHollowRing(mmlsSlotBrushedMetal, barrelFrame.point(0, 0, 1.68), barrelFrame.point(0, 0, 1.88), 0.24, 0.40, segs)
	b.addHollowRing(mmlsSlotEmitterGlow, barrelFrame.point(0, 0, 1.86), barrelFrame.point(0, 0, 1.94), 0.22, 0.28, segs)
	b.addCrystalCore(mmlsSlotEmitterGlow, barrelFrame, 1.98, 0.20, 0.34, 6)

	if opts.Beam {
		b.addActiveBeam(barrelFrame, 2.32, 3.2, 0.11)
	}
}

func mmlsBuild(opts mmlsOptions) (*scenemodel.Built, mmlsReport, error) {
	b := mmlsNewBuilder(opts.Segments, opts.Seed)

	switch opts.Style {
	case "rig":
		b.buildRig(opts)
	case "tripod":
		b.buildTripod(opts)
	case "turret":
		b.buildTurret(opts)
	default:
		return nil, mmlsReport{}, fmt.Errorf("gen mesh mininglaser: unsupported style %q", opts.Style)
	}

	// Compute natural bounds across all submeshes.
	bMin, bMax := b.bounds()
	natW := bMax[0] - bMin[0]
	natH := bMax[1] - bMin[1]
	natD := bMax[2] - bMin[2]
	if natW <= 1e-6 || natH <= 1e-6 || natD <= 1e-6 {
		return nil, mmlsReport{}, errors.New("gen mesh mininglaser: generated degenerate geometry")
	}

	// Center X/Z around 0 and ground minY to 0, then apply optional explicit width/depth/height scaling.
	cx := (bMin[0] + bMax[0]) * 0.5
	cz := (bMin[2] + bMax[2]) * 0.5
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

	materials := mmlsMaterials(opts.BeamColor)
	parts := make([]scenemodel.Part, 0, mmlsSlotCount)
	matNames := make([]string, 0, mmlsSlotCount)
	hasEmissive := false

	for s := mmlsSlot(0); s < mmlsSlotCount; s++ {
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
	node := scene3d.NewNode("mininglaser_" + opts.Style)
	if err := root.AddChild(node); err != nil {
		return nil, mmlsReport{}, fmt.Errorf("gen mesh mininglaser: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mininglaser": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mininglaser",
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

	rep := mmlsReport{
		Style:       opts.Style,
		BeamColor:   opts.BeamColor,
		Beam:        opts.Beam,
		Width:       mmlsCleanZero(finalMax[0] - finalMin[0]),
		Depth:       mmlsCleanZero(finalMax[2] - finalMin[2]),
		Height:      mmlsCleanZero(finalMax[1] - finalMin[1]),
		Elevation:   opts.Elevation,
		Yaw:         opts.Yaw,
		Segments:    opts.Segments,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mmlsCleanVec3(finalMin),
		BoundsMax:   mmlsCleanVec3(finalMax),
	}
	return built, rep, nil
}

func (b *mmlsBuilder) bounds() ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVert := false
	for s := mmlsSlot(0); s < mmlsSlotCount; s++ {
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

func (b *mmlsBuilder) recenterAndScale(cx, minY, cz, sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for s := mmlsSlot(0); s < mmlsSlotCount; s++ {
		sub := &b.subs[s]
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nn := mmlsNorm3(mmlsVec3{
				x: float64(n.X) * invX,
				y: float64(n.Y) * invY,
				z: float64(n.Z) * invZ,
			})
			sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
		}
	}
}

func mmlsWriteGLB(outPath string, opts mmlsOptions) (mmlsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmlsReport{}, errors.New("gen mesh mininglaser: output path is required")
	}
	built, rep, err := mmlsBuild(opts)
	if err != nil {
		return mmlsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmlsReport{}, fmt.Errorf("gen mesh mininglaser: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmlsReport{}, fmt.Errorf("gen mesh mininglaser: mkdir: %w", err)
	}
	if err := mmlsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmlsReport{}, fmt.Errorf("gen mesh mininglaser: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmlsMaterials(beamColor string) [mmlsSlotCount]scenemodel.Material {
	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		lin := mmlsMustHexLinear(hex)
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(lin[0]), Y: float32(lin[1]), Z: float32(lin[2]), W: 1},
			Roughness: rough,
			Metallic:  metal,
		}
	}
	makeEmissive := func(name, hex string, strength float32) scenemodel.Material {
		lin := mmlsMustHexLinear(hex)
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(lin[0]), Y: float32(lin[1]), Z: float32(lin[2]), W: 1},
			Roughness: 0.16,
			Metallic:  0.05,
			Emissive:  math3d.Vec3{X: float32(lin[0]) * strength, Y: float32(lin[1]) * strength, Z: float32(lin[2]) * strength},
		}
	}

	emitterHex := "#ff6b1a"
	switch beamColor {
	case "cyan":
		emitterHex = "#1ce8ff"
	case "amber":
		emitterHex = "#ffbf24"
	case "violet":
		emitterHex = "#b84dff"
	}

	return [mmlsSlotCount]scenemodel.Material{
		mmlsSlotHazardYellow: makeMat("mininglaser_hazard_yellow", "#e2a418", 0.44, 0.18),
		mmlsSlotDarkSteel:    makeMat("mininglaser_dark_steel", "#2e343c", 0.42, 0.82),
		mmlsSlotBrushedMetal: makeMat("mininglaser_brushed_metal", "#8e98a4", 0.28, 0.90),
		mmlsSlotCopperCoil:   makeMat("mininglaser_copper_coil", "#b86832", 0.30, 0.92),
		mmlsSlotRubberCable:  makeMat("mininglaser_rubber_cable", "#1b1d21", 0.84, 0.04),
		mmlsSlotEmitterGlow:  makeEmissive("mininglaser_emitter_glow", emitterHex, 2.4),
		mmlsSlotBeaconGlow:   makeEmissive("mininglaser_beacon_glow", "#ff3b14", 2.0),
	}
}

type mmlsRNG struct {
	state uint64
}

func mmlsNewRNG(seed int64) *mmlsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmlsRNG{state: s}
}

func (r *mmlsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmlsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mmlsSign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func mmlsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmlsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmlsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmlsCleanZero(v[0]), mmlsCleanZero(v[1]), mmlsCleanZero(v[2])}
}

func mmlsMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mmlsSRGBToLinear(float64(r) / 255.0),
		mmlsSRGBToLinear(float64(g) / 255.0),
		mmlsSRGBToLinear(float64(b) / 255.0),
	}
}

func mmlsSRGBToLinear(c float64) float64 {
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

func mmlsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmininglaser-*.tmp")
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
