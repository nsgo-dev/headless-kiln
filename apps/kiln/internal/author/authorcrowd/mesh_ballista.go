package authorcrowd

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Ballista style names accepted by MeshBallistaOptions.Style.
const (
	MeshBallistaStyleSiege    = "siege"
	MeshBallistaStyleScorpion = "scorpion"
	MeshBallistaStyleRampart  = "rampart"
	MeshBallistaStyleHarpoon  = "harpoon"
	MeshBallistaStyleElven    = "elven"
)

const (
	mblsDefaultStyle      = MeshBallistaStyleSiege
	mblsDefaultLength     = 2.2
	mblsDefaultSpan       = 2.0
	mblsDefaultElevation  = 10.0
	mblsDefaultLoaded     = true
	mblsDefaultWoodColor  = "#6b4423"
	mblsDefaultMetalColor = "#4a4f55"
	mblsDefaultRopeColor  = "#b89c6f"
	mblsDefaultSeed       = int64(1)

	mblsMinLength    = 0.4
	mblsMaxLength    = 20.0
	mblsMinSpan      = 0.4
	mblsMaxSpan      = 20.0
	mblsMinElevation = -15.0
	mblsMaxElevation = 45.0
	mblsEps          = 1e-9
)

// MeshBallistaOptions configures BuildMeshBallista and WriteMeshBallistaGLB.
type MeshBallistaOptions struct {
	// Style selects the ballista archetype: siege, scorpion, rampart, harpoon, or elven.
	Style string
	// Length is the firing rail length in metres (default 2.2).
	Length float64
	// Span is the bow-arm tip-to-tip wingspan in metres (default 2.0).
	Span float64
	// Elevation is the aim pitch angle in degrees in [-15, 45] (default 10).
	Elevation float64
	// Loaded draws the bowstring back and places a bolt or harpoon on the firing rail (default true).
	Loaded bool
	// WoodColor is the sRGB #RRGGBB colour for timber components (default "#6b4423").
	WoodColor string
	// MetalColor is the sRGB #RRGGBB colour for iron/brass fittings and bolt heads (default "#4a4f55").
	MetalColor string
	// RopeColor is the sRGB #RRGGBB colour for torsion skeins, bowstring, and rope coils (default "#b89c6f").
	RopeColor string
	// Seed controls deterministic subtle variation across builds.
	Seed int64
}

// DefaultMeshBallistaOptions returns the default procedural ballista generator options.
func DefaultMeshBallistaOptions() MeshBallistaOptions {
	return MeshBallistaOptions{
		Style:      mblsDefaultStyle,
		Length:     mblsDefaultLength,
		Span:       mblsDefaultSpan,
		Elevation:  mblsDefaultElevation,
		Loaded:     mblsDefaultLoaded,
		WoodColor:  mblsDefaultWoodColor,
		MetalColor: mblsDefaultMetalColor,
		RopeColor:  mblsDefaultRopeColor,
		Seed:       mblsDefaultSeed,
	}
}

// MeshBallistaReport summarizes a BuildMeshBallista or WriteMeshBallistaGLB run.
type MeshBallistaReport struct {
	Output    string  `json:"output,omitempty"`
	Style     string  `json:"style"`
	Length    float64 `json:"length"`
	Span      float64 `json:"span"`
	Elevation float64 `json:"elevation"`
	Loaded    bool    `json:"loaded"`
	Seed      int64   `json:"seed"`
	Materials int     `json:"materials"`
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
	MinY      float64 `json:"minY"`
	MaxY      float64 `json:"maxY"`
}

type mblsNormalizedOpts struct {
	style    string
	length   float64
	span     float64
	elevDeg  float64
	elevRad  float64
	loaded   bool
	woodLin  [3]float32
	metalLin [3]float32
	ropeLin  [3]float32
	seed     int64
}

type mblsVec3 struct {
	x, y, z float64
}

func mblsV(x, y, z float64) mblsVec3 { return mblsVec3{x: x, y: y, z: z} }

func (a mblsVec3) Add(b mblsVec3) mblsVec3 {
	return mblsVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func (a mblsVec3) Sub(b mblsVec3) mblsVec3 {
	return mblsVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func (a mblsVec3) Scale(s float64) mblsVec3 {
	return mblsVec3{a.x * s, a.y * s, a.z * s}
}

func (a mblsVec3) Dot(b mblsVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func (a mblsVec3) Cross(b mblsVec3) mblsVec3 {
	return mblsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mblsVec3) Len() float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func (a mblsVec3) Norm() mblsVec3 {
	l := a.Len()
	if l <= mblsEps {
		return mblsVec3{0, 1, 0}
	}
	return mblsVec3{a.x / l, a.y / l, a.z / l}
}

func mblsLerp3(a, b mblsVec3, t float64) mblsVec3 {
	return mblsVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mblsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mblsParseHexColor(s, fallback, flagName string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh ballista: %s %q must be #RRGGBB", flagName, s)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh ballista: invalid %s %q", flagName, s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func mblsNormalizeOptions(opts MeshBallistaOptions) (mblsNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mblsDefaultStyle
	}
	switch style {
	case MeshBallistaStyleSiege, MeshBallistaStyleScorpion, MeshBallistaStyleRampart, MeshBallistaStyleHarpoon, MeshBallistaStyleElven:
	default:
		return mblsNormalizedOpts{}, diag.Usagef("-style must be siege, scorpion, rampart, harpoon, or elven, got %q", opts.Style)
	}
	if !mblsIsFinite(opts.Length) || opts.Length < mblsMinLength || opts.Length > mblsMaxLength {
		return mblsNormalizedOpts{}, fmt.Errorf("gen mesh ballista: length must be finite in [%g, %g], got %v", mblsMinLength, mblsMaxLength, opts.Length)
	}
	if !mblsIsFinite(opts.Span) || opts.Span < mblsMinSpan || opts.Span > mblsMaxSpan {
		return mblsNormalizedOpts{}, fmt.Errorf("gen mesh ballista: span must be finite in [%g, %g], got %v", mblsMinSpan, mblsMaxSpan, opts.Span)
	}
	if !mblsIsFinite(opts.Elevation) || opts.Elevation < mblsMinElevation || opts.Elevation > mblsMaxElevation {
		return mblsNormalizedOpts{}, fmt.Errorf("gen mesh ballista: elevation must be finite in [%g, %g], got %v", mblsMinElevation, mblsMaxElevation, opts.Elevation)
	}
	woodLin, err := mblsParseHexColor(opts.WoodColor, mblsDefaultWoodColor, "wood-color")
	if err != nil {
		return mblsNormalizedOpts{}, err
	}
	metalLin, err := mblsParseHexColor(opts.MetalColor, mblsDefaultMetalColor, "metal-color")
	if err != nil {
		return mblsNormalizedOpts{}, err
	}
	ropeLin, err := mblsParseHexColor(opts.RopeColor, mblsDefaultRopeColor, "rope-color")
	if err != nil {
		return mblsNormalizedOpts{}, err
	}
	return mblsNormalizedOpts{
		style:    style,
		length:   opts.Length,
		span:     opts.Span,
		elevDeg:  opts.Elevation,
		elevRad:  opts.Elevation * math.Pi / 180.0,
		loaded:   opts.Loaded,
		woodLin:  woodLin,
		metalLin: metalLin,
		ropeLin:  ropeLin,
		seed:     opts.Seed,
	}, nil
}

// mblsPitchXform rotates points and normals around a horizontal X-axis trunnion pivot.
// Positive angle pitches the forward (+Z) muzzle upward (+Y).
type mblsPitchXform struct {
	pivot mblsVec3
	cosA  float64
	sinA  float64
	valid bool
}

func mblsNewPitchXform(pivot mblsVec3, angleRad float64) mblsPitchXform {
	return mblsPitchXform{
		pivot: pivot,
		cosA:  math.Cos(angleRad),
		sinA:  math.Sin(angleRad),
		valid: true,
	}
}

func (x mblsPitchXform) Point(p mblsVec3) mblsVec3 {
	if !x.valid {
		return p
	}
	dy := p.y - x.pivot.y
	dz := p.z - x.pivot.z
	return mblsVec3{
		x: p.x,
		y: x.pivot.y + dy*x.cosA + dz*x.sinA,
		z: x.pivot.z - dy*x.sinA + dz*x.cosA,
	}
}

func (x mblsPitchXform) Dir(d mblsVec3) mblsVec3 {
	if !x.valid {
		return d
	}
	return mblsVec3{
		x: d.x,
		y: d.y*x.cosA + d.z*x.sinA,
		z: -d.y*x.sinA + d.z*x.cosA,
	}
}

type mblsMeshBuf struct {
	name      string
	mat       scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	xf        mblsPitchXform
}

func (b *mblsMeshBuf) AddVert(p, n mblsVec3, u, v float64) uint32 {
	tp := b.xf.Point(p)
	tn := b.xf.Dir(n).Norm()
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(tp.x), Y: float32(tp.y), Z: float32(tp.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(tn.x), Y: float32(tn.y), Z: float32(tn.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mblsMeshBuf) AddQuad(p0, p1, p2, p3, n mblsVec3, uScale, vScale float64) {
	n = n.Norm()
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, uScale, 0)
	v2 := b.AddVert(p2, n, uScale, vScale)
	v3 := b.AddVert(p3, n, 0, vScale)
	b.indices = append(b.indices, v0, v1, v2, v0, v2, v3)
}

// addBox appends an oriented rectangular box with outward face normals.
func (b *mblsMeshBuf) AddBox(center, ux, uy, uz mblsVec3, hx, hy, hz float64) {
	if hx <= mblsEps || hy <= mblsEps || hz <= mblsEps {
		return
	}
	ux = ux.Norm()
	uy = uy.Norm()
	uz = uz.Norm()
	if ux.Cross(uy).Dot(uz) < 0 {
		uz = uz.Scale(-1)
	}
	dx := ux.Scale(hx)
	dy := uy.Scale(hy)
	dz := uz.Scale(hz)

	c := func(sx, sy, sz float64) mblsVec3 {
		return center.Add(dx.Scale(sx)).Add(dy.Scale(sy)).Add(dz.Scale(sz))
	}

	// +X
	b.AddQuad(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), ux, 1, 1)
	// -X
	b.AddQuad(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), ux.Scale(-1), 1, 1)
	// +Y
	b.AddQuad(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), uy, 1, 1)
	// -Y
	b.AddQuad(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), uy.Scale(-1), 1, 1)
	// +Z
	b.AddQuad(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), uz, 1, 1)
	// -Z
	b.AddQuad(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), uz.Scale(-1), 1, 1)
}

// addAABox appends an axis-aligned box.
func (b *mblsMeshBuf) addAABox(center mblsVec3, sx, sy, sz float64) {
	b.AddBox(center, mblsV(1, 0, 0), mblsV(0, 1, 0), mblsV(0, 0, 1), sx*0.5, sy*0.5, sz*0.5)
}

// addBeam appends a rectangular timber or iron beam from p0 to p1 with cross-section (width, height).
func (b *mblsMeshBuf) AddBeam(p0, p1 mblsVec3, width, height float64, upHint mblsVec3) {
	axis := p1.Sub(p0)
	length := axis.Len()
	if length <= mblsEps || width <= mblsEps || height <= mblsEps {
		return
	}
	uz := axis.Scale(1.0 / length)
	up := upHint
	if math.Abs(uz.Dot(up.Norm())) > 0.98 {
		up = mblsV(1, 0, 0)
		if math.Abs(uz.Dot(up)) > 0.98 {
			up = mblsV(0, 0, 1)
		}
	}
	ux := up.Cross(uz).Norm()
	uy := uz.Cross(ux).Norm()
	center := mblsLerp3(p0, p1, 0.5)
	b.AddBox(center, ux, uy, uz, width*0.5, height*0.5, length*0.5)
}

func mblsOrthoBasis(axis mblsVec3) (mblsVec3, mblsVec3, mblsVec3) {
	uz := axis.Norm()
	ref := mblsV(0, 1, 0)
	if math.Abs(uz.Dot(ref)) > 0.95 {
		ref = mblsV(1, 0, 0)
	}
	ux := ref.Cross(uz).Norm()
	uy := uz.Cross(ux).Norm()
	return ux, uy, uz
}

// addCylinder appends a tapered cylinder or cone from p0 (radius r0) to p1 (radius r1).
func (b *mblsMeshBuf) AddCylinder(p0, p1 mblsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.Sub(p0)
	length := axis.Len()
	if length <= mblsEps || segs < 3 || (r0 <= mblsEps && r1 <= mblsEps) {
		return
	}
	ux, uy, uz := mblsOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := ux.Scale(ca).Add(uy.Scale(sa))
		n := rad.Add(uz.Scale(slope)).Norm()
		ring0[i] = b.AddVert(p0.Add(rad.Scale(r0)), n, u, 0)
		ring1[i] = b.AddVert(p1.Add(rad.Scale(r1)), n, u, 1)
	}
	for i := 0; i < segs; i++ {
		if r0 > mblsEps {
			b.indices = append(b.indices, ring0[i], ring0[i+1], ring1[i+1])
		}
		if r1 > mblsEps {
			b.indices = append(b.indices, ring0[i], ring1[i+1], ring1[i])
		}
	}

	if cap0 && r0 > mblsEps {
		n0 := uz.Scale(-1)
		cIdx := b.AddVert(p0, n0, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := ux.Scale(ca).Add(uy.Scale(sa))
			capVerts[i] = b.AddVert(p0.Add(rad.Scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.indices = append(b.indices, cIdx, capVerts[next], capVerts[i])
		}
	}
	if cap1 && r1 > mblsEps {
		n1 := uz
		cIdx := b.AddVert(p1, n1, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := ux.Scale(ca).Add(uy.Scale(sa))
			capVerts[i] = b.AddVert(p1.Add(rad.Scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.indices = append(b.indices, cIdx, capVerts[i], capVerts[next])
		}
	}
}

// addTorusRing appends a torus ring centered at center with symmetry axis.
func (b *mblsMeshBuf) AddTorusRing(center, axis mblsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= mblsEps || minorR <= mblsEps || majorSegs < 3 || minorSegs < 3 {
		return
	}
	ux, uy, uz := mblsOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		phi := u * 2.0 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := ux.Scale(cp).Add(uy.Scale(sp))
		ringCenter := center.Add(radDir.Scale(majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			theta := v * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := radDir.Scale(ct).Add(uz.Scale(st)).Norm()
			p := ringCenter.Add(n.Scale(minorR))
			grid[i][j] = b.AddVert(p, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b0 := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			b.indices = append(b.indices, a, b0, c, a, c, d)
		}
	}
}

// addTube sweeps a circular tube with per-station radii along points using parallel-transport frames.
func (b *mblsMeshBuf) AddTube(points []mblsVec3, radii []float64, radialSegs int, capStart, capEnd bool) {
	nPts := len(points)
	if nPts < 2 || len(radii) != nPts || radialSegs < 3 {
		return
	}
	tangents := make([]mblsVec3, nPts)
	for i := 0; i < nPts; i++ {
		switch {
		case i == 0:
			tangents[i] = points[1].Sub(points[0]).Norm()
		case i == nPts-1:
			tangents[i] = points[nPts-1].Sub(points[nPts-2]).Norm()
		default:
			t := points[i+1].Sub(points[i-1])
			if t.Len() <= mblsEps {
				t = points[i+1].Sub(points[i])
			}
			tangents[i] = t.Norm()
		}
	}

	normals := make([]mblsVec3, nPts)
	binormals := make([]mblsVec3, nPts)
	ux, uy, _ := mblsOrthoBasis(tangents[0])
	normals[0] = ux
	binormals[0] = uy
	for i := 1; i < nPts; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		rotAxis := tPrev.Cross(tCur)
		sinA := rotAxis.Len()
		cosA := tPrev.Dot(tCur)
		nPrev := normals[i-1]
		if sinA > 1e-7 {
			k := rotAxis.Scale(1.0 / sinA)
			// Rodrigues rotation of nPrev around k by atan2(sinA, cosA)
			nCur := nPrev.Scale(cosA).Add(k.Cross(nPrev).Scale(sinA)).Add(k.Scale(k.Dot(nPrev) * (1.0 - cosA)))
			normals[i] = nCur.Sub(tCur.Scale(nCur.Dot(tCur))).Norm()
		} else {
			normals[i] = nPrev.Sub(tCur.Scale(nPrev.Dot(tCur))).Norm()
		}
		binormals[i] = tCur.Cross(normals[i]).Norm()
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		v := float64(i) / float64(nPts-1)
		rings[i] = make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			u := float64(j) / float64(radialSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := normals[i].Scale(ca).Add(binormals[i].Scale(sa)).Norm()
			p := points[i].Add(rad.Scale(radii[i]))
			rings[i][j] = b.AddVert(p, rad, u, v)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := rings[i][j]
			b0 := rings[i][j+1]
			c := rings[i+1][j+1]
			d := rings[i+1][j]
			b.indices = append(b.indices, a, b0, c, a, c, d)
		}
	}

	if capStart && radii[0] > mblsEps {
		n0 := tangents[0].Scale(-1)
		cIdx := b.AddVert(points[0], n0, 0.5, 0.5)
		capV := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := normals[0].Scale(ca).Add(binormals[0].Scale(sa))
			capV[j] = b.AddVert(points[0].Add(rad.Scale(radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			next := (j + 1) % radialSegs
			b.indices = append(b.indices, cIdx, capV[next], capV[j])
		}
	}
	if capEnd && radii[nPts-1] > mblsEps {
		last := nPts - 1
		n1 := tangents[last]
		cIdx := b.AddVert(points[last], n1, 0.5, 0.5)
		capV := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := normals[last].Scale(ca).Add(binormals[last].Scale(sa))
			capV[j] = b.AddVert(points[last].Add(rad.Scale(radii[last])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < radialSegs; j++ {
			next := (j + 1) % radialSegs
			b.indices = append(b.indices, cIdx, capV[j], capV[next])
		}
	}
}

type mblsBuilder struct {
	wood  *mblsMeshBuf
	metal *mblsMeshBuf
	rope  *mblsMeshBuf
	gold  *mblsMeshBuf
	runeM *mblsMeshBuf
	rng   *rand.Rand
}

func mblsNewBuilder(cfg mblsNormalizedOpts) *mblsBuilder {
	woodRough := float32(0.76)
	metalRough := float32(0.36)
	metalMet := float32(0.88)
	if cfg.style == MeshBallistaStyleScorpion {
		// Brass/bronze-bound fittings are slightly warmer and smoother.
		metalRough = 0.30
		metalMet = 0.90
	} else if cfg.style == MeshBallistaStyleElven {
		woodRough = 0.55
		metalRough = 0.24
		metalMet = 0.92
	}

	b := &mblsBuilder{
		wood: &mblsMeshBuf{
			name: "ballista_wood",
			mat: scenemodel.Material{
				Name:      "ballista_wood",
				BaseColor: math3d.Vec4{X: cfg.woodLin[0], Y: cfg.woodLin[1], Z: cfg.woodLin[2], W: 1},
				Metallic:  0.0,
				Roughness: woodRough,
			},
		},
		metal: &mblsMeshBuf{
			name: "ballista_metal",
			mat: scenemodel.Material{
				Name:      "ballista_metal",
				BaseColor: math3d.Vec4{X: cfg.metalLin[0], Y: cfg.metalLin[1], Z: cfg.metalLin[2], W: 1},
				Metallic:  metalMet,
				Roughness: metalRough,
			},
		},
		rope: &mblsMeshBuf{
			name: "ballista_rope",
			mat: scenemodel.Material{
				Name:      "ballista_rope",
				BaseColor: math3d.Vec4{X: cfg.ropeLin[0], Y: cfg.ropeLin[1], Z: cfg.ropeLin[2], W: 1},
				Metallic:  0.0,
				Roughness: 0.90,
			},
		},
		rng: rand.New(rand.NewSource(cfg.seed)),
	}

	if cfg.style == MeshBallistaStyleElven {
		goldLin, _ := mblsParseHexColor("#d8b24c", "#d8b24c", "gold")
		runeLin, _ := mblsParseHexColor("#66e5ff", "#66e5ff", "rune")
		b.gold = &mblsMeshBuf{
			name: "ballista_gilded_trim",
			mat: scenemodel.Material{
				Name:      "ballista_gilded_trim",
				BaseColor: math3d.Vec4{X: goldLin[0], Y: goldLin[1], Z: goldLin[2], W: 1},
				Metallic:  0.94,
				Roughness: 0.22,
			},
		}
		b.runeM = &mblsMeshBuf{
			name: "ballista_runic_glow",
			mat: scenemodel.Material{
				Name:      "ballista_runic_glow",
				BaseColor: math3d.Vec4{X: runeLin[0], Y: runeLin[1], Z: runeLin[2], W: 1},
				Metallic:  0.10,
				Roughness: 0.18,
				Emissive:  math3d.Vec3{X: runeLin[0] * 2.4, Y: runeLin[1] * 2.4, Z: runeLin[2] * 2.4},
			},
		}
	}
	return b
}

func (b *mblsBuilder) setPitch(xf mblsPitchXform) {
	b.wood.xf = xf
	b.metal.xf = xf
	b.rope.xf = xf
	if b.gold != nil {
		b.gold.xf = xf
	}
	if b.runeM != nil {
		b.runeM.xf = xf
	}
}

func (b *mblsBuilder) clearPitch() {
	b.setPitch(mblsPitchXform{})
}

func (b *mblsBuilder) Jitter(scale float64) float64 {
	return (b.rng.Float64()*2.0 - 1.0) * scale
}

func (b *mblsBuilder) addSpokedWheel(center mblsVec3, outerR, rimWidth, rimThick float64, spokes int, phase float64) {
	axis := mblsV(1, 0, 0)
	// Wooden felloe rim
	b.wood.AddTorusRing(center, axis, outerR-rimThick*0.65, rimThick*0.55, 24, 10)
	// Iron tire band around the rim perimeter
	b.metal.AddTorusRing(center, axis, outerR-rimThick*0.18, rimThick*0.24, 24, 8)
	// Wooden hub
	hubHalf := rimWidth * 0.72
	hubR := outerR * 0.20
	b.wood.AddCylinder(center.Add(mblsV(-hubHalf, 0, 0)), center.Add(mblsV(hubHalf, 0, 0)), hubR, hubR, 14, true, true)
	// Iron hub bands & axle cap
	b.metal.AddCylinder(center.Add(mblsV(-hubHalf*1.04, 0, 0)), center.Add(mblsV(-hubHalf*0.72, 0, 0)), hubR*1.06, hubR*1.06, 14, true, true)
	b.metal.AddCylinder(center.Add(mblsV(hubHalf*0.72, 0, 0)), center.Add(mblsV(hubHalf*1.04, 0, 0)), hubR*1.06, hubR*1.06, 14, true, true)
	// Spokes
	spokeR := outerR * 0.048
	for i := 0; i < spokes; i++ {
		ang := phase + float64(i)/float64(spokes)*2.0*math.Pi
		dir := mblsV(0, math.Cos(ang), math.Sin(ang))
		p0 := center.Add(dir.Scale(hubR * 0.75))
		p1 := center.Add(dir.Scale(outerR - rimThick*0.55))
		b.wood.AddCylinder(p0, p1, spokeR*1.1, spokeR*0.85, 8, false, false)
	}
}

// buildUndercarriage constructs the style-specific mount and returns the trunnion pivot height.
func (b *mblsBuilder) buildUndercarriage(cfg mblsNormalizedOpts) mblsVec3 {
	L := cfg.length
	S := cfg.span
	phase := b.rng.Float64() * 2.0 * math.Pi

	switch cfg.style {
	case MeshBallistaStyleSiege:
		wheelR := math.Max(0.32, math.Min(0.65, L*0.21)) * (1.0 + b.Jitter(0.015))
		trackHalf := math.Max(0.42, math.Min(0.85, S*0.28))
		axleZ := L * 0.14
		axleY := wheelR
		pivotY := wheelR + L*0.22
		pivot := mblsV(0, pivotY, L*0.05)

		// Main axle beam
		b.wood.AddBeam(mblsV(-trackHalf*1.12, axleY, axleZ), mblsV(trackHalf*1.12, axleY, axleZ), 0.11, 0.11, mblsV(0, 1, 0))
		// Iron axle spindles & linchpins
		b.metal.AddCylinder(mblsV(-trackHalf*1.18, axleY, axleZ), mblsV(trackHalf*1.18, axleY, axleZ), 0.036, 0.036, 12, true, true)
		b.addSpokedWheel(mblsV(-trackHalf, axleY, axleZ), wheelR, 0.10, 0.075, 10, phase)
		b.addSpokedWheel(mblsV(trackHalf, axleY, axleZ), wheelR, 0.10, 0.075, 10, phase+0.35)

		// Twin A-frame carriage side sills converging to rear trail spade on the ground
		trailZ := -L * 0.56
		trailY := 0.055
		for _, side := range []float64{-1, 1} {
			frontPt := mblsV(side*trackHalf*0.62, axleY+0.08, axleZ+0.12)
			rearPt := mblsV(side*0.14, trailY, trailZ)
			b.wood.AddBeam(frontPt, rearPt, 0.095, 0.11, mblsV(0, 1, 0))

			// Vertical + diagonal A-frame uprights to trunnion cradle
			postTop := mblsV(side*0.18, pivotY-0.02, pivot.z)
			b.wood.AddBeam(mblsV(side*trackHalf*0.58, axleY+0.06, axleZ), postTop, 0.085, 0.085, mblsV(0, 1, 0))
			b.wood.AddBeam(mblsV(side*0.26, (axleY+trailY)*0.52, -L*0.24), postTop, 0.075, 0.075, mblsV(0, 1, 0))

			// Iron trunnion cheek plates
			b.metal.addAABox(mblsV(side*0.18, pivotY, pivot.z), 0.025, 0.16, 0.16)
		}
		// Cross-ties and rear trail spade
		b.wood.AddBeam(mblsV(-trackHalf*0.58, axleY+0.08, axleZ+0.08), mblsV(trackHalf*0.58, axleY+0.08, axleZ+0.08), 0.09, 0.09, mblsV(0, 1, 0))
		b.wood.AddBeam(mblsV(-0.22, trailY+0.02, trailZ+0.04), mblsV(0.22, trailY+0.02, trailZ+0.04), 0.12, 0.08, mblsV(0, 1, 0))
		b.metal.addAABox(mblsV(0, trailY*0.65, trailZ-0.04), 0.36, 0.07, 0.06)
		// Trunnion axle pin
		b.metal.AddCylinder(mblsV(-0.23, pivotY, pivot.z), mblsV(0.23, pivotY, pivot.z), 0.028, 0.028, 12, true, true)
		return pivot

	case MeshBallistaStyleScorpion:
		pivotY := math.Max(0.68, L*0.44) * (1.0 + b.Jitter(0.015))
		pivot := mblsV(0, pivotY, L*0.04)
		colBaseY := pivotY * 0.42
		// Central Roman tripod column (columen)
		b.wood.AddCylinder(mblsV(0, colBaseY, pivot.z), mblsV(0, pivotY-0.05, pivot.z), 0.072, 0.058, 12, true, true)
		// Brass swivel collar & yoke
		b.metal.AddCylinder(mblsV(0, pivotY-0.11, pivot.z), mblsV(0, pivotY-0.03, pivot.z), 0.072, 0.072, 14, true, true)
		b.metal.addAABox(mblsV(0, pivotY-0.02, pivot.z), 0.24, 0.04, 0.09)
		for _, side := range []float64{-1, 1} {
			b.metal.addAABox(mblsV(side*0.11, pivotY+0.04, pivot.z), 0.025, 0.12, 0.08)
		}
		b.metal.AddCylinder(mblsV(-0.14, pivotY+0.06, pivot.z), mblsV(0.14, pivotY+0.06, pivot.z), 0.02, 0.02, 10, true, true)

		// Splayed 3-legged tripod (two forward splayed legs + one rear stabilizing leg)
		legSpread := math.Max(0.45, L*0.30)
		legAngles := []float64{math.Pi / 4.0, -math.Pi / 4.0, math.Pi}
		for _, ang := range legAngles {
			foot := mblsV(math.Sin(ang)*legSpread, 0.02, pivot.z+math.Cos(ang)*legSpread)
			top := mblsV(math.Sin(ang)*0.05, colBaseY+0.12, pivot.z+math.Cos(ang)*0.05)
			b.wood.AddBeam(top, foot, 0.065, 0.065, mblsV(0, 1, 0))
			// Iron ground shoe spike
			b.metal.AddCylinder(foot.Add(mblsV(0, 0.08, 0)), foot.Add(mblsV(0, -0.02, 0)), 0.038, 0.018, 10, true, true)
			// Horizontal brace from leg midpoint to column base
			mid := mblsLerp3(top, foot, 0.45)
			b.wood.AddBeam(mblsV(0, colBaseY+0.02, pivot.z), mid, 0.042, 0.042, mblsV(0, 1, 0))
		}
		return mblsV(0, pivotY+0.06, pivot.z)

	case MeshBallistaStyleRampart:
		pedH := math.Max(0.62, L*0.36) * (1.0 + b.Jitter(0.015))
		pedR := math.Max(0.24, L*0.14)
		pivot := mblsV(0, pedH+0.16, 0)

		// Wide bolted iron parapet base flange
		b.metal.AddCylinder(mblsV(0, 0, 0), mblsV(0, 0.055, 0), pedR*1.45, pedR*1.42, 20, true, true)
		for i := 0; i < 8; i++ {
			ang := phase + float64(i)/8.0*2.0*math.Pi
			bx, bz := math.Cos(ang)*pedR*1.26, math.Sin(ang)*pedR*1.26
			b.metal.AddCylinder(mblsV(bx, 0.05, bz), mblsV(bx, 0.09, bz), 0.026, 0.026, 6, true, true)
		}
		// Heavy cylindrical timber pedestal with iron reinforcing hoops
		b.wood.AddCylinder(mblsV(0, 0.055, 0), mblsV(0, pedH, 0), pedR*1.04, pedR*0.92, 18, true, true)
		for _, frac := range []float64{0.25, 0.55, 0.88} {
			hy := 0.055 + (pedH-0.055)*frac
			hr := pedR * (1.04 - 0.12*frac)
			b.metal.AddTorusRing(mblsV(0, hy, 0), mblsV(0, 1, 0), hr, 0.024, 20, 8)
		}
		// Rotating turret swivel ring & U-shaped yoke cradle
		b.metal.AddCylinder(mblsV(0, pedH, 0), mblsV(0, pedH+0.06, 0), pedR*1.08, pedR*1.08, 20, true, true)
		b.wood.addAABox(mblsV(0, pedH+0.09, 0), 0.34, 0.06, 0.24)
		for _, side := range []float64{-1, 1} {
			b.wood.addAABox(mblsV(side*0.16, pedH+0.17, 0), 0.06, 0.18, 0.18)
			b.metal.addAABox(mblsV(side*0.195, pedH+0.17, 0), 0.018, 0.16, 0.14)
		}
		b.metal.AddCylinder(mblsV(-0.23, pivot.y, 0), mblsV(0.23, pivot.y, 0), 0.03, 0.03, 12, true, true)
		return pivot

	case MeshBallistaStyleHarpoon:
		plinthH := math.Max(0.55, L*0.33) * (1.0 + b.Jitter(0.015))
		pivot := mblsV(0, plinthH+0.18, 0)

		// Bolted oak deck plinth
		b.wood.addAABox(mblsV(0, 0.06, 0), 0.72, 0.12, 0.72)
		b.metal.addAABox(mblsV(0, 0.018, 0), 0.78, 0.036, 0.78)
		for _, sx := range []float64{-0.33, 0.33} {
			for _, sz := range []float64{-0.33, 0.33} {
				b.metal.AddCylinder(mblsV(sx, 0.035, sz), mblsV(sx, 0.145, sz), 0.028, 0.028, 6, true, true)
			}
		}
		// Central iron-bound deck stanchion & swivel fork
		b.metal.AddCylinder(mblsV(0, 0.12, 0), mblsV(0, plinthH, 0), 0.14, 0.10, 16, true, true)
		b.metal.AddCylinder(mblsV(0, plinthH-0.02, 0), mblsV(0, plinthH+0.05, 0), 0.16, 0.16, 16, true, true)
		for _, side := range []float64{-1, 1} {
			b.metal.AddBeam(mblsV(side*0.09, plinthH+0.03, 0), mblsV(side*0.16, pivot.y+0.02, 0), 0.055, 0.08, mblsV(0, 0, 1))
		}
		b.metal.AddCylinder(mblsV(-0.20, pivot.y, 0), mblsV(0.20, pivot.y, 0), 0.028, 0.028, 12, true, true)

		// Side-mounted coiled harpoon rope drum on deck plinth
		drumX := 0.34
		drumY := 0.28
		drumZ := -0.06
		b.metal.AddBeam(mblsV(0.10, 0.24, drumZ), mblsV(drumX+0.12, drumY, drumZ), 0.045, 0.045, mblsV(0, 1, 0))
		// Reel end flanges
		b.metal.AddCylinder(mblsV(drumX-0.11, drumY, drumZ), mblsV(drumX-0.09, drumY, drumZ), 0.18, 0.18, 16, true, true)
		b.metal.AddCylinder(mblsV(drumX+0.09, drumY, drumZ), mblsV(drumX+0.11, drumY, drumZ), 0.18, 0.18, 16, true, true)
		// Stacked rope coils on drum
		for i := 0; i < 6; i++ {
			cx := drumX - 0.075 + float64(i)*0.03
			b.rope.AddTorusRing(mblsV(cx, drumY, drumZ), mblsV(1, 0, 0), 0.125, 0.022, 18, 8)
		}
		return pivot

	default: // MeshBallistaStyleElven
		spireH := math.Max(0.72, L*0.42) * (1.0 + b.Jitter(0.015))
		pivot := mblsV(0, spireH+0.12, 0)

		// Fluted central spire stand
		b.wood.AddCylinder(mblsV(0, 0.18, 0), mblsV(0, spireH, 0), 0.11, 0.065, 16, true, true)
		b.gold.AddTorusRing(mblsV(0, spireH*0.45, 0), mblsV(0, 1, 0), 0.095, 0.022, 18, 8)
		b.gold.AddTorusRing(mblsV(0, spireH-0.04, 0), mblsV(0, 1, 0), 0.088, 0.024, 18, 8)

		// Three graceful curved arched legs
		legR := math.Max(0.46, L*0.26)
		for i := 0; i < 3; i++ {
			ang := phase*0.15 + float64(i)*2.0*math.Pi/3.0
			dx, dz := math.Sin(ang), math.Cos(ang)
			pts := make([]mblsVec3, 7)
			rads := make([]float64, 7)
			for k := 0; k < 7; k++ {
				t := float64(k) / 6.0
				r := 0.06 + (legR-0.06)*math.Pow(t, 0.85)
				y := spireH*0.62*(1.0-t*t) + 0.04*math.Sin(t*math.Pi) + 0.02
				pts[k] = mblsV(dx*r, y, dz*r)
				rads[k] = 0.048*(1.0-0.45*t) + 0.012
			}
			b.wood.AddTube(pts, rads, 10, true, true)
			// Gilded foot cap
			b.gold.AddCylinder(pts[6].Add(mblsV(0, 0.04, 0)), pts[6].Add(mblsV(0, -0.02, 0)), 0.032, 0.024, 10, true, true)
		}
		// Gilded crescent cradle
		for _, side := range []float64{-1, 1} {
			b.gold.AddBeam(mblsV(side*0.05, spireH-0.02, 0), mblsV(side*0.14, pivot.y+0.02, 0), 0.036, 0.05, mblsV(0, 0, 1))
		}
		b.gold.AddCylinder(mblsV(-0.17, pivot.y, 0), mblsV(0.17, pivot.y, 0), 0.022, 0.022, 12, true, true)
		return pivot
	}
}

// buildUpperWeapon constructs the pitched firing rail, torsion frame, bow arms, bowstring, winch, and optional bolt.
func (b *mblsBuilder) buildUpperWeapon(cfg mblsNormalizedOpts, pivot mblsVec3) {
	L := cfg.length
	S := cfg.span
	halfSpan := S * 0.5

	// Pitch the entire upper weapon assembly around the trunnion pivot.
	b.setPitch(mblsNewPitchXform(pivot, cfg.elevRad))
	defer b.clearPitch()

	railRearZ := pivot.z - L*0.46
	railFrontZ := pivot.z + L*0.54
	railY := pivot.y + 0.06

	railW := 0.16
	railH := 0.10
	if cfg.style == MeshBallistaStyleScorpion {
		railW = 0.11
		railH = 0.075
	} else if cfg.style == MeshBallistaStyleElven {
		railW = 0.12
		railH = 0.08
	}

	// 1. Grooved firing rail (central floor + twin parallel side cheeks + iron slide strips)
	b.wood.AddBeam(mblsV(0, railY-railH*0.25, railRearZ), mblsV(0, railY-railH*0.25, railFrontZ), railW, railH*0.5, mblsV(0, 1, 0))
	cheekOff := railW * 0.36
	cheekW := railW * 0.28
	for _, side := range []float64{-1, 1} {
		b.wood.AddBeam(mblsV(side*cheekOff, railY+railH*0.22, railRearZ), mblsV(side*cheekOff, railY+railH*0.22, railFrontZ), cheekW, railH*0.55, mblsV(0, 1, 0))
		// Metallic guide strips along top of rail cheeks
		stripBuf := b.metal
		if cfg.style == MeshBallistaStyleElven {
			stripBuf = b.gold
		}
		stripBuf.AddBeam(mblsV(side*cheekOff, railY+railH*0.52, railRearZ+0.06), mblsV(side*cheekOff, railY+railH*0.52, railFrontZ-0.02), cheekW*0.55, 0.014, mblsV(0, 1, 0))
	}
	// Front muzzle iron collar
	b.metal.addAABox(mblsV(0, railY, railFrontZ), railW*1.12, railH*1.12, 0.06)

	// 2. Torsion Frame & Twin Vertical Torsion Rope Skeins
	headZ := pivot.z + L*0.30
	skeinX := math.Max(0.18, math.Min(halfSpan*0.32, railW*1.85))
	skeinH := math.Max(0.32, L*0.20)
	skeinR := math.Max(0.048, L*0.028)
	if cfg.style == MeshBallistaStyleScorpion {
		skeinH *= 0.80
		skeinR *= 0.78
	}
	frameHalfW := skeinX + skeinR*2.2
	frameTopY := railY + skeinH*0.52
	frameBotY := railY - skeinH*0.48

	// Top & bottom torsion crossbeams
	b.wood.AddBeam(mblsV(-frameHalfW, frameTopY, headZ), mblsV(frameHalfW, frameTopY, headZ), 0.11, 0.085, mblsV(0, 1, 0))
	b.wood.AddBeam(mblsV(-frameHalfW, frameBotY, headZ), mblsV(frameHalfW, frameBotY, headZ), 0.11, 0.085, mblsV(0, 1, 0))

	// 4 vertical stanchions (inner pair flanking rail, outer pair closing torsion bays)
	stanchionXs := []float64{-frameHalfW + 0.04, -railW*0.65 - 0.03, railW*0.65 + 0.03, frameHalfW - 0.04}
	for _, sx := range stanchionXs {
		b.wood.AddBeam(mblsV(sx, frameBotY, headZ), mblsV(sx, frameTopY, headZ), 0.07, 0.095, mblsV(0, 0, 1))
	}
	// Iron corner brackets on torsion frame
	bracketBuf := b.metal
	if cfg.style == MeshBallistaStyleElven {
		bracketBuf = b.gold
	}
	for _, side := range []float64{-1, 1} {
		for _, by := range []float64{frameBotY, frameTopY} {
			bracketBuf.addAABox(mblsV(side*(frameHalfW-0.02), by, headZ), 0.09, 0.10, 0.13)
		}
	}

	// Twin vertical torsion rope skeins + iron modiolus washers/ratchets
	for _, side := range []float64{-1, 1} {
		cx := side * skeinX
		// Central bundled rope column + 3 twisted outer strands for rich silhouette
		b.rope.AddCylinder(mblsV(cx, frameBotY+0.03, headZ), mblsV(cx, frameTopY-0.03, headZ), skeinR, skeinR, 14, true, true)
		for k := 0; k < 3; k++ {
			ang := float64(k)*2.0*math.Pi/3.0 + side*0.4
			ox := math.Cos(ang) * skeinR * 0.45
			oz := math.Sin(ang) * skeinR * 0.45
			b.rope.AddCylinder(
				mblsV(cx+ox, frameBotY+0.04, headZ+oz),
				mblsV(cx-ox, frameTopY-0.04, headZ-oz),
				skeinR*0.42, skeinR*0.42, 8, false, false,
			)
		}
		// Top & bottom iron modiolus washers and tensioning cross-pins
		bracketBuf.AddCylinder(mblsV(cx, frameTopY+0.03, headZ), mblsV(cx, frameTopY+0.09, headZ), skeinR*1.25, skeinR*1.12, 14, true, true)
		bracketBuf.AddCylinder(mblsV(cx, frameBotY-0.09, headZ), mblsV(cx, frameBotY-0.03, headZ), skeinR*1.12, skeinR*1.25, 14, true, true)
		bracketBuf.AddCylinder(mblsV(cx-skeinR*1.4, frameTopY+0.07, headZ), mblsV(cx+skeinR*1.4, frameTopY+0.07, headZ), 0.016, 0.016, 8, true, true)
	}

	// 3. Bow Arms (swept outward to ±span/2; flexed further back when loaded)
	sweepBack := L * 0.18
	if cfg.loaded {
		sweepBack = L * 0.28
	}

	buildArm := func(side, yOffset, radiusScale float64) mblsVec3 {
		const segs = 8
		pts := make([]mblsVec3, segs+1)
		rads := make([]float64, segs+1)
		startX := side * skeinX
		endX := side * halfSpan
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			x := startX + (endX-startX)*t
			var z, y float64
			if cfg.style == MeshBallistaStyleElven {
				// Graceful recurve S-curve: sweeps back in the middle, curls slightly forward at the tip.
				z = headZ - sweepBack*(1.15*t*t-0.25*math.Sin(t*math.Pi*1.5)*t)
				y = railY + yOffset + 0.06*math.Sin(t*math.Pi)
			} else {
				z = headZ - sweepBack*math.Pow(t, 1.35)
				y = railY + yOffset + 0.025*t
			}
			pts[i] = mblsV(x, y, z)
			rads[i] = (0.044*(1.0-0.55*t) + 0.012) * radiusScale
		}
		armBuf := b.wood
		if cfg.style == MeshBallistaStyleHarpoon {
			// Heavy iron-clad sleeves near the torsion root
			b.metal.AddTube(pts[:4], []float64{rads[0] * 1.15, rads[1] * 1.15, rads[2] * 1.15, rads[3] * 1.15}, 10, true, true)
		}
		armBuf.AddTube(pts, rads, 10, true, true)
		// Reinforced nock tip collar
		nockBuf := b.metal
		if cfg.style == MeshBallistaStyleElven {
			nockBuf = b.gold
		}
		nockBuf.AddCylinder(pts[segs-1], pts[segs], rads[segs]*1.18, rads[segs]*0.95, 10, true, true)
		return pts[segs]
	}

	var leftTip, rightTip mblsVec3
	if cfg.style == MeshBallistaStyleElven {
		// Twin stacked recurve limbs per side
		leftTop := buildArm(-1, 0.09, 0.80)
		leftBot := buildArm(-1, -0.06, 0.80)
		rightTop := buildArm(1, 0.09, 0.80)
		rightBot := buildArm(1, -0.06, 0.80)
		// Vertical gilded limb-tip linkers
		b.gold.AddCylinder(leftBot, leftTop, 0.018, 0.018, 8, true, true)
		b.gold.AddCylinder(rightBot, rightTop, 0.018, 0.018, 8, true, true)
		leftTip = mblsLerp3(leftBot, leftTop, 0.5)
		rightTip = mblsLerp3(rightBot, rightTop, 0.5)
		// Runic riser inlays on the elven torsion frame
		for _, side := range []float64{-1, 1} {
			b.runeM.addAABox(mblsV(side*(railW*0.65+0.03), railY+0.02, headZ+0.052), 0.024, 0.14, 0.016)
		}
		// Side repeating bolt magazine / quiver rail
		b.wood.addAABox(mblsV(railW*0.92, railY+0.04, pivot.z-L*0.05), 0.07, 0.09, L*0.42)
		b.gold.addAABox(mblsV(railW*0.92, railY+0.09, pivot.z-L*0.05), 0.075, 0.018, L*0.43)
	} else {
		armScale := 1.0
		if cfg.style == MeshBallistaStyleScorpion {
			armScale = 0.78
		}
		leftTip = buildArm(-1, 0.02, armScale)
		rightTip = buildArm(1, 0.02, armScale)
	}

	// 4. Bowstring + Slider Nut + Rear Crank Winch
	nockZ := railRearZ + L*0.24
	braceZ := (leftTip.z + rightTip.z) * 0.5
	ropeR := 0.014
	if cfg.style == MeshBallistaStyleScorpion {
		ropeR = 0.010
	}

	if cfg.loaded {
		// Drawn V-shaped taut bowstring pulled back to the slider claw
		nockPt := mblsV(0, railY+railH*0.58, nockZ)
		b.rope.AddCylinder(leftTip, nockPt, ropeR, ropeR, 8, true, true)
		b.rope.AddCylinder(nockPt, rightTip, ropeR, ropeR, 8, true, true)
	} else {
		// Resting straight bowstring across the front brace position
		b.rope.AddCylinder(leftTip, rightTip, ropeR, ropeR, 8, true, true)
	}

	// Sliding trigger block on rail
	sliderZ := braceZ
	if cfg.loaded {
		sliderZ = nockZ - 0.04
	}
	b.wood.addAABox(mblsV(0, railY+railH*0.42, sliderZ), railW*0.62, 0.07, 0.16)
	b.metal.addAABox(mblsV(0, railY+railH*0.72, sliderZ+0.03), 0.05, 0.045, 0.06)

	// Rear crank winch (windlass drum + twin crank handles + ratchet wheel)
	winchZ := railRearZ + 0.08
	winchY := railY - 0.02
	winchW := railW * 0.85
	b.wood.AddCylinder(mblsV(-winchW, winchY, winchZ), mblsV(winchW, winchY, winchZ), 0.052, 0.052, 12, true, true)
	b.rope.AddCylinder(mblsV(-winchW*0.65, winchY, winchZ), mblsV(winchW*0.65, winchY, winchZ), 0.060, 0.060, 12, true, true)
	// Winch tension line to slider
	b.rope.AddCylinder(mblsV(0, winchY+0.045, winchZ+0.04), mblsV(0, railY+railH*0.32, sliderZ-0.07), 0.009, 0.009, 6, false, false)
	// Iron ratchet wheel + twin crank arms & handles
	b.metal.AddCylinder(mblsV(-winchW*1.08, winchY, winchZ), mblsV(-winchW*0.92, winchY, winchZ), 0.085, 0.085, 14, true, true)
	crankLen := 0.22
	if cfg.style == MeshBallistaStyleScorpion {
		crankLen = 0.15
	}
	for _, side := range []float64{-1, 1} {
		cx := side * (winchW + 0.03)
		ang := side * 0.65
		armEnd := mblsV(cx, winchY+math.Cos(ang)*crankLen, winchZ+math.Sin(ang)*crankLen)
		b.metal.AddBeam(mblsV(cx, winchY, winchZ), armEnd, 0.028, 0.028, mblsV(1, 0, 0))
		b.wood.AddCylinder(armEnd, armEnd.Add(mblsV(side*0.13, 0, 0)), 0.022, 0.020, 8, true, true)
	}

	// 5. Optional Loaded Projectile (iron-tipped bolt, barbed harpoon, or runic elven bolt)
	if cfg.loaded {
		boltStartZ := nockZ + 0.02
		boltTipZ := railFrontZ + L*0.22
		boltY := railY + railH*0.58
		shaftR := 0.022
		if cfg.style == MeshBallistaStyleScorpion {
			shaftR = 0.015
		} else if cfg.style == MeshBallistaStyleElven {
			shaftR = 0.016
		}
		headBaseZ := boltTipZ - L*0.14

		switch cfg.style {
		case MeshBallistaStyleHarpoon:
			// Heavy iron harpoon shaft + twin swept barbs + butt eye-ring
			b.metal.AddCylinder(mblsV(0, boltY, boltStartZ), mblsV(0, boltY, headBaseZ), shaftR*1.05, shaftR*0.95, 10, true, true)
			b.metal.AddCylinder(mblsV(0, boltY, headBaseZ), mblsV(0, boltY, boltTipZ), shaftR*1.75, 0.003, 8, true, false)
			// Swept iron barbs
			for _, side := range []float64{-1, 1} {
				barbTip := mblsV(side*shaftR*4.4, boltY, headBaseZ-0.06)
				barbRoot := mblsV(side*shaftR*0.8, boltY, headBaseZ+0.09)
				b.metal.AddBeam(barbRoot, barbTip, 0.018, 0.024, mblsV(0, 1, 0))
			}
			// Butt tether eye-ring
			b.metal.AddTorusRing(mblsV(0, boltY, boltStartZ-0.03), mblsV(0, 1, 0), 0.034, 0.010, 12, 6)
			// Rope tether draping from harpoon butt toward the deck drum
			b.rope.AddCylinder(mblsV(0, boltY-0.02, boltStartZ-0.03), mblsV(0.22, railY-0.16, pivot.z-0.06), 0.011, 0.011, 6, true, true)

		case MeshBallistaStyleElven:
			// Slender dark-wood gilded shaft + double-edged leaf blade + glowing runic core
			b.wood.AddCylinder(mblsV(0, boltY, boltStartZ), mblsV(0, boltY, headBaseZ), shaftR, shaftR*0.92, 10, true, true)
			b.gold.AddCylinder(mblsV(0, boltY, headBaseZ-0.04), mblsV(0, boltY, headBaseZ+0.02), shaftR*1.35, shaftR*1.25, 10, true, true)
			// Glowing runic bolt head crystal
			b.runeM.AddCylinder(mblsV(0, boltY, headBaseZ+0.01), mblsV(0, boltY, boltTipZ), shaftR*1.9, 0.002, 6, true, false)
			// Ornate gilded fletching fins
			for _, side := range []float64{-1, 1} {
				b.gold.AddBox(
					mblsV(side*shaftR*1.9, boltY+0.006, boltStartZ+0.12),
					mblsV(side, 0.35, 0), mblsV(-0.35*side, 1, 0), mblsV(0, 0, 1),
					shaftR*1.3, 0.005, 0.11,
				)
			}

		default:
			// Heavy timber bolt shaft + forged iron ferrule + 4-sided pyramid bodkin spearhead + wooden/iron fletching
			b.wood.AddCylinder(mblsV(0, boltY, boltStartZ), mblsV(0, boltY, headBaseZ), shaftR, shaftR*0.95, 10, true, true)
			b.metal.AddCylinder(mblsV(0, boltY, headBaseZ-0.04), mblsV(0, boltY, headBaseZ+0.01), shaftR*1.22, shaftR*1.22, 10, true, true)
			// Forged 4-sided iron broadhead point
			b.metal.AddCylinder(mblsV(0, boltY, headBaseZ), mblsV(0, boltY, boltTipZ), shaftR*2.05, 0.003, 4, true, false)
			// Angled tail fletching vanes
			fletchRoll := b.Jitter(0.12)
			for i := 0; i < 3; i++ {
				ang := fletchRoll + float64(i)*2.0*math.Pi/3.0
				ux := mblsV(math.Cos(ang), math.Sin(ang), 0)
				uy := mblsV(-math.Sin(ang), math.Cos(ang), 0)
				center := mblsV(0, boltY, boltStartZ+0.13).Add(ux.Scale(shaftR * 1.85))
				b.wood.AddBox(center, ux, uy, mblsV(0, 0, 1), shaftR*1.35, 0.005, 0.12)
			}
		}
	}
}

// BuildMeshBallista generates a procedural medieval/fantasy ballista scene and report.
func BuildMeshBallista(opts MeshBallistaOptions) (*scenemodel.Built, MeshBallistaReport, error) {
	cfg, err := mblsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBallistaReport{}, err
	}

	b := mblsNewBuilder(cfg)
	pivot := b.buildUndercarriage(cfg)
	b.buildUpperWeapon(cfg, pivot)

	bufs := []*mblsMeshBuf{b.wood, b.metal, b.rope}
	if b.gold != nil && len(b.gold.positions) > 0 {
		bufs = append(bufs, b.gold)
	}
	if b.runeM != nil && len(b.runeM.positions) > 0 {
		bufs = append(bufs, b.runeM)
	}

	// Ground entire assembly strictly at Y = 0.
	globalMinY := math.Inf(1)
	for _, buf := range bufs {
		for _, p := range buf.positions {
			if float64(p.Y) < globalMinY {
				globalMinY = float64(p.Y)
			}
		}
	}
	if math.IsInf(globalMinY, 1) {
		return nil, MeshBallistaReport{}, fmt.Errorf("gen mesh ballista: generated empty geometry")
	}

	shiftY := float32(globalMinY)
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	totalVerts := 0
	totalTris := 0
	parts := make([]scenemodel.Part, 0, len(bufs))
	matNames := make(map[uint32]string, len(bufs))

	for i, buf := range bufs {
		if len(buf.positions) == 0 || len(buf.indices) == 0 {
			continue
		}
		for j := range buf.positions {
			buf.positions[j].Y -= shiftY
			y := float64(buf.positions[j].Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
		id := uint32(i + 1)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: buf.positions,
				Normals:   buf.normals,
				UVs:       buf.uvs,
				Indices:   buf.indices,
			}),
			MeshID:     id,
			Material:   buf.mat,
			MaterialID: id,
		})
		matNames[id] = buf.name
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(buf.indices) / 3
	}

	const nodeName = "mesh_ballista"
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBallistaReport{}, err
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

	report := MeshBallistaReport{
		Style:     cfg.style,
		Length:    cfg.length,
		Span:      cfg.span,
		Elevation: cfg.elevDeg,
		Loaded:    cfg.loaded,
		Seed:      cfg.seed,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		MinY:      minY,
		MaxY:      maxY,
	}
	return built, report, nil
}

// WriteMeshBallistaGLB generates a procedural ballista and writes it as a binary glTF (.glb) file.
func WriteMeshBallistaGLB(outPath string, opts MeshBallistaOptions) (MeshBallistaReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshBallistaReport{}, fmt.Errorf("gen mesh ballista: output path is empty")
	}
	built, report, err := BuildMeshBallista(opts)
	if err != nil {
		return MeshBallistaReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBallistaReport{}, fmt.Errorf("gen mesh ballista: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBallistaReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshBallistaReport{}, err
	}
	report.Output = outPath
	return report, nil
}
