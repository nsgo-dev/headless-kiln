package authormeshglobe

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mflgDefaultStyle      = "flagpole"
	mflgDefaultHeight     = 3.5
	mflgDefaultWaveAmp    = 0.12
	mflgDefaultPoleColor  = "#7a7e84"
	mflgDefaultClothColor = "#b82a2a"

	mflgHorizDefaultFlagWidth  = 1.4
	mflgHorizDefaultFlagHeight = 0.9
	mflgVertDefaultFlagWidth   = 0.8
	mflgVertDefaultFlagHeight  = 1.8

	mflgFlagpoleSubdivX = 16
	mflgFlagpoleSubdivY = 8
	mflgBannerSubdivX   = 12
	mflgBannerSubdivY   = 16
	mflgPennantSubdivX  = 16
	mflgPennantSubdivY  = 6
	mflgTapestrySubdivX = 12
	mflgTapestrySubdivY = 16
	mflgStandSubdivX    = 12
	mflgStandSubdivY    = 16
)

// MeshFlagOptions configures BuildMeshFlag and WriteMeshFlagGLB.
type MeshFlagOptions struct {
	Style      string
	Height     float64
	FlagWidth  float64
	FlagHeight float64
	WaveAmp    float64
	WindColors bool
	PoleColor  string
	ClothColor string
	// ClothMaxDistance adds the cloth's MeshFlagMaxDistanceAttribute vertex attribute: 0 along the edge the cloth is attached by, which pins it there in -engine nsgo's cloth3d, and 1 elsewhere.
	ClothMaxDistance bool
}

// DefaultMeshFlagOptions returns the default fluttering flag generator options.
func DefaultMeshFlagOptions() MeshFlagOptions {
	return MeshFlagOptions{
		Style:      mflgDefaultStyle,
		Height:     mflgDefaultHeight,
		FlagWidth:  0,
		FlagHeight: 0,
		WaveAmp:    mflgDefaultWaveAmp,
		PoleColor:  mflgDefaultPoleColor,
		ClothColor: mflgDefaultClothColor,
	}
}

// MeshFlagReport summarizes a BuildMeshFlag or WriteMeshFlagGLB run.
type MeshFlagReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Height     float64    `json:"height"`
	FlagWidth  float64    `json:"flagWidth"`
	FlagHeight float64    `json:"flagHeight"`
	WaveAmp    float64    `json:"waveAmp"`
	WindColors bool       `json:"windColors"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mflgNormalizedOpts struct {
	style      string
	height     float64
	flagWidth  float64
	flagHeight float64
	waveAmp    float64
	windColors bool
	maxDist    bool
	poleColor  [3]float64
	clothColor [3]float64
}

func mflgNormalizeOptions(opts MeshFlagOptions) (mflgNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mflgDefaultStyle
	}
	var defW, defH float64
	switch style {
	case "flagpole", "pennant":
		defW, defH = mflgHorizDefaultFlagWidth, mflgHorizDefaultFlagHeight
	case "banner", "tapestry", "stand":
		defW, defH = mflgVertDefaultFlagWidth, mflgVertDefaultFlagHeight
	default:
		return mflgNormalizedOpts{}, fmt.Errorf("gen mesh flag: unsupported style %q (want flagpole, banner, pennant, tapestry, or stand)", opts.Style)
	}

	if !mflgIsFinite(opts.Height) || opts.Height <= 0 {
		return mflgNormalizedOpts{}, fmt.Errorf("gen mesh flag: height must be finite and > 0, got %v", opts.Height)
	}

	flagW := opts.FlagWidth
	if !mflgIsFinite(flagW) || flagW < 0 {
		return mflgNormalizedOpts{}, fmt.Errorf("gen mesh flag: flag-width must be finite and >= 0, got %v", opts.FlagWidth)
	}
	if flagW == 0 {
		flagW = defW
	}

	flagH := opts.FlagHeight
	if !mflgIsFinite(flagH) || flagH < 0 {
		return mflgNormalizedOpts{}, fmt.Errorf("gen mesh flag: flag-height must be finite and >= 0, got %v", opts.FlagHeight)
	}
	if flagH == 0 {
		flagH = defH
	}

	if !mflgIsFinite(opts.WaveAmp) || opts.WaveAmp < 0 || opts.WaveAmp > 1 {
		return mflgNormalizedOpts{}, fmt.Errorf("gen mesh flag: wave must be in [0, 1], got %v", opts.WaveAmp)
	}

	poleHex := strings.TrimSpace(opts.PoleColor)
	if poleHex == "" {
		poleHex = mflgDefaultPoleColor
	}
	poleCol, err := mflgParseHexRGBLinear(poleHex)
	if err != nil {
		return mflgNormalizedOpts{}, diag.Usagef("-pole-color: %v", err)
	}

	clothHex := strings.TrimSpace(opts.ClothColor)
	if clothHex == "" {
		clothHex = mflgDefaultClothColor
	}
	clothCol, err := mflgParseHexRGBLinear(clothHex)
	if err != nil {
		return mflgNormalizedOpts{}, diag.Usagef("-cloth-color: %v", err)
	}

	return mflgNormalizedOpts{
		style:      style,
		height:     opts.Height,
		flagWidth:  flagW,
		flagHeight: flagH,
		waveAmp:    opts.WaveAmp,
		windColors: opts.WindColors,
		maxDist:    opts.ClothMaxDistance,
		poleColor:  poleCol,
		clothColor: clothCol,
	}, nil
}

type mflgBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	colors    []math3d.Vec4
	indices   []uint32
	panel     mflgPanel
}

// mflgPanel is the rectangle around a style's cloth, width by height in the model's XY plane, and the edge the cloth is attached along: "left", the hoist at the pole, or "top", the rod it hangs from. -engine nsgo pins the cloth along that edge.
type mflgPanel struct {
	width, height float64
	pin           string
}

func (b *mflgBuilder) AddVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mflgBuilder) AddTri(a, c, d uint32) {
	b.indices = append(b.indices, a, c, d)
}

// addCylinderY adds a vertical tapered cylinder centered at (cx, z=cz) from y0 to y1.
func (b *mflgBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	base := uint32(len(b.positions))

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mflgNormalize3(ca*dy, dr, sa*dy)
		b.AddVertex(cx+r0*ca, y0, cz+r0*sa, nx, ny, nz, u, 0)
		b.AddVertex(cx+r1*ca, y1, cz+r1*sa, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Outward CCW winding when viewed from outside (+X, +Z).
		b.AddTri(i0, i1, i3)
		b.AddTri(i0, i3, i2)
	}

	if capBot && r0 > 1e-7 {
		center := b.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringBase := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex(cx+r0*ca, y0, cz+r0*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}

	if capTop && r1 > 1e-7 {
		center := b.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringBase := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex(cx+r1*ca, y1, cz+r1*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
}

// addCylinderX adds a horizontal cylinder along X from x0 to x1 centered at (cy, cz).
func (b *mflgBuilder) AddCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int, capLeft, capRight bool) {
	if segs < 3 || x1 <= x0 {
		return
	}
	dx := x1 - x0
	dr := r0 - r1
	base := uint32(len(b.positions))

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mflgNormalize3(dr, ca*dx, sa*dx)
		b.AddVertex(x0, cy+r0*ca, cz+r0*sa, nx, ny, nz, 0, u)
		b.AddVertex(x1, cy+r1*ca, cz+r1*sa, nx, ny, nz, 1, u)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.AddTri(i0, i2, i3)
		b.AddTri(i0, i3, i1)
	}

	if capLeft && r0 > 1e-7 {
		center := b.AddVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		ringBase := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex(x0, cy+r0*ca, cz+r0*sa, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	if capRight && r1 > 1e-7 {
		center := b.AddVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		ringBase := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex(x1, cy+r1*ca, cz+r1*sa, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

// addSphere adds a UV sphere centered at (cx, cy, cz) with radius r.
func (b *mflgBuilder) AddSphere(cx, cy, cz, r float64, stacks, slices int) {
	if stacks < 2 || slices < 3 || r <= 0 {
		return
	}
	base := uint32(len(b.positions))
	stride := uint32(slices + 1)

	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			nx, ny, nz = mflgNormalize3(nx, ny, nz)
			b.AddVertex(cx+r*nx, cy+r*ny, cz+r*nz, nx, ny, nz, u, v)
		}
	}

	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			i0 := base + uint32(st)*stride + uint32(sl)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if st > 0 {
				b.AddTri(i0, i1, i2)
			}
			if st < stacks-1 {
				b.AddTri(i1, i3, i2)
			}
		}
	}
}

// addBox adds an axis-aligned box with separate face normals.
func (b *mflgBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	quad := func(p0, p1, p2, p3 [3]float64, n [3]float64) {
		base := uint32(len(b.positions))
		b.AddVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
		b.AddVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
		b.AddVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
		b.AddVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
		b.AddTri(base, base+1, base+2)
		b.AddTri(base, base+2, base+3)
	}
	// +Z front
	quad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z back
	quad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X right
	quad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X left
	quad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// +Y top
	quad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y bottom
	quad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

// computeSmoothNormals computes area-weighted smooth vertex normals from positions and indices.
func (b *mflgBuilder) computeSmoothNormals() {
	n := len(b.positions)
	accum := make([][3]float64, n)
	for i := 0; i+2 < len(b.indices); i += 3 {
		ia, ib, ic := b.indices[i], b.indices[i+1], b.indices[i+2]
		pa, pb, pc := b.positions[ia], b.positions[ib], b.positions[ic]
		e1x, e1y, e1z := float64(pb.X-pa.X), float64(pb.Y-pa.Y), float64(pb.Z-pa.Z)
		e2x, e2y, e2z := float64(pc.X-pa.X), float64(pc.Y-pa.Y), float64(pc.Z-pa.Z)
		cx := e1y*e2z - e1z*e2y
		cy := e1z*e2x - e1x*e2z
		cz := e1x*e2y - e1y*e2x
		accum[ia][0] += cx
		accum[ia][1] += cy
		accum[ia][2] += cz
		accum[ib][0] += cx
		accum[ib][1] += cy
		accum[ib][2] += cz
		accum[ic][0] += cx
		accum[ic][1] += cy
		accum[ic][2] += cz
	}
	b.normals = make([]math3d.Vec3, n)
	for i, v := range accum {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if l <= 1e-12 {
			b.normals[i] = math3d.Vec3{X: 0, Y: 0, Z: 1}
		} else {
			b.normals[i] = math3d.Vec3{X: float32(v[0] / l), Y: float32(v[1] / l), Z: float32(v[2] / l)}
		}
	}
}

// pinned reports, for each vertex of a cloth b, whether it lies on the edge the cloth is attached by: the hoist column (U = 0) of a "left" panel or the top row (V = 0) of a "top" one, which every style writes as exact zeros.
func (b *mflgBuilder) pinned() []bool {
	out := make([]bool, len(b.uvs))
	for i, uv := range b.uvs {
		if b.panel.pin == "left" {
			out[i] = uv.X == 0
		} else {
			out[i] = uv.Y == 0
		}
	}
	return out
}

func mflgClothWave(t, s, amp float64) float64 {
	if amp == 0 || t == 0 {
		return 0
	}
	return amp * t * (math.Sin(t*2.5*math.Pi+s*0.6*math.Pi) + 0.25*math.Sin(t*5.0*math.Pi-s*0.8*math.Pi))
}

func mflgBuildFlagpole(cfg mflgNormalizedOpts, pole, cloth *mflgBuilder) {
	h := cfg.height
	rBot := mflgClamp(h*0.014, 0.025, 0.065)
	rTop := rBot * 0.65
	finialR := rTop * 2.1
	poleTop := math.Max(h-finialR*2.0, h*0.85)
	plinthH := math.Min(0.08, h*0.08)

	// Base plinth, tapered shaft, and finial orb.
	pole.AddCylinderY(0, 0, 0, plinthH, rBot*1.75, rBot*1.35, 16, true, true)
	pole.AddCylinderY(0, 0, 0, poleTop, rBot, rTop, 16, true, true)
	pole.AddSphere(0, h-finialR, 0, finialR, 8, 12)

	// Cloth attached along +X near top of pole.
	yTop := poleTop - finialR*0.6
	yBot := yTop - cfg.flagHeight
	if yBot < 0.04 {
		yBot = 0.04
		yTop = yBot + cfg.flagHeight
	}
	xAttach := rTop + 0.005
	cloth.panel = mflgPanel{width: cfg.flagWidth, height: yTop - yBot, pin: "left"}

	// Two attachment rings at top and bottom of hoist edge.
	ringR := rTop * 1.35
	ringH := math.Min(0.025, cfg.flagHeight*0.05)
	pole.AddCylinderY(0, 0, yTop-ringH, yTop+ringH, ringR, ringR, 12, true, true)
	pole.AddCylinderY(0, 0, yBot-ringH, yBot+ringH, ringR, ringR, 12, true, true)

	sx, sy := mflgFlagpoleSubdivX, mflgFlagpoleSubdivY
	stride := uint32(sx + 1)
	for iy := 0; iy <= sy; iy++ {
		v := float64(iy) / float64(sy)
		for ix := 0; ix <= sx; ix++ {
			u := float64(ix) / float64(sx)
			x := xAttach + u*cfg.flagWidth
			droop := 0.03 * cfg.flagHeight * u * u
			y := yBot + v*(yTop-yBot) - droop
			if y < 0.01 {
				y = 0.01
			}
			z := mflgClothWave(u, v, cfg.waveAmp)
			cloth.AddVertex(x, y, z, 0, 0, 1, u, 1.0-v)
			if cfg.windColors {
				w := float32(u)
				cloth.colors = append(cloth.colors, math3d.Vec4{X: w, Y: w, Z: w, W: 1.0})
			}
		}
	}
	for iy := 0; iy < sy; iy++ {
		for ix := 0; ix < sx; ix++ {
			i00 := uint32(iy)*stride + uint32(ix)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			cloth.AddTri(i00, i10, i11)
			cloth.AddTri(i00, i11, i01)
		}
	}
	cloth.computeSmoothNormals()
}

func mflgBuildBanner(cfg mflgNormalizedOpts, pole, cloth *mflgBuilder) {
	h := cfg.height
	rBot := mflgClamp(h*0.015, 0.026, 0.065)
	rTop := rBot * 0.72
	finialR := rTop * 2.0
	poleTop := math.Max(h-finialR*2.0, h*0.85)
	poleZ := -(rBot + 0.018)

	// Base collar, vertical pole slightly behind cloth, finial orb.
	plinthH := math.Min(0.08, h*0.08)
	pole.AddCylinderY(0, poleZ, 0, plinthH, rBot*1.8, rBot*1.3, 16, true, true)
	pole.AddCylinderY(0, poleZ, 0, poleTop, rBot, rTop, 16, true, true)
	pole.AddSphere(0, h-finialR, poleZ, finialR, 8, 12)

	// Horizontal crossbar mounted at z=0.
	barR := rTop * 0.85
	yBar := poleTop - finialR*1.4
	if yBar-barR-cfg.flagHeight < 0.04 {
		yBar = cfg.flagHeight + barR + 0.04
	}
	barHalf := cfg.flagWidth*0.5 + 0.12
	pole.AddCylinderX(-barHalf, barHalf, yBar, 0, barR, barR, 12, true, true)
	pole.AddSphere(-barHalf, yBar, 0, barR*1.65, 6, 10)
	pole.AddSphere(barHalf, yBar, 0, barR*1.65, 6, 10)
	// Bracket connecting pole to crossbar.
	pole.AddBox(-rTop*0.9, yBar-barR, poleZ, rTop*0.9, yBar+barR, 0)

	// Hanging medieval forked/swallowtail cloth banner from yTop down.
	yTop := yBar - barR
	yBot := yTop - cfg.flagHeight
	notchDepth := 0.22 * cfg.flagHeight
	cloth.panel = mflgPanel{width: cfg.flagWidth, height: cfg.flagHeight, pin: "top"}

	sx, sy := mflgBannerSubdivX, mflgBannerSubdivY
	stride := uint32(sx + 1)
	for iy := 0; iy <= sy; iy++ {
		t := float64(iy) / float64(sy) // 0 at top crossbar, 1 at forked bottom
		for ix := 0; ix <= sx; ix++ {
			u := float64(ix) / float64(sx)
			x := (u - 0.5) * cfg.flagWidth
			bottomY := yBot + notchDepth*(1.0-math.Abs(2.0*u-1.0))
			y := yTop*(1.0-t) + bottomY*t
			z := mflgClothWave(t, u, cfg.waveAmp)
			cloth.AddVertex(x, y, z, 0, 0, 1, u, t)
			if cfg.windColors {
				w := float32(t)
				cloth.colors = append(cloth.colors, math3d.Vec4{X: w, Y: w, Z: w, W: 1.0})
			}
		}
	}
	for iy := 0; iy < sy; iy++ {
		for ix := 0; ix < sx; ix++ {
			i00 := uint32(iy)*stride + uint32(ix)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			// Front face faces +Z: top row (iy) has larger Y than iy+1.
			cloth.AddTri(i00, i01, i11)
			cloth.AddTri(i00, i11, i10)
		}
	}
	cloth.computeSmoothNormals()
}

func mflgBuildPennant(cfg mflgNormalizedOpts, pole, cloth *mflgBuilder) {
	h := cfg.height
	rBot := mflgClamp(h*0.012, 0.022, 0.055)
	rTop := rBot * 0.6
	spearH := math.Min(0.22, h*0.12)
	poleTop := math.Max(h-spearH, h*0.85)
	plinthH := math.Min(0.06, h*0.06)

	// Lance/tournament pole with pointed spearhead finial.
	pole.AddCylinderY(0, 0, 0, plinthH, rBot*1.6, rBot*1.2, 14, true, true)
	pole.AddCylinderY(0, 0, 0, poleTop, rBot, rTop, 14, true, true)
	pole.AddCylinderY(0, 0, poleTop, h, rTop*1.5, 0.001, 12, true, false)

	yTop := poleTop - 0.06
	yBot := yTop - cfg.flagHeight
	if yBot < 0.04 {
		yBot = 0.04
		yTop = yBot + cfg.flagHeight
	}
	yMid := 0.5 * (yTop + yBot)
	xAttach := rTop + 0.005
	cloth.panel = mflgPanel{width: cfg.flagWidth, height: yTop - yBot, pin: "left"}

	// Attachment rings.
	ringR := rTop * 1.35
	ringH := math.Min(0.02, cfg.flagHeight*0.05)
	pole.AddCylinderY(0, 0, yTop-ringH, yTop+ringH, ringR, ringR, 12, true, true)
	pole.AddCylinderY(0, 0, yBot-ringH, yBot+ringH, ringR, ringR, 12, true, true)

	// Long tapering triangular pennant flying along +X, converging to a clean tip vertex at u=1.
	sx, sy := mflgPennantSubdivX, mflgPennantSubdivY
	stride := uint32(sx) // columns 0..sx-1
	for iy := 0; iy <= sy; iy++ {
		v := float64(iy) / float64(sy)
		for ix := 0; ix < sx; ix++ {
			u := float64(ix) / float64(sx)
			halfH := 0.5 * cfg.flagHeight * (1.0 - u)
			x := xAttach + u*cfg.flagWidth
			droop := 0.03 * cfg.flagHeight * u * u
			y := yMid + (2.0*v-1.0)*halfH - droop
			if y < 0.01 {
				y = 0.01
			}
			z := mflgClothWave(u, v, cfg.waveAmp)
			cloth.AddVertex(x, y, z, 0, 0, 1, u, 1.0-v)
			if cfg.windColors {
				w := float32(u)
				cloth.colors = append(cloth.colors, math3d.Vec4{X: w, Y: w, Z: w, W: 1.0})
			}
		}
	}
	// Single sharp tip vertex at u=1, v=0.5.
	tipY := yMid - 0.03*cfg.flagHeight
	if tipY < 0.01 {
		tipY = 0.01
	}
	tipZ := mflgClothWave(1.0, 0.5, cfg.waveAmp)
	tipIdx := cloth.AddVertex(xAttach+cfg.flagWidth, tipY, tipZ, 0, 0, 1, 1.0, 0.5)
	if cfg.windColors {
		cloth.colors = append(cloth.colors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1.0})
	}

	// Main grid quads for columns 0..sx-2.
	for iy := 0; iy < sy; iy++ {
		for ix := 0; ix < sx-1; ix++ {
			i00 := uint32(iy)*stride + uint32(ix)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			cloth.AddTri(i00, i10, i11)
			cloth.AddTri(i00, i11, i01)
		}
		// Final fan triangles converging into the pennant tip.
		i0 := uint32(iy)*stride + uint32(sx-1)
		i1 := uint32(iy+1)*stride + uint32(sx-1)
		cloth.AddTri(i0, tipIdx, i1)
	}
	cloth.computeSmoothNormals()
}

func mflgBuildTapestry(cfg mflgNormalizedOpts, pole, cloth *mflgBuilder) {
	// Grounded cleanly at Y=0: tapestry hangs from yTop=flagHeight down to yBot=0.
	yBot := 0.0
	yTop := cfg.flagHeight
	rodR := mflgClamp(cfg.flagWidth*0.028, 0.016, 0.04)
	yRod := yTop + rodR
	rodHalf := cfg.flagWidth*0.5 + 0.14
	cloth.panel = mflgPanel{width: cfg.flagWidth, height: yTop - yBot, pin: "top"}

	// Horizontal gilded wall rod with ornate endcap spheres.
	pole.AddCylinderX(-rodHalf, rodHalf, yRod, 0, rodR, rodR, 14, true, true)
	pole.AddSphere(-rodHalf, yRod, 0, rodR*1.8, 8, 12)
	pole.AddSphere(rodHalf, yRod, 0, rodR*1.8, 8, 12)

	// Two wall-mount brackets behind the rod.
	brX := cfg.flagWidth * 0.36
	brDepth := rodR * 3.5
	for _, sign := range []float64{-1, 1} {
		bx := sign * brX
		pole.AddBox(bx-rodR*0.7, yRod-rodR*0.8, -brDepth, bx+rodR*0.7, yRod+rodR*0.8, 0)
		// Wall mounting plate.
		pole.AddBox(bx-rodR*1.4, yRod-rodR*2.0, -brDepth-0.015, bx+rodR*1.4, yRod+rodR*2.0, -brDepth)
	}

	// Decorative tassels hanging from the left and right rod ends.
	tasselLen := math.Min(0.24, cfg.flagHeight*0.25)
	tasselX := rodHalf - rodR*1.2
	for _, sign := range []float64{-1, 1} {
		tx := sign * tasselX
		cordBot := yRod - tasselLen*0.55
		bellBot := yRod - tasselLen
		pole.AddCylinderY(tx, 0, cordBot, yRod, rodR*0.25, rodR*0.25, 8, true, true)
		pole.AddSphere(tx, cordBot, 0, rodR*0.65, 6, 8)
		pole.AddCylinderY(tx, 0, bellBot, cordBot, rodR*0.95, rodR*0.45, 10, true, true)
	}

	// Hanging rectangular tapestry cloth with gentle drape folds and wind ripple.
	sx, sy := mflgTapestrySubdivX, mflgTapestrySubdivY
	stride := uint32(sx + 1)
	for iy := 0; iy <= sy; iy++ {
		t := float64(iy) / float64(sy) // 0 at top rod, 1 at bottom hem
		for ix := 0; ix <= sx; ix++ {
			u := float64(ix) / float64(sx)
			x := (u - 0.5) * cfg.flagWidth
			y := yTop*(1.0-t) + yBot*t
			var z float64
			if cfg.waveAmp > 0 && t > 0 {
				z = cfg.waveAmp * t * (0.7*math.Sin(u*4.0*math.Pi) + 0.5*math.Sin(t*2.0*math.Pi+u*0.5*math.Pi))
			}
			cloth.AddVertex(x, y, z, 0, 0, 1, u, t)
			if cfg.windColors {
				w := float32(t)
				cloth.colors = append(cloth.colors, math3d.Vec4{X: w, Y: w, Z: w, W: 1.0})
			}
		}
	}
	for iy := 0; iy < sy; iy++ {
		for ix := 0; ix < sx; ix++ {
			i00 := uint32(iy)*stride + uint32(ix)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			cloth.AddTri(i00, i01, i11)
			cloth.AddTri(i00, i11, i10)
		}
	}
	cloth.computeSmoothNormals()
}

func mflgBuildStand(cfg mflgNormalizedOpts, pole, cloth *mflgBuilder) {
	h := cfg.height
	rPole := mflgClamp(h*0.014, 0.024, 0.055)
	poleZ := -(rPole + 0.018)
	baseR := mflgClamp(h*0.095, 0.20, 0.42)
	baseH1 := math.Min(0.08, h*0.05)
	baseH2 := math.Min(0.16, h*0.10)

	// Ornate weighted stepped pedestal base grounded at Y=0.
	pole.AddCylinderY(0, poleZ, 0, baseH1, baseR, baseR*0.88, 12, true, true)
	pole.AddCylinderY(0, poleZ, baseH1, baseH2, baseR*0.62, rPole*1.6, 12, true, true)
	// Four radial support feet around pedestal base.
	footW := baseR * 0.22
	footL := baseR * 1.15
	footH := baseH1 * 0.75
	pole.AddBox(-footL, 0, poleZ-footW*0.5, footL, footH, poleZ+footW*0.5)
	pole.AddBox(-footW*0.5, 0, poleZ-footL, footW*0.5, footH, poleZ+footL)

	// Vertical staff and ornate finial.
	finialH := math.Min(0.20, h*0.10)
	poleTop := math.Max(h-finialH, h*0.85)
	pole.AddCylinderY(0, poleZ, baseH2, poleTop, rPole, rPole*0.82, 14, true, true)
	pole.AddSphere(0, poleTop, poleZ, rPole*1.65, 8, 10)
	pole.AddCylinderY(0, poleZ, poleTop+rPole, h, rPole*1.2, 0.001, 10, true, false)

	// Crossbar at z=0 with endcap orbs and center bracket.
	barR := rPole * 0.8
	yBar := poleTop - 0.10
	if yBar-barR-cfg.flagHeight < 0.04 {
		yBar = cfg.flagHeight + barR + 0.04
	}
	barHalf := cfg.flagWidth*0.5 + 0.14
	pole.AddCylinderX(-barHalf, barHalf, yBar, 0, barR, barR, 12, true, true)
	pole.AddSphere(-barHalf, yBar, 0, barR*1.8, 6, 10)
	pole.AddSphere(barHalf, yBar, 0, barR*1.8, 6, 10)
	pole.AddBox(-rPole*0.9, yBar-barR, poleZ, rPole*0.9, yBar+barR, 0)

	// Guild war-banner cloth with pointed chevron bottom tip.
	yTop := yBar - barR
	yBot := yTop - cfg.flagHeight
	pointDepth := 0.22 * cfg.flagHeight
	cloth.panel = mflgPanel{width: cfg.flagWidth, height: cfg.flagHeight, pin: "top"}

	sx, sy := mflgStandSubdivX, mflgStandSubdivY
	stride := uint32(sx + 1)
	for iy := 0; iy <= sy; iy++ {
		t := float64(iy) / float64(sy) // 0 at crossbar, 1 at pointed bottom
		for ix := 0; ix <= sx; ix++ {
			u := float64(ix) / float64(sx)
			x := (u - 0.5) * cfg.flagWidth
			bottomY := yBot + pointDepth*math.Abs(2.0*u-1.0)
			y := yTop*(1.0-t) + bottomY*t
			z := mflgClothWave(t, u, cfg.waveAmp)
			cloth.AddVertex(x, y, z, 0, 0, 1, u, t)
			if cfg.windColors {
				w := float32(t)
				cloth.colors = append(cloth.colors, math3d.Vec4{X: w, Y: w, Z: w, W: 1.0})
			}
		}
	}
	for iy := 0; iy < sy; iy++ {
		for ix := 0; ix < sx; ix++ {
			i00 := uint32(iy)*stride + uint32(ix)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			cloth.AddTri(i00, i01, i11)
			cloth.AddTri(i00, i11, i10)
		}
	}
	cloth.computeSmoothNormals()
}

// mflgBuildParts builds the pole and cloth geometry of cfg's style, grounded at Y = 0.
func mflgBuildParts(cfg mflgNormalizedOpts) (*mflgBuilder, *mflgBuilder) {
	var pole, cloth mflgBuilder
	switch cfg.style {
	case "flagpole":
		mflgBuildFlagpole(cfg, &pole, &cloth)
	case "banner":
		mflgBuildBanner(cfg, &pole, &cloth)
	case "pennant":
		mflgBuildPennant(cfg, &pole, &cloth)
	case "tapestry":
		mflgBuildTapestry(cfg, &pole, &cloth)
	case "stand":
		mflgBuildStand(cfg, &pole, &cloth)
	}

	// Ensure combined geometry is strictly grounded at Y = 0.
	bMin, _ := mflgCombinedBounds(pole.positions, cloth.positions)
	if math.Abs(bMin[1]) > 1e-9 {
		shiftY := float32(-bMin[1])
		for i := range pole.positions {
			pole.positions[i].Y += shiftY
		}
		for i := range cloth.positions {
			cloth.positions[i].Y += shiftY
		}
	}
	return &pole, &cloth
}

// BuildMeshFlag constructs a deterministic procedural flag, banner, pennant,
// tapestry, or guild stand scene model according to opts.
func BuildMeshFlag(opts MeshFlagOptions) (*scenemodel.Built, MeshFlagReport, error) {
	cfg, err := mflgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFlagReport{}, err
	}
	pole, cloth := mflgBuildParts(cfg)
	bMin, bMax := mflgCombinedBounds(pole.positions, cloth.positions)

	poleMat := scenemodel.Material{
		Name: "flag_pole",
		BaseColor: math3d.Vec4{
			X: float32(cfg.poleColor[0]),
			Y: float32(cfg.poleColor[1]),
			Z: float32(cfg.poleColor[2]),
			W: 1.0,
		},
		Roughness:   0.35,
		Metallic:    0.75,
		DoubleSided: false,
	}

	clothMat := scenemodel.Material{
		Name: "flag_cloth",
		BaseColor: math3d.Vec4{
			X: float32(cfg.clothColor[0]),
			Y: float32(cfg.clothColor[1]),
			Z: float32(cfg.clothColor[2]),
			W: 1.0,
		},
		Roughness:   0.85,
		Metallic:    0.0,
		DoubleSided: true,
	}

	poleMesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions: pole.positions,
		Normals:   pole.normals,
		UVs:       pole.uvs,
		Indices:   pole.indices,
	})
	clothMesh := render3d.Mesh{
		Positions:    cloth.positions,
		Normals:      cloth.normals,
		UVs:          cloth.uvs,
		Indices:      cloth.indices,
		LinearColors: slices.Clone(cloth.colors),
	}
	if cfg.maxDist {
		data := make([]float32, len(cloth.positions))
		for i, pinned := range cloth.pinned() {
			if !pinned {
				data[i] = 1
			}
		}
		clothMesh.Custom = map[string]render3d.VertexAttribute{MeshFlagMaxDistanceAttribute: {Format: render3d.VertexAttributeUnorm8, Components: 1, Data: data}}
	}
	clothMesh = sceneuvupright.Mesh(clothMesh)
	clothColors := clothMesh.LinearColors
	if !cfg.windColors {
		clothMesh.LinearColors = nil
	}

	polePart := scenemodel.Part{
		Mesh:       poleMesh,
		MeshID:     0,
		MaterialID: 0,
		Material:   poleMat,
	}
	clothPart := scenemodel.Part{
		Mesh:         clothMesh,
		VertexColors: clothColors,
		MeshID:       1,
		MaterialID:   1,
		Material:     clothMat,
	}

	root := scene3d.NewNode("main")
	poleNode := scene3d.NewNode(MeshFlagPoleNode)
	clothNode := scene3d.NewNode(MeshFlagClothNode)
	if err := root.AddChild(poleNode); err != nil {
		return nil, MeshFlagReport{}, fmt.Errorf("gen mesh flag: build scene graph: %w", err)
	}
	if err := root.AddChild(clothNode); err != nil {
		return nil, MeshFlagReport{}, fmt.Errorf("gen mesh flag: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{
			MeshFlagPoleNode:  poleNode,
			MeshFlagClothNode: clothNode,
		},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   poleNode,
				Object: MeshFlagPoleNode,
				Parts:  []scenemodel.Part{polePart},
			},
			{
				Node:   clothNode,
				Object: MeshFlagClothNode,
				Parts:  []scenemodel.Part{clothPart},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	totalVerts := len(poleMesh.Positions) + len(clothMesh.Positions)
	totalTris := (len(pole.indices) + len(cloth.indices)) / 3

	rep := MeshFlagReport{
		Style:      cfg.style,
		Height:     cfg.height,
		FlagWidth:  cfg.flagWidth,
		FlagHeight: cfg.flagHeight,
		WaveAmp:    cfg.waveAmp,
		WindColors: cfg.windColors,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  2,
		BoundsMin:  mflgCleanVec3(bMin),
		BoundsMax:  mflgCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFlagGLB generates a flag/banner mesh and writes it atomically to outPath.
func WriteMeshFlagGLB(outPath string, opts MeshFlagOptions) (MeshFlagReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFlagReport{}, errors.New("gen mesh flag: output path is required")
	}

	built, rep, err := BuildMeshFlag(opts)
	if err != nil {
		return MeshFlagReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFlagReport{}, fmt.Errorf("gen mesh flag: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFlagReport{}, fmt.Errorf("gen mesh flag: mkdir: %w", err)
	}
	if err := mflgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFlagReport{}, fmt.Errorf("gen mesh flag: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mflgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mflgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mflgCombinedBounds(a, b []math3d.Vec3) ([3]float64, [3]float64) {
	first := true
	var bMin, bMax [3]float64
	scan := func(pos []math3d.Vec3) {
		for _, p := range pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if first {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				first = false
				continue
			}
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
	scan(a)
	scan(b)
	return bMin, bMax
}

func mflgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mflgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mflgCleanZero(v[0]), mflgCleanZero(v[1]), mflgCleanZero(v[2])}
}

func mflgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mflgParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mflgSRGBToLinear(float64(r) / 255.0),
		mflgSRGBToLinear(float64(g) / 255.0),
		mflgSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mflgSRGBToLinear(c float64) float64 {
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

func mflgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshflag-*.tmp")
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
