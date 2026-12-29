package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mswgDefaultStyle      = "park"
	mswgDefaultWidth      = 3.4
	mswgDefaultHeight     = 2.4
	mswgDefaultSeats      = 2
	mswgDefaultSwingAngle = 0.0

	mswgMinSeats      = 1
	mswgMaxSeats      = 4
	mswgMinSwingAngle = -45.0
	mswgMaxSwingAngle = 45.0
	mswgEps           = 1e-9
)

// MeshSwingOptions configures BuildMeshSwing and WriteMeshSwingGLB for
// procedural playground swing sets, garden porch swings, tire swings,
// seesaws, and playground slides.
type MeshSwingOptions struct {
	// Style selects the playground prop archetype: park, porch, tire, seesaw, or slide.
	Style string
	// Width is the overall frame width along X in meters (> 0).
	Width float64
	// Height is the overall frame height along +Y in meters (> 0).
	Height float64
	// Seats is the number of suspended swing seats on the park style (1..4).
	Seats int
	// SwingAngle poses the swing seat arc or seesaw beam tilt in degrees (-45..45).
	SwingAngle float64
	// FrameColor is an optional #RRGGBB hex override for the primary frame material.
	FrameColor string
	// SeatColor is an optional #RRGGBB hex override for the seat, plank, tire, or chute material.
	SeatColor string
}

// DefaultMeshSwingOptions returns the default procedural swing and playground prop options.
func DefaultMeshSwingOptions() MeshSwingOptions {
	return MeshSwingOptions{
		Style:      mswgDefaultStyle,
		Width:      mswgDefaultWidth,
		Height:     mswgDefaultHeight,
		Seats:      mswgDefaultSeats,
		SwingAngle: mswgDefaultSwingAngle,
	}
}

// MeshSwingStyles returns the supported procedural swing prop style names.
func MeshSwingStyles() []string {
	return []string{"park", "porch", "tire", "seesaw", "slide"}
}

// MeshSwingReport summarizes a BuildMeshSwing or WriteMeshSwingGLB run.
type MeshSwingReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	Seats      int        `json:"seats"`
	SwingAngle float64    `json:"swingAngle"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mswgStyleMatPreset struct {
	frameHex   string
	frameRough float32
	frameMetal float32
	seatHex    string
	seatRough  float32
	seatMetal  float32
	hwHex      string
	hwRough    float32
	hwMetal    float32
}

type mswgNormalizedOpts struct {
	style      string
	width      float64
	height     float64
	seats      int
	swingAngle float64
	frameRGB   [3]float32
	seatRGB    [3]float32
	hwRGB      [3]float32
	preset     mswgStyleMatPreset
}

func mswgStylePreset(style string) mswgStyleMatPreset {
	switch style {
	case "porch":
		return mswgStyleMatPreset{
			frameHex: "#7a4f2f", frameRough: 0.78, frameMetal: 0.0,
			seatHex: "#9c6a3e", seatRough: 0.72, seatMetal: 0.0,
			hwHex: "#4e535a", hwRough: 0.40, hwMetal: 0.82,
		}
	case "tire":
		return mswgStyleMatPreset{
			frameHex: "#6b4c32", frameRough: 0.84, frameMetal: 0.0,
			seatHex: "#232528", seatRough: 0.88, seatMetal: 0.0,
			hwHex: "#b59a6e", hwRough: 0.86, hwMetal: 0.0,
		}
	case "seesaw":
		return mswgStyleMatPreset{
			frameHex: "#2c5d8f", frameRough: 0.40, frameMetal: 0.45,
			seatHex: "#e0a82e", seatRough: 0.58, seatMetal: 0.0,
			hwHex: "#7c848c", hwRough: 0.34, hwMetal: 0.85,
		}
	case "slide":
		return mswgStyleMatPreset{
			frameHex: "#d64531", frameRough: 0.42, frameMetal: 0.35,
			seatHex: "#c4ccd4", seatRough: 0.26, seatMetal: 0.78,
			hwHex: "#929aa2", hwRough: 0.36, hwMetal: 0.82,
		}
	default: // park
		return mswgStyleMatPreset{
			frameHex: "#2e6b4e", frameRough: 0.42, frameMetal: 0.35,
			seatHex: "#d99b26", seatRough: 0.62, seatMetal: 0.0,
			hwHex: "#8e959c", hwRough: 0.34, hwMetal: 0.85,
		}
	}
}

func mswgNormalizeOptions(opts MeshSwingOptions) (mswgNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mswgDefaultStyle
	}
	switch style {
	case "park", "porch", "tire", "seesaw", "slide":
	default:
		return mswgNormalizedOpts{}, fmt.Errorf("gen mesh swing: style must be park, porch, tire, seesaw, or slide, got %q", opts.Style)
	}
	if !mswgIsFinite(opts.Width) || opts.Width <= 0 {
		return mswgNormalizedOpts{}, fmt.Errorf("gen mesh swing: width must be finite and > 0, got %v", opts.Width)
	}
	if !mswgIsFinite(opts.Height) || opts.Height <= 0 {
		return mswgNormalizedOpts{}, fmt.Errorf("gen mesh swing: height must be finite and > 0, got %v", opts.Height)
	}
	seats := opts.Seats
	if seats == 0 {
		seats = mswgDefaultSeats
	}
	if seats < mswgMinSeats || seats > mswgMaxSeats {
		return mswgNormalizedOpts{}, fmt.Errorf("gen mesh swing: seats must be in [%d, %d], got %d", mswgMinSeats, mswgMaxSeats, opts.Seats)
	}
	if !mswgIsFinite(opts.SwingAngle) || opts.SwingAngle < mswgMinSwingAngle || opts.SwingAngle > mswgMaxSwingAngle {
		return mswgNormalizedOpts{}, fmt.Errorf("gen mesh swing: swing-angle must be finite and in [%.0f, %.0f], got %v",
			mswgMinSwingAngle, mswgMaxSwingAngle, opts.SwingAngle)
	}

	preset := mswgStylePreset(style)

	frameHex := strings.TrimSpace(opts.FrameColor)
	if frameHex == "" {
		frameHex = preset.frameHex
	}
	frameRGB, err := mswgParseHexColor(frameHex)
	if err != nil {
		return mswgNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	seatHex := strings.TrimSpace(opts.SeatColor)
	if seatHex == "" {
		seatHex = preset.seatHex
	}
	seatRGB, err := mswgParseHexColor(seatHex)
	if err != nil {
		return mswgNormalizedOpts{}, diag.Usagef("-seat-color: %v", err)
	}

	hwRGB, _ := mswgParseHexColor(preset.hwHex)

	return mswgNormalizedOpts{
		style:      style,
		width:      opts.Width,
		height:     opts.Height,
		seats:      seats,
		swingAngle: opts.SwingAngle,
		frameRGB:   frameRGB,
		seatRGB:    seatRGB,
		hwRGB:      hwRGB,
		preset:     preset,
	}, nil
}

type mswgMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mswgBuffers struct {
	frame    mswgMeshBuf
	seat     mswgMeshBuf
	hardware mswgMeshBuf
}

type mswgVec3 [3]float64

func mswgAdd(a, b mswgVec3) mswgVec3 { return mswgVec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func mswgSub(a, b mswgVec3) mswgVec3 { return mswgVec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func mswgScale(a mswgVec3, s float64) mswgVec3 { return mswgVec3{a[0] * s, a[1] * s, a[2] * s} }

func mswgLerp(a, b mswgVec3, t float64) mswgVec3 {
	return mswgVec3{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func mswgDot(a, b mswgVec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func mswgCross(a, b mswgVec3) mswgVec3 {
	return mswgVec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mswgLen(a mswgVec3) float64 { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }

func mswgNorm(a mswgVec3) mswgVec3 {
	l := mswgLen(a)
	if l <= mswgEps {
		return mswgVec3{0, 1, 0}
	}
	return mswgVec3{a[0] / l, a[1] / l, a[2] / l}
}

// mswgRotAroundX rotates point p around a line parallel to the X axis through pivot by rad.
func mswgRotAroundX(p, pivot mswgVec3, rad float64) mswgVec3 {
	if rad == 0 {
		return p
	}
	c, s := math.Cos(rad), math.Sin(rad)
	dy := p[1] - pivot[1]
	dz := p[2] - pivot[2]
	// Positive rad swings hanging objects (dy < 0) forward toward +Z.
	return mswgVec3{
		p[0],
		pivot[1] + dy*c + dz*s,
		pivot[2] - dy*s + dz*c,
	}
}

// mswgRotVecX rotates a direction vector around X matching mswgRotAroundX.
func mswgRotVecX(v mswgVec3, rad float64) mswgVec3 {
	if rad == 0 {
		return v
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return mswgVec3{
		v[0],
		v[1]*c + v[2]*s,
		-v[1]*s + v[2]*c,
	}
}

// mswgRotAroundZ rotates point p around a line parallel to the Z axis through pivot by rad.
func mswgRotAroundZ(p, pivot mswgVec3, rad float64) mswgVec3 {
	if rad == 0 {
		return p
	}
	c, s := math.Cos(rad), math.Sin(rad)
	dx := p[0] - pivot[0]
	dy := p[1] - pivot[1]
	return mswgVec3{
		pivot[0] + dx*c - dy*s,
		pivot[1] + dx*s + dy*c,
		p[2],
	}
}

// mswgRotVecZ rotates a direction vector around Z matching mswgRotAroundZ.
func mswgRotVecZ(v mswgVec3, rad float64) mswgVec3 {
	if rad == 0 {
		return v
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return mswgVec3{
		v[0]*c - v[1]*s,
		v[0]*s + v[1]*c,
		v[2],
	}
}

func (b *mswgMeshBuf) AddVertex(p, n mswgVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	nu := mswgNorm(n)
	b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nu[0]), Y: float32(nu[1]), Z: float32(nu[2])})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(mswgClamp01(u)), Y: float32(mswgClamp01(v))})
	return idx
}

func (b *mswgMeshBuf) AddQuad(p0, p1, p2, p3, n mswgVec3) {
	i0 := b.AddVertex(p0, n, 0, 0)
	i1 := b.AddVertex(p1, n, 1, 0)
	i2 := b.AddVertex(p2, n, 1, 1)
	i3 := b.AddVertex(p3, n, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

// mswgAddBoxBasis appends a solid box centered at center with full extents size
// aligned to right-handed orthonormal basis (ax, ay, az).
func mswgAddBoxBasis(b *mswgMeshBuf, center, size, ax, ay, az mswgVec3) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= mswgEps || hy <= mswgEps || hz <= mswgEps {
		return
	}
	pt := func(sx, sy, sz float64) mswgVec3 {
		return mswgAdd(center, mswgAdd(mswgAdd(mswgScale(ax, sx*hx), mswgScale(ay, sy*hy)), mswgScale(az, sz*hz)))
	}
	// +X
	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ax)
	// -X
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mswgScale(ax, -1))
	// +Y
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ay)
	// -Y
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mswgScale(ay, -1))
	// +Z
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), az)
	// -Z
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mswgScale(az, -1))
}

func mswgAddBox(b *mswgMeshBuf, center, size mswgVec3) {
	mswgAddBoxBasis(b, center, size, mswgVec3{1, 0, 0}, mswgVec3{0, 1, 0}, mswgVec3{0, 0, 1})
}

// mswgAddBeam appends a rectangular timber or steel beam from p0 to p1 with
// cross-section width (along local U) and thickness (along local V).
func mswgAddBeam(b *mswgMeshBuf, p0, p1 mswgVec3, width, thick float64, refUp mswgVec3) {
	diff := mswgSub(p1, p0)
	length := mswgLen(diff)
	if length <= mswgEps {
		return
	}
	ax := mswgScale(diff, 1.0/length)
	if math.Abs(mswgDot(ax, refUp)) > 0.96 {
		refUp = mswgVec3{0, 0, 1}
		if math.Abs(mswgDot(ax, refUp)) > 0.96 {
			refUp = mswgVec3{1, 0, 0}
		}
	}
	az := mswgNorm(mswgCross(ax, refUp))
	ay := mswgNorm(mswgCross(az, ax))
	center := mswgLerp(p0, p1, 0.5)
	mswgAddBoxBasis(b, center, mswgVec3{length, thick, width}, ax, ay, az)
}

func mswgOrthoFrame(dir mswgVec3) (u, v mswgVec3) {
	ref := mswgVec3{0, 1, 0}
	if math.Abs(mswgDot(dir, ref)) > 0.95 {
		ref = mswgVec3{1, 0, 0}
	}
	u = mswgNorm(mswgCross(ref, dir))
	v = mswgNorm(mswgCross(dir, u))
	return u, v
}

// mswgAddCylinder appends a cylinder or frustum between p0 and p1 with outward normals.
func mswgAddCylinder(b *mswgMeshBuf, p0, p1 mswgVec3, r0, r1 float64, segs int, capped bool) {
	if segs < 3 {
		segs = 3
	}
	diff := mswgSub(p1, p0)
	length := mswgLen(diff)
	if length <= mswgEps || (r0 <= mswgEps && r1 <= mswgEps) {
		return
	}
	dir := mswgScale(diff, 1.0/length)
	u, v := mswgOrthoFrame(dir)
	slope := (r0 - r1) / length

	base := uint32(len(b.positions))
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := uf * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mswgAdd(mswgScale(u, ca), mswgScale(v, sa))
		nrm := mswgNorm(mswgAdd(rad, mswgScale(dir, slope)))
		q0 := mswgAdd(p0, mswgScale(rad, r0))
		q1 := mswgAdd(p1, mswgScale(rad, r1))
		b.AddVertex(q0, nrm, uf, 0)
		b.AddVertex(q1, nrm, uf, 1)
	}
	for i := 0; i < segs; i++ {
		i00 := base + uint32(i*2)
		i01 := i00 + 1
		i10 := i00 + 2
		i11 := i00 + 3
		b.indices = append(b.indices, i00, i10, i11, i00, i11, i01)
	}

	if capped && r0 > mswgEps {
		negDir := mswgScale(dir, -1)
		cIdx := b.AddVertex(p0, negDir, 0.5, 0.5)
		ringStart := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mswgAdd(mswgScale(u, ca), mswgScale(v, sa))
			b.AddVertex(mswgAdd(p0, mswgScale(rad, r0)), negDir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.indices = append(b.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capped && r1 > mswgEps {
		cIdx := b.AddVertex(p1, dir, 0.5, 0.5)
		ringStart := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mswgAdd(mswgScale(u, ca), mswgScale(v, sa))
			b.AddVertex(mswgAdd(p1, mswgScale(rad, r1)), dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.indices = append(b.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// mswgAddTorus appends a torus centered at center in right-handed frame (u, v, n)
// where n is the torus symmetry axis (u x v = n).
func mswgAddTorus(b *mswgMeshBuf, center, u, v, n mswgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	base := uint32(len(b.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		phi := uf * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		rDir := mswgAdd(mswgScale(u, cp), mswgScale(v, sp))
		ringCenter := mswgAdd(center, mswgScale(rDir, majorR))
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			psi := vf * 2.0 * math.Pi
			cs, ss := math.Cos(psi), math.Sin(psi)
			nrm := mswgAdd(mswgScale(rDir, cs), mswgScale(n, ss))
			pos := mswgAdd(ringCenter, mswgScale(nrm, minorR))
			b.AddVertex(pos, nrm, uf, vf)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := base + uint32(i)*stride + uint32(j)
			i10 := base + uint32(i+1)*stride + uint32(j)
			i11 := i10 + 1
			i01 := i00 + 1
			b.indices = append(b.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

// mswgAddChain appends a chain of alternating perpendicular oval links from p0 to p1.
func mswgAddChain(b *mswgMeshBuf, p0, p1 mswgVec3, linkLen, linkW, wireR float64) {
	diff := mswgSub(p1, p0)
	totalLen := mswgLen(diff)
	if totalLen <= mswgEps {
		return
	}
	dir := mswgScale(diff, 1.0/totalLen)
	u, v := mswgOrthoFrame(dir)

	step := linkLen * 0.72
	if step < wireR*3 {
		step = wireR * 3
	}
	count := int(math.Max(2, math.Round(totalLen/step)))
	actualStep := totalLen / float64(count)
	halfL := math.Min(linkLen*0.5, actualStep*0.72)
	halfW := linkW * 0.5

	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		c := mswgLerp(p0, p1, t)
		side := u
		if i%2 == 1 {
			side = v
		}
		a0 := mswgAdd(mswgAdd(c, mswgScale(dir, -halfL)), mswgScale(side, -halfW))
		a1 := mswgAdd(mswgAdd(c, mswgScale(dir, halfL)), mswgScale(side, -halfW))
		b0 := mswgAdd(mswgAdd(c, mswgScale(dir, -halfL)), mswgScale(side, halfW))
		b1 := mswgAdd(mswgAdd(c, mswgScale(dir, halfL)), mswgScale(side, halfW))
		mswgAddCylinder(b, a0, a1, wireR, wireR, 6, true)
		mswgAddCylinder(b, b0, b1, wireR, wireR, 6, true)
		mswgAddCylinder(b, a0, b0, wireR, wireR, 6, true)
		mswgAddCylinder(b, a1, b1, wireR, wireR, 6, true)
	}
}

// BuildMeshSwing constructs a deterministic playground swing, porch swing, tire swing,
// seesaw, or slide model grounded at Y = 0 with three PBR submeshes
// (swing_frame, swing_seat, and swing_hardware).
func BuildMeshSwing(opts MeshSwingOptions) (*scenemodel.Built, MeshSwingReport, error) {
	cfg, err := mswgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSwingReport{}, err
	}

	var bufs mswgBuffers
	switch cfg.style {
	case "park":
		mswgBuildPark(cfg, &bufs)
	case "porch":
		mswgBuildPorch(cfg, &bufs)
	case "tire":
		mswgBuildTire(cfg, &bufs)
	case "seesaw":
		mswgBuildSeesaw(cfg, &bufs)
	case "slide":
		mswgBuildSlide(cfg, &bufs)
	}

	// Ground strictly at Y = 0 across all submeshes.
	minY := math.Inf(1)
	for _, buf := range []*mswgMeshBuf{&bufs.frame, &bufs.seat, &bufs.hardware} {
		for _, p := range buf.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 0 {
		shift := float32(-minY)
		for _, buf := range []*mswgMeshBuf{&bufs.frame, &bufs.seat, &bufs.hardware} {
			for i := range buf.positions {
				buf.positions[i].Y += shift
			}
		}
	}

	matDefs := [3]scenemodel.Material{
		{
			Name:      "swing_frame",
			BaseColor: math3d.Vec4{X: cfg.frameRGB[0], Y: cfg.frameRGB[1], Z: cfg.frameRGB[2], W: 1},
			Roughness: cfg.preset.frameRough,
			Metallic:  cfg.preset.frameMetal,
		},
		{
			Name:      "swing_seat",
			BaseColor: math3d.Vec4{X: cfg.seatRGB[0], Y: cfg.seatRGB[1], Z: cfg.seatRGB[2], W: 1},
			Roughness: cfg.preset.seatRough,
			Metallic:  cfg.preset.seatMetal,
		},
		{
			Name:      "swing_hardware",
			BaseColor: math3d.Vec4{X: cfg.hwRGB[0], Y: cfg.hwRGB[1], Z: cfg.hwRGB[2], W: 1},
			Roughness: cfg.preset.hwRough,
			Metallic:  cfg.preset.hwMetal,
		},
	}

	bufList := [3]*mswgMeshBuf{&bufs.frame, &bufs.seat, &bufs.hardware}
	var parts []scenemodel.Part
	var matNames []string
	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)

	for i, buf := range bufList {
		if len(buf.positions) == 0 || len(buf.indices) == 0 {
			continue
		}
		for _, p := range buf.positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < minB[0] {
				minB[0] = px
			}
			if py < minB[1] {
				minB[1] = py
			}
			if pz < minB[2] {
				minB[2] = pz
			}
			if px > maxB[0] {
				maxB[0] = px
			}
			if py > maxB[1] {
				maxB[1] = py
			}
			if pz > maxB[2] {
				maxB[2] = pz
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: buf.positions,
				Normals:   buf.normals,
				UVs:       buf.uvs,
				Indices:   buf.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   matDefs[i],
		})
		matNames = append(matNames, matDefs[i].Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(buf.indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshSwingReport{}, errors.New("gen mesh swing: generated empty mesh")
	}

	objName := "swing_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(objName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshSwingReport{}, fmt.Errorf("gen mesh swing: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{
			objName: node,
		},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: objName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshSwingReport{
		Style:      cfg.style,
		Width:      mswgCleanZero(cfg.width),
		Height:     mswgCleanZero(cfg.height),
		Seats:      cfg.seats,
		SwingAngle: mswgCleanZero(cfg.swingAngle),
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  [3]float64{mswgCleanZero(minB[0]), mswgCleanZero(minB[1]), mswgCleanZero(minB[2])},
		BoundsMax:  [3]float64{mswgCleanZero(maxB[0]), mswgCleanZero(maxB[1]), mswgCleanZero(maxB[2])},
	}
	return built, rep, nil
}

// WriteMeshSwingGLB generates a procedural swing prop and writes it atomically as a GLB file.
func WriteMeshSwingGLB(outPath string, opts MeshSwingOptions) (MeshSwingReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshSwingReport{}, errors.New("gen mesh swing: output path is required")
	}
	built, rep, err := BuildMeshSwing(opts)
	if err != nil {
		return MeshSwingReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSwingReport{}, fmt.Errorf("gen mesh swing: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSwingReport{}, fmt.Errorf("gen mesh swing: create output directory: %w", err)
	}
	if err := mswgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSwingReport{}, fmt.Errorf("gen mesh swing: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// mswgBuildPark constructs a classic steel-pipe A-frame playground swing set
// with horizontal top crossbar and 1..4 poseable twin-chain seats.
func mswgBuildPark(cfg mswgNormalizedOpts, bufs *mswgBuffers) {
	w := cfg.width
	h := cfg.height
	pipeR := mswgClamp(h*0.019, 0.024, 0.065)
	barR := pipeR * 1.15
	topY := h - barR
	spreadZ := h * 0.64
	hz := spreadZ * 0.5
	xBase := w * 0.47
	xTop := w * 0.43
	padH := pipeR * 0.55
	padR := pipeR * 2.1

	// Top horizontal crossbar.
	mswgAddCylinder(&bufs.frame, mswgVec3{-w * 0.5, topY, 0}, mswgVec3{w * 0.5, topY, 0}, barR, barR, 14, true)
	// End caps on crossbar.
	mswgAddCylinder(&bufs.hardware, mswgVec3{-w*0.5 - 0.01, topY, 0}, mswgVec3{-w*0.5 + 0.03, topY, 0}, barR*1.12, barR*1.12, 12, true)
	mswgAddCylinder(&bufs.hardware, mswgVec3{w*0.5 - 0.03, topY, 0}, mswgVec3{w*0.5 + 0.01, topY, 0}, barR*1.12, barR*1.12, 12, true)

	// Left and right A-frame leg assemblies.
	for _, sign := range []float64{-1, 1} {
		xb := sign * xBase
		xt := sign * xTop
		pTop := mswgVec3{xt, topY, 0}
		pFront := mswgVec3{xb, padH, hz}
		pRear := mswgVec3{xb, padH, -hz}

		mswgAddCylinder(&bufs.frame, pFront, pTop, pipeR, pipeR, 12, true)
		mswgAddCylinder(&bufs.frame, pRear, pTop, pipeR, pipeR, 12, true)

		// Ground anchor base plates.
		mswgAddCylinder(&bufs.hardware, mswgVec3{xb, 0, hz}, mswgVec3{xb, padH, hz}, padR, padR*0.92, 12, true)
		mswgAddCylinder(&bufs.hardware, mswgVec3{xb, 0, -hz}, mswgVec3{xb, padH, -hz}, padR, padR*0.92, 12, true)

		// Mid-height horizontal side brace.
		braceT := 0.42
		bFront := mswgLerp(pFront, pTop, braceT)
		bRear := mswgLerp(pRear, pTop, braceT)
		mswgAddCylinder(&bufs.frame, bFront, bRear, pipeR*0.8, pipeR*0.8, 10, true)

		// Apex A-frame gusset collar on the top crossbar.
		mswgAddCylinder(&bufs.hardware, mswgVec3{xt - barR*1.5, topY, 0}, mswgVec3{xt + barR*1.5, topY, 0}, barR*1.28, barR*1.28, 12, true)
	}

	// Suspended seats.
	clearSpan := xTop * 2.0 * 0.84
	seatW := math.Min(0.46, clearSpan/(float64(cfg.seats)*1.42))
	if seatW < 0.24 {
		seatW = 0.24
	}
	seatD := mswgClamp(seatW*0.42, 0.14, 0.22)
	seatThick := 0.032
	hangLen := topY * 0.74
	rad := cfg.swingAngle * math.Pi / 180.0

	for i := 0; i < cfg.seats; i++ {
		frac := (float64(i) + 0.5) / float64(cfg.seats)
		seatX := -clearSpan*0.5 + frac*clearSpan
		pivot := mswgVec3{seatX, topY, 0}

		// Local axes of the swung seat.
		ax := mswgVec3{1, 0, 0}
		ay := mswgRotVecX(mswgVec3{0, 1, 0}, rad)
		az := mswgRotVecX(mswgVec3{0, 0, 1}, rad)
		seatCenter := mswgRotAroundX(mswgVec3{seatX, topY - hangLen, 0}, pivot, rad)

		// Contoured 3-segment sling seat: flat middle + slightly upturned side cheeks.
		mswgAddBoxBasis(&bufs.seat, seatCenter, mswgVec3{seatW * 0.72, seatThick, seatD}, ax, ay, az)
		for _, s := range []float64{-1, 1} {
			cheekLocal := mswgVec3{seatX + s*seatW*0.41, topY - hangLen + seatThick*0.45, 0}
			cheekPos := mswgRotAroundX(cheekLocal, pivot, rad)
			// Tilt cheek slightly upward along X.
			ca, sa := math.Cos(s*0.24), math.Sin(s*0.24)
			cAx := mswgAdd(mswgScale(ax, ca), mswgScale(ay, sa))
			cAy := mswgAdd(mswgScale(ax, -sa), mswgScale(ay, ca))
			mswgAddBoxBasis(&bufs.seat, cheekPos, mswgVec3{seatW * 0.20, seatThick * 0.9, seatD * 0.96}, cAx, cAy, az)
		}

		// Twin hanging chains + top hanger collars + seat clevis brackets.
		chainDX := seatW * 0.44
		for _, s := range []float64{-1, 1} {
			cx := seatX + s*chainDX
			topAnchor := mswgVec3{cx, topY - barR*1.15, 0}
			botAnchor := mswgRotAroundX(mswgVec3{cx, topY - hangLen + seatThick*0.85, 0}, pivot, rad)

			// Crossbar hanger collar + eye lug.
			mswgAddCylinder(&bufs.hardware, mswgVec3{cx - 0.025, topY, 0}, mswgVec3{cx + 0.025, topY, 0}, barR*1.25, barR*1.25, 10, true)
			mswgAddCylinder(&bufs.hardware, mswgVec3{cx, topY - barR*0.6, 0}, topAnchor, 0.012, 0.012, 8, true)

			// Chain links.
			mswgAddChain(&bufs.hardware, topAnchor, botAnchor, 0.065, 0.028, 0.006)

			// Seat triangular clevis bracket.
			mswgAddBoxBasis(&bufs.hardware, botAnchor, mswgVec3{0.024, 0.036, seatD * 0.65}, ax, ay, az)
		}
	}
}

// mswgBuildPorch constructs a cozy wooden A-frame garden pergola bench swing
// with overhead rafters, slatted wooden backrest bench, and hanging chains.
func mswgBuildPorch(cfg mswgNormalizedOpts, bufs *mswgBuffers) {
	w := cfg.width
	h := cfg.height
	postW := mswgClamp(h*0.042, 0.065, 0.13)
	spreadZ := h * 0.62
	hz := spreadZ * 0.5
	xFrame := w * 0.42
	ridgeY := h - postW*1.65
	skidH := postW * 0.85

	// Left and right timber A-frame trestles.
	for _, sign := range []float64{-1, 1} {
		xf := sign * xFrame
		// Ground timber skid connecting front & rear feet.
		mswgAddBox(&bufs.frame, mswgVec3{xf, skidH * 0.5, 0}, mswgVec3{postW * 1.15, skidH, spreadZ + postW*1.4})

		pFront := mswgVec3{xf, skidH * 0.7, hz}
		pRear := mswgVec3{xf, skidH * 0.7, -hz}
		pApex := mswgVec3{xf, ridgeY, 0}
		mswgAddBeam(&bufs.frame, pFront, pApex, postW, postW, mswgVec3{1, 0, 0})
		mswgAddBeam(&bufs.frame, pRear, pApex, postW, postW, mswgVec3{1, 0, 0})

		// Lower and upper horizontal side cross-braces.
		for _, t := range []float64{0.34, 0.74} {
			b0 := mswgLerp(pFront, pApex, t)
			b1 := mswgLerp(pRear, pApex, t)
			mswgAddBeam(&bufs.frame, b0, b1, postW*0.78, postW*0.78, mswgVec3{0, 1, 0})
		}

		// Angled knee brace supporting the overhead ridge beam.
		k0 := mswgVec3{xf, ridgeY - h*0.18, 0}
		k1 := mswgVec3{xf - sign*w*0.11, ridgeY - postW*0.35, 0}
		mswgAddBeam(&bufs.frame, k0, k1, postW*0.72, postW*0.72, mswgVec3{0, 0, 1})

		// Iron pergola gusset plates at apex.
		mswgAddBox(&bufs.hardware, mswgVec3{xf, ridgeY, 0}, mswgVec3{postW * 1.32, postW * 1.25, postW * 1.32})
	}

	// Main overhead timber ridge beam.
	mswgAddBox(&bufs.frame, mswgVec3{0, ridgeY, 0}, mswgVec3{w, postW * 1.25, postW * 1.15})

	// Pergola overhead rafters running along Z + longitudinal purlins.
	rafterCount := 7
	rafterLen := spreadZ * 0.78
	rafterY := ridgeY + postW*0.95
	for i := 0; i < rafterCount; i++ {
		rx := -w*0.46 + (w*0.92)*float64(i)/float64(rafterCount-1)
		mswgAddBox(&bufs.frame, mswgVec3{rx, rafterY, 0}, mswgVec3{postW * 0.52, postW * 0.72, rafterLen})
	}
	purlinY := rafterY + postW*0.52
	for _, pz := range []float64{-rafterLen * 0.36, rafterLen * 0.36} {
		mswgAddBox(&bufs.frame, mswgVec3{0, purlinY, pz}, mswgVec3{w * 0.96, postW * 0.36, postW * 0.45})
	}

	// Hanging slatted wooden garden bench.
	benchW := w * 0.56
	seatD := mswgClamp(h*0.20, 0.38, 0.56)
	backH := mswgClamp(h*0.21, 0.40, 0.58)
	hangLen := ridgeY * 0.72
	rad := cfg.swingAngle * math.Pi / 180.0
	pivot := mswgVec3{0, ridgeY, 0}

	ax := mswgVec3{1, 0, 0}
	ay := mswgRotVecX(mswgVec3{0, 1, 0}, rad)
	az := mswgRotVecX(mswgVec3{0, 0, 1}, rad)
	rotPt := func(x, y, z float64) mswgVec3 {
		return mswgRotAroundX(mswgVec3{x, y, z}, pivot, rad)
	}

	seatY := ridgeY - hangLen
	slatThick := 0.024

	// Seat under-rails (left, center, right).
	for _, rx := range []float64{-benchW * 0.46, 0, benchW * 0.46} {
		mswgAddBoxBasis(&bufs.seat, rotPt(rx, seatY-0.028, 0), mswgVec3{0.048, 0.045, seatD * 0.96}, ax, ay, az)
	}

	// 6 seat slats along X.
	seatSlats := 6
	slatD := (seatD * 0.86) / float64(seatSlats)
	for i := 0; i < seatSlats; i++ {
		sz := -seatD*0.44 + seatD*0.88*float64(i)/float64(seatSlats-1)
		mswgAddBoxBasis(&bufs.seat, rotPt(0, seatY, sz), mswgVec3{benchW, slatThick, slatD}, ax, ay, az)
	}

	// Reclined backrest (tilted 14 degrees backward toward -Z).
	backTilt := 14.0 * math.Pi / 180.0
	bAy := mswgRotVecX(mswgVec3{0, math.Cos(backTilt), -math.Sin(backTilt)}, rad)
	bAz := mswgRotVecX(mswgVec3{0, math.Sin(backTilt), math.Cos(backTilt)}, rad)
	backBaseZ := -seatD * 0.45

	// Backrest side & center stiles.
	for _, rx := range []float64{-benchW * 0.46, 0, benchW * 0.46} {
		cLocal := mswgVec3{rx, seatY + backH*0.5*math.Cos(backTilt), backBaseZ - backH*0.5*math.Sin(backTilt)}
		mswgAddBoxBasis(&bufs.seat, mswgRotAroundX(cLocal, pivot, rad), mswgVec3{0.046, backH, 0.036}, ax, bAy, bAz)
	}
	// 5 horizontal backrest slats.
	backSlats := 5
	for i := 0; i < backSlats; i++ {
		frac := 0.16 + 0.78*float64(i)/float64(backSlats-1)
		d := backH * frac
		cLocal := mswgVec3{0, seatY + d*math.Cos(backTilt), backBaseZ - d*math.Sin(backTilt) + 0.022}
		mswgAddBoxBasis(&bufs.seat, mswgRotAroundX(cLocal, pivot, rad), mswgVec3{benchW, backH * 0.12, slatThick}, ax, bAy, bAz)
	}

	// Armrests and front arm support posts on both ends.
	armH := backH * 0.44
	for _, s := range []float64{-1, 1} {
		ex := s * (benchW*0.5 - 0.028)
		mswgAddBoxBasis(&bufs.seat, rotPt(ex, seatY+armH, 0.02), mswgVec3{0.056, 0.034, seatD * 0.98}, ax, ay, az)
		mswgAddBoxBasis(&bufs.seat, rotPt(ex, seatY+armH*0.5, seatD*0.42), mswgVec3{0.044, armH, 0.044}, ax, ay, az)

		// Y-bridle hanging wrought-iron chains from ridge beam to bench armrests.
		topEye := mswgVec3{ex, ridgeY - postW*0.68, 0}
		splitPt := rotPt(ex, seatY+armH+hangLen*0.36, 0)
		frontAttach := rotPt(ex, seatY+armH+0.02, seatD*0.40)
		rearAttach := rotPt(ex, seatY+backH*0.72, backBaseZ-backH*0.72*math.Sin(backTilt))

		mswgAddCylinder(&bufs.hardware, mswgVec3{ex, ridgeY - postW*0.3, 0}, topEye, 0.015, 0.015, 8, true)
		mswgAddChain(&bufs.hardware, topEye, splitPt, 0.068, 0.030, 0.0065)
		mswgAddChain(&bufs.hardware, splitPt, frontAttach, 0.062, 0.026, 0.0055)
		mswgAddChain(&bufs.hardware, splitPt, rearAttach, 0.062, 0.026, 0.0055)
		mswgAddTorus(&bufs.hardware, splitPt, ax, ay, az, 0.022, 0.006, 12, 6)
	}
}

// mswgBuildTire constructs a rustic timber A-frame holding a single suspended
// toroidal rubber tire swing on a rope.
func mswgBuildTire(cfg mswgNormalizedOpts, bufs *mswgBuffers) {
	w := cfg.width
	h := cfg.height
	logR := mswgClamp(h*0.034, 0.05, 0.11)
	ridgeY := h * 0.87
	spreadZ := h * 0.65
	hz := spreadZ * 0.5
	xBase := w * 0.45
	xApex := w * 0.41

	// Left and right rustic crossed-log A-frames.
	for _, sign := range []float64{-1, 1} {
		xb := sign * xBase
		xt := sign * xApex
		// Logs extend slightly above the ridge crutch for an authentic rustic X-apex.
		pF0 := mswgVec3{xb, 0, hz}
		pF1 := mswgVec3{xt, h, -hz * 0.16}
		pR0 := mswgVec3{xb, 0, -hz}
		pR1 := mswgVec3{xt, h, hz * 0.16}

		mswgAddCylinder(&bufs.frame, pF0, pF1, logR*1.12, logR*0.86, 12, true)
		mswgAddCylinder(&bufs.frame, pR0, pR1, logR*1.12, logR*0.86, 12, true)

		// Side horizontal brace log.
		b0 := mswgLerp(pF0, pF1, 0.38)
		b1 := mswgLerp(pR0, pR1, 0.38)
		mswgAddCylinder(&bufs.frame, b0, b1, logR*0.72, logR*0.72, 10, true)

		// Rope lashing collar at the A-frame crossing.
		mswgAddCylinder(&bufs.hardware, mswgVec3{xt - logR*1.2, ridgeY, 0}, mswgVec3{xt + logR*1.2, ridgeY, 0}, logR*1.22, logR*1.22, 12, true)
	}

	// Top horizontal timber ridge log.
	mswgAddCylinder(&bufs.frame, mswgVec3{-w * 0.5, ridgeY, 0}, mswgVec3{w * 0.5, ridgeY, 0}, logR*1.08, logR*1.08, 14, true)

	// Suspended tire & rope pivoted around (0, ridgeY, 0).
	pivot := mswgVec3{0, ridgeY, 0}
	rad := cfg.swingAngle * math.Pi / 180.0

	tireMajorR := math.Min(h*0.145, w*0.125)
	if tireMajorR < 0.18 {
		tireMajorR = 0.18
	}
	tireMinorR := tireMajorR * 0.36
	ropeLen := ridgeY*0.76 - tireMajorR*2.0
	if ropeLen < h*0.22 {
		ropeLen = h * 0.22
	}
	ropeR := mswgClamp(logR*0.24, 0.014, 0.030)

	// Rope wrap around top ridge beam.
	mswgAddCylinder(&bufs.hardware, mswgVec3{-ropeR * 3.2, ridgeY, 0}, mswgVec3{ropeR * 3.2, ridgeY, 0}, logR*1.22, logR*1.22, 12, true)

	ropeTop := mswgVec3{0, ridgeY - logR*0.9, 0}
	ropeBot := mswgRotAroundX(mswgVec3{0, ridgeY - ropeLen, 0}, pivot, rad)
	mswgAddCylinder(&bufs.hardware, ropeTop, ropeBot, ropeR, ropeR, 10, true)

	// Hitch knot at top of tire.
	tireCenter := mswgRotAroundX(mswgVec3{0, ridgeY - ropeLen - tireMajorR, 0}, pivot, rad)
	ax := mswgVec3{1, 0, 0}
	ay := mswgRotVecX(mswgVec3{0, 1, 0}, rad)
	az := mswgRotVecX(mswgVec3{0, 0, 1}, rad)

	mswgAddTorus(&bufs.hardware, ropeBot, az, ay, mswgScale(ax, -1), tireMinorR*1.12, ropeR*1.15, 14, 8)

	// Toroidal rubber tire (vertical orientation, hole facing +-Z).
	mswgAddTorus(&bufs.seat, tireCenter, ax, ay, az, tireMajorR, tireMinorR, 28, 16)

	// Molded rubber tread lugs around the outer tire circumference.
	treadCount := 18
	lugW := tireMinorR * 1.45
	lugH := tireMinorR * 0.18
	lugL := (2.0 * math.Pi * (tireMajorR + tireMinorR)) / float64(treadCount) * 0.45
	for i := 0; i < treadCount; i++ {
		ang := float64(i) / float64(treadCount) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rDir := mswgAdd(mswgScale(ax, ca), mswgScale(ay, sa))
		tDir := mswgAdd(mswgScale(ax, -sa), mswgScale(ay, ca))
		pos := mswgAdd(tireCenter, mswgScale(rDir, tireMajorR+tireMinorR*0.94))
		// Right-handed frame (tDir, rDir, az): tDir x rDir = -az -> use (-tDir, rDir, az).
		mswgAddBoxBasis(&bufs.seat, pos, mswgVec3{lugL, lugH, lugW}, mswgScale(tDir, -1), rDir, az)
	}
}

// mswgBuildSeesaw constructs a classic playground teeter-totter seesaw with
// central steel fulcrum pivot, painted timber plank beam, dual grip handles,
// and poseable tilt via SwingAngle.
func mswgBuildSeesaw(cfg mswgNormalizedOpts, bufs *mswgBuffers) {
	w := cfg.width
	h := cfg.height
	halfL := w * 0.48
	// Fulcrum height scales naturally for playground proportions even with default 2.4m height.
	fulcrumH := math.Min(h*0.32, w*0.22)
	if fulcrumH < 0.36 {
		fulcrumH = math.Min(h*0.75, 0.36)
	}
	pipeR := mswgClamp(fulcrumH*0.045, 0.022, 0.05)
	spreadZ := mswgClamp(fulcrumH*0.85, 0.44, 0.90)
	hz := spreadZ * 0.5
	spreadX := mswgClamp(fulcrumH*0.48, 0.24, 0.52)
	hx := spreadX * 0.5
	padH := pipeR * 0.55

	// Central steel A-frame fulcrum stand.
	for _, sz := range []float64{-1, 1} {
		pTop := mswgVec3{0, fulcrumH, sz * 0.16}
		pLeft := mswgVec3{-hx, padH, sz * hz}
		pRight := mswgVec3{hx, padH, sz * hz}
		mswgAddCylinder(&bufs.frame, pLeft, pTop, pipeR, pipeR, 10, true)
		mswgAddCylinder(&bufs.frame, pRight, pTop, pipeR, pipeR, 10, true)
		// Foot pads.
		mswgAddCylinder(&bufs.hardware, mswgVec3{-hx, 0, sz * hz}, mswgVec3{-hx, padH, sz * hz}, pipeR*2.0, pipeR*1.85, 10, true)
		mswgAddCylinder(&bufs.hardware, mswgVec3{hx, 0, sz * hz}, mswgVec3{hx, padH, sz * hz}, pipeR*2.0, pipeR*1.85, 10, true)
		// Mid crossbar between legs.
		mswgAddCylinder(&bufs.frame, mswgLerp(pLeft, pTop, 0.45), mswgLerp(pRight, pTop, 0.45), pipeR*0.75, pipeR*0.75, 8, true)
	}
	// Longitudinal tie bar connecting front & back fulcrum frames.
	mswgAddCylinder(&bufs.frame, mswgVec3{0, fulcrumH * 0.48, -hz * 0.6}, mswgVec3{0, fulcrumH * 0.48, hz * 0.6}, pipeR*0.8, pipeR*0.8, 8, true)

	// Pivot axle & bearing collars at (0, fulcrumH, 0).
	mswgAddCylinder(&bufs.hardware, mswgVec3{0, fulcrumH, -0.22}, mswgVec3{0, fulcrumH, 0.22}, pipeR*1.15, pipeR*1.15, 14, true)
	for _, sz := range []float64{-0.16, 0.16} {
		mswgAddCylinder(&bufs.hardware, mswgVec3{0, fulcrumH, sz - 0.028}, mswgVec3{0, fulcrumH, sz + 0.028}, pipeR*1.55, pipeR*1.55, 12, true)
	}

	// Compute physically grounded tilt angle so the low end does not pierce Y = 0.
	beamThick := mswgClamp(w*0.022, 0.055, 0.095)
	beamW := mswgClamp(w*0.075, 0.20, 0.30)
	bumperH := 0.07
	clearance := fulcrumH - (beamThick*0.5 + bumperH + 0.02)
	maxSin := clearance / halfL
	maxRad := math.Pi / 4.0
	if maxSin < 0.05 {
		maxSin = 0.05
	}
	if maxSin < 1.0 {
		maxRad = math.Asin(maxSin)
	}
	tiltRad := mswgClamp(cfg.swingAngle*math.Pi/180.0, -maxRad, maxRad)

	pivot := mswgVec3{0, fulcrumH, 0}
	ax := mswgRotVecZ(mswgVec3{1, 0, 0}, tiltRad)
	ay := mswgRotVecZ(mswgVec3{0, 1, 0}, tiltRad)
	az := mswgVec3{0, 0, 1}
	rotPt := func(x, y, z float64) mswgVec3 {
		return mswgRotAroundZ(mswgVec3{x, y, z}, pivot, tiltRad)
	}

	// Main painted timber plank beam.
	beamY := fulcrumH + beamThick*0.65
	mswgAddBoxBasis(&bufs.seat, rotPt(0, beamY, 0), mswgVec3{halfL * 2.0, beamThick, beamW}, ax, ay, az)

	// Center steel U-bracket saddle clamping beam to pivot axle.
	mswgAddBoxBasis(&bufs.hardware, rotPt(0, beamY-beamThick*0.45, 0), mswgVec3{0.26, beamThick * 0.65, beamW * 1.12}, ax, ay, az)

	// End seat pads, underside rubber shock bumpers, and U-shaped steel grip handles.
	handleR := mswgClamp(pipeR*0.52, 0.012, 0.022)
	handleH := mswgClamp(fulcrumH*0.28, 0.16, 0.26)
	handleW := beamW * 0.84
	for _, sx := range []float64{-1, 1} {
		seatX := sx * (halfL - beamW*0.62)
		// Slightly raised contoured end seat cushion.
		mswgAddBoxBasis(&bufs.seat, rotPt(seatX, beamY+beamThick*0.62, 0), mswgVec3{beamW * 1.05, beamThick * 0.36, beamW * 1.08}, ax, ay, az)

		// Underside rubber ground-impact bumper.
		bTop := rotPt(seatX, beamY-beamThick*0.5, 0)
		bBot := rotPt(seatX, beamY-beamThick*0.5-bumperH, 0)
		mswgAddCylinder(&bufs.hardware, bTop, bBot, beamW*0.32, beamW*0.24, 10, true)

		// Dual-post U-shaped grip handle in front of the seat.
		hxPos := sx * (halfL - beamW*1.55)
		mswgAddBoxBasis(&bufs.hardware, rotPt(hxPos, beamY+beamThick*0.55, 0), mswgVec3{0.07, 0.018, handleW + 0.05}, ax, ay, az)
		pL0 := rotPt(hxPos, beamY+beamThick*0.5, -handleW*0.5)
		pL1 := rotPt(hxPos, beamY+beamThick*0.5+handleH, -handleW*0.5)
		pR0 := rotPt(hxPos, beamY+beamThick*0.5, handleW*0.5)
		pR1 := rotPt(hxPos, beamY+beamThick*0.5+handleH, handleW*0.5)
		mswgAddCylinder(&bufs.frame, pL0, pL1, handleR, handleR, 8, true)
		mswgAddCylinder(&bufs.frame, pR0, pR1, handleR, handleR, 8, true)
		mswgAddCylinder(&bufs.frame, pL1, pR1, handleR*1.12, handleR*1.12, 10, true)
	}
}

// mswgBuildSlide constructs a classic park playground chute slide with rear
// climbing ladder, safety handrails, top landing platform, and S-curved U-channel chute.
func mswgBuildSlide(cfg mswgNormalizedOpts, bufs *mswgBuffers) {
	w := cfg.width
	h := cfg.height
	platformH := h * 0.74
	chuteW := mswgClamp(w*0.18, 0.44, 0.82)
	halfW := chuteW * 0.5
	pipeR := mswgClamp(h*0.016, 0.020, 0.048)
	padH := pipeR * 0.5

	// Key X coordinates along the slide length [-w*0.5, +w*0.5].
	ladderBotX := -w * 0.48
	platStartX := -w * 0.24
	platEndX := -w * 0.04
	chuteEndX := w * 0.48
	chuteExitY := math.Min(0.26, platformH*0.22)

	// Rear climbing ladder stringers & ground pads.
	for _, sz := range []float64{-1, 1} {
		z := sz * halfW
		pBot := mswgVec3{ladderBotX, padH, z}
		pTop := mswgVec3{platStartX, platformH, z}
		mswgAddCylinder(&bufs.frame, pBot, pTop, pipeR, pipeR, 10, true)
		mswgAddCylinder(&bufs.hardware, mswgVec3{ladderBotX, 0, z}, mswgVec3{ladderBotX, padH, z}, pipeR*2.0, pipeR*1.85, 10, true)

		// Ladder handrails running parallel above stringers into top guardrails.
		railBot := mswgVec3{ladderBotX + 0.04, platformH * 0.24, z}
		railKnee := mswgVec3{platStartX, h, z}
		railEnd := mswgVec3{platEndX + 0.04, h, z}
		railDrop := mswgVec3{platEndX + 0.04, platformH, z}
		mswgAddCylinder(&bufs.frame, railBot, railKnee, pipeR*0.82, pipeR*0.82, 10, true)
		mswgAddCylinder(&bufs.frame, railKnee, railEnd, pipeR*0.82, pipeR*0.82, 10, true)
		mswgAddCylinder(&bufs.frame, railEnd, railDrop, pipeR*0.82, pipeR*0.82, 10, true)
		mswgAddCylinder(&bufs.frame, pTop, railKnee, pipeR*0.82, pipeR*0.82, 10, true)
		mswgAddCylinder(&bufs.frame, mswgLerp(pBot, pTop, 0.25), railBot, pipeR*0.75, pipeR*0.75, 8, true)

		// Platform vertical support posts.
		postX := platEndX - 0.04
		mswgAddCylinder(&bufs.frame, mswgVec3{postX, padH, z}, mswgVec3{postX, platformH, z}, pipeR*1.05, pipeR*1.05, 10, true)
		mswgAddCylinder(&bufs.hardware, mswgVec3{postX, 0, z}, mswgVec3{postX, padH, z}, pipeR*2.0, pipeR*1.85, 10, true)
	}

	// Overhead safety bar across chute entrance + support cross-brace.
	mswgAddCylinder(&bufs.frame, mswgVec3{platEndX + 0.04, h, -halfW}, mswgVec3{platEndX + 0.04, h, halfW}, pipeR*0.82, pipeR*0.82, 10, true)
	mswgAddCylinder(&bufs.frame, mswgVec3{platEndX - 0.04, platformH * 0.45, -halfW}, mswgVec3{platEndX - 0.04, platformH * 0.45, halfW}, pipeR*0.78, pipeR*0.78, 8, true)

	// Ladder treads / rungs.
	rungCount := int(mswgClamp(math.Round(platformH/0.28), 4, 10))
	for i := 1; i <= rungCount; i++ {
		t := float64(i) / float64(rungCount+1)
		rx := ladderBotX + (platStartX-ladderBotX)*t
		ry := padH + (platformH-padH)*t
		mswgAddBox(&bufs.hardware, mswgVec3{rx, ry, 0}, mswgVec3{0.08, 0.024, chuteW * 0.96})
	}

	// Top landing platform deck & frame.
	platLen := platEndX - platStartX
	platMidX := (platStartX + platEndX) * 0.5
	mswgAddBox(&bufs.hardware, mswgVec3{platMidX, platformH, 0}, mswgVec3{platLen + 0.04, 0.045, chuteW * 1.02})
	mswgAddBox(&bufs.frame, mswgVec3{platMidX, platformH - 0.04, 0}, mswgVec3{platLen, 0.04, chuteW * 0.98})

	// Curved S-profile chute with raised side walls (solid U-channel extrusion).
	chuteSteps := 20
	chuteLen := chuteEndX - platEndX
	wallH := mswgClamp(chuteW*0.24, 0.11, 0.20)
	wallT := 0.032

	// Sample centerline curve: smooth cosine S-curve with gentle flat runout at bottom.
	chutePos := func(t float64) (x, y float64) {
		x = platEndX + chuteLen*t
		// Smooth cubic/cosine blend from platformH to chuteExitY with zero slope at both ends.
		s := 0.5 * (1.0 - math.Cos(math.Pi*t))
		// Slight ease-out so the lower runout levels smoothly.
		s = math.Pow(s, 0.88)
		y = platformH + (chuteExitY-platformH)*s
		return x, y
	}

	// Cross-section polygon in (s, u) coordinates where s is +Z and u is local bed-up.
	// Ordered CCW in (s, u) so edges have exact outward normals.
	hwOut := halfW + wallT*0.5
	hwIn := halfW - wallT*0.5
	prof := [][2]float64{
		{-hwOut, -wallT}, // 0: bottom-left outer
		{hwOut, -wallT},  // 1: bottom-right outer
		{hwOut, wallH},   // 2: top-right outer lip
		{hwIn, wallH},    // 3: top-right inner lip
		{hwIn, 0},        // 4: inner bed right
		{-hwIn, 0},       // 5: inner bed left
		{-hwIn, wallH},   // 6: top-left inner lip
		{-hwOut, wallH},  // 7: top-left outer lip
	}

	rings := make([][]mswgVec3, chuteSteps+1)
	for i := 0; i <= chuteSteps; i++ {
		t := float64(i) / float64(chuteSteps)
		x, y := chutePos(t)
		// Finite-difference tangent along chute.
		dt := 0.002
		t0 := math.Max(0, t-dt)
		t1 := math.Min(1, t+dt)
		x0, y0 := chutePos(t0)
		x1, y1 := chutePos(t1)
		tang := mswgNorm(mswgVec3{x1 - x0, y1 - y0, 0})
		sVec := mswgVec3{0, 0, 1}
		uVec := mswgNorm(mswgCross(sVec, tang)) // points upward from bed

		ring := make([]mswgVec3, len(prof))
		for k, pt := range prof {
			ring[k] = mswgAdd(mswgVec3{x, y, 0}, mswgAdd(mswgScale(sVec, pt[0]), mswgScale(uVec, pt[1])))
		}
		rings[i] = ring
	}

	// Emit side quads along the extrusion with per-face outward normals.
	nProf := len(prof)
	for i := 0; i < chuteSteps; i++ {
		v0 := float64(i) / float64(chuteSteps)
		v1 := float64(i+1) / float64(chuteSteps)
		for k := 0; k < nProf; k++ {
			kn := (k + 1) % nProf
			u0 := float64(k) / float64(nProf)
			u1 := float64(k+1) / float64(nProf)
			p00 := rings[i][k]
			p10 := rings[i][kn]
			p11 := rings[i+1][kn]
			p01 := rings[i+1][k]
			// Since prof is CCW in (s, u) and s x u = -tang,
			// (p01 - p00) x (p10 - p00) points outward.
			nrm := mswgNorm(mswgCross(mswgSub(p01, p00), mswgSub(p10, p00)))
			i0 := bufs.seat.AddVertex(p00, nrm, u0, v0)
			i1 := bufs.seat.AddVertex(p01, nrm, u0, v1)
			i2 := bufs.seat.AddVertex(p11, nrm, u1, v1)
			i3 := bufs.seat.AddVertex(p10, nrm, u1, v0)
			bufs.seat.indices = append(bufs.seat.indices, i0, i1, i2, i0, i2, i3)
		}
	}

	// End caps at top (t=0) and bottom exit (t=1) of the chute cross-section.
	// Decompose the U-channel into 3 clean quads: bottom bar + left wall + right wall.
	emitCap := func(ring []mswgVec3, flip bool) {
		quads := [3][4]int{
			{0, 1, 4, 5}, // bed thickness
			{0, 5, 6, 7}, // left wall
			{1, 2, 3, 4}, // right wall
		}
		for _, q := range quads {
			a, b, c, d := ring[q[0]], ring[q[1]], ring[q[2]], ring[q[3]]
			if flip {
				b, d = d, b
			}
			nrm := mswgNorm(mswgCross(mswgSub(b, a), mswgSub(c, a)))
			bufs.seat.AddQuad(a, b, c, d, nrm)
		}
	}
	emitCap(rings[0], false)
	emitCap(rings[chuteSteps], true)

	// Chute exit underside support legs grounded at Y = 0.
	exitSupX := chuteEndX - chuteLen*0.08
	_, exitSupY := chutePos(0.92)
	for _, sz := range []float64{-1, 1} {
		z := sz * (halfW * 0.78)
		mswgAddCylinder(&bufs.frame, mswgVec3{exitSupX, padH, z}, mswgVec3{exitSupX, exitSupY - wallT*0.5, z}, pipeR*0.9, pipeR*0.9, 10, true)
		mswgAddCylinder(&bufs.hardware, mswgVec3{exitSupX, 0, z}, mswgVec3{exitSupX, padH, z}, pipeR*1.85, pipeR*1.7, 10, true)
	}
	mswgAddCylinder(&bufs.frame, mswgVec3{exitSupX, exitSupY - wallT*0.9, -halfW * 0.85}, mswgVec3{exitSupX, exitSupY - wallT*0.9, halfW * 0.85}, pipeR*0.85, pipeR*0.85, 8, true)
}

func mswgParseHexColor(s string) ([3]float32, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mswgSRGBToLinear(r)),
		float32(mswgSRGBToLinear(g)),
		float32(mswgSRGBToLinear(b)),
	}, nil
}

func mswgSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mswgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mswgClamp01(v float64) float64 {
	return mswgClamp(v, 0, 1)
}

func mswgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mswgCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mswgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshswing-*.tmp")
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
