package authormeshhydrant

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshGreenhouseStyle selects the botanical conservatory or greenhouse archetype to generate.
type MeshGreenhouseStyle string

const (
	MeshGreenhouseGarden    MeshGreenhouseStyle = "garden"
	MeshGreenhouseVictorian MeshGreenhouseStyle = "victorian"
	MeshGreenhouseBiodome   MeshGreenhouseStyle = "biodome"
	MeshGreenhouseHoop      MeshGreenhouseStyle = "hoop"
	MeshGreenhouseLeanto    MeshGreenhouseStyle = "leanto"
)

const (
	mgrhDefaultWidth  = 4.2
	mgrhDefaultDepth  = 6.0
	mgrhDefaultHeight = 3.2
	mgrhEps           = 1e-9
)

// MeshGreenhouseOptions configures BuildMeshGreenhouse and WriteMeshGreenhouseGLB.
type MeshGreenhouseOptions struct {
	// Style selects the greenhouse archetype: garden, victorian, biodome, hoop, or leanto.
	Style MeshGreenhouseStyle
	// Width is the overall structure width along X in metres (> 0, default 4.2).
	Width float64
	// Depth is the overall structure depth along Z in metres (> 0, default 6.0).
	Depth float64
	// Height is the overall structure height along Y in metres (> 0, default 3.2).
	Height float64
	// Beds adds interior raised soil planter beds or benches when true (default true).
	Beds bool
	// FrameColor overrides the mullion/rib/frame sRGB #RRGGBB colour when non-empty.
	FrameColor string
	// BaseColor overrides the brick/stone/alloy plinth sRGB #RRGGBB colour when non-empty.
	BaseColor string
	// GlassColor overrides the translucent glazing/canopy sRGB #RRGGBB colour when non-empty.
	GlassColor string
}

// DefaultMeshGreenhouseOptions returns the default procedural greenhouse generator options.
func DefaultMeshGreenhouseOptions() MeshGreenhouseOptions {
	return MeshGreenhouseOptions{
		Style:  MeshGreenhouseGarden,
		Width:  mgrhDefaultWidth,
		Depth:  mgrhDefaultDepth,
		Height: mgrhDefaultHeight,
		Beds:   true,
	}
}

// MeshGreenhouseReport summarizes a BuildMeshGreenhouse or WriteMeshGreenhouseGLB run.
type MeshGreenhouseReport struct {
	Output    string              `json:"output,omitempty"`
	Style     MeshGreenhouseStyle `json:"style"`
	Width     float64             `json:"width"`
	Depth     float64             `json:"depth"`
	Height    float64             `json:"height"`
	Beds      bool                `json:"beds"`
	Vertices  int                 `json:"vertices"`
	Triangles int                 `json:"triangles"`
	Materials []string            `json:"materials"`
	MinY      float64             `json:"minY"`
	MaxY      float64             `json:"maxY"`
}

type mgrhSlot int

const (
	mgrhSlotBase mgrhSlot = iota
	mgrhSlotFrame
	mgrhSlotGlass
	mgrhSlotBedBox
	mgrhSlotSoil
	mgrhSlotCount
)

type mgrhPalette struct {
	baseHex    string
	frameHex   string
	glassHex   string
	bedBoxHex  string
	soilHex    string
	baseRough  float32
	baseMetal  float32
	frameRough float32
	frameMetal float32
	glassRough float32
	glassAlpha float32
	bedRough   float32
	bedMetal   float32
}

type mgrhNormalizedOpts struct {
	style     MeshGreenhouseStyle
	width     float64
	depth     float64
	height    float64
	beds      bool
	baseLin   [3]float32
	frameLin  [3]float32
	glassLin  [3]float32
	bedBoxLin [3]float32
	soilLin   [3]float32
	palette   mgrhPalette
}

func mgrhIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrhClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgrhStylePalette(style MeshGreenhouseStyle) mgrhPalette {
	switch style {
	case MeshGreenhouseVictorian:
		return mgrhPalette{
			baseHex:    "#CFC9BE", // dressed limestone plinth
			frameHex:   "#2A3B34", // classic Kew dark wrought iron
			glassHex:   "#B8DCE8",
			bedBoxHex:  "#A8A296", // cast stone planter curbs
			soilHex:    "#36251A",
			baseRough:  0.84,
			baseMetal:  0.0,
			frameRough: 0.36,
			frameMetal: 0.78,
			glassRough: 0.07,
			glassAlpha: 0.34,
			bedRough:   0.82,
			bedMetal:   0.05,
		}
	case MeshGreenhouseBiodome:
		return mgrhPalette{
			baseHex:    "#5A6068", // pressurized colony foundation alloy/concrete
			frameHex:   "#D4D9E0", // aerospace titanium/white alloy struts
			glassHex:   "#8FD3F4", // tinted pressurized dome glass
			bedBoxHex:  "#474F59", // hydroponic composite planter ring
			soilHex:    "#3D281C",
			baseRough:  0.58,
			baseMetal:  0.35,
			frameRough: 0.32,
			frameMetal: 0.80,
			glassRough: 0.06,
			glassAlpha: 0.32,
			bedRough:   0.52,
			bedMetal:   0.40,
		}
	case MeshGreenhouseHoop:
		return mgrhPalette{
			baseHex:    "#7A6A58", // pressure-treated timber base rail
			frameHex:   "#9AA4AE", // galvanized steel hoop ribs
			glassHex:   "#E6EEF2", // translucent milky polyethylene film
			bedBoxHex:  "#8C6847", // farm timber raised beds
			soilHex:    "#3A271B",
			baseRough:  0.86,
			baseMetal:  0.0,
			frameRough: 0.38,
			frameMetal: 0.74,
			glassRough: 0.30,
			glassAlpha: 0.48,
			bedRough:   0.84,
			bedMetal:   0.0,
		}
	case MeshGreenhouseLeanto:
		return mgrhPalette{
			baseHex:    "#9B4F3B", // warm red-terracotta garden brick
			frameHex:   "#EAE6DC", // painted cream timber/aluminum mullions
			glassHex:   "#AED6E6",
			bedBoxHex:  "#7D593C", // cedar potting bench
			soilHex:    "#38261B",
			baseRough:  0.88,
			baseMetal:  0.0,
			frameRough: 0.56,
			frameMetal: 0.15,
			glassRough: 0.08,
			glassAlpha: 0.35,
			bedRough:   0.82,
			bedMetal:   0.0,
		}
	default: // garden
		return mgrhPalette{
			baseHex:    "#9E4B39", // classic red brick dwarf wall
			frameHex:   "#3B5243", // heritage garden green aluminum/wood frame
			glassHex:   "#B0DAE8",
			bedBoxHex:  "#825C3E", // timber planting benches
			soilHex:    "#3A281C",
			baseRough:  0.88,
			baseMetal:  0.0,
			frameRough: 0.48,
			frameMetal: 0.35,
			glassRough: 0.08,
			glassAlpha: 0.34,
			bedRough:   0.82,
			bedMetal:   0.0,
		}
	}
}

func mgrhParseHexColor(label, raw, fallback string) ([3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh greenhouse: %s %q must be #RRGGBB", label, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh greenhouse: invalid %s %q", label, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mgrhNormalizeOptions(opts MeshGreenhouseOptions) (mgrhNormalizedOpts, error) {
	style := MeshGreenhouseStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = MeshGreenhouseGarden
	}
	switch style {
	case MeshGreenhouseGarden, MeshGreenhouseVictorian, MeshGreenhouseBiodome, MeshGreenhouseHoop, MeshGreenhouseLeanto:
	default:
		return mgrhNormalizedOpts{}, diag.Usagef("-style must be garden, victorian, biodome, hoop, or leanto, got %q", opts.Style)
	}
	if !mgrhIsFinite(opts.Width) || opts.Width <= 0 {
		return mgrhNormalizedOpts{}, fmt.Errorf("gen mesh greenhouse: width must be finite and > 0, got %v", opts.Width)
	}
	if !mgrhIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mgrhNormalizedOpts{}, fmt.Errorf("gen mesh greenhouse: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mgrhIsFinite(opts.Height) || opts.Height <= 0 {
		return mgrhNormalizedOpts{}, fmt.Errorf("gen mesh greenhouse: height must be finite and > 0, got %v", opts.Height)
	}

	pal := mgrhStylePalette(style)
	baseLin, err := mgrhParseHexColor("base-color", opts.BaseColor, pal.baseHex)
	if err != nil {
		return mgrhNormalizedOpts{}, err
	}
	frameLin, err := mgrhParseHexColor("frame-color", opts.FrameColor, pal.frameHex)
	if err != nil {
		return mgrhNormalizedOpts{}, err
	}
	glassLin, err := mgrhParseHexColor("glass-color", opts.GlassColor, pal.glassHex)
	if err != nil {
		return mgrhNormalizedOpts{}, err
	}
	bedBoxLin, err := mgrhParseHexColor("bed-box-color", "", pal.bedBoxHex)
	if err != nil {
		return mgrhNormalizedOpts{}, err
	}
	soilLin, err := mgrhParseHexColor("soil-color", "", pal.soilHex)
	if err != nil {
		return mgrhNormalizedOpts{}, err
	}

	return mgrhNormalizedOpts{
		style:     style,
		width:     opts.Width,
		depth:     opts.Depth,
		height:    opts.Height,
		beds:      opts.Beds,
		baseLin:   baseLin,
		frameLin:  frameLin,
		glassLin:  glassLin,
		bedBoxLin: bedBoxLin,
		soilLin:   soilLin,
		palette:   pal,
	}, nil
}

// -----------------------------------------------------------------------------
// Geometry builder
// -----------------------------------------------------------------------------

type mgrhVec3 struct {
	x, y, z float64
}

func mgrhSub(a, b mgrhVec3) mgrhVec3 {
	return mgrhVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mgrhAdd(a, b mgrhVec3) mgrhVec3 {
	return mgrhVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mgrhScale(a mgrhVec3, s float64) mgrhVec3 {
	return mgrhVec3{a.x * s, a.y * s, a.z * s}
}

func mgrhCross(a, b mgrhVec3) mgrhVec3 {
	return mgrhVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mgrhDot(a, b mgrhVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mgrhLen(a mgrhVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mgrhNorm(a mgrhVec3) (mgrhVec3, float64) {
	l := mgrhLen(a)
	if l < mgrhEps {
		return mgrhVec3{0, 1, 0}, 0
	}
	return mgrhVec3{a.x / l, a.y / l, a.z / l}, l
}

func mgrhToVec3(v mgrhVec3) math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mgrhMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mgrhBuilder struct {
	slots [mgrhSlotCount]*mgrhMeshBuf
}

func mgrhNewBuilder() *mgrhBuilder {
	b := &mgrhBuilder{}
	for i := range b.slots {
		b.slots[i] = &mgrhMeshBuf{}
	}
	return b
}

func (b *mgrhBuilder) AddTri(slot mgrhSlot, p0, p1, p2 mgrhVec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := mgrhSub(p1, p0)
	e2 := mgrhSub(p2, p0)
	n, l := mgrhNorm(mgrhCross(e1, e2))
	if l < mgrhEps {
		return
	}
	buf := b.slots[slot]
	base := uint32(len(buf.positions))
	nv := mgrhToVec3(n)
	buf.positions = append(buf.positions, mgrhToVec3(p0), mgrhToVec3(p1), mgrhToVec3(p2))
	buf.normals = append(buf.normals, nv, nv, nv)
	buf.uvs = append(buf.uvs, uv0, uv1, uv2)
	buf.indices = append(buf.indices, base, base+1, base+2)
}

func (b *mgrhBuilder) addTriAutoUV(slot mgrhSlot, p0, p1, p2 mgrhVec3) {
	e1 := mgrhSub(p1, p0)
	e2 := mgrhSub(p2, p0)
	n, l := mgrhNorm(mgrhCross(e1, e2))
	if l < mgrhEps {
		return
	}
	uAxis, ul := mgrhNorm(e1)
	if ul < mgrhEps {
		return
	}
	vAxis := mgrhCross(n, uAxis)
	uv0 := math3d.Vec2{X: 0, Y: 0}
	uv1 := math3d.Vec2{X: float32(ul), Y: 0}
	uv2 := math3d.Vec2{X: float32(mgrhDot(e2, uAxis)), Y: float32(mgrhDot(e2, vAxis))}
	b.AddTri(slot, p0, p1, p2, uv0, uv1, uv2)
}

func (b *mgrhBuilder) AddQuad(slot mgrhSlot, p0, p1, p2, p3 mgrhVec3) {
	e1 := mgrhSub(p1, p0)
	e2 := mgrhSub(p3, p0)
	n, l := mgrhNorm(mgrhCross(e1, e2))
	if l < mgrhEps {
		e1b := mgrhSub(p2, p0)
		n, l = mgrhNorm(mgrhCross(e1b, e2))
		if l < mgrhEps {
			return
		}
	}
	uLen := mgrhLen(e1)
	vLen := mgrhLen(e2)
	buf := b.slots[slot]
	base := uint32(len(buf.positions))
	nv := mgrhToVec3(n)
	buf.positions = append(buf.positions, mgrhToVec3(p0), mgrhToVec3(p1), mgrhToVec3(p2), mgrhToVec3(p3))
	buf.normals = append(buf.normals, nv, nv, nv, nv)
	buf.uvs = append(buf.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	buf.indices = append(buf.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mgrhBuilder) AddBox(slot mgrhSlot, minX, minY, minZ, maxX, maxY, maxZ float64) {
	if maxX <= minX+mgrhEps || maxY <= minY+mgrhEps || maxZ <= minZ+mgrhEps {
		return
	}
	p000 := mgrhVec3{minX, minY, minZ}
	p100 := mgrhVec3{maxX, minY, minZ}
	p110 := mgrhVec3{maxX, maxY, minZ}
	p010 := mgrhVec3{minX, maxY, minZ}
	p001 := mgrhVec3{minX, minY, maxZ}
	p101 := mgrhVec3{maxX, minY, maxZ}
	p111 := mgrhVec3{maxX, maxY, maxZ}
	p011 := mgrhVec3{minX, maxY, maxZ}

	// +Z front
	b.AddQuad(slot, p001, p101, p111, p011)
	// -Z back
	b.AddQuad(slot, p100, p000, p010, p110)
	// +X right
	b.AddQuad(slot, p101, p100, p110, p111)
	// -X left
	b.AddQuad(slot, p000, p001, p011, p010)
	// +Y top
	b.AddQuad(slot, p011, p111, p110, p010)
	// -Y bottom
	b.AddQuad(slot, p000, p100, p101, p001)
}

// addBeam emits a rectangular strut oriented from a to b with cross-section (thickW x thickH).
func (b *mgrhBuilder) AddBeam(slot mgrhSlot, a, c mgrhVec3, thickW, thickH float64) {
	dir, length := mgrhNorm(mgrhSub(c, a))
	if length < mgrhEps || thickW <= mgrhEps || thickH <= mgrhEps {
		return
	}
	ref := mgrhVec3{0, 1, 0}
	if math.Abs(mgrhDot(dir, ref)) > 0.96 {
		ref = mgrhVec3{1, 0, 0}
	}
	side, _ := mgrhNorm(mgrhCross(dir, ref))
	up, _ := mgrhNorm(mgrhCross(side, dir))

	hw := thickW * 0.5
	hh := thickH * 0.5
	sw := mgrhScale(side, hw)
	su := mgrhScale(up, hh)

	a0 := mgrhAdd(mgrhSub(a, sw), mgrhScale(su, -1))
	a1 := mgrhAdd(mgrhAdd(a, sw), mgrhScale(su, -1))
	a2 := mgrhAdd(mgrhAdd(a, sw), su)
	a3 := mgrhAdd(mgrhSub(a, sw), su)

	c0 := mgrhAdd(mgrhSub(c, sw), mgrhScale(su, -1))
	c1 := mgrhAdd(mgrhAdd(c, sw), mgrhScale(su, -1))
	c2 := mgrhAdd(mgrhAdd(c, sw), su)
	c3 := mgrhAdd(mgrhSub(c, sw), su)

	// Side faces (outward normals)
	b.AddQuad(slot, a0, a1, c1, c0) // -up
	b.AddQuad(slot, a1, a2, c2, c1) // +side
	b.AddQuad(slot, a2, a3, c3, c2) // +up
	b.AddQuad(slot, a3, a0, c0, c3) // -side
	// End caps
	b.AddQuad(slot, a3, a2, a1, a0) // -dir
	b.AddQuad(slot, c0, c1, c2, c3) // +dir
}

// addOctaNode adds a faceted octahedral hub joint centered at center with radius r.
func (b *mgrhBuilder) addOctaNode(slot mgrhSlot, center mgrhVec3, r float64) {
	if r <= mgrhEps {
		return
	}
	px := mgrhAdd(center, mgrhVec3{r, 0, 0})
	nx := mgrhAdd(center, mgrhVec3{-r, 0, 0})
	py := mgrhAdd(center, mgrhVec3{0, r, 0})
	ny := mgrhAdd(center, mgrhVec3{0, -r, 0})
	pz := mgrhAdd(center, mgrhVec3{0, 0, r})
	nz := mgrhAdd(center, mgrhVec3{0, 0, -r})

	// Upper 4 faces (CCW from outside)
	b.addTriAutoUV(slot, pz, px, py)
	b.addTriAutoUV(slot, px, nz, py)
	b.addTriAutoUV(slot, nz, nx, py)
	b.addTriAutoUV(slot, nx, pz, py)
	// Lower 4 faces (CCW from outside)
	b.addTriAutoUV(slot, px, pz, ny)
	b.addTriAutoUV(slot, nz, px, ny)
	b.addTriAutoUV(slot, nx, nz, ny)
	b.addTriAutoUV(slot, pz, nx, ny)
}

// addAnnularBed emits a segmented circular planter bed ring (or solid disk if innerR <= 0)
// grounded on floorY up to rimY, with dark soil recessed slightly inside the rim.
func (b *mgrhBuilder) addAnnularBed(innerR, outerR, floorY, rimY float64, segs int) {
	if outerR <= innerR+0.04 || rimY <= floorY+0.04 || segs < 6 {
		return
	}
	wallT := mgrhClamp((outerR-innerR)*0.12, 0.035, 0.08)
	soilY := rimY - 0.04
	if soilY < floorY+0.02 {
		soilY = rimY
	}

	ringPt := func(r, y, ang float64) mgrhVec3 {
		return mgrhVec3{r * math.Cos(ang), y, r * math.Sin(ang)}
	}

	soilOutR := outerR - wallT
	soilInR := innerR + wallT
	hasHole := innerR > 0.02

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)

		// Outer vertical wall (+radial outward)
		ob0 := ringPt(outerR, floorY, a0)
		ob1 := ringPt(outerR, floorY, a1)
		ot0 := ringPt(outerR, rimY, a0)
		ot1 := ringPt(outerR, rimY, a1)
		b.AddQuad(mgrhSlotBedBox, ob1, ob0, ot0, ot1)

		// Outer rim top lip
		iot0 := ringPt(soilOutR, rimY, a0)
		iot1 := ringPt(soilOutR, rimY, a1)
		b.AddQuad(mgrhSlotBedBox, ot1, ot0, iot0, iot1)

		// Inner face of outer rim down to soil
		ios0 := ringPt(soilOutR, soilY, a0)
		ios1 := ringPt(soilOutR, soilY, a1)
		b.AddQuad(mgrhSlotBedBox, iot1, iot0, ios0, ios1)

		if hasHole && soilInR < soilOutR-0.02 {
			// Inner vertical wall (-radial outward into central hole)
			ib0 := ringPt(innerR, floorY, a0)
			ib1 := ringPt(innerR, floorY, a1)
			it0 := ringPt(innerR, rimY, a0)
			it1 := ringPt(innerR, rimY, a1)
			b.AddQuad(mgrhSlotBedBox, ib0, ib1, it1, it0)

			// Inner rim top lip
			iit0 := ringPt(soilInR, rimY, a0)
			iit1 := ringPt(soilInR, rimY, a1)
			b.AddQuad(mgrhSlotBedBox, it0, it1, iit1, iit0)

			// Outer face of inner rim down to soil
			iis0 := ringPt(soilInR, soilY, a0)
			iis1 := ringPt(soilInR, soilY, a1)
			b.AddQuad(mgrhSlotBedBox, iit0, iit1, iis1, iis0)

			// Annular soil top surface (+Y)
			b.AddQuad(mgrhSlotSoil, ios1, ios0, iis0, iis1)
		} else {
			// Solid circular soil disk (+Y)
			center := mgrhVec3{0, soilY, 0}
			b.addTriAutoUV(mgrhSlotSoil, center, ios1, ios0)
		}
	}
}

// addRectBed emits a raised rectangular planter bed with box walls, optional corner legs, and recessed soil.
func (b *mgrhBuilder) addRectBed(minX, minZ, maxX, maxZ, floorY, bedH float64, legs bool) {
	w := maxX - minX
	d := maxZ - minZ
	if w <= 0.12 || d <= 0.12 || bedH <= 0.08 {
		return
	}
	wallT := mgrhClamp(math.Min(w, d)*0.08, 0.035, 0.07)
	boxBotY := floorY
	if legs {
		boxBotY = floorY + bedH*0.52
		legW := wallT * 1.4
		// Four corner legs grounded at floorY
		b.AddBox(mgrhSlotBedBox, minX, floorY, minZ, minX+legW, boxBotY, minZ+legW)
		b.AddBox(mgrhSlotBedBox, maxX-legW, floorY, minZ, maxX, boxBotY, minZ+legW)
		b.AddBox(mgrhSlotBedBox, minX, floorY, maxZ-legW, minX+legW, boxBotY, maxZ)
		b.AddBox(mgrhSlotBedBox, maxX-legW, floorY, maxZ-legW, maxX, boxBotY, maxZ)
		// Mid legs for long benches
		if d > 2.4 {
			midZ := (minZ + maxZ) * 0.5
			b.AddBox(mgrhSlotBedBox, minX, floorY, midZ-legW*0.5, minX+legW, boxBotY, midZ+legW*0.5)
			b.AddBox(mgrhSlotBedBox, maxX-legW, floorY, midZ-legW*0.5, maxX, boxBotY, midZ+legW*0.5)
		}
		// Bottom tray plank
		b.AddBox(mgrhSlotBedBox, minX, boxBotY, minZ, maxX, boxBotY+wallT, maxZ)
	}
	topY := floorY + bedH
	// Perimeter planter walls
	b.AddBox(mgrhSlotBedBox, minX, boxBotY, minZ, maxX, topY, minZ+wallT)
	b.AddBox(mgrhSlotBedBox, minX, boxBotY, maxZ-wallT, maxX, topY, maxZ)
	b.AddBox(mgrhSlotBedBox, minX, boxBotY, minZ+wallT, minX+wallT, topY, maxZ-wallT)
	b.AddBox(mgrhSlotBedBox, maxX-wallT, boxBotY, minZ+wallT, maxX, topY, maxZ-wallT)

	// Soil fill recessed slightly below rim
	soilTopY := topY - 0.035
	if soilTopY > boxBotY+0.02 {
		b.AddBox(mgrhSlotSoil, minX+wallT, boxBotY+wallT*0.5, minZ+wallT, maxX-wallT, soilTopY, maxZ-wallT)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Garden (classic rectangular backyard brick-plinth glass greenhouse)
// -----------------------------------------------------------------------------

func mgrhBuildGarden(b *mgrhBuilder, cfg mgrhNormalizedOpts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5

	baseH := mgrhClamp(H*0.22, 0.25, 0.72)
	eaveH := H * 0.64
	if eaveH <= baseH+0.4 {
		eaveH = baseH + (H-baseH)*0.55
	}
	wallT := mgrhClamp(math.Min(W, D)*0.032, 0.08, 0.16)
	mullW := mgrhClamp(math.Min(W, D)*0.016, 0.04, 0.075)
	doorW := mgrhClamp(W*0.28, 0.78, 1.15)
	if doorW > W-wallT*4 {
		doorW = W * 0.45
	}
	doorH := mgrhClamp(eaveH*0.92, baseH+0.5, 2.08)
	if doorH > eaveH-mullW {
		doorH = eaveH - mullW
	}

	// Brick dwarf-wall plinth around perimeter with doorway opening on +Z
	b.AddBox(mgrhSlotBase, -hw, 0, -hd, -hw+wallT, baseH, hd)             // left -X
	b.AddBox(mgrhSlotBase, hw-wallT, 0, -hd, hw, baseH, hd)               // right +X
	b.AddBox(mgrhSlotBase, -hw+wallT, 0, -hd, hw-wallT, baseH, -hd+wallT) // back -Z
	// Front +Z left & right of doorway
	b.AddBox(mgrhSlotBase, -hw+wallT, 0, hd-wallT, -doorW*0.5, baseH, hd)
	b.AddBox(mgrhSlotBase, doorW*0.5, 0, hd-wallT, hw-wallT, baseH, hd)
	// Low doorway threshold step
	b.AddBox(mgrhSlotBase, -doorW*0.5, 0, hd-wallT, doorW*0.5, 0.05, hd+0.04)

	// Slight projecting sill cap on dwarf wall
	capOvr := 0.02
	capH := 0.045
	b.AddBox(mgrhSlotBase, -hw-capOvr, baseH-capH, -hd-capOvr, -hw+wallT+capOvr, baseH, hd+capOvr)
	b.AddBox(mgrhSlotBase, hw-wallT-capOvr, baseH-capH, -hd-capOvr, hw+capOvr, baseH, hd+capOvr)
	b.AddBox(mgrhSlotBase, -hw-capOvr, baseH-capH, -hd-capOvr, hw+capOvr, baseH, -hd+wallT+capOvr)
	b.AddBox(mgrhSlotBase, -hw-capOvr, baseH-capH, hd-wallT-capOvr, -doorW*0.5, baseH, hd+capOvr)
	b.AddBox(mgrhSlotBase, doorW*0.5, baseH-capH, hd-wallT-capOvr, hw+capOvr, baseH, hd+capOvr)

	// Number of bays along Z and X
	baysZ := int(math.Round(D / 0.85))
	if baysZ < 3 {
		baysZ = 3
	}
	if baysZ > 12 {
		baysZ = 12
	}
	baysX := int(math.Round(W / 0.90))
	if baysX < 3 {
		baysX = 3
	}
	if baysX > 8 {
		baysX = 8
	}

	frameX := hw - wallT*0.5
	frameZ := hd - wallT*0.5
	glassInset := mullW * 0.5

	// Eave plates & ridge beam
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.5, eaveH-mullW, -frameZ-mullW*0.5, -frameX+mullW*0.5, eaveH, frameZ+mullW*0.5)
	b.AddBox(mgrhSlotFrame, frameX-mullW*0.5, eaveH-mullW, -frameZ-mullW*0.5, frameX+mullW*0.5, eaveH, frameZ+mullW*0.5)
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.5, eaveH-mullW, -frameZ-mullW*0.5, frameX+mullW*0.5, eaveH, -frameZ+mullW*0.5)
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.5, eaveH-mullW, frameZ-mullW*0.5, frameX+mullW*0.5, eaveH, frameZ+mullW*0.5)
	b.AddBox(mgrhSlotFrame, -mullW*0.65, H-mullW*1.3, -frameZ-mullW*0.5, mullW*0.65, H, frameZ+mullW*0.5)

	// Mid horizontal transom along side walls
	transomY := baseH + (eaveH-baseH)*0.52
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.35, transomY-mullW*0.35, -frameZ, -frameX+mullW*0.35, transomY+mullW*0.35, frameZ)
	b.AddBox(mgrhSlotFrame, frameX-mullW*0.35, transomY-mullW*0.35, -frameZ, frameX+mullW*0.35, transomY+mullW*0.35, frameZ)
	b.AddBox(mgrhSlotFrame, -frameX, transomY-mullW*0.35, -frameZ-mullW*0.35, frameX, transomY+mullW*0.35, -frameZ+mullW*0.35)

	// Side wall mullions, roof rafters, and side/roof glass panels
	for i := 0; i <= baysZ; i++ {
		z := -frameZ + (2*frameZ)*float64(i)/float64(baysZ)
		// Left & right vertical mullions
		b.AddBox(mgrhSlotFrame, -frameX-mullW*0.5, baseH, z-mullW*0.5, -frameX+mullW*0.5, eaveH, z+mullW*0.5)
		b.AddBox(mgrhSlotFrame, frameX-mullW*0.5, baseH, z-mullW*0.5, frameX+mullW*0.5, eaveH, z+mullW*0.5)
		// Left & right sloped roof rafters
		b.AddBeam(mgrhSlotFrame, mgrhVec3{-frameX, eaveH - mullW*0.3, z}, mgrhVec3{0, H - mullW*0.4, z}, mullW, mullW*1.1)
		b.AddBeam(mgrhSlotFrame, mgrhVec3{frameX, eaveH - mullW*0.3, z}, mgrhVec3{0, H - mullW*0.4, z}, mullW, mullW*1.1)

		if i < baysZ {
			zNext := -frameZ + (2*frameZ)*float64(i+1)/float64(baysZ)
			z0 := z + glassInset
			z1 := zNext - glassInset
			if z1 > z0+0.02 {
				// Left wall glass (-X outward normal)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{-frameX, baseH, z0},
					mgrhVec3{-frameX, baseH, z1},
					mgrhVec3{-frameX, eaveH - mullW, z1},
					mgrhVec3{-frameX, eaveH - mullW, z0},
				)
				// Right wall glass (+X outward normal)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{frameX, baseH, z1},
					mgrhVec3{frameX, baseH, z0},
					mgrhVec3{frameX, eaveH - mullW, z0},
					mgrhVec3{frameX, eaveH - mullW, z1},
				)
				// Left roof glass (up-left outward normal)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{-frameX, eaveH - mullW*0.2, z0},
					mgrhVec3{-frameX, eaveH - mullW*0.2, z1},
					mgrhVec3{0, H - mullW*0.3, z1},
					mgrhVec3{0, H - mullW*0.3, z0},
				)
				// Right roof glass (up-right outward normal)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{frameX, eaveH - mullW*0.2, z1},
					mgrhVec3{frameX, eaveH - mullW*0.2, z0},
					mgrhVec3{0, H - mullW*0.3, z0},
					mgrhVec3{0, H - mullW*0.3, z1},
				)
			}
		}
	}

	// Mid roof purlins along Z on both slopes
	midRoofX := frameX * 0.5
	midRoofY := (eaveH + H) * 0.5
	b.AddBeam(mgrhSlotFrame, mgrhVec3{-midRoofX, midRoofY - mullW*0.25, -frameZ}, mgrhVec3{-midRoofX, midRoofY - mullW*0.25, frameZ}, mullW*0.7, mullW*0.7)
	b.AddBeam(mgrhSlotFrame, mgrhVec3{midRoofX, midRoofY - mullW*0.25, -frameZ}, mgrhVec3{midRoofX, midRoofY - mullW*0.25, frameZ}, mullW*0.7, mullW*0.7)

	// Back wall (-Z) mullions + glass
	for i := 0; i <= baysX; i++ {
		x := -frameX + (2*frameX)*float64(i)/float64(baysX)
		roofY := H - (H-eaveH)*math.Abs(x)/frameX
		if i > 0 && i < baysX {
			b.AddBox(mgrhSlotFrame, x-mullW*0.45, baseH, -frameZ-mullW*0.45, x+mullW*0.45, roofY-mullW*0.2, -frameZ+mullW*0.45)
		}
		if i < baysX {
			xNext := -frameX + (2*frameX)*float64(i+1)/float64(baysX)
			x0 := x + glassInset
			x1 := xNext - glassInset
			if x1 > x0+0.02 {
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{x1, baseH, -frameZ},
					mgrhVec3{x0, baseH, -frameZ},
					mgrhVec3{x0, eaveH - mullW, -frameZ},
					mgrhVec3{x1, eaveH - mullW, -frameZ},
				)
			}
		}
	}
	// Back gable glass triangle (-Z outward)
	b.addTriAutoUV(mgrhSlotGlass,
		mgrhVec3{frameX - glassInset, eaveH - mullW*0.3, -frameZ},
		mgrhVec3{-frameX + glassInset, eaveH - mullW*0.3, -frameZ},
		mgrhVec3{0, H - mullW*0.5, -frameZ},
	)

	// Front wall (+Z): doorway frame, sidelights, gable mullions & glass
	doorHalf := doorW * 0.5
	b.AddBox(mgrhSlotFrame, -doorHalf-mullW, 0.05, frameZ-mullW*0.7, -doorHalf, doorH, frameZ+mullW*0.7)
	b.AddBox(mgrhSlotFrame, doorHalf, 0.05, frameZ-mullW*0.7, doorHalf+mullW, doorH, frameZ+mullW*0.7)
	b.AddBox(mgrhSlotFrame, -doorHalf-mullW, doorH, frameZ-mullW*0.7, doorHalf+mullW, doorH+mullW, frameZ+mullW*0.7)
	// Front gable vertical mullions above doorway
	b.AddBox(mgrhSlotFrame, -doorHalf-mullW*0.45, eaveH, frameZ-mullW*0.45, -doorHalf+mullW*0.45, H-(H-eaveH)*(doorHalf/frameX), frameZ+mullW*0.45)
	b.AddBox(mgrhSlotFrame, doorHalf-mullW*0.45, eaveH, frameZ-mullW*0.45, doorHalf+mullW*0.45, H-(H-eaveH)*(doorHalf/frameX), frameZ+mullW*0.45)
	// Sidelight glass left & right of front door (+Z outward)
	if frameX-doorHalf > mullW*2 {
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{-frameX + glassInset, baseH, frameZ},
			mgrhVec3{-doorHalf - mullW, baseH, frameZ},
			mgrhVec3{-doorHalf - mullW, eaveH - mullW, frameZ},
			mgrhVec3{-frameX + glassInset, eaveH - mullW, frameZ},
		)
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{doorHalf + mullW, baseH, frameZ},
			mgrhVec3{frameX - glassInset, baseH, frameZ},
			mgrhVec3{frameX - glassInset, eaveH - mullW, frameZ},
			mgrhVec3{doorHalf + mullW, eaveH - mullW, frameZ},
		)
	}
	// Transom glass above doorway if doorH < eaveH-mullW*1.5
	if eaveH-mullW > doorH+mullW+0.06 {
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{-doorHalf, doorH + mullW, frameZ},
			mgrhVec3{doorHalf, doorH + mullW, frameZ},
			mgrhVec3{doorHalf, eaveH - mullW, frameZ},
			mgrhVec3{-doorHalf, eaveH - mullW, frameZ},
		)
	}
	// Front gable glass triangle (+Z outward)
	b.addTriAutoUV(mgrhSlotGlass,
		mgrhVec3{-frameX + glassInset, eaveH - mullW*0.3, frameZ},
		mgrhVec3{frameX - glassInset, eaveH - mullW*0.3, frameZ},
		mgrhVec3{0, H - mullW*0.5, frameZ},
	)

	// Interior raised planting benches along left and right walls
	if cfg.beds {
		innerX := hw - wallT - 0.06
		innerZ := hd - wallT - 0.12
		bedW := mgrhClamp((innerX*2-doorW)*0.44, 0.45, 0.95)
		bedH := mgrhClamp(baseH+0.25, 0.55, 0.88)
		if innerX-bedW > 0.25 && innerZ > 0.4 {
			b.addRectBed(-innerX, -innerZ, -innerX+bedW, innerZ-0.25, 0, bedH, true)
			b.addRectBed(innerX-bedW, -innerZ, innerX, innerZ-0.25, 0, bedH, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Victorian (ornate Kew-Gardens wrought-iron conservatory + clerestory)
// -----------------------------------------------------------------------------

func mgrhBuildVictorian(b *mgrhBuilder, cfg mgrhNormalizedOpts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5

	baseH := mgrhClamp(H*0.20, 0.28, 0.78)
	eaveH := H * 0.54
	barrelTopH := H * 0.80
	clerestoryTopH := H * 0.93
	crestTopH := H

	wallT := mgrhClamp(math.Min(W, D)*0.036, 0.10, 0.18)
	mullW := mgrhClamp(math.Min(W, D)*0.015, 0.04, 0.075)
	doorW := mgrhClamp(W*0.30, 0.85, 1.35)
	doorH := mgrhClamp(eaveH*0.92, baseH+0.5, 2.2)

	// Raised stone plinth with moulded base foot and projecting coping cornice
	b.AddBox(mgrhSlotBase, -hw-0.04, 0, -hd-0.04, hw+0.04, 0.08, hd+0.04)
	b.AddBox(mgrhSlotBase, -hw, 0.08, -hd, -hw+wallT, baseH, hd)
	b.AddBox(mgrhSlotBase, hw-wallT, 0.08, -hd, hw, baseH, hd)
	b.AddBox(mgrhSlotBase, -hw+wallT, 0.08, -hd, hw-wallT, baseH, -hd+wallT)
	b.AddBox(mgrhSlotBase, -hw+wallT, 0.08, hd-wallT, -doorW*0.5, baseH, hd)
	b.AddBox(mgrhSlotBase, doorW*0.5, 0.08, hd-wallT, hw-wallT, baseH, hd)
	// Coping cornice ledge
	b.AddBox(mgrhSlotBase, -hw-0.03, baseH-0.06, -hd-0.03, -hw+wallT+0.03, baseH, hd+0.03)
	b.AddBox(mgrhSlotBase, hw-wallT-0.03, baseH-0.06, -hd-0.03, hw+0.03, baseH, hd+0.03)
	b.AddBox(mgrhSlotBase, -hw-0.03, baseH-0.06, -hd-0.03, hw+0.03, baseH, -hd+wallT+0.03)
	// Front stone entry steps
	b.AddBox(mgrhSlotBase, -doorW*0.62, 0, hd, doorW*0.62, 0.08, hd+0.28)
	b.AddBox(mgrhSlotBase, -doorW*0.54, 0.08, hd, doorW*0.54, 0.14, hd+0.14)

	baysZ := int(math.Round(D / 0.85))
	if baysZ < 4 {
		baysZ = 4
	}
	if baysZ > 12 {
		baysZ = 12
	}

	frameX := hw - wallT*0.5
	frameZ := hd - wallT*0.5
	clereHalfW := frameX * 0.24
	if clereHalfW < 0.25 {
		clereHalfW = 0.25
	}
	glassInset := mullW * 0.45

	// Ornate eave cornice & upper barrel cornice beams
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.8, eaveH-mullW*1.2, -frameZ-mullW*0.8, -frameX+mullW*0.8, eaveH+mullW*0.3, frameZ+mullW*0.8)
	b.AddBox(mgrhSlotFrame, frameX-mullW*0.8, eaveH-mullW*1.2, -frameZ-mullW*0.8, frameX+mullW*0.8, eaveH+mullW*0.3, frameZ+mullW*0.8)
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.8, eaveH-mullW*1.2, -frameZ-mullW*0.8, frameX+mullW*0.8, eaveH+mullW*0.3, -frameZ+mullW*0.8)
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.8, eaveH-mullW*1.2, frameZ-mullW*0.8, frameX+mullW*0.8, eaveH+mullW*0.3, frameZ+mullW*0.8)

	// Clerestory sill, eave, and ridge beams
	clereEaveH := barrelTopH + (clerestoryTopH-barrelTopH)*0.58
	b.AddBox(mgrhSlotFrame, -clereHalfW-mullW*0.5, barrelTopH-mullW*0.5, -frameZ, -clereHalfW+mullW*0.5, barrelTopH+mullW*0.5, frameZ)
	b.AddBox(mgrhSlotFrame, clereHalfW-mullW*0.5, barrelTopH-mullW*0.5, -frameZ, clereHalfW+mullW*0.5, barrelTopH+mullW*0.5, frameZ)
	b.AddBox(mgrhSlotFrame, -clereHalfW-mullW*0.5, clereEaveH-mullW*0.4, -frameZ, -clereHalfW+mullW*0.5, clereEaveH+mullW*0.4, frameZ)
	b.AddBox(mgrhSlotFrame, clereHalfW-mullW*0.5, clereEaveH-mullW*0.4, -frameZ, clereHalfW+mullW*0.5, clereEaveH+mullW*0.4, frameZ)
	b.AddBox(mgrhSlotFrame, -mullW*0.55, clerestoryTopH-mullW, -frameZ, mullW*0.55, clerestoryTopH, frameZ)

	// Helper to evaluate curved barrel-vault profile from eave (t=0) to clerestory base (t=1)
	archSegs := 5
	barrelPt := func(side float64, t, z float64) mgrhVec3 {
		ang := t * (math.Pi * 0.5)
		x := side * (clereHalfW + (frameX-clereHalfW)*math.Cos(ang))
		y := eaveH + (barrelTopH-eaveH)*math.Sin(ang)
		return mgrhVec3{x, y, z}
	}

	// Longitudinal purlins along the curved barrel roof
	for s := 1; s < archSegs; s++ {
		t := float64(s) / float64(archSegs)
		pL0 := barrelPt(-1, t, -frameZ)
		pL1 := barrelPt(-1, t, frameZ)
		b.AddBeam(mgrhSlotFrame, pL0, pL1, mullW*0.65, mullW*0.65)
		pR0 := barrelPt(1, t, -frameZ)
		pR1 := barrelPt(1, t, frameZ)
		b.AddBeam(mgrhSlotFrame, pR0, pR1, mullW*0.65, mullW*0.65)
	}

	// Side pilasters, arched roof ribs, clerestory posts, and glass panels
	transomY := baseH + (eaveH-baseH)*0.68
	b.AddBox(mgrhSlotFrame, -frameX-mullW*0.35, transomY-mullW*0.3, -frameZ, -frameX+mullW*0.35, transomY+mullW*0.3, frameZ)
	b.AddBox(mgrhSlotFrame, frameX-mullW*0.35, transomY-mullW*0.3, -frameZ, frameX+mullW*0.35, transomY+mullW*0.3, frameZ)

	for i := 0; i <= baysZ; i++ {
		z := -frameZ + (2*frameZ)*float64(i)/float64(baysZ)
		// Pilasters with base & capital collars
		for _, sx := range []float64{-frameX, frameX} {
			b.AddBox(mgrhSlotFrame, sx-mullW*0.6, baseH, z-mullW*0.6, sx+mullW*0.6, eaveH, z+mullW*0.6)
			b.AddBox(mgrhSlotFrame, sx-mullW*0.85, baseH, z-mullW*0.85, sx+mullW*0.85, baseH+0.07, z+mullW*0.85)
			b.AddBox(mgrhSlotFrame, sx-mullW*0.85, eaveH-mullW*1.6, z-mullW*0.85, sx+mullW*0.85, eaveH-mullW*1.1, z+mullW*0.85)
		}

		// Arched barrel ribs
		for s := 0; s < archSegs; s++ {
			t0 := float64(s) / float64(archSegs)
			t1 := float64(s+1) / float64(archSegs)
			b.AddBeam(mgrhSlotFrame, barrelPt(-1, t0, z), barrelPt(-1, t1, z), mullW, mullW*1.1)
			b.AddBeam(mgrhSlotFrame, barrelPt(1, t0, z), barrelPt(1, t1, z), mullW, mullW*1.1)
		}

		// Clerestory lantern posts and pitched cap rafters
		b.AddBox(mgrhSlotFrame, -clereHalfW-mullW*0.4, barrelTopH, z-mullW*0.4, -clereHalfW+mullW*0.4, clereEaveH, z+mullW*0.4)
		b.AddBox(mgrhSlotFrame, clereHalfW-mullW*0.4, barrelTopH, z-mullW*0.4, clereHalfW+mullW*0.4, clereEaveH, z+mullW*0.4)
		b.AddBeam(mgrhSlotFrame, mgrhVec3{-clereHalfW, clereEaveH, z}, mgrhVec3{0, clerestoryTopH, z}, mullW*0.8, mullW*0.8)
		b.AddBeam(mgrhSlotFrame, mgrhVec3{clereHalfW, clereEaveH, z}, mgrhVec3{0, clerestoryTopH, z}, mullW*0.8, mullW*0.8)

		if i < baysZ {
			zNext := -frameZ + (2*frameZ)*float64(i+1)/float64(baysZ)
			z0 := z + glassInset
			z1 := zNext - glassInset
			if z1 > z0+0.02 {
				// Sidewall glass
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{-frameX, baseH, z0},
					mgrhVec3{-frameX, baseH, z1},
					mgrhVec3{-frameX, eaveH - mullW, z1},
					mgrhVec3{-frameX, eaveH - mullW, z0},
				)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{frameX, baseH, z1},
					mgrhVec3{frameX, baseH, z0},
					mgrhVec3{frameX, eaveH - mullW, z0},
					mgrhVec3{frameX, eaveH - mullW, z1},
				)
				// Curved barrel roof glass strips
				for s := 0; s < archSegs; s++ {
					t0 := float64(s) / float64(archSegs)
					t1 := float64(s+1) / float64(archSegs)
					// Left slope (outward normal up-left)
					b.AddQuad(mgrhSlotGlass,
						barrelPt(-1, t0, z0),
						barrelPt(-1, t0, z1),
						barrelPt(-1, t1, z1),
						barrelPt(-1, t1, z0),
					)
					// Right slope (outward normal up-right)
					b.AddQuad(mgrhSlotGlass,
						barrelPt(1, t0, z1),
						barrelPt(1, t0, z0),
						barrelPt(1, t1, z0),
						barrelPt(1, t1, z1),
					)
				}
				// Clerestory side glass & cap roof glass
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{-clereHalfW, barrelTopH, z0},
					mgrhVec3{-clereHalfW, barrelTopH, z1},
					mgrhVec3{-clereHalfW, clereEaveH, z1},
					mgrhVec3{-clereHalfW, clereEaveH, z0},
				)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{clereHalfW, barrelTopH, z1},
					mgrhVec3{clereHalfW, barrelTopH, z0},
					mgrhVec3{clereHalfW, clereEaveH, z0},
					mgrhVec3{clereHalfW, clereEaveH, z1},
				)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{-clereHalfW, clereEaveH, z0},
					mgrhVec3{-clereHalfW, clereEaveH, z1},
					mgrhVec3{0, clerestoryTopH, z1},
					mgrhVec3{0, clerestoryTopH, z0},
				)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{clereHalfW, clereEaveH, z1},
					mgrhVec3{clereHalfW, clereEaveH, z0},
					mgrhVec3{0, clerestoryTopH, z0},
					mgrhVec3{0, clerestoryTopH, z1},
				)
			}
		}
	}

	// Decorative wrought-iron crest ridge along the very top
	crestRailY := clerestoryTopH + (crestTopH-clerestoryTopH)*0.45
	b.AddBox(mgrhSlotFrame, -mullW*0.25, crestRailY-0.015, -frameZ, mullW*0.25, crestRailY+0.015, frameZ)
	finials := baysZ*2 + 1
	for i := 0; i <= finials; i++ {
		z := -frameZ + (2*frameZ)*float64(i)/float64(finials)
		tipY := crestTopH
		if i%2 == 1 {
			tipY = clerestoryTopH + (crestTopH-clerestoryTopH)*0.75
		}
		b.AddBox(mgrhSlotFrame, -0.016, clerestoryTopH, z-0.016, 0.016, tipY-0.04, z+0.016)
		b.addOctaNode(mgrhSlotFrame, mgrhVec3{0, tipY - 0.025, z}, 0.028)
	}

	// End walls (-Z solid glazed, +Z with ornate doorway)
	addEndBarrelGlass := func(z float64, flip bool) {
		for s := 0; s < archSegs; s++ {
			t0 := float64(s) / float64(archSegs)
			t1 := float64(s+1) / float64(archSegs)
			l0, l1 := barrelPt(-1, t0, z), barrelPt(-1, t1, z)
			r0, r1 := barrelPt(1, t0, z), barrelPt(1, t1, z)
			if flip {
				b.AddQuad(mgrhSlotGlass, r0, l0, l1, r1)
			} else {
				b.AddQuad(mgrhSlotGlass, l0, r0, r1, l1)
			}
		}
		// Clerestory end glass
		cL0 := mgrhVec3{-clereHalfW, barrelTopH, z}
		cR0 := mgrhVec3{clereHalfW, barrelTopH, z}
		cL1 := mgrhVec3{-clereHalfW, clereEaveH, z}
		cR1 := mgrhVec3{clereHalfW, clereEaveH, z}
		apex := mgrhVec3{0, clerestoryTopH, z}
		if flip {
			b.AddQuad(mgrhSlotGlass, cR0, cL0, cL1, cR1)
			b.addTriAutoUV(mgrhSlotGlass, cR1, cL1, apex)
		} else {
			b.AddQuad(mgrhSlotGlass, cL0, cR0, cR1, cL1)
			b.addTriAutoUV(mgrhSlotGlass, cL1, cR1, apex)
		}
	}
	addEndBarrelGlass(-frameZ, true)
	addEndBarrelGlass(frameZ, false)

	// Back wall (-Z) lower glazing & mullions
	b.AddBox(mgrhSlotFrame, -clereHalfW-mullW*0.4, baseH, -frameZ-mullW*0.4, -clereHalfW+mullW*0.4, barrelTopH, -frameZ+mullW*0.4)
	b.AddBox(mgrhSlotFrame, clereHalfW-mullW*0.4, baseH, -frameZ-mullW*0.4, clereHalfW+mullW*0.4, barrelTopH, -frameZ+mullW*0.4)
	b.AddQuad(mgrhSlotGlass,
		mgrhVec3{frameX - glassInset, baseH, -frameZ},
		mgrhVec3{-frameX + glassInset, baseH, -frameZ},
		mgrhVec3{-frameX + glassInset, eaveH - mullW, -frameZ},
		mgrhVec3{frameX - glassInset, eaveH - mullW, -frameZ},
	)

	// Front wall (+Z) doorway frame & sidelights
	doorHalf := doorW * 0.5
	b.AddBox(mgrhSlotFrame, -doorHalf-mullW, 0.08, frameZ-mullW*0.8, -doorHalf, doorH, frameZ+mullW*0.8)
	b.AddBox(mgrhSlotFrame, doorHalf, 0.08, frameZ-mullW*0.8, doorHalf+mullW, doorH, frameZ+mullW*0.8)
	b.AddBox(mgrhSlotFrame, -doorHalf-mullW, doorH, frameZ-mullW*0.8, doorHalf+mullW, doorH+mullW, frameZ+mullW*0.8)
	if frameX-doorHalf > mullW*2 {
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{-frameX + glassInset, baseH, frameZ},
			mgrhVec3{-doorHalf - mullW, baseH, frameZ},
			mgrhVec3{-doorHalf - mullW, eaveH - mullW, frameZ},
			mgrhVec3{-frameX + glassInset, eaveH - mullW, frameZ},
		)
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{doorHalf + mullW, baseH, frameZ},
			mgrhVec3{frameX - glassInset, baseH, frameZ},
			mgrhVec3{frameX - glassInset, eaveH - mullW, frameZ},
			mgrhVec3{doorHalf + mullW, eaveH - mullW, frameZ},
		)
	}

	// Interior stone-and-iron planter beds (side benches + central island bed if wide enough)
	if cfg.beds {
		innerX := hw - wallT - 0.08
		innerZ := hd - wallT - 0.16
		bedW := mgrhClamp(innerX*0.36, 0.42, 0.85)
		bedH := mgrhClamp(baseH+0.12, 0.50, 0.82)
		if innerX-bedW > 0.35 && innerZ > 0.5 {
			b.addRectBed(-innerX, -innerZ, -innerX+bedW, innerZ-0.3, 0, bedH, false)
			b.addRectBed(innerX-bedW, -innerZ, innerX, innerZ-0.3, 0, bedH, false)
		}
		if W >= 4.0 && D >= 4.5 {
			islHalfW := mgrhClamp(W*0.11, 0.35, 0.65)
			islHalfD := mgrhClamp(D*0.22, 0.65, 1.45)
			b.addRectBed(-islHalfW, -islHalfD, islHalfW, islHalfD, 0, bedH*0.82, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Biodome (sci-fi Mars/colony geodesic hemisphere + airlock + planter ring)
// -----------------------------------------------------------------------------

type mgrhEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

// mgrhBuildGeodesicHemisphere generates a pole-aligned frequency-2 icosahedral hemisphere
// with an exact 10-vertex equator ring at y = 0 and 40 outward-facing triangular facets.
func mgrhBuildGeodesicHemisphere() ([]mgrhVec3, [][3]int) {
	// Pole-aligned unit icosahedron
	invSqrt5 := 1.0 / math.Sqrt(5.0)
	ringR := 2.0 * invSqrt5
	icoVerts := make([]mgrhVec3, 12)
	icoVerts[0] = mgrhVec3{0, 1, 0}   // north pole
	icoVerts[11] = mgrhVec3{0, -1, 0} // south pole
	for k := 0; k < 5; k++ {
		angU := float64(k) * 2.0 * math.Pi / 5.0
		icoVerts[1+k] = mgrhVec3{ringR * math.Cos(angU), invSqrt5, ringR * math.Sin(angU)}
		angL := angU + math.Pi/5.0
		icoVerts[6+k] = mgrhVec3{ringR * math.Cos(angL), -invSqrt5, ringR * math.Sin(angL)}
	}

	// Build outward-facing icosahedron faces relevant to upper hemisphere:
	// 5 top cap faces + 10 equatorial band faces.
	var icoFaces [][3]int
	for k := 0; k < 5; k++ {
		kNext := (k + 1) % 5
		// Top cap: north pole -> upper[kNext] -> upper[k] (verify outward normal via centroid dot)
		icoFaces = append(icoFaces, [3]int{0, 1 + kNext, 1 + k})
		// Equatorial downward-pointing: upper[k], upper[kNext], lower[k]
		icoFaces = append(icoFaces, [3]int{1 + k, 1 + kNext, 6 + k})
		// Equatorial upward-pointing: upper[kNext], lower[kNext], lower[k]
		icoFaces = append(icoFaces, [3]int{1 + kNext, 6 + kNext, 6 + k})
	}

	// Frequency-2 subdivision with vertex deduplication
	verts := make([]mgrhVec3, len(icoVerts))
	copy(verts, icoVerts)
	midCache := make(map[mgrhEdgeKey]int)
	getMid := func(i, j int) int {
		if i > j {
			i, j = j, i
		}
		key := mgrhEdgeKey{i, j}
		if idx, ok := midCache[key]; ok {
			return idx
		}
		m := mgrhScale(mgrhAdd(verts[i], verts[j]), 0.5)
		u, _ := mgrhNorm(m)
		if math.Abs(u.y) < 1e-6 {
			u.y = 0
			u, _ = mgrhNorm(u)
		}
		idx := len(verts)
		verts = append(verts, u)
		midCache[key] = idx
		return idx
	}

	var rawTris [][3]int
	for _, f := range icoFaces {
		a, b, c := f[0], f[1], f[2]
		ab := getMid(a, b)
		bc := getMid(b, c)
		ca := getMid(c, a)
		sub := [][3]int{
			{a, ab, ca},
			{ab, b, bc},
			{ca, bc, c},
			{ab, bc, ca},
		}
		for _, t := range sub {
			if verts[t[0]].y < -1e-5 || verts[t[1]].y < -1e-5 || verts[t[2]].y < -1e-5 {
				continue
			}
			// Enforce outward CCW winding relative to sphere center
			p0, p1, p2 := verts[t[0]], verts[t[1]], verts[t[2]]
			n := mgrhCross(mgrhSub(p1, p0), mgrhSub(p2, p0))
			centroid := mgrhScale(mgrhAdd(mgrhAdd(p0, p1), p2), 1.0/3.0)
			if mgrhDot(n, centroid) < 0 {
				t[1], t[2] = t[2], t[1]
			}
			rawTris = append(rawTris, t)
		}
	}

	// Compact vertex list to only vertices referenced by upper-hemisphere triangles
	remap := make(map[int]int)
	var outVerts []mgrhVec3
	var outTris [][3]int
	mapVert := func(old int) int {
		if n, ok := remap[old]; ok {
			return n
		}
		n := len(outVerts)
		outVerts = append(outVerts, verts[old])
		remap[old] = n
		return n
	}
	for _, t := range rawTris {
		outTris = append(outTris, [3]int{mapVert(t[0]), mapVert(t[1]), mapVert(t[2])})
	}
	return outVerts, outTris
}

func mgrhBuildBiodome(b *mgrhBuilder, cfg mgrhNormalizedOpts) {
	W, D, H := cfg.width, cfg.depth, cfg.height

	baseH := mgrhClamp(H*0.12, 0.22, 0.45)
	domeH := H - baseH
	if domeH < 0.5 {
		domeH = H * 0.85
		baseH = H - domeH
	}
	// Reserve airlock protrusion within depth when D > W, otherwise scale cleanly
	airlockLen := mgrhClamp(D*0.22, 0.75, 1.5)
	domeR := math.Min(W*0.5, (D-airlockLen*0.5)*0.5)
	if domeR < W*0.32 {
		domeR = math.Min(W, D) * 0.44
	}
	strutW := mgrhClamp(domeR*0.032, 0.045, 0.095)

	// Segmented pressurized alloy-and-concrete foundation ring (20 segments)
	ringSegs := 20
	ringWallT := mgrhClamp(domeR*0.08, 0.14, 0.28)
	ringPt := func(r, y, ang float64) mgrhVec3 {
		return mgrhVec3{r * math.Cos(ang), y, r * math.Sin(ang)}
	}
	for i := 0; i < ringSegs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(ringSegs)
		a1 := 2 * math.Pi * float64(i+1) / float64(ringSegs)
		// Outer sloped plinth face
		b.AddQuad(mgrhSlotBase,
			ringPt(domeR+0.08, 0, a1),
			ringPt(domeR+0.08, 0, a0),
			ringPt(domeR+0.02, baseH, a0),
			ringPt(domeR+0.02, baseH, a1),
		)
		// Top collar ring
		b.AddQuad(mgrhSlotBase,
			ringPt(domeR+0.02, baseH, a1),
			ringPt(domeR+0.02, baseH, a0),
			ringPt(domeR-ringWallT, baseH, a0),
			ringPt(domeR-ringWallT, baseH, a1),
		)
		// Inner plinth wall
		b.AddQuad(mgrhSlotBase,
			ringPt(domeR-ringWallT, 0, a0),
			ringPt(domeR-ringWallT, 0, a1),
			ringPt(domeR-ringWallT, baseH, a1),
			ringPt(domeR-ringWallT, baseH, a0),
		)
		// Interior floor deck disk at Y = 0.04
		b.addTriAutoUV(mgrhSlotBase,
			mgrhVec3{0, 0.04, 0},
			ringPt(domeR-ringWallT, 0.04, a1),
			ringPt(domeR-ringWallT, 0.04, a0),
		)
	}

	// Geodesic dome vertices scaled to (domeR, domeH) above baseH
	unitVerts, tris := mgrhBuildGeodesicHemisphere()
	worldVerts := make([]mgrhVec3, len(unitVerts))
	for i, u := range unitVerts {
		worldVerts[i] = mgrhVec3{
			x: u.x * domeR,
			y: baseH + u.y*domeH,
			z: u.z * domeR,
		}
	}

	// Unique geodesic edges
	edgeSet := make(map[mgrhEdgeKey]struct{})
	for _, t := range tris {
		edges := [3][2]int{{t[0], t[1]}, {t[1], t[2]}, {t[2], t[0]}}
		for _, e := range edges {
			a, c := e[0], e[1]
			if a > c {
				a, c = c, a
			}
			edgeSet[mgrhEdgeKey{a, c}] = struct{}{}
		}
	}
	edgeKeys := make([]mgrhEdgeKey, 0, len(edgeSet))
	for k := range edgeSet {
		edgeKeys = append(edgeKeys, k)
	}
	sort.Slice(edgeKeys, func(i, j int) bool {
		if edgeKeys[i].A != edgeKeys[j].A {
			return edgeKeys[i].A < edgeKeys[j].A
		}
		return edgeKeys[i].B < edgeKeys[j].B
	})

	// Emit alloy struts and hub nodes
	for _, k := range edgeKeys {
		b.AddBeam(mgrhSlotFrame, worldVerts[k.A], worldVerts[k.B], strutW, strutW)
	}
	for _, v := range worldVerts {
		b.addOctaNode(mgrhSlotFrame, v, strutW*0.85)
	}

	// Emit faceted tinted glass dome triangles (inset slightly toward centroid for crisp mullions)
	for _, t := range tris {
		p0, p1, p2 := worldVerts[t[0]], worldVerts[t[1]], worldVerts[t[2]]
		centroid := mgrhScale(mgrhAdd(mgrhAdd(p0, p1), p2), 1.0/3.0)
		q0 := mgrhAdd(centroid, mgrhScale(mgrhSub(p0, centroid), 0.94))
		q1 := mgrhAdd(centroid, mgrhScale(mgrhSub(p1, centroid), 0.94))
		q2 := mgrhAdd(centroid, mgrhScale(mgrhSub(p2, centroid), 0.94))
		b.addTriAutoUV(mgrhSlotGlass, q0, q1, q2)
	}

	// Pressurized airlock tunnel entrance projecting along +Z
	airW := mgrhClamp(domeR*0.62, 0.95, 1.55)
	airH := mgrhClamp(H*0.58, 1.55, 2.25)
	if airH > baseH+domeH*0.72 {
		airH = baseH + domeH*0.72
	}
	airZ0 := domeR * 0.78
	airZ1 := domeR + airlockLen
	airHalfW := airW * 0.5
	airWallT := 0.11

	// Airlock base deck & side walls
	b.AddBox(mgrhSlotBase, -airHalfW-0.06, 0, airZ0, airHalfW+0.06, 0.14, airZ1)
	b.AddBox(mgrhSlotFrame, -airHalfW-airWallT, 0.14, airZ0, -airHalfW, airH, airZ1)
	b.AddBox(mgrhSlotFrame, airHalfW, 0.14, airZ0, airHalfW+airWallT, airH, airZ1)
	b.AddBox(mgrhSlotFrame, -airHalfW-airWallT, airH, airZ0, airHalfW+airWallT, airH+airWallT, airZ1)
	// Chamfered exterior bulkhead ribs along the airlock tunnel
	for r := 0; r < 3; r++ {
		rz := airZ0 + (airZ1-airZ0)*float64(r+1)/3.0 - 0.06
		b.AddBox(mgrhSlotBase, -airHalfW-airWallT-0.05, 0, rz, -airHalfW-airWallT, airH+airWallT+0.05, rz+0.09)
		b.AddBox(mgrhSlotBase, airHalfW+airWallT, 0, rz, airHalfW+airWallT+0.05, airH+airWallT+0.05, rz+0.09)
		b.AddBox(mgrhSlotBase, -airHalfW-airWallT-0.05, airH+airWallT, rz, airHalfW+airWallT+0.05, airH+airWallT+0.05, rz+0.09)
	}
	// Glazed airlock hatch door panel at +Z end
	b.AddBox(mgrhSlotFrame, -airHalfW, 0.14, airZ1-0.06, airHalfW, 0.14+airH*0.36, airZ1)
	b.AddQuad(mgrhSlotGlass,
		mgrhVec3{-airHalfW * 0.75, 0.14 + airH*0.38, airZ1 - 0.02},
		mgrhVec3{airHalfW * 0.75, 0.14 + airH*0.38, airZ1 - 0.02},
		mgrhVec3{airHalfW * 0.75, airH - 0.12, airZ1 - 0.02},
		mgrhVec3{-airHalfW * 0.75, airH - 0.12, airZ1 - 0.02},
	)

	// Interior circular hydroponic soil planter ring + central circular bed
	if cfg.beds {
		innerLimit := domeR - ringWallT - 0.18
		if innerLimit > 0.75 {
			ringOuter := innerLimit
			ringInner := innerLimit * 0.62
			bedTop := mgrhClamp(baseH+0.32, 0.45, 0.72)
			b.addAnnularBed(ringInner, ringOuter, 0.04, bedTop, 20)
			// Central circular planter island if walkway allows
			if ringInner > 0.85 {
				b.addAnnularBed(0, ringInner*0.42, 0.04, bedTop*0.85, 14)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Style 4: Hoop (rural farm semicircular polytunnel greenhouse)
// -----------------------------------------------------------------------------

func mgrhBuildHoop(b *mgrhBuilder, cfg mgrhNormalizedOpts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5

	baseH := mgrhClamp(H*0.10, 0.14, 0.30)
	archH := H - baseH
	if archH < 0.5 {
		archH = H * 0.85
		baseH = H - archH
	}
	ribThick := mgrhClamp(math.Min(W, D)*0.014, 0.036, 0.068)
	railW := mgrhClamp(W*0.035, 0.09, 0.16)

	// Pressure-treated timber base rails along -X and +X
	b.AddBox(mgrhSlotBase, -hw, 0, -hd, -hw+railW, baseH, hd)
	b.AddBox(mgrhSlotBase, hw-railW, 0, -hd, hw, baseH, hd)

	ribs := int(math.Round(D/1.15)) + 1
	if ribs < 4 {
		ribs = 4
	}
	if ribs > 12 {
		ribs = 12
	}
	archSegs := 16
	archX := hw - railW*0.5

	archPt := func(seg int, z float64) mgrhVec3 {
		ang := math.Pi * float64(seg) / float64(archSegs)
		return mgrhVec3{
			x: -archX * math.Cos(ang),
			y: baseH + archH*math.Sin(ang),
			z: z,
		}
	}

	// Longitudinal steel purlins (ridge + 2 shoulder purlins)
	for _, segIdx := range []int{archSegs / 4, archSegs / 2, 3 * archSegs / 4} {
		p0 := archPt(segIdx, -hd)
		p1 := archPt(segIdx, hd)
		b.AddBeam(mgrhSlotFrame, p0, p1, ribThick*0.85, ribThick*0.85)
	}

	// Arched galvanized steel ribs & translucent polyethylene canopy strips
	for i := 0; i < ribs; i++ {
		z := -hd + D*float64(i)/float64(ribs-1)
		for s := 0; s < archSegs; s++ {
			p0 := archPt(s, z)
			p1 := archPt(s+1, z)
			b.AddBeam(mgrhSlotFrame, p0, p1, ribThick, ribThick)
		}
		if i < ribs-1 {
			zNext := -hd + D*float64(i+1)/float64(ribs-1)
			for s := 0; s < archSegs; s++ {
				// Canopy sits just outside rib centerline to avoid z-fighting
				a0 := math.Pi * float64(s) / float64(archSegs)
				a1 := math.Pi * float64(s+1) / float64(archSegs)
				rX := archX + ribThick*0.55
				rY := archH + ribThick*0.55
				q00 := mgrhVec3{-rX * math.Cos(a0), baseH + rY*math.Sin(a0), z}
				q01 := mgrhVec3{-rX * math.Cos(a0), baseH + rY*math.Sin(a0), zNext}
				q11 := mgrhVec3{-rX * math.Cos(a1), baseH + rY*math.Sin(a1), zNext}
				q10 := mgrhVec3{-rX * math.Cos(a1), baseH + rY*math.Sin(a1), z}
				// Outward normal points away from tunnel axis
				b.AddQuad(mgrhSlotGlass, q00, q01, q11, q10)
			}
		}
	}

	// Endwall framing (-Z closed, +Z with centered farm doorway)
	doorW := mgrhClamp(W*0.30, 0.85, 1.35)
	doorHalf := doorW * 0.5
	// Height of arch at x = doorHalf
	doorArchRatio := mgrhClamp(doorHalf/archX, 0, 0.92)
	archAtDoor := baseH + archH*math.Sqrt(1.0-doorArchRatio*doorArchRatio)
	doorH := math.Min(archAtDoor-ribThick*1.5, 2.05)
	if doorH < baseH+0.6 {
		doorH = archAtDoor - ribThick
	}

	// Back endwall (-Z): vertical framing posts + translucent endwall film
	b.AddBox(mgrhSlotBase, -hw+railW, 0, -hd, hw-railW, baseH, -hd+railW)
	b.AddBox(mgrhSlotFrame, -doorHalf-ribThick, baseH, -hd-ribThick*0.5, -doorHalf, archAtDoor, -hd+ribThick*0.5)
	b.AddBox(mgrhSlotFrame, doorHalf, baseH, -hd-ribThick*0.5, doorHalf+ribThick, archAtDoor, -hd+ribThick*0.5)
	b.AddBox(mgrhSlotFrame, -doorHalf, doorH, -hd-ribThick*0.5, doorHalf, doorH+ribThick, -hd+ribThick*0.5)
	// Semicircular fan of triangles for back endwall film (-Z outward)
	backCenter := mgrhVec3{0, baseH, -hd - ribThick*0.2}
	for s := 0; s < archSegs; s++ {
		p0 := archPt(s, -hd-ribThick*0.2)
		p1 := archPt(s+1, -hd-ribThick*0.2)
		b.addTriAutoUV(mgrhSlotGlass, backCenter, p0, p1)
	}

	// Front endwall (+Z): doorway framing + side base rails + poly film above/beside doorway
	b.AddBox(mgrhSlotBase, -hw+railW, 0, hd-railW, -doorHalf, baseH, hd)
	b.AddBox(mgrhSlotBase, doorHalf, 0, hd-railW, hw-railW, baseH, hd)
	b.AddBox(mgrhSlotFrame, -doorHalf-ribThick, 0, hd-ribThick*0.6, -doorHalf, archAtDoor, hd+ribThick*0.6)
	b.AddBox(mgrhSlotFrame, doorHalf, 0, hd-ribThick*0.6, doorHalf+ribThick, archAtDoor, hd+ribThick*0.6)
	b.AddBox(mgrhSlotFrame, -doorHalf-ribThick, doorH, hd-ribThick*0.6, doorHalf+ribThick, doorH+ribThick, hd+ribThick*0.6)
	// Front endwall poly strips outside doorway (+Z outward)
	for s := 0; s < archSegs; s++ {
		p0 := archPt(s, hd+ribThick*0.2)
		p1 := archPt(s+1, hd+ribThick*0.2)
		midX := (p0.x + p1.x) * 0.5
		if math.Abs(midX) <= doorHalf {
			// Above doorway header
			b.AddQuad(mgrhSlotGlass,
				mgrhVec3{p0.x, doorH + ribThick, hd + ribThick*0.2},
				mgrhVec3{p1.x, doorH + ribThick, hd + ribThick*0.2},
				p1, p0,
			)
		} else {
			// Side cheek panels down to baseH
			b.AddQuad(mgrhSlotGlass,
				mgrhVec3{p0.x, baseH, hd + ribThick*0.2},
				mgrhVec3{p1.x, baseH, hd + ribThick*0.2},
				p1, p0,
			)
		}
	}

	// Interior farm raised timber soil rows
	if cfg.beds {
		innerX := hw - railW - 0.14
		innerZ := hd - railW - 0.18
		bedH := mgrhClamp(H*0.14, 0.30, 0.50)
		bedW := mgrhClamp((innerX*2-doorW)*0.42, 0.48, 1.05)
		if innerX-bedW > 0.25 && innerZ > 0.4 {
			b.addRectBed(-innerX, -innerZ, -innerX+bedW, innerZ-0.25, 0, bedH, false)
			b.addRectBed(innerX-bedW, -innerZ, innerX, innerZ-0.25, 0, bedH, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 5: Lean-to (compact wall-attached sunroom/potting greenhouse + side door)
// -----------------------------------------------------------------------------

func mgrhBuildLeanto(b *mgrhBuilder, cfg mgrhNormalizedOpts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5

	baseH := mgrhClamp(H*0.22, 0.25, 0.70)
	eaveH := H * 0.64
	if eaveH <= baseH+0.45 {
		eaveH = baseH + (H-baseH)*0.55
	}
	backWallT := mgrhClamp(W*0.055, 0.14, 0.24)
	dwarfT := mgrhClamp(math.Min(W, D)*0.032, 0.08, 0.15)
	mullW := mgrhClamp(math.Min(W, D)*0.016, 0.04, 0.075)

	// Tall attached masonry back wall along -X
	b.AddBox(mgrhSlotBase, -hw, 0, -hd, -hw+backWallT, H, hd)
	// Dwarf walls along +X front, -Z back end, and +Z side end (with doorway gap)
	doorW := mgrhClamp(W*0.30, 0.78, 1.08)
	doorCenterX := mgrhClamp(0.08*W, -hw+backWallT+doorW*0.5+0.2, hw-dwarfT-doorW*0.5-0.2)
	doorMinX := doorCenterX - doorW*0.5
	doorMaxX := doorCenterX + doorW*0.5
	if doorMinX < -hw+backWallT+0.1 {
		doorMinX = -hw + backWallT + 0.1
		doorMaxX = doorMinX + doorW
	}
	if doorMaxX > hw-dwarfT-0.1 {
		doorMaxX = hw - dwarfT - 0.1
		doorMinX = doorMaxX - doorW
	}

	b.AddBox(mgrhSlotBase, hw-dwarfT, 0, -hd, hw, baseH, hd)                    // +X front dwarf wall
	b.AddBox(mgrhSlotBase, -hw+backWallT, 0, -hd, hw-dwarfT, baseH, -hd+dwarfT) // -Z end dwarf wall
	b.AddBox(mgrhSlotBase, -hw+backWallT, 0, hd-dwarfT, doorMinX, baseH, hd)    // +Z left of door
	b.AddBox(mgrhSlotBase, doorMaxX, 0, hd-dwarfT, hw-dwarfT, baseH, hd)        // +Z right of door
	b.AddBox(mgrhSlotBase, doorMinX, 0, hd-dwarfT, doorMaxX, 0.05, hd+0.03)     // threshold

	// Roof height function along X from -hw+backWallT (H) down to hw-dwarfT*0.5 (eaveH)
	backX := -hw + backWallT
	frontX := hw - dwarfT*0.5
	frameZ := hd - dwarfT*0.5
	roofYAt := func(x float64) float64 {
		t := mgrhClamp((x-backX)/(frontX-backX), 0, 1)
		return H*(1-t) + eaveH*t
	}

	baysZ := int(math.Round(D / 0.85))
	if baysZ < 3 {
		baysZ = 3
	}
	if baysZ > 12 {
		baysZ = 12
	}
	glassInset := mullW * 0.45

	// Ledger beam against -X wall, eave beam on +X, and mid roof purlin
	b.AddBox(mgrhSlotFrame, backX, H-mullW*1.4, -frameZ-mullW*0.5, backX+mullW, H, frameZ+mullW*0.5)
	b.AddBox(mgrhSlotFrame, frontX-mullW*0.5, eaveH-mullW, -frameZ-mullW*0.5, frontX+mullW*0.5, eaveH, frameZ+mullW*0.5)
	midRoofX := (backX + frontX) * 0.5
	midRoofY := roofYAt(midRoofX)
	b.AddBeam(mgrhSlotFrame, mgrhVec3{midRoofX, midRoofY - mullW*0.25, -frameZ}, mgrhVec3{midRoofX, midRoofY - mullW*0.25, frameZ}, mullW*0.7, mullW*0.7)
	// Horizontal transom on +X front glazed wall
	transomY := baseH + (eaveH-baseH)*0.52
	b.AddBox(mgrhSlotFrame, frontX-mullW*0.35, transomY-mullW*0.35, -frameZ, frontX+mullW*0.35, transomY+mullW*0.35, frameZ)

	// Front +X mullions, single-sloped roof rafters, front glass, and roof glass
	for i := 0; i <= baysZ; i++ {
		z := -frameZ + (2*frameZ)*float64(i)/float64(baysZ)
		b.AddBox(mgrhSlotFrame, frontX-mullW*0.5, baseH, z-mullW*0.5, frontX+mullW*0.5, eaveH, z+mullW*0.5)
		b.AddBeam(mgrhSlotFrame, mgrhVec3{backX + mullW*0.5, H - mullW*0.35, z}, mgrhVec3{frontX, eaveH - mullW*0.25, z}, mullW, mullW*1.1)

		if i < baysZ {
			zNext := -frameZ + (2*frameZ)*float64(i+1)/float64(baysZ)
			z0 := z + glassInset
			z1 := zNext - glassInset
			if z1 > z0+0.02 {
				// Front +X glass (+X outward)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{frontX, baseH, z1},
					mgrhVec3{frontX, baseH, z0},
					mgrhVec3{frontX, eaveH - mullW, z0},
					mgrhVec3{frontX, eaveH - mullW, z1},
				)
				// Single-sloped roof glass (up-+X outward)
				b.AddQuad(mgrhSlotGlass,
					mgrhVec3{frontX, eaveH - mullW*0.2, z1},
					mgrhVec3{frontX, eaveH - mullW*0.2, z0},
					mgrhVec3{backX + mullW*0.5, H - mullW*0.3, z0},
					mgrhVec3{backX + mullW*0.5, H - mullW*0.3, z1},
				)
			}
		}
	}

	// Back endwall (-Z) mullions + glass (trapezoid under sloped roof)
	endMullX := (backX + frontX) * 0.5
	b.AddBox(mgrhSlotFrame, endMullX-mullW*0.45, baseH, -frameZ-mullW*0.45, endMullX+mullW*0.45, roofYAt(endMullX)-mullW*0.2, -frameZ+mullW*0.45)
	b.AddQuad(mgrhSlotGlass,
		mgrhVec3{frontX - glassInset, baseH, -frameZ},
		mgrhVec3{backX + glassInset, baseH, -frameZ},
		mgrhVec3{backX + glassInset, H - mullW*0.4, -frameZ},
		mgrhVec3{frontX - glassInset, eaveH - mullW*0.4, -frameZ},
	)

	// Side doorway endwall (+Z)
	doorTopLimit := roofYAt(doorMaxX) - mullW*1.2
	doorH := mgrhClamp(doorTopLimit*0.95, baseH+0.5, 2.05)
	if doorH > doorTopLimit {
		doorH = doorTopLimit
	}
	b.AddBox(mgrhSlotFrame, doorMinX-mullW, 0.05, frameZ-mullW*0.7, doorMinX, roofYAt(doorMinX)-mullW*0.2, frameZ+mullW*0.7)
	b.AddBox(mgrhSlotFrame, doorMaxX, 0.05, frameZ-mullW*0.7, doorMaxX+mullW, roofYAt(doorMaxX)-mullW*0.2, frameZ+mullW*0.7)
	b.AddBox(mgrhSlotFrame, doorMinX-mullW, doorH, frameZ-mullW*0.7, doorMaxX+mullW, doorH+mullW, frameZ+mullW*0.7)
	// Glazing left, right, and above side door (+Z outward)
	if doorMinX-mullW > backX+glassInset+0.05 {
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{backX + glassInset, baseH, frameZ},
			mgrhVec3{doorMinX - mullW, baseH, frameZ},
			mgrhVec3{doorMinX - mullW, roofYAt(doorMinX-mullW) - mullW*0.3, frameZ},
			mgrhVec3{backX + glassInset, H - mullW*0.4, frameZ},
		)
	}
	if frontX-glassInset > doorMaxX+mullW+0.05 {
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{doorMaxX + mullW, baseH, frameZ},
			mgrhVec3{frontX - glassInset, baseH, frameZ},
			mgrhVec3{frontX - glassInset, eaveH - mullW*0.4, frameZ},
			mgrhVec3{doorMaxX + mullW, roofYAt(doorMaxX+mullW) - mullW*0.3, frameZ},
		)
	}
	if roofYAt(doorMaxX)-mullW*0.4 > doorH+mullW+0.05 {
		b.AddQuad(mgrhSlotGlass,
			mgrhVec3{doorMinX, doorH + mullW, frameZ},
			mgrhVec3{doorMaxX, doorH + mullW, frameZ},
			mgrhVec3{doorMaxX, roofYAt(doorMaxX) - mullW*0.4, frameZ},
			mgrhVec3{doorMinX, roofYAt(doorMinX) - mullW*0.4, frameZ},
		)
	}

	// Interior potting bench along tall -X wall + narrow front bed along +X wall
	if cfg.beds {
		innerMinX := -hw + backWallT + 0.06
		innerMaxX := hw - dwarfT - 0.06
		innerZ := hd - dwarfT - 0.14
		bedH := mgrhClamp(baseH+0.24, 0.58, 0.88)
		backBedW := mgrhClamp((innerMaxX-innerMinX)*0.30, 0.45, 0.85)
		if innerMaxX-innerMinX > backBedW+0.75 && innerZ > 0.4 {
			b.addRectBed(innerMinX, -innerZ, innerMinX+backBedW, innerZ-0.2, 0, bedH, true)
		}
		frontBedW := mgrhClamp((innerMaxX-innerMinX)*0.22, 0.35, 0.62)
		if innerMaxX-innerMinX > backBedW+frontBedW+0.85 && innerZ > 0.4 {
			b.addRectBed(innerMaxX-frontBedW, -innerZ, innerMaxX, innerZ-0.25, 0, bedH*0.86, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Entry points
// -----------------------------------------------------------------------------

// BuildMeshGreenhouse constructs a procedural multi-material greenhouse scene model.
func BuildMeshGreenhouse(opts MeshGreenhouseOptions) (*scenemodel.Built, MeshGreenhouseReport, error) {
	cfg, err := mgrhNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGreenhouseReport{}, err
	}

	b := mgrhNewBuilder()
	switch cfg.style {
	case MeshGreenhouseGarden:
		mgrhBuildGarden(b, cfg)
	case MeshGreenhouseVictorian:
		mgrhBuildVictorian(b, cfg)
	case MeshGreenhouseBiodome:
		mgrhBuildBiodome(b, cfg)
	case MeshGreenhouseHoop:
		mgrhBuildHoop(b, cfg)
	case MeshGreenhouseLeanto:
		mgrhBuildLeanto(b, cfg)
	}

	// Ground strictly at Y = 0 and compute final vertical bounds.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for s := range b.slots {
		for _, p := range b.slots[s].positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, MeshGreenhouseReport{}, fmt.Errorf("gen mesh greenhouse: style %q produced no geometry", cfg.style)
	}
	if minY != 0 {
		shift := float32(-minY)
		for s := range b.slots {
			for i := range b.slots[s].positions {
				b.slots[s].positions[i].Y += shift
			}
		}
		maxY -= minY
		minY = 0
	}

	slotSpecs := [mgrhSlotCount]struct {
		name        string
		baseColor   math3d.Vec4
		roughness   float32
		metallic    float32
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}{
		mgrhSlotBase: {
			name:      "greenhouse_base",
			baseColor: math3d.Vec4{X: cfg.baseLin[0], Y: cfg.baseLin[1], Z: cfg.baseLin[2], W: 1.0},
			roughness: cfg.palette.baseRough,
			metallic:  cfg.palette.baseMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		mgrhSlotFrame: {
			name:      "greenhouse_frame",
			baseColor: math3d.Vec4{X: cfg.frameLin[0], Y: cfg.frameLin[1], Z: cfg.frameLin[2], W: 1.0},
			roughness: cfg.palette.frameRough,
			metallic:  cfg.palette.frameMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		mgrhSlotGlass: {
			name:        "greenhouse_glass",
			baseColor:   math3d.Vec4{X: cfg.glassLin[0], Y: cfg.glassLin[1], Z: cfg.glassLin[2], W: cfg.palette.glassAlpha},
			roughness:   cfg.palette.glassRough,
			metallic:    0.0,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		mgrhSlotBedBox: {
			name:      "greenhouse_bed_box",
			baseColor: math3d.Vec4{X: cfg.bedBoxLin[0], Y: cfg.bedBoxLin[1], Z: cfg.bedBoxLin[2], W: 1.0},
			roughness: cfg.palette.bedRough,
			metallic:  cfg.palette.bedMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		mgrhSlotSoil: {
			name:      "greenhouse_soil",
			baseColor: math3d.Vec4{X: cfg.soilLin[0], Y: cfg.soilLin[1], Z: cfg.soilLin[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
		},
	}

	var (
		parts      []scenemodel.Part
		matNames   = make(map[uint32]string)
		usedMats   []string
		totalVerts int
		totalTris  int
		nextID     uint32 = 1
	)

	for s := mgrhSlot(0); s < mgrhSlotCount; s++ {
		buf := b.slots[s]
		if len(buf.indices) == 0 {
			continue
		}
		spec := slotSpecs[s]
		mat := scenemodel.Material{
			Name:        spec.name,
			BaseColor:   spec.baseColor,
			Roughness:   spec.roughness,
			Metallic:    spec.metallic,
			IOR:         1.5,
			AlphaMode:   spec.alphaMode,
			DoubleSided: spec.doubleSided,
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: buf.positions,
			Normals:   buf.normals,
			UVs:       buf.uvs,
			Indices:   authorwinding.FaceOutward(buf.positions, buf.normals, buf.indices),
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			Material:   mat,
			MaterialID: nextID,
		})
		matNames[nextID] = spec.name
		usedMats = append(usedMats, spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	nodeName := "mesh_greenhouse_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshGreenhouseReport{}, err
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

	report := MeshGreenhouseReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Beds:      cfg.beds,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: usedMats,
		MinY:      minY,
		MaxY:      maxY,
	}
	return built, report, nil
}

// WriteMeshGreenhouseGLB generates a procedural greenhouse and writes it as a binary glTF (.glb) file.
func WriteMeshGreenhouseGLB(outPath string, opts MeshGreenhouseOptions) (MeshGreenhouseReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshGreenhouseReport{}, fmt.Errorf("gen mesh greenhouse: output path is empty")
	}
	built, report, err := BuildMeshGreenhouse(opts)
	if err != nil {
		return MeshGreenhouseReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGreenhouseReport{}, fmt.Errorf("gen mesh greenhouse: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGreenhouseReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshGreenhouseReport{}, err
	}
	report.Output = outPath
	return report, nil
}
