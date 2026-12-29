package sceneobject

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural campsite & survival prop pieces for BuildCamp.
const (
	CampPieceTent       = "tent"
	CampPieceCampfire   = "campfire"
	CampPieceCookingPot = "cooking-pot"
	CampPieceBedroll    = "bedroll"
	CampPieceWoodpile   = "woodpile"
	CampPieceWatchtower = "watchtower"
	CampPieceBarricade  = "barricade"
	CampPieceWell       = "well"
	CampPieceCampsite   = "campsite"
)

// Supported visual styles for BuildCamp.
const (
	CampStyleMedieval = "medieval"
	CampStyleFrontier = "frontier"
	CampStyleMilitary = "military"
	CampStyleNomad    = "nomad"
)

// Default parameters for procedural campsite & field prop generation.
const (
	DefaultCampPiece = CampPieceTent
	DefaultCampStyle = CampStyleMedieval
	DefaultCampScale = 1.0
	DefaultCampLit   = true
	DefaultCampSeed  = int64(1)
)

// CampPieces returns all 9 supported campsite prop pieces in canonical order.
func CampPieces() []string {
	return []string{
		CampPieceTent,
		CampPieceCampfire,
		CampPieceCookingPot,
		CampPieceBedroll,
		CampPieceWoodpile,
		CampPieceWatchtower,
		CampPieceBarricade,
		CampPieceWell,
		CampPieceCampsite,
	}
}

// CampStyles returns all 4 supported campsite visual styles in canonical order.
func CampStyles() []string {
	return []string{
		CampStyleMedieval,
		CampStyleFrontier,
		CampStyleMilitary,
		CampStyleNomad,
	}
}

// CampSpec configures procedural RPG & survival campsite prop generation.
// All pieces are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type CampSpec struct {
	Piece string  `json:"piece"`
	Style string  `json:"style,omitempty"`
	Scale float64 `json:"scale,omitempty"`
	Lit   *bool   `json:"lit,omitempty"`
	Seed  int64   `json:"seed,omitempty"`
}

// CampSocket describes an attachment anchor node exported with the campsite prop.
type CampSocket struct {
	Name     string     `json:"name"`
	Position [3]float64 `json:"position"`
}

// CampStats summarizes a generated procedural campsite prop.
type CampStats struct {
	Piece       string         `json:"piece"`
	Style       string         `json:"style"`
	Scale       float64        `json:"scale"`
	Lit         bool           `json:"lit"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Sockets     []CampSocket   `json:"sockets,omitempty"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type campStylePalette struct {
	canvas  FurnitureMatDef
	wood    FurnitureMatDef
	bark    FurnitureMatDef
	woodEnd FurnitureMatDef
	charred FurnitureMatDef
	stone   FurnitureMatDef
	metal   FurnitureMatDef
	rope    FurnitureMatDef
	fabric  FurnitureMatDef
	leather FurnitureMatDef
	roof    FurnitureMatDef
	water   FurnitureMatDef
	ember   FurnitureMatDef
	ash     FurnitureMatDef
}

type resolvedCampSpec struct {
	piece   string
	style   string
	scale   float64
	lit     bool
	seed    int64
	palette campStylePalette
}

func resolveCampPalette(style string) (campStylePalette, bool) {
	switch style {
	case CampStyleMedieval:
		return campStylePalette{
			canvas:  FurnitureMatDef{Color: FurnColor("#d8ccb4"), Roughness: 0.88, Metallic: 0.0},
			wood:    FurnitureMatDef{Color: FurnColor("#5b3c22"), Roughness: 0.80, Metallic: 0.0},
			bark:    FurnitureMatDef{Color: FurnColor("#3b2718"), Roughness: 0.92, Metallic: 0.0},
			woodEnd: FurnitureMatDef{Color: FurnColor("#c8a472"), Roughness: 0.84, Metallic: 0.0},
			charred: FurnitureMatDef{Color: FurnColor("#24201e"), Roughness: 0.94, Metallic: 0.0},
			stone:   FurnitureMatDef{Color: FurnColor("#7a7c7e"), Roughness: 0.88, Metallic: 0.0},
			metal:   FurnitureMatDef{Color: FurnColor("#2f3338"), Roughness: 0.44, Metallic: 0.84},
			rope:    FurnitureMatDef{Color: FurnColor("#9c8459"), Roughness: 0.90, Metallic: 0.0},
			fabric:  FurnitureMatDef{Color: FurnColor("#7e2a28"), Roughness: 0.90, Metallic: 0.0},
			leather: FurnitureMatDef{Color: FurnColor("#5c331c"), Roughness: 0.68, Metallic: 0.02},
			roof:    FurnitureMatDef{Color: FurnColor("#5c4a3e"), Roughness: 0.84, Metallic: 0.0},
			water:   FurnitureMatDef{Color: FurnColor("#1d3b4a"), Roughness: 0.14, Metallic: 0.08},
			ember:   FurnitureMatDef{Color: FurnColor("#ff6a18"), Roughness: 0.30, Metallic: 0.0, Emissive: FurnEmissive("#ff6a18", 3.2)},
			ash:     FurnitureMatDef{Color: FurnColor("#3a3734"), Roughness: 0.95, Metallic: 0.0},
		}, true
	case CampStyleFrontier:
		return campStylePalette{
			canvas:  FurnitureMatDef{Color: FurnColor("#c9ae82"), Roughness: 0.88, Metallic: 0.0},
			wood:    FurnitureMatDef{Color: FurnColor("#8a5a32"), Roughness: 0.78, Metallic: 0.0},
			bark:    FurnitureMatDef{Color: FurnColor("#54341e"), Roughness: 0.90, Metallic: 0.0},
			woodEnd: FurnitureMatDef{Color: FurnColor("#dfb986"), Roughness: 0.82, Metallic: 0.0},
			charred: FurnitureMatDef{Color: FurnColor("#26211e"), Roughness: 0.94, Metallic: 0.0},
			stone:   FurnitureMatDef{Color: FurnColor("#8e8270"), Roughness: 0.86, Metallic: 0.0},
			metal:   FurnitureMatDef{Color: FurnColor("#3e4246"), Roughness: 0.46, Metallic: 0.82},
			rope:    FurnitureMatDef{Color: FurnColor("#b09668"), Roughness: 0.90, Metallic: 0.0},
			fabric:  FurnitureMatDef{Color: FurnColor("#364e68"), Roughness: 0.88, Metallic: 0.0},
			leather: FurnitureMatDef{Color: FurnColor("#7c4c28"), Roughness: 0.66, Metallic: 0.02},
			roof:    FurnitureMatDef{Color: FurnColor("#6f4b2f"), Roughness: 0.84, Metallic: 0.0},
			water:   FurnitureMatDef{Color: FurnColor("#214452"), Roughness: 0.14, Metallic: 0.08},
			ember:   FurnitureMatDef{Color: FurnColor("#ff7b1c"), Roughness: 0.28, Metallic: 0.0, Emissive: FurnEmissive("#ff7b1c", 3.2)},
			ash:     FurnitureMatDef{Color: FurnColor("#3f3b37"), Roughness: 0.95, Metallic: 0.0},
		}, true
	case CampStyleMilitary:
		return campStylePalette{
			canvas:  FurnitureMatDef{Color: FurnColor("#4e583b"), Roughness: 0.86, Metallic: 0.0},
			wood:    FurnitureMatDef{Color: FurnColor("#5a5240"), Roughness: 0.80, Metallic: 0.0},
			bark:    FurnitureMatDef{Color: FurnColor("#3a3328"), Roughness: 0.92, Metallic: 0.0},
			woodEnd: FurnitureMatDef{Color: FurnColor("#bfa882"), Roughness: 0.84, Metallic: 0.0},
			charred: FurnitureMatDef{Color: FurnColor("#22201f"), Roughness: 0.94, Metallic: 0.0},
			stone:   FurnitureMatDef{Color: FurnColor("#626668"), Roughness: 0.88, Metallic: 0.0},
			metal:   FurnitureMatDef{Color: FurnColor("#353a3e"), Roughness: 0.38, Metallic: 0.86},
			rope:    FurnitureMatDef{Color: FurnColor("#7f7a5c"), Roughness: 0.90, Metallic: 0.0},
			fabric:  FurnitureMatDef{Color: FurnColor("#4a4f3d"), Roughness: 0.88, Metallic: 0.0},
			leather: FurnitureMatDef{Color: FurnColor("#3f2b1e"), Roughness: 0.65, Metallic: 0.02},
			roof:    FurnitureMatDef{Color: FurnColor("#444b39"), Roughness: 0.72, Metallic: 0.14},
			water:   FurnitureMatDef{Color: FurnColor("#1c333e"), Roughness: 0.15, Metallic: 0.08},
			ember:   FurnitureMatDef{Color: FurnColor("#ff5a14"), Roughness: 0.30, Metallic: 0.0, Emissive: FurnEmissive("#ff5a14", 3.0)},
			ash:     FurnitureMatDef{Color: FurnColor("#343433"), Roughness: 0.95, Metallic: 0.0},
		}, true
	case CampStyleNomad:
		return campStylePalette{
			canvas:  FurnitureMatDef{Color: FurnColor("#b8633b"), Roughness: 0.86, Metallic: 0.0},
			wood:    FurnitureMatDef{Color: FurnColor("#7c5c3e"), Roughness: 0.80, Metallic: 0.0},
			bark:    FurnitureMatDef{Color: FurnColor("#4e3a28"), Roughness: 0.90, Metallic: 0.0},
			woodEnd: FurnitureMatDef{Color: FurnColor("#d6b384"), Roughness: 0.82, Metallic: 0.0},
			charred: FurnitureMatDef{Color: FurnColor("#28201c"), Roughness: 0.94, Metallic: 0.0},
			stone:   FurnitureMatDef{Color: FurnColor("#a68b67"), Roughness: 0.88, Metallic: 0.0},
			metal:   FurnitureMatDef{Color: FurnColor("#8f6e3c"), Roughness: 0.36, Metallic: 0.86},
			rope:    FurnitureMatDef{Color: FurnColor("#a88e64"), Roughness: 0.90, Metallic: 0.0},
			fabric:  FurnitureMatDef{Color: FurnColor("#275863"), Roughness: 0.88, Metallic: 0.0},
			leather: FurnitureMatDef{Color: FurnColor("#6e3a22"), Roughness: 0.64, Metallic: 0.02},
			roof:    FurnitureMatDef{Color: FurnColor("#8e4830"), Roughness: 0.86, Metallic: 0.0},
			water:   FurnitureMatDef{Color: FurnColor("#1d4a54"), Roughness: 0.14, Metallic: 0.08},
			ember:   FurnitureMatDef{Color: FurnColor("#ff5810"), Roughness: 0.28, Metallic: 0.0, Emissive: FurnEmissive("#ff5810", 3.4)},
			ash:     FurnitureMatDef{Color: FurnColor("#423a35"), Roughness: 0.95, Metallic: 0.0},
		}, true
	default:
		return campStylePalette{}, false
	}
}

func resolveCampSpec(spec CampSpec) (resolvedCampSpec, error) {
	piece := strings.ToLower(strings.TrimSpace(spec.Piece))
	if piece == "" {
		piece = DefaultCampPiece
	}
	validPiece := false
	for _, p := range CampPieces() {
		if piece == p {
			validPiece = true
			break
		}
	}
	if !validPiece {
		return resolvedCampSpec{}, fmt.Errorf("scene: unsupported camp piece %q (want one of: %s)", spec.Piece, strings.Join(CampPieces(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultCampStyle
	}
	palette, ok := resolveCampPalette(style)
	if !ok {
		return resolvedCampSpec{}, fmt.Errorf("scene: unsupported camp style %q (want one of: %s)", spec.Style, strings.Join(CampStyles(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultCampScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedCampSpec{}, fmt.Errorf("scene: camp scale must be positive, got %v", spec.Scale)
	}

	lit := DefaultCampLit
	if spec.Lit != nil {
		lit = *spec.Lit
	}

	return resolvedCampSpec{
		piece:   piece,
		style:   style,
		scale:   scale,
		lit:     lit,
		seed:    spec.Seed,
		palette: palette,
	}, nil
}

// campMeshBuilder extends furnitureMeshBuilder with arbitrary-axis tubes, thick canvas
// sheets, faceted stones/embers, smooth sandbags, and hanging iron chains.
type CampMeshBuilder struct {
	FurnitureMeshBuilder
}

func CampNorm(v [3]float64) ([3]float64, float64) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, l
}

func CampCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func CampBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u, _ = CampNorm(CampCross(ref, dir))
	v, _ = CampNorm(CampCross(dir, u))
	return u, v
}

// addTube emits a tapered cylinder along the segment from p0 to p1 with radii r0..r1.
func (b *CampMeshBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis, length := CampNorm([3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]})
	if length <= 1e-9 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	uAxis, vAxis := CampBasis(axis)
	avgR := 0.5 * (r0 + r1)
	slope := (r0 - r1) / length

	ringPos := func(origin [3]float64, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			origin[0] + r*(c*uAxis[0]+s*vAxis[0]),
			origin[1] + r*(c*uAxis[1]+s*vAxis[1]),
			origin[2] + r*(c*uAxis[2]+s*vAxis[2]),
		}
	}
	ringNrm := func(ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		rn := [3]float64{
			c*uAxis[0] + s*vAxis[0] + slope*axis[0],
			c*uAxis[1] + s*vAxis[1] + slope*axis[1],
			c*uAxis[2] + s*vAxis[2] + slope*axis[2],
		}
		n, _ := CampNorm(rn)
		return n
	}

	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		q0 := ringPos(p0, r0, ang)
		q1 := ringPos(p1, r1, ang)
		n := ringNrm(ang)
		uCoord := float32(t * 2 * math.Pi * max(avgR, 0.05))
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
			math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
		)
		nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		b.Nrm = append(b.Nrm, nv, nv)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: uCoord, Y: 0},
			math3d.Vec2{X: uCoord, Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.Idx = append(b.Idx, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-9 {
		n0 := [3]float64{-axis[0], -axis[1], -axis[2]}
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p0, ringPos(p0, r0, a1), ringPos(p0, r0, a0), n0)
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p1, ringPos(p1, r1, a0), ringPos(p1, r1, a1), axis)
		}
	}
}

// addTubeCapsOnly emits only the planar circular end caps of a tube onto this builder,
// allowing logs to have separate bark walls and lighter wood end-grain caps.
func (b *CampMeshBuilder) addTubeCapsOnly(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis, length := CampNorm([3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]})
	if length <= 1e-9 {
		return
	}
	uAxis, vAxis := CampBasis(axis)
	ringPos := func(origin [3]float64, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			origin[0] + r*(c*uAxis[0]+s*vAxis[0]),
			origin[1] + r*(c*uAxis[1]+s*vAxis[1]),
			origin[2] + r*(c*uAxis[2]+s*vAxis[2]),
		}
	}
	if r0 > 1e-9 {
		n0 := [3]float64{-axis[0], -axis[1], -axis[2]}
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p0, ringPos(p0, r0, a1), ringPos(p0, r0, a0), n0)
		}
	}
	if r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p1, ringPos(p1, r1, a0), ringPos(p1, r1, a1), axis)
		}
	}
}

// addThickQuad extrudes a planar quad along its normal by thickness, emitting front, back, and 4 side rims.
func (b *CampMeshBuilder) AddThickQuad(p0, p1, p2, p3 [3]float64, thickness float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
	n, l := CampNorm(CampCross(e1, e2))
	if l <= 1e-9 {
		return
	}
	ht := thickness * 0.5
	shift := func(p [3]float64, s float64) [3]float64 {
		return [3]float64{p[0] + n[0]*s, p[1] + n[1]*s, p[2] + n[2]*s}
	}
	f0, f1, f2, f3 := shift(p0, ht), shift(p1, ht), shift(p2, ht), shift(p3, ht)
	b0, b1, b2, b3 := shift(p0, -ht), shift(p1, -ht), shift(p2, -ht), shift(p3, -ht)

	b.AddQuad(f0, f1, f2, f3, n)
	b.AddQuad(b3, b2, b1, b0, [3]float64{-n[0], -n[1], -n[2]})

	addRim := func(a0, a1, c1, c0 [3]float64) {
		re1 := [3]float64{a1[0] - a0[0], a1[1] - a0[1], a1[2] - a0[2]}
		re2 := [3]float64{c0[0] - a0[0], c0[1] - a0[1], c0[2] - a0[2]}
		rn, rl := CampNorm(CampCross(re1, re2))
		if rl > 1e-9 {
			b.AddQuad(a0, a1, c1, c0, rn)
		}
	}
	addRim(b0, b1, f1, f0)
	addRim(b1, b2, f2, f1)
	addRim(b2, b3, f3, f2)
	addRim(b3, b0, f0, f3)
}

// addThickTri extrudes a triangle along its normal by thickness, emitting front, back, and 3 side rims.
func (b *CampMeshBuilder) addThickTri(p0, p1, p2 [3]float64, thickness float64) {
	n, l := CampNorm(CampCross(
		[3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]},
		[3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]},
	))
	if l <= 1e-9 {
		return
	}
	var front, back [3][3]float64
	for i, p := range [3][3]float64{p0, p1, p2} {
		for k := range 3 {
			front[i][k] = p[k] + n[k]*thickness*0.5
			back[i][k] = p[k] - n[k]*thickness*0.5
		}
	}
	b.AddTri(front[0], front[1], front[2], n)
	b.AddTri(back[2], back[1], back[0], [3]float64{-n[0], -n[1], -n[2]})
	for i := range 3 {
		j := (i + 1) % 3
		edge := [3]float64{front[j][0] - front[i][0], front[j][1] - front[i][1], front[j][2] - front[i][2]}
		if rim, rl := CampNorm(CampCross(edge, n)); rl > 1e-9 {
			b.AddQuad(back[i], back[j], front[j], front[i], rim)
		}
	}
}

// addFacetedStone emits a low-poly organic river stone or ember chunk centered at center
// with semi-axes (rx, ry, rz) and deterministic radial jitter, using exact outward face normals.
func (b *CampMeshBuilder) addFacetedStone(center [3]float64, rx, ry, rz float64, segsU, segsV int, jitter float64, rng *sceneprop.PropRNG) {
	if segsU < 5 {
		segsU = 5
	}
	if segsV < 3 {
		segsV = 3
	}
	grid := make([][][3]float64, segsV+1)
	for iv := 0; iv <= segsV; iv++ {
		phi := math.Pi * float64(iv) / float64(segsV)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[iv] = make([][3]float64, segsU)
		if iv == 0 || iv == segsV {
			jr := 1.0
			if jitter > 0 && rng != nil {
				jr = 1.0 + rng.RangeF(-jitter*0.5, jitter*0.5)
			}
			pt := [3]float64{center[0], center[1] + ry*cp*jr, center[2]}
			for iu := 0; iu < segsU; iu++ {
				grid[iv][iu] = pt
			}
			continue
		}
		for iu := 0; iu < segsU; iu++ {
			theta := 2 * math.Pi * float64(iu) / float64(segsU)
			jr := 1.0
			if jitter > 0 && rng != nil {
				jr = 1.0 + rng.RangeF(-jitter, jitter)
			}
			x := rx * sp * math.Cos(theta) * jr
			y := ry * cp * jr
			z := rz * sp * math.Sin(theta) * jr
			grid[iv][iu] = [3]float64{center[0] + x, center[1] + y, center[2] + z}
		}
	}

	emitTri := func(p0, p1, p2 [3]float64) {
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		n, l := CampNorm(CampCross(e1, e2))
		if l <= 1e-10 {
			return
		}
		// Ensure outward orientation relative to center.
		mid := [3]float64{
			(p0[0]+p1[0]+p2[0])/3.0 - center[0],
			(p0[1]+p1[1]+p2[1])/3.0 - center[1],
			(p0[2]+p1[2]+p2[2])/3.0 - center[2],
		}
		if n[0]*mid[0]+n[1]*mid[1]+n[2]*mid[2] < 0 {
			p1, p2 = p2, p1
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		b.AddTri(p0, p1, p2, n)
	}

	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			nextU := (iu + 1) % segsU
			p00 := grid[iv][iu]
			p01 := grid[iv][nextU]
			p10 := grid[iv+1][iu]
			p11 := grid[iv+1][nextU]
			if iv == 0 {
				emitTri(p00, p11, p10)
			} else if iv == segsV-1 {
				emitTri(p00, p01, p10)
			} else {
				emitTri(p00, p01, p11)
				emitTri(p00, p11, p10)
			}
		}
	}
}

// addChain emits interlocking forged iron torus links descending from p0 to p1.
func (b *CampMeshBuilder) addChain(p0, p1 [3]float64, linkR, wireR float64) {
	axis, length := CampNorm([3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]})
	if length <= 1e-6 || linkR <= 1e-6 {
		return
	}
	uAxis, vAxis := CampBasis(axis)
	step := linkR * 1.45
	count := max(int(math.Round(length/step)), 2)
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		c := [3]float64{
			p0[0] + axis[0]*length*t,
			p0[1] + axis[1]*length*t,
			p0[2] + axis[2]*length*t,
		}
		if i%2 == 0 {
			b.AddTorus(c, axis, uAxis, vAxis, linkR, wireR, 10, 6)
		} else {
			b.AddTorus(c, axis, vAxis, uAxis, linkR, wireR, 10, 6)
		}
	}
}

func (b *CampMeshBuilder) TransformSince(start int, tx, ty, tz, yaw float64) {
	cy, sy := float32(math.Cos(yaw)), float32(math.Sin(yaw))
	ftx, fty, ftz := float32(tx), float32(ty), float32(tz)
	for i := start; i < len(b.Pos); i++ {
		p := b.Pos[i]
		rx := p.X*cy + p.Z*sy
		rz := -p.X*sy + p.Z*cy
		b.Pos[i] = math3d.Vec3{X: rx + ftx, Y: p.Y + fty, Z: rz + ftz}
		n := b.Nrm[i]
		rnx := n.X*cy + n.Z*sy
		rnz := -n.X*sy + n.Z*cy
		b.Nrm[i] = math3d.Vec3{X: rnx, Y: n.Y, Z: rnz}
	}
}

type campBuilders struct {
	canvas  CampMeshBuilder
	wood    CampMeshBuilder
	bark    CampMeshBuilder
	woodEnd CampMeshBuilder
	charred CampMeshBuilder
	stone   CampMeshBuilder
	metal   CampMeshBuilder
	rope    CampMeshBuilder
	fabric  CampMeshBuilder
	leather CampMeshBuilder
	roof    CampMeshBuilder
	water   CampMeshBuilder
	ember   CampMeshBuilder
	sockets []CampSocket
}

type campMark struct {
	canvas, wood, bark, woodEnd, charred, stone, metal, rope, fabric, leather, roof, water, ember int
	sockets                                                                                       int
}

func (cb *campBuilders) Mark() campMark {
	return campMark{
		canvas:  len(cb.canvas.Pos),
		wood:    len(cb.wood.Pos),
		bark:    len(cb.bark.Pos),
		woodEnd: len(cb.woodEnd.Pos),
		charred: len(cb.charred.Pos),
		stone:   len(cb.stone.Pos),
		metal:   len(cb.metal.Pos),
		rope:    len(cb.rope.Pos),
		fabric:  len(cb.fabric.Pos),
		leather: len(cb.leather.Pos),
		roof:    len(cb.roof.Pos),
		water:   len(cb.water.Pos),
		ember:   len(cb.ember.Pos),
		sockets: len(cb.sockets),
	}
}

func (cb *campBuilders) TransformSince(m campMark, tx, ty, tz, yaw float64) {
	cb.canvas.TransformSince(m.canvas, tx, ty, tz, yaw)
	cb.wood.TransformSince(m.wood, tx, ty, tz, yaw)
	cb.bark.TransformSince(m.bark, tx, ty, tz, yaw)
	cb.woodEnd.TransformSince(m.woodEnd, tx, ty, tz, yaw)
	cb.charred.TransformSince(m.charred, tx, ty, tz, yaw)
	cb.stone.TransformSince(m.stone, tx, ty, tz, yaw)
	cb.metal.TransformSince(m.metal, tx, ty, tz, yaw)
	cb.rope.TransformSince(m.rope, tx, ty, tz, yaw)
	cb.fabric.TransformSince(m.fabric, tx, ty, tz, yaw)
	cb.leather.TransformSince(m.leather, tx, ty, tz, yaw)
	cb.roof.TransformSince(m.roof, tx, ty, tz, yaw)
	cb.water.TransformSince(m.water, tx, ty, tz, yaw)
	cb.ember.TransformSince(m.ember, tx, ty, tz, yaw)

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	for i := m.sockets; i < len(cb.sockets); i++ {
		p := cb.sockets[i].Position
		rx := p[0]*cy + p[2]*sy
		rz := -p[0]*sy + p[2]*cy
		cb.sockets[i].Position = [3]float64{rx + tx, p[1] + ty, rz + tz}
	}
}

func (cb *campBuilders) addLog(p0, p1 [3]float64, r0, r1 float64, segs int) {
	cb.bark.AddTube(p0, p1, r0, r1, segs, false, false)
	cb.woodEnd.addTubeCapsOnly(p0, p1, r0, r1, segs)
}

// BuildCamp generates a deterministic, ground-aligned (Y=0, facing +Z) campsite or survival
// field prop with style-specific PBR material palettes, world-scale UVs, unit normals,
// glTF tangents, and flame-anchor socket nodes where applicable.
func BuildCamp(spec CampSpec) (*sceneclothedit1.Scene, CampStats, error) {
	norm, err := resolveCampSpec(spec)
	if err != nil {
		return nil, CampStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var cb campBuilders

	switch norm.piece {
	case CampPieceTent:
		buildCampTent(&cb, norm.style, norm.scale, rng)
	case CampPieceCampfire:
		buildCampCampfire(&cb, norm.style, norm.scale, rng)
	case CampPieceCookingPot:
		buildCampCookingPot(&cb, norm.style, norm.scale, rng)
	case CampPieceBedroll:
		buildCampBedroll(&cb, norm.style, norm.scale, rng)
	case CampPieceWoodpile:
		buildCampWoodpile(&cb, norm.style, norm.scale, rng)
	case CampPieceWatchtower:
		buildCampWatchtower(&cb, norm.style, norm.scale, rng)
	case CampPieceBarricade:
		buildCampBarricade(&cb, norm.style, norm.scale, rng)
	case CampPieceWell:
		buildCampWell(&cb, norm.style, norm.scale, rng)
	case CampPieceCampsite:
		buildCampCampsite(&cb, norm.style, norm.scale, rng)
	}

	pal := norm.palette
	emberMat := pal.ember
	if !norm.lit {
		emberMat = pal.ash
	}

	type slotSpec struct {
		name    string
		builder *CampMeshBuilder
		mat     FurnitureMatDef
	}
	slots := []slotSpec{
		{name: "canvas", builder: &cb.canvas, mat: pal.canvas},
		{name: "wood", builder: &cb.wood, mat: pal.wood},
		{name: "bark", builder: &cb.bark, mat: pal.bark},
		{name: "wood_end", builder: &cb.woodEnd, mat: pal.woodEnd},
		{name: "charred", builder: &cb.charred, mat: pal.charred},
		{name: "stone", builder: &cb.stone, mat: pal.stone},
		{name: "metal", builder: &cb.metal, mat: pal.metal},
		{name: "rope", builder: &cb.rope, mat: pal.rope},
		{name: "fabric", builder: &cb.fabric, mat: pal.fabric},
		{name: "leather", builder: &cb.leather, mat: pal.leather},
		{name: "roof", builder: &cb.roof, mat: pal.roof},
		{name: "water", builder: &cb.water, mat: pal.water},
		{name: "ember", builder: &cb.ember, mat: emberMat},
	}

	// Compute exact minimum Y across all geometry and shift flush onto Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.Pos {
			minY = min(minY, float64(p.Y))
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				sl.builder.Pos[i].Y += shift
			}
		}
		for i := range cb.sockets {
			cb.sockets[i].Position[1] -= minY
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CampStats{}, fmt.Errorf("scene: camp %s %s tangents: %w", norm.piece, sl.name, err)
		}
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
			Name:      sl.name,
			BaseColor: sl.mat.Color,
			Roughness: sl.mat.Roughness,
			Metallic:  sl.mat.Metallic,
			Emissive:  sl.mat.Emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, CampStats{}, fmt.Errorf("scene: camp %q (%s) produced no geometry", norm.piece, norm.style)
	}

	nodeName := "camp_" + norm.piece + "_" + norm.style
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CampStats{}, err
	}

	objects := map[string]*scene3d.Node{nodeName: meshNode}
	for _, sock := range cb.sockets {
		sNode := scene3d.NewNode(sock.Name)
		sNode.SetPosition(math3d.Vec3{
			X: float32(sock.Position[0]),
			Y: float32(sock.Position[1]),
			Z: float32(sock.Position[2]),
		})
		if err := meshNode.AddChild(sNode); err != nil {
			return nil, CampStats{}, err
		}
		objects[sock.Name] = sNode
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: objects,
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := CampStats{
		Piece:       norm.piece,
		Style:       norm.style,
		Scale:       norm.scale,
		Lit:         norm.lit,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Sockets:     cb.sockets,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// buildCampTent constructs an A-frame / pavilion canvas tent with wooden ridge & upright
// poles, open entry flap tied back at +Z, interior groundsheet, tent stakes, and taut guy-ropes.
func buildCampTent(cb *campBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	halfW := rng.RangeF(0.95, 1.08) * s
	halfL := rng.RangeF(1.22, 1.38) * s
	ridgeH := rng.RangeF(1.48, 1.66) * s
	wallH := 0.0
	if style == CampStyleMilitary {
		halfW *= 1.12
		wallH = 0.52 * s
		ridgeH += 0.18 * s
	} else if style == CampStyleNomad {
		wallH = 0.34 * s
		ridgeH += 0.22 * s
	}
	canvasT := 0.024 * s
	poleR := 0.028 * s

	// Interior groundsheet resting flush on Y=0.
	cb.fabric.AddBox(-halfW*0.86, halfW*0.86, 0, 0.018*s, -halfL*0.92, halfL*0.92)

	// Front and rear wooden upright poles + ridge pole overhanging slightly.
	cb.wood.AddCylinder(0, -halfL, 0, ridgeH+0.12*s, poleR, 10)
	cb.wood.AddCylinder(0, halfL, 0, ridgeH+0.12*s, poleR, 10)
	cb.wood.AddTube([3]float64{0, ridgeH, -halfL - 0.14*s}, [3]float64{0, ridgeH, halfL + 0.14*s}, poleR*0.92, poleR*0.92, 10, true, true)

	// Decorative metal finials on ridge poles for medieval & nomad styles.
	if style == CampStyleMedieval || style == CampStyleNomad {
		for _, pz := range []float64{-halfL, halfL} {
			cb.metal.AddLatheAt(0, pz, []sceneprop.LatheRing{
				{Y: ridgeH + 0.10*s, R: poleR * 1.15},
				{Y: ridgeH + 0.16*s, R: poleR * 1.55},
				{Y: ridgeH + 0.24*s, R: 0.006 * s},
			}, 10, true, true)
		}
	}

	// Sloped left and right canvas roof panels.
	cb.canvas.AddThickQuad(
		[3]float64{-halfW, wallH, halfL},
		[3]float64{0, ridgeH, halfL},
		[3]float64{0, ridgeH, -halfL},
		[3]float64{-halfW, wallH, -halfL},
		canvasT,
	)
	cb.canvas.AddThickQuad(
		[3]float64{0, ridgeH, halfL},
		[3]float64{halfW, wallH, halfL},
		[3]float64{halfW, wallH, -halfL},
		[3]float64{0, ridgeH, -halfL},
		canvasT,
	)

	// Optional vertical canvas side walls for military / nomad pavilion tents.
	if wallH > 0.01 {
		cb.canvas.AddThickQuad(
			[3]float64{-halfW, 0, halfL},
			[3]float64{-halfW, wallH, halfL},
			[3]float64{-halfW, wallH, -halfL},
			[3]float64{-halfW, 0, -halfL},
			canvasT,
		)
		cb.canvas.AddThickQuad(
			[3]float64{halfW, 0, -halfL},
			[3]float64{halfW, wallH, -halfL},
			[3]float64{halfW, wallH, halfL},
			[3]float64{halfW, 0, halfL},
			canvasT,
		)
		// Corner eave poles.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cb.wood.AddCylinder(sx*(halfW-0.03*s), sz*(halfL-0.03*s), 0, wallH+0.02*s, poleR*0.72, 8)
			}
		}
	}

	// Closed rear gable canvas wall (-Z).
	cb.canvas.addThickTri(
		[3]float64{-halfW, wallH, -halfL},
		[3]float64{0, ridgeH, -halfL},
		[3]float64{halfW, wallH, -halfL},
		canvasT,
	)
	if wallH > 0.01 {
		cb.canvas.AddThickQuad(
			[3]float64{-halfW, 0, -halfL},
			[3]float64{-halfW, wallH, -halfL},
			[3]float64{halfW, wallH, -halfL},
			[3]float64{halfW, 0, -halfL},
			canvasT,
		)
	}

	// Open front entry flaps folded outward & tied back on left and right (+Z).
	flapOpenX := halfW * 0.42
	for _, sx := range []float64{-1, 1} {
		// Each flap is folded along the line from the eave to the ridge, so its two leaves are separate sheets that face opposite ways.
		eave := [3]float64{sx * halfW, wallH, halfL}
		ridge := [3]float64{0, ridgeH, halfL}
		cb.canvas.addThickTri(eave, [3]float64{sx * flapOpenX, ridgeH * 0.56, halfL + 0.18*s}, ridge, canvasT*0.9)
		cb.canvas.addThickTri(eave, ridge, [3]float64{sx * halfW * 0.72, wallH + 0.04*s, halfL + 0.22*s}, canvasT*0.9)
	}
	// Leather tie-back straps holding entry flaps open.
	for _, sx := range []float64{-1, 1} {
		cb.leather.AddTube(
			[3]float64{sx * halfW * 0.62, ridgeH * 0.44, halfL + 0.14*s},
			[3]float64{sx * halfW * 0.80, ridgeH * 0.40, halfL + 0.02*s},
			0.014*s, 0.014*s, 6, true, true,
		)
	}

	// Decorative accent trim along the ridge seam.
	cb.fabric.AddBox(-0.045*s, 0.045*s, ridgeH+0.005*s, ridgeH+0.032*s, -halfL, halfL)

	// Tent stakes & taut guy-ropes along both sides and front/rear ridge ends.
	stakeR := 0.016 * s
	ropeR := 0.007 * s
	eaveY := max(wallH, 0.14*s)
	stakeOut := halfW + 0.46*s

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-halfL * 0.85, 0, halfL * 0.85} {
			anchor := [3]float64{sx * halfW, eaveY, sz}
			stakeBase := [3]float64{sx * stakeOut, 0, sz}
			stakeTop := [3]float64{sx * (stakeOut + 0.06*s), 0.18 * s, sz}
			cb.wood.AddTube(stakeBase, stakeTop, stakeR*0.65, stakeR, 6, true, true)
			cb.rope.AddTube(anchor, [3]float64{sx * (stakeOut + 0.04*s), 0.13 * s, sz}, ropeR, ropeR, 6, true, true)
		}
	}
	// Front and rear ridge guy-ropes.
	for _, sz := range []float64{-1, 1} {
		anchor := [3]float64{0, ridgeH, sz * (halfL + 0.08*s)}
		stakeZ := sz * (halfL + 0.62*s)
		stakeBase := [3]float64{0, 0, stakeZ}
		stakeTop := [3]float64{0, 0.18 * s, stakeZ + sz*0.06*s}
		cb.wood.AddTube(stakeBase, stakeTop, stakeR*0.65, stakeR, 6, true, true)
		cb.rope.AddTube(anchor, [3]float64{0, 0.13 * s, stakeZ + sz*0.04*s}, ropeR, ropeR, 6, true, true)
	}
}

// buildCampCampfire constructs a ring of river stones, ash/ember bed, crossed charred
// firewood logs, and registers a `socket_flame` anchor node above the embers.
func buildCampCampfire(cb *campBuilders, _ string, s float64, rng *sceneprop.PropRNG) {
	ringR := rng.RangeF(0.46, 0.54) * s
	stoneCount := 11

	// Ring of organic river stones seated flush on Y=0.
	for i := 0; i < stoneCount; i++ {
		ang := float64(i)/float64(stoneCount)*2*math.Pi + rng.RangeF(-0.08, 0.08)
		rad := ringR + rng.RangeF(-0.025, 0.025)*s
		rx := rng.RangeF(0.095, 0.135) * s
		ry := rng.RangeF(0.068, 0.095) * s
		rz := rng.RangeF(0.085, 0.120) * s
		cx := math.Cos(ang) * rad
		cz := math.Sin(ang) * rad
		cb.stone.addFacetedStone([3]float64{cx, ry * 0.78, cz}, rx, ry, rz, 7, 4, 0.16, rng)
	}

	// Inner charred ash base disc resting on Y=0.
	cb.charred.AddLathe([]sceneprop.LatheRing{
		{Y: 0, R: ringR * 0.88},
		{Y: 0.032 * s, R: ringR * 0.80},
		{Y: 0.055 * s, R: ringR * 0.45},
	}, 16, true, true)

	// Glowing emissive ember bed mound + scattered hot coals.
	cb.ember.AddLathe([]sceneprop.LatheRing{
		{Y: 0.025 * s, R: ringR * 0.62},
		{Y: 0.075 * s, R: ringR * 0.42},
		{Y: 0.115 * s, R: ringR * 0.14},
	}, 14, true, true)
	for i := 0; i < 8; i++ {
		ang := float64(i)/8.0*2*math.Pi + rng.RangeF(-0.2, 0.2)
		dist := rng.RangeF(0.08, ringR*0.50)
		er := rng.RangeF(0.030, 0.052) * s
		cb.ember.addFacetedStone([3]float64{math.Cos(ang) * dist, 0.065*s + er*0.4, math.Sin(ang) * dist}, er*1.2, er*0.7, er, 6, 3, 0.18, rng)
	}

	// Crossed charred firewood logs leaning over the ember bed.
	logCount := 6
	for i := 0; i < logCount; i++ {
		ang := float64(i)/float64(logCount)*2*math.Pi + rng.RangeF(-0.14, 0.14)
		outerR := ringR * rng.RangeF(0.76, 0.88)
		innerR := rng.RangeF(0.04, 0.11) * s
		logR := rng.RangeF(0.036, 0.050) * s
		p0 := [3]float64{math.Cos(ang) * outerR, logR + 0.01*s, math.Sin(ang) * outerR}
		p1 := [3]float64{-math.Cos(ang) * innerR, rng.RangeF(0.24, 0.34) * s, -math.Sin(ang) * innerR}
		cb.charred.AddTube(p0, p1, logR, logR*0.86, 8, false, false)
		cb.woodEnd.addTubeCapsOnly(p0, p1, logR, logR*0.86, 8)
	}

	// Flame-anchor socket positioned right above the ember bed & crossed logs.
	cb.sockets = append(cb.sockets, CampSocket{
		Name:     "socket_flame",
		Position: [3]float64{0, 0.24 * s, 0},
	})
}

// buildCampCookingPot constructs a lashed wooden tripod, hanging forged iron chain,
// cast-iron cauldron with bail handle, and a glowing ember bed underneath.
func buildCampCookingPot(cb *campBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	// Grounded mini campfire ember bed underneath the cauldron.
	ringR := 0.38 * s
	for i := 0; i < 9; i++ {
		ang := float64(i)/9.0*2*math.Pi + rng.RangeF(-0.08, 0.08)
		rx := rng.RangeF(0.075, 0.100) * s
		ry := rng.RangeF(0.055, 0.078) * s
		cb.stone.addFacetedStone([3]float64{math.Cos(ang) * ringR, ry * 0.78, math.Sin(ang) * ringR}, rx, ry, rx*0.9, 6, 4, 0.14, rng)
	}
	cb.ember.AddLathe([]sceneprop.LatheRing{
		{Y: 0.015 * s, R: ringR * 0.68},
		{Y: 0.068 * s, R: ringR * 0.42},
		{Y: 0.095 * s, R: ringR * 0.12},
	}, 12, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.35
		cb.charred.AddTube(
			[3]float64{math.Cos(ang) * ringR * 0.78, 0.035 * s, math.Sin(ang) * ringR * 0.78},
			[3]float64{-math.Cos(ang) * 0.06 * s, 0.14 * s, -math.Sin(ang) * 0.06 * s},
			0.032*s, 0.026*s, 7, true, true,
		)
	}

	// Three sturdy wooden tripod poles planted around the fire and crossing at apex.
	tripodFootR := 0.72 * s
	apexY := 1.48 * s
	poleR := 0.030 * s
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi/6.0
		foot := [3]float64{math.Cos(ang) * tripodFootR, 0, math.Sin(ang) * tripodFootR}
		// Extend slightly past the apex crossing so the poles visibly interlock.
		top := [3]float64{-math.Cos(ang) * 0.14 * s, apexY + 0.22*s, -math.Sin(ang) * 0.14 * s}
		cb.wood.AddTube(foot, top, poleR, poleR*0.80, 8, true, true)
	}

	// Rope lashing coils wrapped around the tripod apex.
	for k := -2; k <= 2; k++ {
		ry := apexY + float64(k)*0.020*s
		cb.rope.AddTorus([3]float64{0, ry, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.068*s, 0.013*s, 14, 6)
	}

	// Hanging iron chain from apex down to cauldron bail handle.
	potBotY := 0.34 * s
	potTopY := 0.68 * s
	bailApexY := potTopY + 0.22*s
	cb.metal.addChain([3]float64{0, apexY - 0.02*s, 0}, [3]float64{0, bailApexY, 0}, 0.026*s, 0.008*s)

	// Cast-iron cauldron body (rounded belly + flared rim lip + bottom ring).
	potR := 0.24 * s
	if style == CampStyleNomad {
		potR = 0.26 * s
	}
	cb.metal.AddLathe([]sceneprop.LatheRing{
		{Y: potBotY, R: potR * 0.45},
		{Y: potBotY + 0.04*s, R: potR * 0.84},
		{Y: potBotY + 0.14*s, R: potR},
		{Y: potBotY + 0.24*s, R: potR * 0.92},
		{Y: potTopY - 0.03*s, R: potR * 0.80},
		{Y: potTopY, R: potR * 0.90},
		{Y: potTopY, R: potR * 0.78},
		{Y: potTopY - 0.08*s, R: potR * 0.74},
	}, 20, true, true)

	// Side mounting lugs & arched iron bail handle over the cauldron.
	for _, sx := range []float64{-1, 1} {
		cb.metal.AddBox(sx*potR*0.84-0.02*s, sx*potR*0.84+0.02*s, potTopY-0.02*s, potTopY+0.04*s, -0.022*s, 0.022*s)
	}
	bailSegs := 10
	prev := [3]float64{-potR * 0.84, potTopY + 0.02*s, 0}
	for i := 1; i <= bailSegs; i++ {
		t := float64(i) / float64(bailSegs)
		ang := math.Pi * (1.0 - t)
		cur := [3]float64{math.Cos(ang) * potR * 0.84, potTopY + 0.02*s + math.Sin(ang)*0.20*s, 0}
		cb.metal.AddTube(prev, cur, 0.011*s, 0.011*s, 6, true, true)
		prev = cur
	}

	cb.sockets = append(cb.sockets, CampSocket{
		Name:     "socket_flame",
		Position: [3]float64{0, 0.16 * s, 0},
	})
}

// buildCampBedroll constructs an unrolled padded sleeping mat with quilted baffles,
// folded blanket flap, rolled cylindrical pillow bolster, and buckled leather straps.
func buildCampBedroll(cb *campBuilders, _ string, s float64, rng *sceneprop.PropRNG) {
	w := rng.RangeF(0.76, 0.86) * s
	l := rng.RangeF(1.86, 2.02) * s
	matH := 0.068 * s

	// Base waterproof canvas ground pad resting flush on Y=0.
	cb.canvas.AddBeveledBox(-w*0.5, w*0.5, 0, matH*0.45, -l*0.5, l*0.5, 0.012*s)

	// Quilted padded blanket baffles along the length.
	baffles := 7
	baffleStart := -l*0.5 + 0.24*s
	baffleEnd := l * 0.48
	baffleStep := (baffleEnd - baffleStart) / float64(baffles)
	for i := 0; i < baffles; i++ {
		z0 := baffleStart + float64(i)*baffleStep + 0.008*s
		z1 := baffleStart + float64(i+1)*baffleStep - 0.008*s
		cb.fabric.AddBeveledBox(-w*0.46, w*0.46, matH*0.38, matH, z0, z1, 0.016*s)
	}

	// Folded-back upper blanket cuff near the pillow end.
	cb.canvas.AddBeveledBox(-w*0.45, w*0.45, matH*0.92, matH+0.028*s, baffleStart-0.02*s, baffleStart+0.24*s, 0.010*s)

	// Rolled cylindrical pillow bolster at the head end (-Z).
	bolsterR := 0.115 * s
	bolsterZ := -l*0.5 + bolsterR + 0.03*s
	cb.fabric.AddTube(
		[3]float64{-w * 0.48, bolsterR + 0.01*s, bolsterZ},
		[3]float64{w * 0.48, bolsterR + 0.01*s, bolsterZ},
		bolsterR, bolsterR, 14, true, true,
	)
	// Inner spiral core detail on bolster ends.
	cb.canvas.AddTube(
		[3]float64{-w * 0.495, bolsterR + 0.01*s, bolsterZ},
		[3]float64{w * 0.495, bolsterR + 0.01*s, bolsterZ},
		bolsterR*0.55, bolsterR*0.55, 10, true, true,
	)

	// Two leather cinch straps with metal buckles wrapping the head bolster.
	for _, sx := range []float64{-w * 0.28, w * 0.28} {
		cb.leather.AddTorus(
			[3]float64{sx, bolsterR + 0.01*s, bolsterZ},
			[3]float64{0, 1, 0},
			[3]float64{0, 0, 1},
			[3]float64{1, 0, 0},
			bolsterR+0.008*s, 0.013*s, 14, 6,
		)
		// Metal buckle on top of each strap.
		cb.metal.AddBox(sx-0.018*s, sx+0.018*s, bolsterR*2.02+0.005*s, bolsterR*2.02+0.030*s, bolsterZ-0.022*s, bolsterZ+0.022*s)
	}
}

// buildCampWoodpile constructs a tiered stack of firewood logs (separate bark & cut end-grain
// materials) on ground skids, paired with a chopping stump and an embedded steel hatchet.
func buildCampWoodpile(cb *campBuilders, _ string, s float64, rng *sceneprop.PropRNG) {
	logLen := 0.58 * s
	logR := 0.068 * s

	// Two ground skids resting on Y=0 supporting the stacked woodpile.
	stackCX := -0.26 * s
	for _, dz := range []float64{-logLen * 0.34, logLen * 0.34} {
		cb.wood.AddBox(stackCX-0.54*s, stackCX+0.54*s, 0, 0.045*s, dz-0.04*s, dz+0.04*s)
	}

	// Pyramid stack of 4 tiers (6, 5, 4, 3 logs) with slight natural RNG jitter.
	tiers := []int{6, 5, 4, 3}
	baseY := 0.045*s + logR
	rowDy := logR * 1.72
	for row, count := range tiers {
		y := baseY + float64(row)*rowDy
		span := float64(count-1) * logR * 2.02
		for i := 0; i < count; i++ {
			x := stackCX - span*0.5 + float64(i)*logR*2.02 + rng.RangeF(-0.006, 0.006)*s
			r := logR * rng.RangeF(0.90, 1.04)
			zOff := rng.RangeF(-0.025, 0.025) * s
			cb.addLog(
				[3]float64{x, y, -logLen*0.5 + zOff},
				[3]float64{x, y, logLen*0.5 + zOff},
				r, r*rng.RangeF(0.94, 1.03), 9,
			)
		}
	}

	// Sturdy cylindrical chopping stump to the right (+X) resting flush on Y=0.
	stumpX := 0.62 * s
	stumpZ := 0.14 * s
	stumpH := 0.56 * s
	stumpR := 0.22 * s
	cb.bark.AddTube([3]float64{stumpX, 0, stumpZ}, [3]float64{stumpX, stumpH, stumpZ}, stumpR*1.08, stumpR, 14, false, false)
	cb.woodEnd.addTubeCapsOnly([3]float64{stumpX, 0, stumpZ}, [3]float64{stumpX, stumpH, stumpZ}, stumpR*1.08, stumpR, 14)

	// Embedded hatchet wedged at an angle into the top of the chopping stump.
	embedPt := [3]float64{stumpX - 0.02*s, stumpH - 0.02*s, stumpZ}
	headTop := [3]float64{stumpX + 0.06*s, stumpH + 0.12*s, stumpZ + 0.02*s}
	// Forged steel wedge blade embedded into stump top.
	ax, _ := CampNorm([3]float64{0.92, 0.39, 0.05})
	az := [3]float64{0, 0, 1}
	ay, _ := CampNorm(CampCross(az, ax))
	cb.metal.AddOrientedBox(
		[3]float64{embedPt[0] + 0.04*s, stumpH + 0.05*s, stumpZ},
		ax, ay, az,
		0.15*s, 0.085*s, 0.024*s,
	)
	// Wooden hatchet handle extending upward & outward from the axe head poll.
	handleEnd := [3]float64{headTop[0] + 0.28*s, headTop[1] + 0.24*s, headTop[2] + 0.08*s}
	cb.wood.AddTube(
		[3]float64{embedPt[0] + 0.05*s, stumpH + 0.07*s, stumpZ},
		handleEnd,
		0.017*s, 0.021*s, 8, true, true,
	)

	// Two split logs resting on the ground near the chopping stump.
	cb.addLog(
		[3]float64{stumpX - 0.24*s, 0.055 * s, stumpZ + 0.34*s},
		[3]float64{stumpX + 0.22*s, 0.055 * s, stumpZ + 0.42*s},
		0.055*s, 0.050*s, 8,
	)
	cb.addLog(
		[3]float64{stumpX + 0.26*s, 0.048 * s, stumpZ - 0.28*s},
		[3]float64{stumpX + 0.44*s, 0.048 * s, stumpZ + 0.18*s},
		0.048*s, 0.045*s, 8,
	)
}

// buildCampWatchtower constructs an elevated timber guard lookout platform on 4 braced
// stilts with a sloped roof, waist-high parapet rails, and an angled access ladder.
func buildCampWatchtower(cb *campBuilders, style string, s float64, _ *sceneprop.PropRNG) {
	halfSpan := 0.92 * s
	deckY := 2.45 * s
	parapetH := 0.95 * s
	roofFrontY := deckY + 2.15*s
	roofBackY := deckY + 1.78*s
	postR := 0.072 * s

	// Four main corner timber stilts grounded at Y=0 rising to support the sloped roof.
	corners := [4][2]float64{
		{-halfSpan, -halfSpan},
		{halfSpan, -halfSpan},
		{halfSpan, halfSpan},
		{-halfSpan, halfSpan},
	}
	for _, c := range corners {
		topY := roofFrontY
		if c[1] < 0 {
			topY = roofBackY
		}
		cb.wood.AddBox(c[0]-postR, c[0]+postR, 0, topY, c[1]-postR, c[1]+postR)
	}

	// Horizontal ledger beams & diagonal X-bracing between stilts on all 4 sides.
	midY := deckY * 0.50
	braceR := 0.036 * s
	for i := 0; i < 4; i++ {
		a := corners[i]
		b := corners[(i+1)%4]
		// Mid-level horizontal ledger.
		cb.wood.AddTube([3]float64{a[0], midY, a[1]}, [3]float64{b[0], midY, b[1]}, braceR, braceR, 6, true, true)
		// Deck support beam.
		cb.wood.AddTube([3]float64{a[0], deckY - 0.08*s, a[1]}, [3]float64{b[0], deckY - 0.08*s, b[1]}, braceR*1.25, braceR*1.25, 6, true, true)
		// Skip lower X-brace on the front (+Z) face where the ladder ascends.
		if !(a[1] > 0 && b[1] > 0) {
			cb.wood.AddTube([3]float64{a[0], 0.14 * s, a[1]}, [3]float64{b[0], deckY - 0.14*s, b[1]}, braceR*0.85, braceR*0.85, 6, true, true)
			cb.wood.AddTube([3]float64{b[0], 0.14 * s, b[1]}, [3]float64{a[0], deckY - 0.14*s, a[1]}, braceR*0.85, braceR*0.85, 6, true, true)
		}
	}

	// Planked lookout deck platform with slight overhang.
	deckOver := halfSpan + 0.22*s
	plankCount := 8
	plankW := (2 * deckOver) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		x0 := -deckOver + float64(i)*plankW + 0.008*s
		x1 := -deckOver + float64(i+1)*plankW - 0.008*s
		cb.wood.AddBox(x0, x1, deckY, deckY+0.065*s, -deckOver, deckOver)
	}

	// Waist-high parapet rails & infill boards on left, right, back, and partial front.
	railY := deckY + parapetH
	midRailY := deckY + parapetH*0.52
	railR := 0.042 * s
	// Back (-Z), Left (-X), Right (+X) full parapet rails & boards.
	cb.wood.AddBox(-deckOver, deckOver, railY-railR, railY+railR, -halfSpan-railR, -halfSpan+railR)
	cb.wood.AddBox(-deckOver, deckOver, midRailY-railR, midRailY+railR, -halfSpan-railR, -halfSpan+railR)
	cb.wood.AddBox(-halfSpan-railR, -halfSpan+railR, railY-railR, railY+railR, -deckOver, deckOver)
	cb.wood.AddBox(-halfSpan-railR, -halfSpan+railR, midRailY-railR, midRailY+railR, -deckOver, deckOver)
	cb.wood.AddBox(halfSpan-railR, halfSpan+railR, railY-railR, railY+railR, -deckOver, deckOver)
	cb.wood.AddBox(halfSpan-railR, halfSpan+railR, midRailY-railR, midRailY+railR, -deckOver, deckOver)
	// Front (+Z) split parapet leaving a central ladder opening [-0.34*s, +0.34*s].
	cb.wood.AddBox(-deckOver, -0.34*s, railY-railR, railY+railR, halfSpan-railR, halfSpan+railR)
	cb.wood.AddBox(0.34*s, deckOver, railY-railR, railY+railR, halfSpan-railR, halfSpan+railR)
	cb.wood.AddBox(-deckOver, -0.34*s, midRailY-railR, midRailY+railR, halfSpan-railR, halfSpan+railR)
	cb.wood.AddBox(0.34*s, deckOver, midRailY-railR, midRailY+railR, halfSpan-railR, halfSpan+railR)

	// Angled wooden ladder resting on Y=0 at +Z and climbing to the lookout deck.
	ladHalfW := 0.24 * s
	ladBotZ := halfSpan + 0.78*s
	ladTopZ := halfSpan + 0.14*s
	ladTopY := deckY + 0.36*s
	for _, sx := range []float64{-ladHalfW, ladHalfW} {
		cb.wood.AddTube([3]float64{sx, 0, ladBotZ}, [3]float64{sx, ladTopY, ladTopZ}, 0.028*s, 0.028*s, 8, true, true)
	}
	rungs := 8
	for i := 1; i <= rungs; i++ {
		t := float64(i) / float64(rungs+1)
		ry := t * ladTopY
		rz := ladBotZ + t*(ladTopZ-ladBotZ)
		cb.wood.AddTube([3]float64{-ladHalfW, ry, rz}, [3]float64{ladHalfW, ry, rz}, 0.018*s, 0.018*s, 6, true, true)
	}

	// Sloped shed roof overhanging all 4 sides (canvas tarp for nomad/military, shingled wood roof for medieval/frontier).
	roofOver := halfSpan + 0.44*s
	roofBuilder := &cb.roof
	if style == CampStyleNomad {
		roofBuilder = &cb.canvas
	}
	roofBuilder.AddThickQuad(
		[3]float64{-roofOver, roofFrontY, roofOver},
		[3]float64{roofOver, roofFrontY, roofOver},
		[3]float64{roofOver, roofBackY, -roofOver},
		[3]float64{-roofOver, roofBackY, -roofOver},
		0.075*s,
	)
	// Roof purlin beams underneath.
	for _, rx := range []float64{-halfSpan, 0, halfSpan} {
		cb.wood.AddTube(
			[3]float64{rx, roofBackY - 0.06*s, -roofOver * 0.92},
			[3]float64{rx, roofFrontY - 0.06*s, roofOver * 0.92},
			0.042*s, 0.042*s, 6, true, true,
		)
	}
}

// buildCampBarricade constructs a defensive spiked timber cheval-de-frise backed by
// stacked sandbags and heavy defensive shield planks.
func buildCampBarricade(cb *campBuilders, _ string, s float64, rng *sceneprop.PropRNG) {
	width := 2.10 * s
	spineY := 0.62 * s

	// Heavy horizontal timber spine beam.
	cb.wood.AddTube([3]float64{-width * 0.5, spineY, 0}, [3]float64{width * 0.5, spineY, 0}, 0.088*s, 0.088*s, 10, true, true)

	// Two stout crossed X-frame end supports grounded at Y=0.
	for _, ex := range []float64{-width * 0.40, width * 0.40} {
		cb.wood.AddTube([3]float64{ex, 0, -0.46 * s}, [3]float64{ex, 1.12 * s, 0.42 * s}, 0.052*s, 0.046*s, 8, true, true)
		cb.wood.AddTube([3]float64{ex, 0, 0.46 * s}, [3]float64{ex, 1.12 * s, -0.42 * s}, 0.052*s, 0.046*s, 8, true, true)
		// Rope lashings at the X-frame crossings.
		cb.rope.AddTorus([3]float64{ex, spineY, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.115*s, 0.018*s, 12, 6)
	}

	// Sharpened defensive timber spikes projecting forward (+Z) and upward.
	spikeCount := 7
	for i := 0; i < spikeCount; i++ {
		t := float64(i) / float64(spikeCount-1)
		sx := -width*0.44 + t*width*0.88
		// Upper forward-angled spike.
		p0 := [3]float64{sx, 0.06 * s, -0.44 * s}
		p1 := [3]float64{sx + rng.RangeF(-0.03, 0.03)*s, 1.24*s + rng.RangeF(-0.06, 0.06)*s, 0.58 * s}
		cb.wood.AddTube(p0, p1, 0.042*s, 0.008*s, 7, true, true)
		// Alternating lower counter-spike.
		if i%2 == 0 {
			q0 := [3]float64{sx, 0, 0.42 * s}
			q1 := [3]float64{sx, 0.96 * s, -0.34 * s}
			cb.wood.AddTube(q0, q1, 0.038*s, 0.008*s, 7, true, true)
		}
	}

	// Nailed horizontal defensive shield planks along the lower front/center.
	for _, py := range []float64{0.22 * s, 0.44 * s} {
		cb.wood.AddBox(-width*0.46, width*0.46, py-0.085*s, py+0.085*s, -0.18*s, -0.11*s)
	}

	// Stacked defensive sandbags (2 staggered courses) backing the barricade base on Y=0.
	bagRx, bagRy, bagRz := 0.24*s, 0.105*s, 0.14*s
	for i := 0; i < 4; i++ {
		bx := -0.72*s + float64(i)*0.48*s + rng.RangeF(-0.02, 0.02)*s
		cb.canvas.addFacetedStone([3]float64{bx, bagRy * 0.85, -0.36 * s}, bagRx, bagRy, bagRz, 10, 5, 0.05, rng)
	}
	for i := 0; i < 3; i++ {
		bx := -0.48*s + float64(i)*0.48*s + rng.RangeF(-0.02, 0.02)*s
		cb.canvas.addFacetedStone([3]float64{bx, bagRy * 2.25, -0.34 * s}, bagRx*0.96, bagRy*0.95, bagRz*0.95, 10, 5, 0.05, rng)
	}
}

// buildCampWell constructs a circular stone village well curb, twin timber uprights,
// peaked shingled roof, windlass crank with coiled rope, and a stave-built wooden bucket.
func buildCampWell(cb *campBuilders, _ string, s float64, rng *sceneprop.PropRNG) {
	outerR := 0.72 * s
	innerR := 0.50 * s
	curbH := 0.86 * s

	// Circular stone masonry well curb (outer + inner wall via closed lathe profile).
	cb.stone.AddLathe([]sceneprop.LatheRing{
		{Y: 0, R: outerR + 0.04*s},
		{Y: 0.08 * s, R: outerR},
		{Y: curbH - 0.10*s, R: outerR},
		{Y: curbH - 0.08*s, R: outerR + 0.06*s},
		{Y: curbH, R: outerR + 0.05*s},
		{Y: curbH, R: innerR - 0.02*s},
		{Y: curbH - 0.10*s, R: innerR},
		{Y: 0.26 * s, R: innerR},
	}, 20, true, false)

	// Coursed protruding stone blocks around the outer curb for silhouette breakup.
	courses := 3
	blocksPerCourse := 12
	for c := 0; c < courses; c++ {
		by := 0.16*s + float64(c)*0.22*s
		angOff := float64(c%2) * (math.Pi / float64(blocksPerCourse))
		for i := 0; i < blocksPerCourse; i++ {
			ang := float64(i)/float64(blocksPerCourse)*2*math.Pi + angOff
			ax := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
			ay := [3]float64{0, 1, 0}
			az := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
			rad := outerR + rng.RangeF(-0.006, 0.014)*s
			cb.stone.AddOrientedBox([3]float64{ax[0] * rad, by, ax[2] * rad}, ax, ay, az, 0.06*s, 0.17*s, 0.31*s)
		}
	}

	// Dark water surface recessed inside the well shaft.
	cb.water.AddCylinder(0, 0, 0.26*s, 0.30*s, innerR+0.01*s, 18)

	// Twin timber upright posts rising from left and right sides of the stone curb.
	postX := outerR - 0.06*s
	eaveY := curbH + 1.24*s
	ridgeY := eaveY + 0.62*s
	postW := 0.065 * s
	for _, sx := range []float64{-postX, postX} {
		cb.wood.AddBox(sx-postW, sx+postW, curbH-0.06*s, eaveY+0.06*s, -postW, postW)
		// Diagonal knee braces supporting the roof plate.
		sign := 1.0
		if sx < 0 {
			sign = -1.0
		}
		cb.wood.AddTube(
			[3]float64{sx - sign*0.04*s, eaveY - 0.34*s, 0},
			[3]float64{sx - sign*0.32*s, eaveY, 0},
			0.032*s, 0.032*s, 6, true, true,
		)
	}
	// Top horizontal tie beam & ridge beam.
	cb.wood.AddBox(-postX-0.14*s, postX+0.14*s, eaveY-0.05*s, eaveY+0.05*s, -0.06*s, 0.06*s)
	cb.wood.AddBox(-postX-0.22*s, postX+0.22*s, ridgeY-0.05*s, ridgeY+0.05*s, -0.05*s, 0.05*s)

	// Peaked gable shingled roof slopes overhanging front (+Z) and back (-Z).
	roofX := postX + 0.28*s
	roofZ := outerR + 0.26*s
	cb.roof.AddThickQuad(
		[3]float64{-roofX, eaveY - 0.06*s, roofZ},
		[3]float64{roofX, eaveY - 0.06*s, roofZ},
		[3]float64{roofX, ridgeY, 0},
		[3]float64{-roofX, ridgeY, 0},
		0.07*s,
	)
	cb.roof.AddThickQuad(
		[3]float64{-roofX, ridgeY, 0},
		[3]float64{roofX, ridgeY, 0},
		[3]float64{roofX, eaveY - 0.06*s, -roofZ},
		[3]float64{-roofX, eaveY - 0.06*s, -roofZ},
		0.07*s,
	)

	// Windlass wooden roller drum, iron crank handle, and coiled rope.
	windY := curbH + 0.64*s
	cb.wood.AddTube([3]float64{-postX, windY, 0}, [3]float64{postX, windY, 0}, 0.068*s, 0.068*s, 12, true, true)
	// Iron axle & crank handle on the +X side.
	cb.metal.AddTube([3]float64{postX, windY, 0}, [3]float64{postX + 0.16*s, windY, 0}, 0.018*s, 0.018*s, 8, true, true)
	cb.metal.AddTube([3]float64{postX + 0.15*s, windY, 0}, [3]float64{postX + 0.15*s, windY + 0.22*s, 0.06 * s}, 0.016*s, 0.016*s, 8, true, true)
	cb.wood.AddTube([3]float64{postX + 0.15*s, windY + 0.22*s, 0.06 * s}, [3]float64{postX + 0.30*s, windY + 0.22*s, 0.06 * s}, 0.022*s, 0.022*s, 8, true, true)
	// Coiled rope wrapped around the windlass drum.
	for k := -4; k <= 4; k++ {
		cb.rope.AddTorus([3]float64{float64(k) * 0.024 * s, windY, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.076*s, 0.012*s, 14, 6)
	}

	// Hanging rope descending to the wooden bucket resting near the curb opening.
	bucketBotY := curbH + 0.02*s
	bucketTopY := bucketBotY + 0.26*s
	cb.rope.AddTube([3]float64{0, windY - 0.06*s, 0}, [3]float64{0, bucketTopY + 0.14*s, 0}, 0.013*s, 0.013*s, 8, true, true)

	// Stave-built wooden bucket with iron hoops & bail handle.
	cb.wood.AddLathe([]sceneprop.LatheRing{
		{Y: bucketBotY, R: 0.115 * s},
		{Y: bucketTopY, R: 0.148 * s},
		{Y: bucketTopY, R: 0.130 * s},
		{Y: bucketBotY + 0.03*s, R: 0.100 * s},
	}, 14, true, true)
	// Two forged iron hoops around the bucket.
	cb.metal.AddTorus([3]float64{0, bucketBotY + 0.06*s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.124*s, 0.010*s, 16, 6)
	cb.metal.AddTorus([3]float64{0, bucketTopY - 0.05*s, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.144*s, 0.010*s, 16, 6)
	// Bucket iron bail handle.
	prev := [3]float64{-0.145 * s, bucketTopY, 0}
	for i := 1; i <= 8; i++ {
		ang := math.Pi * (1.0 - float64(i)/8.0)
		cur := [3]float64{math.Cos(ang) * 0.145 * s, bucketTopY + math.Sin(ang)*0.14*s, 0}
		cb.metal.AddTube(prev, cur, 0.009*s, 0.009*s, 6, true, true)
		prev = cur
	}
}

// buildCampLogBench emits a rustic split-log campsite bench on notched log cradles.
func buildCampLogBench(cb *campBuilders, s float64) {
	lenHalf := 0.68 * s
	seatY := 0.36 * s
	seatR := 0.13 * s

	// Two notched base cradle logs resting on Y=0.
	for _, bx := range []float64{-lenHalf * 0.66, lenHalf * 0.66} {
		cb.addLog([3]float64{bx, 0.11 * s, -0.20 * s}, [3]float64{bx, 0.11 * s, 0.20 * s}, 0.11*s, 0.11*s, 9)
	}
	// Main horizontal seating log with flat top plank feel.
	cb.addLog([3]float64{-lenHalf, seatY, 0}, [3]float64{lenHalf, seatY, 0}, seatR, seatR, 10)
	cb.woodEnd.AddBox(-lenHalf+0.02*s, lenHalf-0.02*s, seatY+seatR*0.65, seatY+seatR*0.95, -seatR*0.72, seatR*0.72)
}

// buildCampCampsite constructs a complete assembled multi-prop campsite cluster:
// central campfire + 2 facing tents + 2 rustic log benches + woodpile + cooking-pot.
func buildCampCampsite(cb *campBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	// 1. Central campfire at (0, 0, 0) with primary socket_flame.
	buildCampCampfire(cb, style, s, rng)

	// 2. Two facing tents arranged in a welcoming semicircle behind the fire.
	m1 := cb.Mark()
	buildCampTent(cb, style, s, rng)
	cb.TransformSince(m1, -2.35*s, 0, -1.75*s, 0.62)

	m2 := cb.Mark()
	buildCampTent(cb, style, s, rng)
	cb.TransformSince(m2, 2.35*s, 0, -1.65*s, -0.66)

	// 3. Two rustic log benches angled toward the central campfire.
	mb1 := cb.Mark()
	buildCampLogBench(cb, s)
	cb.TransformSince(mb1, -1.10*s, 0, 1.32*s, -0.52)

	mb2 := cb.Mark()
	buildCampLogBench(cb, s)
	cb.TransformSince(mb2, 1.15*s, 0, 1.24*s, 0.56)

	// 4. Woodpile with chopping stump & embedded hatchet to the right flank.
	mw := cb.Mark()
	buildCampWoodpile(cb, style, s, rng)
	cb.TransformSince(mw, 2.55*s, 0, 1.05*s, -1.10)

	// 5. Cooking-pot tripod & cauldron station on the left flank (keep primary campfire socket unique).
	mc := cb.Mark()
	buildCampCookingPot(cb, style, s*0.92, rng)
	// Rename secondary cooking-pot flame socket so socket names remain unique in the scene.
	for i := mc.sockets; i < len(cb.sockets); i++ {
		if cb.sockets[i].Name == "socket_flame" {
			cb.sockets[i].Name = "socket_cooking_flame"
		}
	}
	cb.TransformSince(mc, -1.75*s, 0, 0.18*s, 0.35)
}
