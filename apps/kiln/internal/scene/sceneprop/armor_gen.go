package sceneprop

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported modular RPG armor and equipment pieces for BuildArmor.
const (
	ArmorPieceHelmet     = "helmet"
	ArmorPiecePauldron   = "pauldron"
	ArmorPieceChestplate = "chestplate"
	ArmorPieceGauntlet   = "gauntlet"
	ArmorPieceGreaves    = "greaves"
	ArmorPieceShield     = "shield"
	ArmorPieceCape       = "cape"
	ArmorPieceBackpack   = "backpack"
)

// Supported PBR material/faction styles for BuildArmor.
const (
	ArmorMaterialIron           = "iron"
	ArmorMaterialSteel          = "steel"
	ArmorMaterialGold           = "gold"
	ArmorMaterialObsidian       = "obsidian"
	ArmorMaterialLeather        = "leather"
	ArmorMaterialScifiComposite = "scifi-composite"
)

// Supported attachment sides for modular armor pieces.
const (
	ArmorSideLeft   = "left"
	ArmorSideRight  = "right"
	ArmorSidePair   = "pair"
	ArmorSideCenter = "center"
)

// Default parameters for procedural RPG armor generation.
const (
	DefaultArmorPiece    = ArmorPieceHelmet
	DefaultArmorMaterial = ArmorMaterialSteel
	DefaultArmorScale    = 1.0
	DefaultArmorOrnate   = 0.5
	DefaultArmorSeed     = int64(1)
)

// ArmorPieces returns all 8 modular RPG armor and equipment piece names in canonical order.
func ArmorPieces() []string {
	return []string{
		ArmorPieceHelmet,
		ArmorPiecePauldron,
		ArmorPieceChestplate,
		ArmorPieceGauntlet,
		ArmorPieceGreaves,
		ArmorPieceShield,
		ArmorPieceCape,
		ArmorPieceBackpack,
	}
}

// ArmorMaterials returns all 6 PBR armor material/faction style names in canonical order.
func ArmorMaterials() []string {
	return []string{
		ArmorMaterialIron,
		ArmorMaterialSteel,
		ArmorMaterialGold,
		ArmorMaterialObsidian,
		ArmorMaterialLeather,
		ArmorMaterialScifiComposite,
	}
}

// ArmorSpec configures procedural modular RPG armor and equipment generation.
// All pieces are aligned to their target humanoid rig socket origin at (0, 0, 0),
// facing +Z with +Y up and +X as character-left.
type ArmorSpec struct {
	Piece    string  `json:"piece"`
	Material string  `json:"material,omitempty"`
	Side     string  `json:"side,omitempty"`
	Scale    float64 `json:"scale,omitempty"`
	Ornate   float64 `json:"ornate,omitempty"`
	Seed     int64   `json:"seed,omitempty"`
	// WindColors writes the cape's cloth-pin weights to COLOR_0, which glTF viewers multiply into the base colour.
	WindColors bool `json:"windColors,omitempty"`
}

// ArmorStats summarizes a generated procedural armor or equipment mesh.
type ArmorStats struct {
	Piece           string         `json:"piece"`
	Material        string         `json:"material"`
	Side            string         `json:"side"`
	Socket          string         `json:"socket"`
	Scale           float64        `json:"scale"`
	Ornate          float64        `json:"ornate"`
	Seed            int64          `json:"seed"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	Materials       []string       `json:"materials"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasTangents     bool           `json:"hasTangents"`
	HasVertexColors bool           `json:"hasVertexColors"`
}

type armorMaterialSlot struct {
	color     math3d.Vec4
	metallic  float32
	roughness float32
	emissive  math3d.Vec3
}

type armorMaterialPreset struct {
	plate   armorMaterialSlot
	trim    armorMaterialSlot
	leather armorMaterialSlot
	cloth   armorMaterialSlot
}

type resolvedArmorSpec struct {
	piece    string
	material string
	side     string
	socket   string
	scale    float64
	ornate   float64
	seed     int64
	palette  armorMaterialPreset
}

func armorColor(hex string) math3d.Vec4 {
	c, err := scenescatter.ParseCurveColor(hex)
	if err != nil {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	}
	return c
}

func armorEmissive(hex string, strength float32) math3d.Vec3 {
	c := armorColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func resolveArmorMaterialPreset(name string) (armorMaterialPreset, bool) {
	switch name {
	case ArmorMaterialIron:
		return armorMaterialPreset{
			plate:   armorMaterialSlot{color: armorColor("#585e66"), metallic: 0.88, roughness: 0.44},
			trim:    armorMaterialSlot{color: armorColor("#7c838c"), metallic: 0.90, roughness: 0.36},
			leather: armorMaterialSlot{color: armorColor("#3d271a"), metallic: 0.02, roughness: 0.82},
			cloth:   armorMaterialSlot{color: armorColor("#3a424a"), metallic: 0.00, roughness: 0.88},
		}, true
	case ArmorMaterialSteel:
		return armorMaterialPreset{
			plate:   armorMaterialSlot{color: armorColor("#b4bcc6"), metallic: 0.94, roughness: 0.24},
			trim:    armorMaterialSlot{color: armorColor("#c8a24a"), metallic: 0.90, roughness: 0.28},
			leather: armorMaterialSlot{color: armorColor("#52321d"), metallic: 0.02, roughness: 0.78},
			cloth:   armorMaterialSlot{color: armorColor("#7e1d22"), metallic: 0.00, roughness: 0.86},
		}, true
	case ArmorMaterialGold:
		return armorMaterialPreset{
			plate:   armorMaterialSlot{color: armorColor("#e0b84c"), metallic: 0.96, roughness: 0.20},
			trim:    armorMaterialSlot{color: armorColor("#f0e8d4"), metallic: 0.92, roughness: 0.22},
			leather: armorMaterialSlot{color: armorColor("#5c2224"), metallic: 0.02, roughness: 0.76},
			cloth:   armorMaterialSlot{color: armorColor("#4a1c5e"), metallic: 0.00, roughness: 0.84},
		}, true
	case ArmorMaterialObsidian:
		return armorMaterialPreset{
			plate:   armorMaterialSlot{color: armorColor("#1c1824"), metallic: 0.58, roughness: 0.16},
			trim:    armorMaterialSlot{color: armorColor("#8a3fe0"), metallic: 0.72, roughness: 0.24, emissive: armorEmissive("#8a3fe0", 0.9)},
			leather: armorMaterialSlot{color: armorColor("#1e1c20"), metallic: 0.04, roughness: 0.74},
			cloth:   armorMaterialSlot{color: armorColor("#241a2e"), metallic: 0.00, roughness: 0.86},
		}, true
	case ArmorMaterialLeather:
		return armorMaterialPreset{
			plate:   armorMaterialSlot{color: armorColor("#6e4425"), metallic: 0.05, roughness: 0.76},
			trim:    armorMaterialSlot{color: armorColor("#9c7840"), metallic: 0.82, roughness: 0.40},
			leather: armorMaterialSlot{color: armorColor("#422816"), metallic: 0.02, roughness: 0.84},
			cloth:   armorMaterialSlot{color: armorColor("#2b4d32"), metallic: 0.00, roughness: 0.88},
		}, true
	case ArmorMaterialScifiComposite:
		return armorMaterialPreset{
			plate:   armorMaterialSlot{color: armorColor("#cfd6dc"), metallic: 0.22, roughness: 0.34},
			trim:    armorMaterialSlot{color: armorColor("#2ec4e6"), metallic: 0.65, roughness: 0.20, emissive: armorEmissive("#2ec4e6", 1.5)},
			leather: armorMaterialSlot{color: armorColor("#282d33"), metallic: 0.12, roughness: 0.56},
			cloth:   armorMaterialSlot{color: armorColor("#1e2b3c"), metallic: 0.00, roughness: 0.78},
		}, true
	default:
		return armorMaterialPreset{}, false
	}
}

func armorSocketName(piece, side string) string {
	switch piece {
	case ArmorPieceHelmet:
		return "socket_head"
	case ArmorPieceChestplate:
		return "socket_chest"
	case ArmorPieceCape, ArmorPieceBackpack:
		return "socket_back"
	case ArmorPiecePauldron:
		switch side {
		case ArmorSideRight:
			return "socket_shoulder_r"
		case ArmorSidePair:
			return "socket_shoulders"
		default:
			return "socket_shoulder_l"
		}
	case ArmorPieceGauntlet:
		switch side {
		case ArmorSideRight:
			return "socket_forearm_r"
		case ArmorSidePair:
			return "socket_forearms"
		default:
			return "socket_forearm_l"
		}
	case ArmorPieceGreaves:
		switch side {
		case ArmorSideRight:
			return "socket_shin_r"
		case ArmorSidePair:
			return "socket_shins"
		default:
			return "socket_shin_l"
		}
	case ArmorPieceShield:
		if side == ArmorSideRight {
			return "socket_hand_r"
		}
		return "socket_hand_l"
	default:
		return "socket_root"
	}
}

func resolveArmorSpec(spec ArmorSpec) (resolvedArmorSpec, error) {
	piece := strings.ToLower(strings.TrimSpace(spec.Piece))
	if piece == "" {
		piece = DefaultArmorPiece
	}
	validPiece := false
	for _, p := range ArmorPieces() {
		if piece == p {
			validPiece = true
			break
		}
	}
	if !validPiece {
		return resolvedArmorSpec{}, fmt.Errorf("scene: unsupported armor piece %q (want one of: %s)", spec.Piece, strings.Join(ArmorPieces(), ", "))
	}

	matName := strings.ToLower(strings.TrimSpace(spec.Material))
	if matName == "" {
		matName = DefaultArmorMaterial
	}
	palette, ok := resolveArmorMaterialPreset(matName)
	if !ok {
		return resolvedArmorSpec{}, fmt.Errorf("scene: unsupported armor material %q (want one of: %s)", spec.Material, strings.Join(ArmorMaterials(), ", "))
	}

	side := strings.ToLower(strings.TrimSpace(spec.Side))
	switch piece {
	case ArmorPiecePauldron, ArmorPieceGauntlet, ArmorPieceGreaves:
		if side == "" {
			side = ArmorSideLeft
		}
		if side != ArmorSideLeft && side != ArmorSideRight && side != ArmorSidePair {
			return resolvedArmorSpec{}, fmt.Errorf("scene: unsupported side %q for %s (want left, right, or pair)", spec.Side, piece)
		}
	case ArmorPieceShield:
		if side == "" {
			side = ArmorSideLeft
		}
		if side != ArmorSideLeft && side != ArmorSideRight {
			return resolvedArmorSpec{}, fmt.Errorf("scene: unsupported side %q for shield (want left or right)", spec.Side)
		}
	default:
		if side == "" {
			side = ArmorSideCenter
		}
		if side != ArmorSideCenter {
			return resolvedArmorSpec{}, fmt.Errorf("scene: piece %s is symmetric and does not support side %q", piece, spec.Side)
		}
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultArmorScale
	}
	if !IsPositiveFinite(scale) {
		return resolvedArmorSpec{}, fmt.Errorf("scene: armor scale must be positive, got %v", spec.Scale)
	}

	if math.IsNaN(spec.Ornate) || math.IsInf(spec.Ornate, 0) || spec.Ornate < 0 || spec.Ornate > 1 {
		return resolvedArmorSpec{}, fmt.Errorf("scene: armor ornate must be in [0, 1], got %v", spec.Ornate)
	}

	return resolvedArmorSpec{
		piece:    piece,
		material: matName,
		side:     side,
		socket:   armorSocketName(piece, side),
		scale:    scale,
		ornate:   spec.Ornate,
		seed:     spec.Seed,
		palette:  palette,
	}, nil
}

// armorMeshBuilder extends weaponMeshBuilder with curved plate shells, cloth grids with
// per-vertex color weights, rivets, ellipsoids, and exact X-axis mirroring.
type armorMeshBuilder struct {
	weaponMeshBuilder
	vcol []math3d.Vec4
}

func (b *armorMeshBuilder) Translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fx
		b.Pos[i].Y += fy
		b.Pos[i].Z += fz
	}
}

// turnY180 turns all geometry half a turn about the Y axis.
func (b *armorMeshBuilder) turnY180() {
	for i := range b.Pos {
		b.Pos[i].X, b.Pos[i].Z = -b.Pos[i].X, -b.Pos[i].Z
	}
	for i := range b.Nrm {
		b.Nrm[i].X, b.Nrm[i].Z = -b.Nrm[i].X, -b.Nrm[i].Z
	}
}

// mirrorX reflects all geometry across the YZ plane (X -> -X), inverting normal X
// and reversing triangle winding so outward normals remain consistent.
func (b *armorMeshBuilder) mirrorX() {
	for i := range b.Pos {
		b.Pos[i].X = -b.Pos[i].X
	}
	for i := range b.Nrm {
		b.Nrm[i].X = -b.Nrm[i].X
	}
	for i := 0; i+2 < len(b.Idx); i += 3 {
		b.Idx[i+1], b.Idx[i+2] = b.Idx[i+2], b.Idx[i+1]
	}
}

func (b *armorMeshBuilder) Clone() *armorMeshBuilder {
	cp := &armorMeshBuilder{}
	cp.Pos = append([]math3d.Vec3(nil), b.Pos...)
	cp.Nrm = append([]math3d.Vec3(nil), b.Nrm...)
	cp.Uv = append([]math3d.Vec2(nil), b.Uv...)
	cp.Idx = append([]uint32(nil), b.Idx...)
	if len(b.vcol) > 0 {
		cp.vcol = append([]math3d.Vec4(nil), b.vcol...)
	}
	return cp
}

func (b *armorMeshBuilder) InternalAppendFrom(other *armorMeshBuilder) {
	if len(other.Pos) == 0 || len(other.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, other.Pos...)
	b.Nrm = append(b.Nrm, other.Nrm...)
	b.Uv = append(b.Uv, other.Uv...)
	if len(other.vcol) == len(other.Pos) {
		if len(b.vcol) < int(base) {
			for len(b.vcol) < int(base) {
				b.vcol = append(b.vcol, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			}
		}
		b.vcol = append(b.vcol, other.vcol...)
	}
	for _, idx := range other.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

// addShellGrid builds a watertight thickened armor plate from a 2D grid of outer surface points.
// refCenter lies on the interior side of the curved shell so outward normals orient reliably.
func (b *armorMeshBuilder) addShellGrid(outer [][][3]float64, refCenter [3]float64, thickness float64) {
	rows := len(outer)
	if rows < 2 {
		return
	}
	cols := len(outer[0])
	if cols < 2 {
		return
	}

	// Compute smooth outward normals at every grid vertex.
	nrm := make([][][3]float64, rows)
	inner := make([][][3]float64, rows)
	for r := range rows {
		nrm[r] = make([][3]float64, cols)
		inner[r] = make([][3]float64, cols)
		for c := range cols {
			c0, c1 := max(0, c-1), min(cols-1, c+1)
			r0, r1 := max(0, r-1), min(rows-1, r+1)
			du := wVecSub(outer[r][c1], outer[r][c0])
			dv := wVecSub(outer[r1][c], outer[r0][c])
			n := scenescatter.SVecCross(du, dv)
			if scenescatter.CVecDot(n, n) <= 1e-18 {
				n = wVecSub(outer[r][c], refCenter)
			}
			if scenescatter.CVecDot(n, n) <= 1e-18 {
				n = [3]float64{0, 0, 1}
			}
			n = scenescatter.CVecNormalize(n)
			if scenescatter.CVecDot(n, wVecSub(outer[r][c], refCenter)) < 0 {
				n = PVecScale(n, -1)
			}
			nrm[r][c] = n
			inner[r][c] = wVecSub(outer[r][c], PVecScale(n, thickness))
		}
	}

	emitQuad := func(p0, p1, p2, p3, n0, n1, n2, n3 [3]float64, u0, u1, v0, v1 float32) {
		e1 := wVecSub(p1, p0)
		e2 := wVecSub(p2, p0)
		avgN := PVecAdd(PVecAdd(n0, n1), PVecAdd(n2, n3))
		if scenescatter.CVecDot(scenescatter.SVecCross(e1, e2), avgN) < 0 {
			p1, p3 = p3, p1
			n1, n3 = n3, n1
		}
		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
			math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
			math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
		)
		b.Nrm = append(b.Nrm,
			math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
			math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
			math3d.Vec3{X: float32(n2[0]), Y: float32(n2[1]), Z: float32(n2[2])},
			math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])},
		)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: v0},
			math3d.Vec2{X: u1, Y: v0},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u0, Y: v1},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	for r := 0; r < rows-1; r++ {
		v0 := float32(r) / float32(rows-1)
		v1 := float32(r+1) / float32(rows-1)
		for c := 0; c < cols-1; c++ {
			u0 := float32(c) / float32(cols-1)
			u1 := float32(c+1) / float32(cols-1)

			// Outer face
			emitQuad(
				outer[r][c], outer[r][c+1], outer[r+1][c+1], outer[r+1][c],
				nrm[r][c], nrm[r][c+1], nrm[r+1][c+1], nrm[r+1][c],
				u0, u1, v0, v1,
			)
			// Inner face (reversed normals)
			emitQuad(
				inner[r][c], inner[r+1][c], inner[r+1][c+1], inner[r][c+1],
				PVecScale(nrm[r][c], -1), PVecScale(nrm[r+1][c], -1), PVecScale(nrm[r+1][c+1], -1), PVecScale(nrm[r][c+1], -1),
				u0, u1, v0, v1,
			)
		}
	}

	// Stitch the 4 perimeter rims so the plate is watertight.
	addRim := func(a0, a1, b0, b1, outHint [3]float64) {
		n := scenescatter.SVecCross(wVecSub(a1, a0), wVecSub(b0, a0))
		if scenescatter.CVecDot(n, n) <= 1e-18 {
			return
		}
		if scenescatter.CVecDot(n, outHint) < 0 {
			n = PVecScale(n, -1)
		}
		n = scenescatter.CVecNormalize(n)
		b.AddQuad(a0, a1, b1, b0, n)
	}
	for c := 0; c < cols-1; c++ {
		// Top rim (r = 0)
		midTop := wVecLerp(outer[0][c], outer[0][c+1], 0.5)
		nextTop := wVecLerp(outer[1][c], outer[1][c+1], 0.5)
		addRim(outer[0][c], outer[0][c+1], inner[0][c], inner[0][c+1], wVecSub(midTop, nextTop))

		// Bottom rim (r = rows-1)
		midBot := wVecLerp(outer[rows-1][c], outer[rows-1][c+1], 0.5)
		prevBot := wVecLerp(outer[rows-2][c], outer[rows-2][c+1], 0.5)
		addRim(outer[rows-1][c+1], outer[rows-1][c], inner[rows-1][c+1], inner[rows-1][c], wVecSub(midBot, prevBot))
	}
	for r := 0; r < rows-1; r++ {
		// Left rim (c = 0)
		midL := wVecLerp(outer[r][0], outer[r+1][0], 0.5)
		nextL := wVecLerp(outer[r][1], outer[r+1][1], 0.5)
		addRim(outer[r+1][0], outer[r][0], inner[r+1][0], inner[r][0], wVecSub(midL, nextL))

		// Right rim (c = cols-1)
		midR := wVecLerp(outer[r][cols-1], outer[r+1][cols-1], 0.5)
		prevR := wVecLerp(outer[r][cols-2], outer[r+1][cols-2], 0.5)
		addRim(outer[r][cols-1], outer[r+1][cols-1], inner[r][cols-1], inner[r+1][cols-1], wVecSub(midR, prevR))
	}
}

// addClothGrid emits a double-sided cloth mesh with smooth normals, [0..1] UVs,
// and per-vertex cloth-pin weights stored in COLOR_0 (R=0 pinned at shoulders, R=1 free at hem).
func (b *armorMeshBuilder) addClothGrid(pts [][][3]float64, pinWeights [][]float32) {
	rows := len(pts)
	if rows < 2 {
		return
	}
	cols := len(pts[0])
	if cols < 2 {
		return
	}

	nrm := make([][][3]float64, rows)
	for r := range rows {
		nrm[r] = make([][3]float64, cols)
		for c := range cols {
			c0, c1 := max(0, c-1), min(cols-1, c+1)
			r0, r1 := max(0, r-1), min(rows-1, r+1)
			du := wVecSub(pts[r][c1], pts[r][c0])
			dv := wVecSub(pts[r1][c], pts[r0][c])
			n := scenescatter.SVecCross(dv, du)
			if scenescatter.CVecDot(n, n) <= 1e-18 {
				n = [3]float64{0, 0, -1}
			}
			n = scenescatter.CVecNormalize(n)
			if n[2] > 0 {
				n = PVecScale(n, -1)
			}
			nrm[r][c] = n
		}
	}

	base := uint32(len(b.Pos))
	for r := range rows {
		v := float32(r) / float32(rows-1)
		for c := range cols {
			u := float32(c) / float32(cols-1)
			p := pts[r][c]
			n := nrm[r][c]
			w := pinWeights[r][c]
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			b.Uv = append(b.Uv, math3d.Vec2{X: u, Y: v})
			b.vcol = append(b.vcol, math3d.Vec4{X: w, Y: w, Z: w, W: 1})
		}
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			i00 := base + uint32(r*cols+c)
			i10 := base + uint32(r*cols+c+1)
			i11 := base + uint32((r+1)*cols+c+1)
			i01 := base + uint32((r+1)*cols+c)
			// Verify winding matches computed outward normal (-Z).
			p0 := pts[r][c]
			p1 := pts[r][c+1]
			p2 := pts[r+1][c+1]
			if scenescatter.CVecDot(scenescatter.SVecCross(wVecSub(p1, p0), wVecSub(p2, p0)), nrm[r][c]) >= 0 {
				b.Idx = append(b.Idx, i00, i10, i11, i00, i11, i01)
			} else {
				b.Idx = append(b.Idx, i00, i11, i10, i00, i01, i11)
			}
		}
	}
}

// addEllipsoidDome emits a smooth upper hemisphere (full=false) or full ellipsoid (full=true).
func (b *armorMeshBuilder) addEllipsoidDome(center [3]float64, rx, ry, rz float64, latBands, lonSegs int, full bool) {
	if latBands < 3 {
		latBands = 3
	}
	if lonSegs < 8 {
		lonSegs = 8
	}
	phiMin := 0.0
	if full {
		phiMin = -0.5 * math.Pi
	}
	phiMax := 0.5 * math.Pi

	rings := make([][][3]float64, 0, latBands+1)
	for bi := 0; bi <= latBands; bi++ {
		t := float64(bi) / float64(latBands)
		phi := phiMin + (phiMax-phiMin)*t
		// Avoid zero-radius degenerate rings at poles.
		cosP := math.Cos(phi)
		if cosP < 0.02 {
			cosP = 0.02
		}
		sinP := math.Sin(phi)
		ring := make([][3]float64, lonSegs)
		for si := range lonSegs {
			a := 2.0 * math.Pi * float64(si) / float64(lonSegs)
			ring[si] = [3]float64{
				center[0] + rx*cosP*math.Cos(a),
				center[1] + ry*sinP,
				center[2] - rz*cosP*math.Sin(a),
			}
		}
		rings = append(rings, ring)
	}
	b.AddLoftedRings(rings, !full, true, true)
}

// addRivet emits a small faceted/domed decorative stud centered at pos oriented along normal.
func (b *armorMeshBuilder) addRivet(pos, normal [3]float64, r, h float64) {
	n := scenescatter.CVecNormalize(normal)
	up := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(n, up)) > 0.9 {
		up = [3]float64{1, 0, 0}
	}
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(up, n))
	v := scenescatter.CVecNormalize(scenescatter.SVecCross(n, u))

	segs := 6
	r0 := make([][3]float64, segs)
	r1 := make([][3]float64, segs)
	for i := range segs {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		radial := PVecAdd(PVecScale(u, ca), PVecScale(v, sa))
		r0[i] = PVecAdd(pos, PVecScale(radial, r))
		r1[i] = PVecAdd(PVecAdd(pos, PVecScale(n, h*0.6)), PVecScale(radial, r*0.65))
	}
	tip := PVecAdd(pos, PVecScale(n, h))
	b.AddLoftedRings([][][3]float64{r0, r1}, true, false, false)
	b.AddRingToTip(r1, tip)
}

// BuildArmor generates a deterministic, socket-origin-aligned modular RPG armor or equipment piece
// with clean UVs, unit normals, glTF tangents, named PBR materials ("plate", "trim", "leather", "cloth"),
// and, with spec.WindColors, vertex-color cloth-pin weights on a cape (R=0 at shoulders, R=1 at hem).
func BuildArmor(spec ArmorSpec) (*sceneclothedit1.Scene, ArmorStats, error) {
	norm, err := resolveArmorSpec(spec)
	if err != nil {
		return nil, ArmorStats{}, err
	}
	if spec.WindColors && norm.piece != ArmorPieceCape {
		return nil, ArmorStats{}, fmt.Errorf("scene: wind colors are the cloth-pin weights of the %s piece, got piece %q", ArmorPieceCape, norm.piece)
	}

	rng := NewPropRNG(norm.seed)
	var plateB, trimB, leatherB, clothB armorMeshBuilder

	switch norm.piece {
	case ArmorPieceHelmet:
		buildArmorHelmet(&plateB, &trimB, &leatherB, &clothB, norm.scale, norm.ornate, rng)
	case ArmorPiecePauldron:
		buildArmorPauldron(&plateB, &trimB, &leatherB, norm.scale, norm.ornate, norm.side, rng)
	case ArmorPieceChestplate:
		buildArmorChestplate(&plateB, &trimB, &leatherB, norm.scale, norm.ornate, rng)
	case ArmorPieceGauntlet:
		buildArmorGauntlet(&plateB, &trimB, &leatherB, norm.scale, norm.ornate, norm.side, rng)
	case ArmorPieceGreaves:
		buildArmorGreaves(&plateB, &trimB, &leatherB, norm.scale, norm.ornate, norm.side, rng)
	case ArmorPieceShield:
		buildArmorShield(&plateB, &trimB, &leatherB, norm.scale, norm.ornate, norm.side, rng)
	case ArmorPieceCape:
		buildArmorCape(&trimB, &leatherB, &clothB, norm.scale, norm.ornate, rng)
	case ArmorPieceBackpack:
		buildArmorBackpack(&plateB, &trimB, &leatherB, &clothB, norm.scale, norm.ornate, rng)
	}
	if norm.socket == "socket_back" {
		// The back pieces are modeled in the wearer's frame, trailing toward -Z; socket_back faces backward, its +Z out of the wearer's back.
		for _, b := range []*armorMeshBuilder{&plateB, &trimB, &leatherB, &clothB} {
			b.turnY180()
		}
	}

	type slotSpec struct {
		name        string
		builder     *armorMeshBuilder
		mat         armorMaterialSlot
		doubleSided bool
	}
	slots := []slotSpec{
		{name: "plate", builder: &plateB, mat: norm.palette.plate},
		{name: "trim", builder: &trimB, mat: norm.palette.trim},
		{name: "leather", builder: &leatherB, mat: norm.palette.leather},
		{name: "cloth", builder: &clothB, mat: norm.palette.cloth, doubleSided: norm.piece == ArmorPieceCape},
	}

	var (
		parts           []scenemodel.Part
		matNames        = make(map[uint32]string)
		usedMats        []string
		totalVerts      int
		totalTris       int
		hasTangents     = true
		hasVertexColors = false
		bounds          = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		}
		if spec.WindColors && len(sl.builder.vcol) == len(sl.builder.Pos) {
			mesh.LinearColors = sl.builder.vcol
			hasVertexColors = true
		}
		mesh = sceneuvupright.Mesh(mesh)
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, ArmorStats{}, fmt.Errorf("scene: armor %s %s tangents: %w", norm.piece, sl.name, err)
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
			Name:        sl.name,
			BaseColor:   sl.mat.color,
			Roughness:   sl.mat.roughness,
			Metallic:    sl.mat.metallic,
			Emissive:    sl.mat.emissive,
			DoubleSided: sl.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:         mesh,
			MeshID:       nextID,
			MaterialID:   nextID,
			Material:     mat,
			VertexColors: mesh.LinearColors,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, ArmorStats{}, fmt.Errorf("scene: armor %q produced no geometry", norm.piece)
	}

	nodeName := "armor_" + strings.ReplaceAll(norm.piece, "-", "_")
	if norm.side != ArmorSideCenter {
		nodeName += "_" + norm.side
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, ArmorStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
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
	stats := ArmorStats{
		Piece:           norm.piece,
		Material:        norm.material,
		Side:            norm.side,
		Socket:          norm.socket,
		Scale:           norm.scale,
		Ornate:          norm.ornate,
		Seed:            norm.seed,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Materials:       usedMats,
		Bounds:          bounds,
		HasTangents:     hasTangents,
		HasVertexColors: hasVertexColors,
	}
	return sc, stats, nil
}

// applyArmorSide mirrors or duplicates left-canonical armor geometry for right or pair modes.
func applyArmorSide(builders []*armorMeshBuilder, side string, pairHalfSpan float64) {
	switch side {
	case ArmorSideRight:
		for _, b := range builders {
			b.mirrorX()
		}
	case ArmorSidePair:
		for _, b := range builders {
			if len(b.Pos) == 0 {
				continue
			}
			rightCopy := b.Clone()
			rightCopy.mirrorX()
			b.Translate(pairHalfSpan, 0, 0)
			rightCopy.Translate(-pairHalfSpan, 0, 0)
			b.InternalAppendFrom(rightCopy)
		}
	}
}

// buildArmorHelmet builds a socket-origin-aligned helmet (head center at 0,0,0, facing +Z)
// with dome/greathelm crown, sculpted visor, cheek guards, chin strap, and ornate crest/rivets.
func buildArmorHelmet(plate, trim, leather, cloth *armorMeshBuilder, s, ornate float64, rng *PropRNG) {
	variant := rng.Intn(3) // 0: greathelm, 1: visored armet, 2: open barbute with cheek guards
	rx := (0.112 + rng.RangeF(-0.005, 0.006)) * s
	rz := (0.124 + rng.RangeF(-0.005, 0.006)) * s
	ry := (0.126 + rng.RangeF(-0.004, 0.006)) * s
	thick := 0.009 * s

	// Main cranial dome (upper half + upper brow).
	if variant == 0 {
		// Greathelm: flat-domed cylindrical barrel helm.
		rings := [][][3]float64{
			polygonRing(-0.115*s, rx*1.04, rz*1.06, 16, 0),
			polygonRing(-0.030*s, rx*1.01, rz*1.03, 16, 0),
			polygonRing(0.065*s, rx*1.00, rz*1.01, 16, 0),
			polygonRing(0.118*s, rx*0.92, rz*0.93, 16, 0),
			polygonRing(0.140*s, rx*0.58, rz*0.58, 16, 0),
		}
		plate.AddLoftedRings(rings, false, true, true)
		// Central vertical nasal cross-bar and eye-slit brow trim on +Z face.
		trim.AddBox(-0.011*s, 0.011*s, -0.095*s, 0.112*s, rz*1.01, rz*1.09)
		trim.AddBox(-rx*0.82, rx*0.82, 0.018*s, 0.036*s, rz*0.92, rz*1.08)
	} else {
		// Domed skull cap from brow (y = 0.02*s) over crown to back of neck.
		plate.addEllipsoidDome([3]float64{0, 0.025 * s, -0.005 * s}, rx, ry, rz, 7, 18, false)
		// Rear neck guard (nape skirt) wrapping the back half (-Z).
		napeRows, napeCols := 5, 11
		nape := make([][][3]float64, napeRows)
		for r := range napeRows {
			t := float64(r) / float64(napeRows-1)
			y := 0.035*s - 0.155*s*t
			flare := 1.0 + 0.14*t
			nape[r] = make([][3]float64, napeCols)
			for c := range napeCols {
				u := float64(c) / float64(napeCols-1)
				ang := math.Pi*0.25 + math.Pi*1.5*u // spans around -Z from +X to -X
				nape[r][c] = [3]float64{
					rx * flare * math.Sin(ang),
					y,
					-rz * flare * math.Cos(ang),
				}
			}
		}
		plate.addShellGrid(nape, [3]float64{0, -0.04 * s, 0}, thick)
	}

	// Sculpted cheek guards on +X (left) and -X (right) framing the face.
	for _, sideSign := range []float64{1, -1} {
		cgRows, cgCols := 5, 5
		grid := make([][][3]float64, cgRows)
		for r := range cgRows {
			vt := float64(r) / float64(cgRows-1)
			y := 0.022*s - 0.132*s*vt
			grid[r] = make([][3]float64, cgCols)
			for c := range cgCols {
				ut := float64(c) / float64(cgCols-1)
				// Angle from side (pi/2) toward front jaw (pi/6).
				ang := (0.48 - 0.34*ut) * math.Pi
				radX := rx * (1.03 - 0.12*vt)
				radZ := rz * (1.02 - 0.08*vt)
				grid[r][c] = [3]float64{
					sideSign * radX * math.Sin(ang),
					y,
					radZ * math.Cos(ang),
				}
			}
		}
		plate.addShellGrid(grid, [3]float64{0, -0.04 * s, 0}, thick*0.9)
	}

	// Hinged/sculpted visor across the front (+Z) for variants 1 and 2 (and brow visor for 0).
	visorRows, visorCols := 5, 9
	visor := make([][][3]float64, visorRows)
	for r := range visorRows {
		vt := float64(r) / float64(visorRows-1)
		yTop := 0.042 * s
		yBot := -0.055 * s
		if variant == 2 {
			yTop = 0.055 * s
			yBot = 0.005 * s // open-face barbute brow visor
		}
		y := yTop + (yBot-yTop)*vt
		visor[r] = make([][3]float64, visorCols)
		for c := range visorCols {
			ut := float64(c)/float64(visorCols-1)*2.0 - 1.0 // -1..1
			ang := ut * 0.42 * math.Pi
			prow := (1.0 - math.Abs(ut)) * 0.032 * s * math.Sin(math.Pi*vt)
			visor[r][c] = [3]float64{
				(rx * 1.07) * math.Sin(ang),
				y,
				(rz*1.06)*math.Cos(ang) + prow,
			}
		}
	}
	plate.addShellGrid(visor, [3]float64{0, 0, 0}, thick*0.85)

	// Brow fillet trim band wrapping the helmet circumference.
	trim.AddTorus(
		[3]float64{0, 0.036 * s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		rx*1.05, (0.008+0.005*ornate)*s, 20, 6,
	)

	// Leather chin strap & padded liner collar at neck base.
	leather.AddTorus(
		[3]float64{0, -0.095 * s, 0.015 * s},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		rx*0.76, 0.010*s, 14, 6,
	)
	cloth.AddTorus(
		[3]float64{0, -0.105 * s, -0.008 * s},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		rx*0.88, 0.015*s, 16, 6,
	)

	// Ornate dorsal crest, plume, and brow/cheek rivets.
	if ornate > 0.05 {
		crestSteps := 9
		pts := make([][3]float64, crestSteps)
		sxArr := make([]float64, crestSteps)
		syArr := make([]float64, crestSteps)
		crestH := (0.025 + 0.055*ornate) * s
		for i := range crestSteps {
			t := float64(i) / float64(crestSteps-1)
			ang := -0.32*math.Pi + 0.88*math.Pi*t // front brow over crown to nape
			pts[i] = [3]float64{
				0,
				0.025*s + (ry+crestH*math.Sin(math.Pi*t))*math.Cos(ang),
				(rz + crestH*0.5*math.Sin(math.Pi*t)) * math.Sin(ang) * -1.0,
			}
			sxArr[i] = (0.008 + 0.007*ornate) * s
			syArr[i] = (0.014 + 0.024*ornate) * s * (0.4 + 0.6*math.Sin(math.Pi*t))
		}
		frames := buildCurveFrames(pts, [3]float64{1, 0, 0}, sxArr, syArr)
		trim.addCurveLoft(frames, chamferedRectProfile(0.35), true, true, false)

		// Flowing cloth crest plume for higher ornateness.
		if ornate >= 0.45 {
			for i := range crestSteps {
				t := float64(i) / float64(crestSteps-1)
				pts[i][1] += (0.020 + 0.025*ornate) * s * math.Sin(math.Pi*t)
				sxArr[i] = (0.012 + 0.008*ornate) * s
				syArr[i] = (0.018 + 0.020*ornate) * s * (0.35 + 0.65*math.Sin(math.Pi*t))
			}
			pFrames := buildCurveFrames(pts, [3]float64{1, 0, 0}, sxArr, syArr)
			cloth.addCurveLoft(pFrames, regularProfile(6, 0), true, true, true)
		}

		// Brow rivets.
		rivetCount := 4 + int(math.Round(4*ornate))
		for i := range rivetCount {
			u := float64(i)/float64(rivetCount-1)*2.0 - 1.0
			ang := u * 0.48 * math.Pi
			pos := [3]float64{rx * 1.07 * math.Sin(ang), 0.036 * s, rz * 1.07 * math.Cos(ang)}
			nrm := [3]float64{math.Sin(ang), 0.1, math.Cos(ang)}
			trim.addRivet(pos, nrm, 0.006*s, 0.007*s)
		}
	}
}

// buildArmorPauldron builds a layered overlapping shoulder armor assembly with upper cop,
// articulated lames, raised trim, leather strap, and optional ornate haute-piece & rivets.
// Built canonically on the left side (+X), then mirrored/paired according to side.
func buildArmorPauldron(plate, trim, leather *armorMeshBuilder, s, ornate float64, side string, rng *PropRNG) {
	thick := 0.010 * s
	lameCount := 3
	if rng.Intn(2) == 1 {
		lameCount = 4
	}
	baseR := (0.115 + rng.RangeF(-0.005, 0.006)) * s

	// Upper main shoulder cop dome arching over (+X, +Y).
	copRows, copCols := 6, 11
	cop := make([][][3]float64, copRows)
	for r := range copRows {
		vt := float64(r) / float64(copRows-1)
		elev := 0.48*math.Pi - 0.56*math.Pi*vt // from top near neck down over deltoid
		cop[r] = make([][3]float64, copCols)
		for c := range copCols {
			ut := float64(c)/float64(copCols-1)*2.0 - 1.0 // -1 (-Z back) to +1 (+Z front)
			az := ut * 0.52 * math.Pi
			rad := baseR * (1.02 + 0.08*vt)
			cop[r][c] = [3]float64{
				0.025*s + rad*math.Cos(elev)*math.Cos(az),
				0.020*s + rad*math.Sin(elev),
				rad * math.Cos(elev) * math.Sin(az) * 1.08,
			}
		}
	}
	plate.addShellGrid(cop, [3]float64{-0.04 * s, -0.04 * s, 0}, thick)

	// Overlapping articulated lames cascading downward along -Y on the outer (+X) arm.
	for li := range lameCount {
		lf := float64(li)
		yTop := -0.012*s - lf*0.042*s
		yBot := yTop - 0.052*s
		radX := baseR * (1.06 - lf*0.055)
		radZ := baseR * (1.04 - lf*0.050)
		lRows, lCols := 4, 9
		lame := make([][][3]float64, lRows)
		for r := range lRows {
			vt := float64(r) / float64(lRows-1)
			y := yTop + (yBot-yTop)*vt
			flare := 1.0 + 0.06*vt
			lame[r] = make([][3]float64, lCols)
			for c := range lCols {
				ut := float64(c)/float64(lCols-1)*2.0 - 1.0
				az := ut * (0.46 - lf*0.03) * math.Pi
				lame[r][c] = [3]float64{
					0.022*s + radX*flare*math.Cos(az),
					y,
					radZ * flare * math.Sin(az),
				}
			}
		}
		plate.addShellGrid(lame, [3]float64{-0.03 * s, 0.5 * (yTop + yBot), 0}, thick*0.85)

		// Trim lip on the lowest lame and ornate rivets along each overlap.
		if li == lameCount-1 || ornate >= 0.3 {
			for ri := -2; ri <= 2; ri++ {
				az := float64(ri) * 0.17 * math.Pi
				pos := [3]float64{
					0.022*s + (radX*1.05+thick*0.3)*math.Cos(az),
					yTop - 0.014*s,
					(radZ*1.05 + thick*0.3) * math.Sin(az),
				}
				trim.addRivet(pos, [3]float64{math.Cos(az), 0.1, math.Sin(az)}, (0.005+0.003*ornate)*s, 0.006*s)
			}
		}
	}

	// Raised collar trim ridge along the inner neck edge of the cop.
	collarPts := make([][3]float64, 9)
	sxArr := make([]float64, 9)
	syArr := make([]float64, 9)
	for i := range 9 {
		ut := float64(i)/8.0*2.0 - 1.0
		az := ut * 0.48 * math.Pi
		collarPts[i] = [3]float64{
			0.020*s + baseR*0.36*math.Cos(az),
			0.020*s + baseR*1.04,
			baseR * 0.72 * math.Sin(az),
		}
		sxArr[i] = (0.008 + 0.008*ornate) * s
		syArr[i] = (0.010 + 0.018*ornate) * s
	}
	cFrames := buildCurveFrames(collarPts, [3]float64{1, 0, 0}, sxArr, syArr)
	trim.addCurveLoft(cFrames, chamferedRectProfile(0.3), true, true, false)

	// Ornate central dorsal ridge / shoulder fin on top of the cop.
	if ornate > 0.2 {
		ridgePts := make([][3]float64, 7)
		rsx := make([]float64, 7)
		rsy := make([]float64, 7)
		for i := range 7 {
			t := float64(i) / 6.0
			elev := 0.45*math.Pi - 0.55*math.Pi*t
			ridgePts[i] = [3]float64{
				0.025*s + (baseR*1.06+0.016*ornate*s)*math.Cos(elev),
				0.020*s + (baseR*1.06+0.016*ornate*s)*math.Sin(elev),
				0,
			}
			rsx[i] = (0.007 + 0.005*ornate) * s
			rsy[i] = (0.010 + 0.016*ornate) * s * (0.4 + 0.6*math.Sin(math.Pi*t))
		}
		rFrames := buildCurveFrames(ridgePts, [3]float64{0, 0, 1}, rsx, rsy)
		trim.addCurveLoft(rFrames, chamferedRectProfile(0.35), true, true, false)
	}

	// Leather underarm mounting strap + buckle.
	leather.AddTorus(
		[3]float64{0.015 * s, -0.055 * s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		baseR*0.74, 0.011*s, 14, 6,
	)
	trim.AddBox(0.015*s+baseR*0.66, 0.015*s+baseR*0.86, -0.072*s, -0.038*s, 0.020*s, 0.056*s)

	applyArmorSide([]*armorMeshBuilder{plate, trim, leather}, side, 0.21*s)
}

// buildArmorChestplate builds a sculpted front/back cuirass with waist fauld lames,
// shoulder & side buckle straps, collar/armhole trim, and optional ornate chest medallion.
func buildArmorChestplate(plate, trim, leather *armorMeshBuilder, s, ornate float64, rng *PropRNG) {
	thick := 0.012 * s
	chestW := (0.195 + rng.RangeF(-0.008, 0.010)) * s
	waistW := chestW * 0.78
	chestD := (0.135 + rng.RangeF(-0.006, 0.008)) * s
	yTop := 0.20 * s
	yBot := -0.22 * s

	// Front breastplate (+Z) and rear backplate (-Z).
	for _, zSign := range []float64{1, -1} {
		rows, cols := 9, 11
		grid := make([][][3]float64, rows)
		for r := range rows {
			vt := float64(r) / float64(rows-1) // 0=top collar, 1=bottom waist
			y := yTop + (yBot-yTop)*vt
			// Athletic taper from chest to waist, slight flare at bottom lip.
			w := chestW*(1.0-vt) + waistW*vt + 0.012*s*math.Sin(math.Pi*vt)
			// Sculpted pectoral swell on front (+Z), shoulder-blade contour on back (-Z).
			depth := chestD * (0.86 + 0.22*math.Sin(math.Pi*(1.0-vt*0.75)))
			if zSign < 0 {
				depth *= 0.90
			}
			grid[r] = make([][3]float64, cols)
			for c := range cols {
				ut := float64(c)/float64(cols-1)*2.0 - 1.0 // -1..+1
				ang := ut * 0.46 * math.Pi
				// Subtle neck scoop at top center.
				yAdj := y
				if r == 0 {
					yAdj -= 0.032 * s * math.Cos(ut*0.5*math.Pi)
				}
				// Central keel ridge on breastplate.
				keel := 0.0
				if zSign > 0 {
					keel = (1.0 - math.Abs(ut)) * (0.018 + 0.010*ornate) * s * math.Sin(math.Pi*vt)
				}
				grid[r][c] = [3]float64{
					w * math.Sin(ang),
					yAdj,
					zSign * (depth*math.Cos(ang) + keel),
				}
			}
		}
		plate.addShellGrid(grid, [3]float64{0, 0, 0}, thick)
	}

	// 3 overlapping waist fauld lames cascading below the cuirass waist.
	for fi := range 3 {
		ff := float64(fi)
		fyTop := yBot + 0.012*s - ff*0.046*s
		fyBot := fyTop - 0.054*s
		fRows, fCols := 4, 15
		fauld := make([][][3]float64, fRows)
		for r := range fRows {
			vt := float64(r) / float64(fRows-1)
			y := fyTop + (fyBot-fyTop)*vt
			flare := 1.02 + ff*0.045 + vt*0.035
			fauld[r] = make([][3]float64, fCols)
			for c := range fCols {
				ut := float64(c)/float64(fCols-1)*2.0 - 1.0
				ang := ut * 0.68 * math.Pi // wraps front and hips
				fauld[r][c] = [3]float64{
					waistW * flare * math.Sin(ang),
					y,
					chestD * 0.88 * flare * math.Cos(ang),
				}
			}
		}
		plate.addShellGrid(fauld, [3]float64{0, 0.5 * (fyTop + fyBot), 0}, thick*0.8)
	}

	// Gorget collar rim trim around neck opening.
	trim.AddTorus(
		[3]float64{0, yTop - 0.008*s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		0.102*s, (0.011+0.005*ornate)*s, 20, 6,
	)

	// Shoulder leather straps arching over +Y from front to back + buckles.
	for _, xSign := range []float64{-1, 1} {
		strapPts := make([][3]float64, 7)
		ssx := make([]float64, 7)
		ssy := make([]float64, 7)
		for i := range 7 {
			t := float64(i) / 6.0
			ang := -0.45*math.Pi + 0.90*math.Pi*t
			strapPts[i] = [3]float64{
				xSign * 0.125 * s,
				yTop - 0.025*s + 0.055*s*math.Cos(ang),
				0.105 * s * math.Sin(ang),
			}
			ssx[i] = 0.024 * s
			ssy[i] = 0.007 * s
		}
		sFrames := buildCurveFrames(strapPts, [3]float64{1, 0, 0}, ssx, ssy)
		leather.addCurveLoft(sFrames, chamferedRectProfile(0.25), true, true, false)

		// Front strap buckle.
		trim.AddBox(xSign*0.125*s-0.022*s, xSign*0.125*s+0.022*s, yTop-0.055*s, yTop-0.015*s, 0.095*s, 0.125*s)

		// Two side waist leather straps connecting front & back plates.
		for _, sy := range []float64{-0.06 * s, -0.15 * s} {
			leather.AddBox(xSign*(waistW*0.92)-0.012*s, xSign*(waistW*0.92)+0.012*s, sy-0.016*s, sy+0.016*s, -0.075*s, 0.075*s)
			trim.AddBox(xSign*(waistW*0.97)-0.010*s, xSign*(waistW*0.97)+0.010*s, sy-0.020*s, sy+0.020*s, -0.016*s, 0.016*s)
		}
	}

	// Ornate front chest emblem/trim & fauld rivets.
	if ornate > 0.05 {
		emblemR := (0.032 + 0.028*ornate) * s
		trim.addEllipsoidDome([3]float64{0, 0.045 * s, chestD * 1.07}, emblemR, emblemR*1.15, 0.016*s, 4, 10, true)
		// Decorative chevron trim bars flanking the chest center.
		for _, xSign := range []float64{-1, 1} {
			ax := scenescatter.CVecNormalize([3]float64{xSign * 0.9, 0.42, -0.25})
			az := [3]float64{0, 0, 1}
			ay := scenescatter.CVecNormalize(scenescatter.SVecCross(az, ax))
			trim.AddOrientedBox(
				[3]float64{xSign * 0.085 * s, 0.075 * s, chestD * 0.98},
				ax, ay, az,
				(0.08+0.06*ornate)*s, (0.012+0.008*ornate)*s, 0.014*s,
			)
		}
		// Waist rivets along bottom of cuirass.
		for i := -3; i <= 3; i++ {
			ang := float64(i) * 0.13 * math.Pi
			pos := [3]float64{waistW * 1.01 * math.Sin(ang), yBot + 0.018*s, chestD * 0.90 * math.Cos(ang)}
			trim.addRivet(pos, [3]float64{math.Sin(ang), 0, math.Cos(ang)}, 0.006*s, 0.007*s)
		}
	}
}

// buildArmorGauntlet builds a forearm vambrace, flared wrist cuff, articulated hand/knuckle guard,
// thumb plate, leather straps, and ornate studs. Canonical side is left (+X outer ulna bias).
func buildArmorGauntlet(plate, trim, leather *armorMeshBuilder, s, ornate float64, side string, rng *PropRNG) {
	thick := 0.008 * s
	rWrist := (0.046 + rng.RangeF(-0.002, 0.003)) * s
	rElbow := (0.064 + rng.RangeF(-0.003, 0.004)) * s

	// Tapered forearm vambrace shell wrapping from wrist (y = 0) up toward elbow (y = 0.23*s).
	vRows, vCols := 7, 13
	vambrace := make([][][3]float64, vRows)
	for r := range vRows {
		vt := float64(r) / float64(vRows-1)
		y := 0.23 * s * vt
		radX := rWrist + (rElbow-rWrist)*vt
		radZ := radX * 0.92
		vambrace[r] = make([][3]float64, vCols)
		for c := range vCols {
			ut := float64(c) / float64(vCols-1)
			ang := -0.78*math.Pi + 1.56*math.Pi*ut // wraps outer/top/bottom forearm, leaving inner lacing gap
			// Subtle asymmetric ulna crest bias on +X (outer left side).
			ridge := 0.0
			if math.Cos(ang) > 0.5 {
				ridge = (math.Cos(ang) - 0.5) * 0.016 * s
			}
			vambrace[r][c] = [3]float64{
				(radX + ridge) * math.Cos(ang),
				y,
				radZ * math.Sin(ang),
			}
		}
	}
	plate.addShellGrid(vambrace, [3]float64{0, 0.115 * s, 0}, thick)

	// Flared wrist cuff collar around y = 0.
	cuffRings := [][][3]float64{
		polygonRing(-0.016*s, rWrist*1.12, rWrist*1.04, 14, 0),
		polygonRing(0.006*s, rWrist*1.04, rWrist*0.98, 14, 0),
		polygonRing(0.028*s, rWrist*1.14, rWrist*1.06, 14, 0),
	}
	plate.AddLoftedRings(cuffRings, false, false, true)
	trim.AddTorus(
		[3]float64{0, 0.026 * s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		rWrist*1.15, (0.006+0.003*ornate)*s, 16, 6,
	)

	// Sculpted back-of-hand plate + knuckle guard extending from wrist (y = 0) down to y = -0.105*s.
	hRows, hCols := 5, 7
	hand := make([][][3]float64, hRows)
	for r := range hRows {
		vt := float64(r) / float64(hRows-1)
		y := -0.010*s - 0.095*s*vt
		hand[r] = make([][3]float64, hCols)
		for c := range hCols {
			ut := float64(c)/float64(hCols-1)*2.0 - 1.0
			ang := ut * 0.44 * math.Pi
			knuckleBump := 0.0
			if r >= 3 {
				knuckleBump = 0.010 * s
			}
			hand[r][c] = [3]float64{
				(rWrist*1.12 + knuckleBump) * math.Cos(ang),
				y,
				(rWrist * 1.06) * math.Sin(ang),
			}
		}
	}
	plate.addShellGrid(hand, [3]float64{-0.02 * s, -0.055 * s, 0}, thick*0.85)

	// Raised knuckle guard bar + 4 knuckle studs across the back of the hand.
	trim.AddBox(rWrist*0.92, rWrist*1.30, -0.096*s, -0.072*s, -rWrist*0.92, rWrist*0.92)
	if ornate > 0.05 {
		for ki := range 4 {
			kz := (-0.68 + 0.45*float64(ki)) * rWrist
			trim.addRivet([3]float64{rWrist * 1.28, -0.084 * s, kz}, [3]float64{1, 0, 0}, (0.007+0.003*ornate)*s, (0.009+0.006*ornate)*s)
		}
	}

	// Asymmetric thumb guard plate on the inner front side (-X, +Z).
	plate.AddOrientedBox(
		[3]float64{-rWrist * 0.45, -0.055 * s, rWrist * 0.92},
		[3]float64{0.85, -0.35, 0.39},
		[3]float64{0.35, 0.93, 0.08},
		[3]float64{-0.39, 0.07, 0.92},
		0.042*s, 0.058*s, 0.018*s,
	)

	// Leather inner glove liner & two forearm fastening straps.
	leather.AddCylinder(0, 0, -0.085*s, 0.215*s, rWrist*0.86, 12)
	for _, sy := range []float64{0.085 * s, 0.165 * s} {
		rStrap := rWrist + (rElbow-rWrist)*(sy/(0.23*s))
		leather.AddTorus(
			[3]float64{0, sy, 0},
			[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
			rStrap*1.04, 0.008*s, 14, 6,
		)
		trim.AddBox(-rStrap*1.12, -rStrap*0.92, sy-0.012*s, sy+0.012*s, -0.014*s, 0.014*s)
	}

	// Ornate upper elbow cuff trim.
	if ornate > 0.1 {
		trim.AddTorus(
			[3]float64{0, 0.225 * s, 0},
			[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
			rElbow*1.03, (0.006+0.004*ornate)*s, 16, 6,
		)
	}

	applyArmorSide([]*armorMeshBuilder{plate, trim, leather}, side, 0.16*s)
}

// buildArmorGreaves builds an anatomically contoured shin armor plate, domed poleyn knee cop
// with outer side-wing, rear calf straps, and ornate trim/rivets. Canonical side is left (+X outer wing).
func buildArmorGreaves(plate, trim, leather *armorMeshBuilder, s, ornate float64, side string, rng *PropRNG) {
	thick := 0.009 * s
	rAnkle := (0.056 + rng.RangeF(-0.002, 0.003)) * s
	rCalf := (0.076 + rng.RangeF(-0.003, 0.004)) * s

	// Sculpted shin guard plate from ankle (y = -0.20*s) to below knee (y = +0.16*s).
	sRows, sCols := 9, 11
	shin := make([][][3]float64, sRows)
	for r := range sRows {
		vt := float64(r) / float64(sRows-1)
		y := -0.20*s + 0.36*s*vt
		// Anatomical calf swell peaking around vt = 0.68.
		rad := rAnkle + (rCalf-rAnkle)*math.Sin(math.Pi*0.72*vt)
		shin[r] = make([][3]float64, sCols)
		for c := range sCols {
			ut := float64(c)/float64(sCols-1)*2.0 - 1.0
			ang := ut * 0.62 * math.Pi // wraps front (+Z) and both sides
			// Sharp central tibial ridge along +Z.
			keel := (1.0 - math.Abs(ut)) * 0.015 * s
			shin[r][c] = [3]float64{
				rad * math.Sin(ang),
				y,
				rad*math.Cos(ang) + keel,
			}
		}
	}
	plate.addShellGrid(shin, [3]float64{0, -0.02 * s, 0}, thick)

	// Domed poleyn knee cop centered at y = +0.195*s, z = +rCalf*0.72.
	kneeY := 0.195 * s
	kneeZ := rCalf * 0.62
	plate.addEllipsoidDome([3]float64{0, kneeY, kneeZ}, 0.068*s, 0.064*s, 0.056*s, 6, 14, true)

	// Asymmetric outer knee side-wing fan on +X (left leg exterior).
	wRows, wCols := 4, 5
	wing := make([][][3]float64, wRows)
	for r := range wRows {
		vt := float64(r)/float64(wRows-1)*2.0 - 1.0
		wing[r] = make([][3]float64, wCols)
		for c := range wCols {
			ut := float64(c) / float64(wCols-1)
			wing[r][c] = [3]float64{
				rCalf*0.75 + 0.045*s*ut,
				kneeY + vt*(0.042+0.018*ut)*s,
				kneeZ*0.65 - 0.055*s*ut,
			}
		}
	}
	plate.addShellGrid(wing, [3]float64{0, kneeY, 0}, thick*0.8)

	// Poleyn trim rib and ankle/knee rim bands.
	trim.AddBox(-0.010*s, 0.010*s, kneeY-0.062*s, kneeY+0.062*s, kneeZ+0.042*s, kneeZ+0.062*s)
	trim.AddTorus(
		[3]float64{0, -0.195 * s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		rAnkle*1.04, (0.006+0.003*ornate)*s, 14, 6,
	)

	// Two rear calf leather straps + outer buckles.
	for _, sy := range []float64{-0.09 * s, 0.07 * s} {
		rStrap := rAnkle + (rCalf-rAnkle)*0.75
		leather.AddTorus(
			[3]float64{0, sy, 0},
			[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
			rStrap*1.01, 0.009*s, 14, 6,
		)
		trim.AddBox(rStrap*0.92, rStrap*1.12, sy-0.014*s, sy+0.014*s, -0.018*s, 0.018*s)
	}

	// Ornate front shin keel trim & knee wing rivets.
	if ornate > 0.05 {
		trim.AddBox(-0.008*s, 0.008*s, -0.18*s, 0.14*s, rCalf*0.92, rCalf*1.14)
		for i := range 3 {
			yRiv := -0.12*s + float64(i)*0.11*s
			trim.addRivet([3]float64{rCalf * 0.72, yRiv, rCalf * 0.72}, [3]float64{0.7, 0, 0.7}, 0.005*s, 0.006*s)
			trim.addRivet([3]float64{-rCalf * 0.72, yRiv, rCalf * 0.72}, [3]float64{-0.7, 0, 0.7}, 0.005*s, 0.006*s)
		}
	}

	applyArmorSide([]*armorMeshBuilder{plate, trim, leather}, side, 0.13*s)
}

// buildArmorShield builds a heater, kite, round-buckler, or tower shield (selected by seed)
// with curved body, perimeter rim trim, central domed boss, and rear arm grip at origin (0,0,0).
func buildArmorShield(plate, trim, leather *armorMeshBuilder, s, ornate float64, side string, rng *PropRNG) {
	style := rng.Intn(4) // 0: heater, 1: kite, 2: round-buckler, 3: tower
	thick := 0.022 * s
	frontZ := 0.065 * s // shield sits in front of the grip at z = 0

	var halfW, yTop, yBot, curveDepth float64
	switch style {
	case 0: // Heater
		halfW, yTop, yBot, curveDepth = 0.25*s, 0.30*s, -0.34*s, 0.055*s
	case 1: // Kite
		halfW, yTop, yBot, curveDepth = 0.23*s, 0.34*s, -0.48*s, 0.050*s
	case 2: // Round buckler
		halfW, yTop, yBot, curveDepth = 0.26*s, 0.26*s, -0.26*s, 0.045*s
	default: // Tower shield
		halfW, yTop, yBot, curveDepth = 0.27*s, 0.44*s, -0.46*s, 0.085*s
	}

	// Width profile w(vt) where vt=0 is top and vt=1 is bottom.
	widthAt := func(vt float64) float64 {
		switch style {
		case 0: // Heater: flat top, curves to a point at bottom
			if vt < 0.35 {
				return halfW
			}
			u := (vt - 0.35) / 0.65
			return halfW * math.Max(0.06, math.Cos(u*0.48*math.Pi))
		case 1: // Kite: rounded top, long taper to point
			if vt < 0.25 {
				u := 1.0 - vt/0.25
				return halfW * math.Sqrt(math.Max(0.04, 1.0-u*u*0.85))
			}
			u := (vt - 0.25) / 0.75
			return halfW * math.Max(0.05, 1.0-u*0.94)
		case 2: // Round buckler
			u := vt*2.0 - 1.0
			return halfW * math.Sqrt(math.Max(0.02, 1.0-u*u))
		default: // Tower: nearly rectangular with subtle chamfer
			if vt < 0.06 || vt > 0.94 {
				return halfW * 0.92
			}
			return halfW
		}
	}

	rows, cols := 11, 9
	grid := make([][][3]float64, rows)
	for r := range rows {
		vt := float64(r) / float64(rows-1)
		y := yTop + (yBot-yTop)*vt
		w := widthAt(vt)
		grid[r] = make([][3]float64, cols)
		for c := range cols {
			ut := float64(c)/float64(cols-1)*2.0 - 1.0
			x := ut * w
			// Convex horizontal curvature toward +Z.
			z := frontZ + curveDepth*(1.0-ut*ut)
			grid[r][c] = [3]float64{x, y, z}
		}
	}
	plate.addShellGrid(grid, [3]float64{0, 0, frontZ - 0.35*s}, thick)

	// Perimeter rim trim tracing the outer silhouette.
	var rimPts [][3]float64
	// Top edge (left to right)
	for c := 0; c < cols; c++ {
		rimPts = append(rimPts, grid[0][c])
	}
	// Right edge (top to bottom)
	for r := 1; r < rows; r++ {
		rimPts = append(rimPts, grid[r][cols-1])
	}
	// Bottom edge (right to left)
	for c := cols - 2; c >= 0; c-- {
		rimPts = append(rimPts, grid[rows-1][c])
	}
	// Left edge (bottom to top)
	for r := rows - 2; r >= 0; r-- {
		rimPts = append(rimPts, grid[r][0])
	}
	rimR := (0.013 + 0.007*ornate) * s
	rsx := make([]float64, len(rimPts))
	rsy := make([]float64, len(rimPts))
	for i := range rimPts {
		rsx[i] = rimR
		rsy[i] = rimR * 1.15
	}
	rFrames := buildCurveFrames(rimPts, [3]float64{0, 0, 1}, rsx, rsy)
	trim.addCurveLoft(rFrames, regularProfile(6, 0), false, false, false)

	// Central domed metal boss on the front face (+Z).
	bossY := 0.04 * s
	if style == 2 {
		bossY = 0
	}
	bossR := (0.068 + 0.022*ornate) * s
	bossZ := frontZ + curveDepth
	trim.addEllipsoidDome([3]float64{0, bossY, bossZ}, bossR, bossR, (0.042+0.018*ornate)*s, 5, 14, true)

	// Ornate heraldic cross/chevron bars and rim rivets.
	if ornate > 0.1 {
		trim.AddBox(-0.014*s, 0.014*s, yBot*0.72, yTop*0.78, bossZ-0.012*s, bossZ+0.012*s)
		trim.AddBox(-halfW*0.65, halfW*0.65, bossY-0.014*s, bossY+0.014*s, bossZ-0.014*s, bossZ+0.010*s)
		for i := 0; i < len(rimPts); i += 4 {
			p := rimPts[i]
			trim.addRivet([3]float64{p[0], p[1], p[2] + rimR*0.6}, [3]float64{0, 0, 1}, 0.007*s, 0.008*s)
		}
	}

	// Rear arm grip centered at (0, 0, 0) + asymmetric forearm strap on +X (left hand canonical).
	leather.addWrappedGrip(-0.075*s, 0.075*s, 0.018*s, 0.018*s, 5, 10)
	// Upper and lower steel mounting brackets joining grip at Z=0 to shield back at frontZ-thick.
	plate.AddBox(-0.016*s, 0.016*s, 0.065*s, 0.095*s, -0.010*s, frontZ-thick*0.4)
	plate.AddBox(-0.016*s, 0.016*s, -0.095*s, -0.065*s, -0.010*s, frontZ-thick*0.4)
	// Forearm enarmes strap offset to +X for left arm.
	leather.AddBox(0.085*s, 0.135*s, -0.042*s, 0.042*s, -0.025*s, frontZ-thick*0.4)
	trim.AddBox(0.095*s, 0.125*s, -0.022*s, 0.022*s, -0.032*s, -0.014*s)

	if side == ArmorSideRight {
		applyArmorSide([]*armorMeshBuilder{plate, trim, leather}, ArmorSideRight, 0)
	}
}

// buildArmorCape builds a draped shoulder clasp assembly and a multi-segment flowing cape mesh
// with per-vertex cloth-pin weights in COLOR_0 (R=0 at shoulders, R=1 at hem).
func buildArmorCape(trim, leather, cloth *armorMeshBuilder, s, ornate float64, rng *PropRNG) {
	rows := 14
	cols := 13
	topHalfW := (0.23 + rng.RangeF(-0.01, 0.01)) * s
	hemHalfW := (0.42 + rng.RangeF(-0.02, 0.03)) * s
	length := (1.02 + rng.RangeF(-0.04, 0.06)) * s
	foldFreq := 3.0 + float64(rng.Intn(3))
	foldPhase := rng.RangeF(0, math.Pi)

	pts := make([][][3]float64, rows)
	weights := make([][]float32, rows)
	for r := range rows {
		vt := float64(r) / float64(rows-1) // 0 = shoulder pin, 1 = bottom hem
		w := float32(vt)                   // exact R=0 at shoulders, R=1 at hem
		y := -length * vt
		halfW := topHalfW + (hemHalfW-topHalfW)*math.Pow(vt, 0.85)
		// Gentle drape sweep backward along -Z plus natural billow folds increasing toward hem.
		baseZ := -0.025*s - 0.22*s*math.Pow(vt, 1.35)
		foldAmp := (0.018 + 0.018*vt) * s * vt

		pts[r] = make([][3]float64, cols)
		weights[r] = make([]float32, cols)
		for c := range cols {
			ut := float64(c)/float64(cols-1)*2.0 - 1.0 // -1..+1
			x := ut * halfW
			// Shoulder wrap curvature at top, flattening into undulating folds near hem.
			shoulderWrap := 0.065 * s * (1.0 - vt) * (ut * ut)
			fold := foldAmp * math.Sin(ut*foldFreq*math.Pi+foldPhase)
			z := baseZ + shoulderWrap + fold
			pts[r][c] = [3]float64{x, y, z}
			weights[r][c] = w
		}
	}
	cloth.addClothGrid(pts, weights)

	// Draped leather mantle yoke over the shoulders at Y ≈ 0.
	yokePts := make([][3]float64, 9)
	ysx := make([]float64, 9)
	ysy := make([]float64, 9)
	for i := range 9 {
		ut := float64(i)/8.0*2.0 - 1.0
		yokePts[i] = [3]float64{
			ut * topHalfW * 1.04,
			0.008 * s * (1.0 - ut*ut),
			-0.025*s + 0.070*s*ut*ut,
		}
		ysx[i] = 0.022 * s
		ysy[i] = 0.014 * s
	}
	yFrames := buildCurveFrames(yokePts, [3]float64{0, 1, 0}, ysx, ysy)
	leather.addCurveLoft(yFrames, chamferedRectProfile(0.3), true, true, true)

	// Twin shoulder clasp brooches + front collar chain.
	broochR := (0.026 + 0.014*ornate) * s
	for _, xSign := range []float64{-1, 1} {
		trim.addEllipsoidDome([3]float64{xSign * topHalfW * 0.88, 0.005 * s, 0.045 * s}, broochR, broochR, 0.014*s, 4, 10, true)
	}

	// Ornate chest clasp chain sagging gently between the two brooches.
	if ornate > 0.05 {
		chainSteps := 9
		chainPts := make([][3]float64, chainSteps)
		csx := make([]float64, chainSteps)
		csy := make([]float64, chainSteps)
		for i := range chainSteps {
			ut := float64(i)/float64(chainSteps-1)*2.0 - 1.0
			sag := (1.0 - ut*ut) * (0.045 + 0.025*ornate) * s
			chainPts[i] = [3]float64{
				ut * topHalfW * 0.86,
				0.005*s - sag,
				0.045*s + (1.0-ut*ut)*0.035*s,
			}
			csx[i] = (0.006 + 0.004*ornate) * s
			csy[i] = (0.006 + 0.004*ornate) * s
		}
		cFrames := buildCurveFrames(chainPts, [3]float64{0, 1, 0}, csx, csy)
		trim.addCurveLoft(cFrames, regularProfile(6, 0), true, true, false)
	}
}

// buildArmorBackpack builds an adventurer's backpack at the wearer's back, (0,0,0), extending toward -Z before BuildArmor turns it for socket_back,
// with main leather body, top flap, strapped bedroll, side & rear pouches, buckles, and harness straps.
func buildArmorBackpack(plate, trim, leather, cloth *armorMeshBuilder, s, ornate float64, rng *PropRNG) {
	packW := (0.31 + rng.RangeF(-0.015, 0.02)) * s
	packH := (0.42 + rng.RangeF(-0.015, 0.02)) * s
	packD := (0.19 + rng.RangeF(-0.01, 0.015)) * s
	halfW := packW * 0.5
	yBot := -packH * 0.52
	yTop := packH * 0.48

	// Main pack body lofted vertically with soft chamfered rectangular profile, extending into -Z.
	bodySteps := 6
	bodyRings := make([][][3]float64, bodySteps)
	prof := chamferedRectProfile(0.22)
	for i := range bodySteps {
		t := float64(i) / float64(bodySteps-1)
		y := yBot + packH*t
		bulge := 1.0 + 0.08*math.Sin(math.Pi*t)
		ring := make([][3]float64, len(prof))
		for pi, pt := range prof {
			ring[pi] = [3]float64{
				pt[0] * halfW * bulge,
				y,
				-0.025*s - packD*0.5 + pt[1]*packD*0.5*bulge,
			}
		}
		bodyRings[i] = ring
	}
	leather.AddLoftedRings(bodyRings, true, true, true)

	// Overhanging top closure flap.
	leather.AddBox(-halfW*1.04, halfW*1.04, yTop-0.065*s, yTop+0.028*s, -0.025*s-packD*1.08, -0.020*s)

	// Rolled cloth bedroll strapped across the top of the pack.
	rollR := (0.064 + rng.RangeF(-0.004, 0.005)) * s
	rollHalfL := halfW * 1.18
	rollY := yTop + rollR*0.92
	rollZ := -0.025*s - packD*0.52
	rollPts := [][3]float64{
		{-rollHalfL, rollY, rollZ},
		{0, rollY, rollZ},
		{rollHalfL, rollY, rollZ},
	}
	rFrames := buildCurveFrames(rollPts, [3]float64{0, 1, 0}, []float64{rollR, rollR * 1.04, rollR}, []float64{rollR, rollR * 1.04, rollR})
	cloth.addCurveLoft(rFrames, regularProfile(14, 0), true, true, true)

	// Twin bedroll cinch straps + front vertical flap straps & metallic buckles.
	for _, xSign := range []float64{-1, 1} {
		sx := xSign * halfW * 0.56
		// Bedroll cinch ring.
		leather.AddTorus(
			[3]float64{sx, rollY, rollZ},
			[3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0},
			rollR*1.05, 0.011*s, 14, 6,
		)
		// Rear vertical strap down the back (-Z) of the pack.
		leather.AddBox(sx-0.016*s, sx+0.016*s, yBot+0.05*s, yTop+0.02*s, -0.025*s-packD*1.12, -0.025*s-packD*1.02)
		// Metallic buckle on the rear strap.
		trim.AddBox(sx-0.022*s, sx+0.022*s, yTop-0.095*s, yTop-0.055*s, -0.025*s-packD*1.16, -0.025*s-packD*1.06)
	}

	// Side pouches (+X and -X) and rear lower utility pouch (-Z).
	for _, xSign := range []float64{-1, 1} {
		px0, px1 := halfW*0.96, halfW*0.96+0.068*s
		if xSign < 0 {
			px0, px1 = -halfW*0.96-0.068*s, -halfW*0.96
		}
		leather.AddBox(px0, px1, yBot+0.04*s, yBot+0.19*s, -0.025*s-packD*0.82, -0.025*s-packD*0.18)
		trim.AddBox(px0-0.004*s, px1+0.004*s, yBot+0.14*s, yBot+0.165*s, -0.025*s-packD*0.58, -0.025*s-packD*0.42)
	}
	leather.AddBox(-halfW*0.64, halfW*0.64, yBot+0.03*s, yBot+0.17*s, -0.025*s-packD*1.36, -0.025*s-packD*1.00)
	trim.AddBox(-0.024*s, 0.024*s, yBot+0.12*s, yBot+0.15*s, -0.025*s-packD*1.40, -0.025*s-packD*1.32)

	// Shoulder harness straps looping forward around Z = 0 to hug the character's shoulders.
	for _, xSign := range []float64{-1, 1} {
		hPts := make([][3]float64, 9)
		hsx := make([]float64, 9)
		hsy := make([]float64, 9)
		for i := range 9 {
			t := float64(i) / 8.0
			ang := math.Pi * t
			hPts[i] = [3]float64{
				xSign * halfW * 0.66,
				yTop - 0.04*s - (packH-0.10*s)*t,
				-0.022*s + 0.075*s*math.Sin(ang),
			}
			hsx[i] = 0.024 * s
			hsy[i] = 0.008 * s
		}
		hFrames := buildCurveFrames(hPts, [3]float64{1, 0, 0}, hsx, hsy)
		leather.addCurveLoft(hFrames, chamferedRectProfile(0.25), true, true, false)
	}

	// Reinforced metallic frame corners & ornate rivets.
	if ornate > 0.05 {
		cLen := (0.045 + 0.025*ornate) * s
		for _, xSign := range []float64{-1, 1} {
			cx0, cx1 := halfW-cLen, halfW+0.010*s
			if xSign < 0 {
				cx0, cx1 = -halfW-0.010*s, -halfW+cLen
			}
			plate.AddBox(cx0, cx1, yBot-0.006*s, yBot+cLen, -0.025*s-packD*1.06, -0.020*s)
			trim.addRivet([3]float64{xSign * halfW * 0.85, yTop - 0.025*s, -0.025*s - packD*1.08}, [3]float64{0, 0, -1}, 0.007*s, 0.008*s)
		}
	}
}
