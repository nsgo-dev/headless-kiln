package sceneprop

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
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

// Supported procedural game level-dressing prop types for BuildProp.
const (
	PropTypeCrate      = "crate"
	PropTypeBarrel     = "barrel"
	PropTypeChest      = "chest"
	PropTypeTable      = "table"
	PropTypeBench      = "bench"
	PropTypeLantern    = "lantern"
	PropTypeSignpost   = "signpost"
	PropTypeColumnRuin = "column-ruin"
)

// Default scale, seed, and material colors for procedural game props.
const (
	DefaultPropScale         = 1.0
	DefaultPropSeed          = int64(1)
	DefaultPropWoodColor     = "#8b5a2b"
	DefaultPropMetalColor    = "#4a4f55"
	DefaultPropStoneColor    = "#9a968c"
	DefaultPropEmissiveColor = "#ffaa33"

	propWoodRoughness     = 0.78
	propMetalRoughness    = 0.35
	propMetalMetallic     = 0.85
	propStoneRoughness    = 0.88
	propEmissiveRoughness = 0.15
	propEmissiveStrength  = 2.5
)

// PropKitTypes returns all 8 classic game level-dressing prop types in canonical kit order.
func PropKitTypes() []string {
	return []string{
		PropTypeCrate,
		PropTypeBarrel,
		PropTypeChest,
		PropTypeTable,
		PropTypeBench,
		PropTypeLantern,
		PropTypeSignpost,
		PropTypeColumnRuin,
	}
}

// PropSpec configures procedural game level-dressing prop generation.
// All props are bottom-center pivoted at (0, 0, 0) so they rest flush on Y = 0.
type PropSpec struct {
	Type          string  `json:"type"`
	Scale         float64 `json:"scale,omitempty"`
	Seed          int64   `json:"seed,omitempty"`
	WoodColor     string  `json:"woodColor,omitempty"`
	MetalColor    string  `json:"metalColor,omitempty"`
	StoneColor    string  `json:"stoneColor,omitempty"`
	EmissiveColor string  `json:"emissiveColor,omitempty"`
}

// PropStats summarizes a generated procedural game prop.
type PropStats struct {
	Type        string         `json:"type"`
	Scale       float64        `json:"scale"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type resolvedPropSpec struct {
	propType      string
	scale         float64
	seed          int64
	woodColor     math3d.Vec4
	metalColor    math3d.Vec4
	stoneColor    math3d.Vec4
	emissiveColor math3d.Vec4
}

func resolvePropSpec(spec PropSpec) (resolvedPropSpec, error) {
	propType := strings.ToLower(strings.TrimSpace(spec.Type))
	if propType == "" {
		propType = PropTypeCrate
	}
	valid := false
	for _, t := range PropKitTypes() {
		if propType == t {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedPropSpec{}, fmt.Errorf("scene: unsupported prop type %q (want one of: %s)", spec.Type, strings.Join(PropKitTypes(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultPropScale
	}
	if !IsPositiveFinite(scale) {
		return resolvedPropSpec{}, fmt.Errorf("scene: prop scale must be positive, got %v", spec.Scale)
	}

	parseColor := func(raw, def, label string) (math3d.Vec4, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		col, err := scenescatter.ParseCurveColor(s)
		if err != nil {
			return math3d.Vec4{}, diag.Usagef("-%s: %v", label, err)
		}
		return col, nil
	}

	woodCol, err := parseColor(spec.WoodColor, DefaultPropWoodColor, "wood-color")
	if err != nil {
		return resolvedPropSpec{}, err
	}
	metalCol, err := parseColor(spec.MetalColor, DefaultPropMetalColor, "metal-color")
	if err != nil {
		return resolvedPropSpec{}, err
	}
	stoneCol, err := parseColor(spec.StoneColor, DefaultPropStoneColor, "stone-color")
	if err != nil {
		return resolvedPropSpec{}, err
	}
	emissiveCol, err := parseColor(spec.EmissiveColor, DefaultPropEmissiveColor, "emissive-color")
	if err != nil {
		return resolvedPropSpec{}, err
	}

	return resolvedPropSpec{
		propType:      propType,
		scale:         scale,
		seed:          spec.Seed,
		woodColor:     woodCol,
		metalColor:    metalCol,
		stoneColor:    stoneCol,
		emissiveColor: emissiveCol,
	}, nil
}

// propRNG is a deterministic splitmix64 PRNG so prop generation is bit-identical across platforms.
type PropRNG struct {
	state uint64
}

func NewPropRNG(seed int64) *PropRNG {
	return &PropRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *PropRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *PropRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *PropRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func (r *PropRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// propMeshBuilder wraps archMeshBuilder with additional procedural prop primitives.
type PropMeshBuilder struct {
	ArchMeshBuilder
}

func PVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func PVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

// addOrientedBox emits a closed box centered at center with orthonormal local axes
// (ax, ay, az) and full extents (sx, sy, sz).
func (b *PropMeshBuilder) AddOrientedBox(center, ax, ay, az [3]float64, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	hx := PVecScale(ax, sx*0.5)
	hy := PVecScale(ay, sy*0.5)
	hz := PVecScale(az, sz*0.5)

	pt := func(ix, iy, iz float64) [3]float64 {
		return [3]float64{
			center[0] + ix*hx[0] + iy*hy[0] + iz*hz[0],
			center[1] + ix*hx[1] + iy*hy[1] + iz*hz[1],
			center[2] + ix*hx[2] + iy*hy[2] + iz*hz[2],
		}
	}

	// +Z face
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), az)
	// -Z face
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), PVecScale(az, -1))
	// +X face
	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ax)
	// -X face
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), PVecScale(ax, -1))
	// +Y face
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ay)
	// -Y face
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), PVecScale(ay, -1))
}

// addPointedPlank emits a 5-sided directional signboard plank whose rectangular body
// extends from x=-backLen to x=+bodyLen and tapers to an arrow tip at x=+bodyLen+tipLen,
// extruded by thickness along az.
func (b *PropMeshBuilder) addPointedPlank(origin, ax, ay, az [3]float64, backLen, bodyLen, tipLen, height, thickness float64) {
	halfH := height * 0.5
	halfT := thickness * 0.5

	// 2D CCW contour in (ax, ay) plane.
	poly := [5][2]float64{
		{-backLen, -halfH},
		{bodyLen, -halfH},
		{bodyLen + tipLen, 0},
		{bodyLen, halfH},
		{-backLen, halfH},
	}

	toWorld := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			origin[0] + lx*ax[0] + ly*ay[0] + lz*az[0],
			origin[1] + lx*ax[1] + ly*ay[1] + lz*az[1],
			origin[2] + lx*ax[2] + ly*ay[2] + lz*az[2],
		}
	}

	// Front (+az) and back (-az) faces triangulated from centroid.
	cx := (bodyLen - backLen) * 0.5
	fCenter := toWorld(cx, 0, halfT)
	bCenter := toWorld(cx, 0, -halfT)
	negAz := PVecScale(az, -1)
	for i := range 5 {
		j := (i + 1) % 5
		fi := toWorld(poly[i][0], poly[i][1], halfT)
		fj := toWorld(poly[j][0], poly[j][1], halfT)
		b.AddTri(fCenter, fi, fj, az)

		bi := toWorld(poly[i][0], poly[i][1], -halfT)
		bj := toWorld(poly[j][0], poly[j][1], -halfT)
		b.AddTri(bCenter, bj, bi, negAz)

		// Side rim quad along edge i->j.
		dx := poly[j][0] - poly[i][0]
		dy := poly[j][1] - poly[i][1]
		// Outward normal in (ax, ay) for CCW edge (dx, dy) is (dy, -dx).
		edgeN := scenescatter.CVecNormalize(PVecAdd(PVecScale(ax, dy), PVecScale(ay, -dx)))
		b.AddQuad(bi, fi, fj, bj, edgeN)
	}
}

type LatheRing struct {
	Y float64 `json:"-" yaml:"-" xml:"-"`
	R float64 `json:"-" yaml:"-" xml:"-"`
}

// addLathe revolves a profile of (y, r) rings around the Y axis with smooth normals
// and world-scale cylindrical UVs. Rings should be ordered from bottom to top.
func (b *PropMeshBuilder) AddLathe(rings []LatheRing, segs int, capBottom, capTop bool) {
	if len(rings) < 2 || segs < 3 {
		return
	}

	// Precompute cumulative profile arc length for V coordinates and smooth radial/vertical normals.
	vCoord := make([]float64, len(rings))
	nr := make([]float64, len(rings))
	ny := make([]float64, len(rings))
	for i := range rings {
		if i > 0 {
			dr := rings[i].R - rings[i-1].R
			dy := rings[i].Y - rings[i-1].Y
			vCoord[i] = vCoord[i-1] + math.Hypot(dr, dy)
		}
		var dr, dy float64
		switch {
		case i == 0:
			dr = rings[1].R - rings[0].R
			dy = rings[1].Y - rings[0].Y
		case i == len(rings)-1:
			dr = rings[i].R - rings[i-1].R
			dy = rings[i].Y - rings[i-1].Y
		default:
			dr = rings[i+1].R - rings[i-1].R
			dy = rings[i+1].Y - rings[i-1].Y
		}
		// Outward normal in (r, y) for upward tangent (dr, dy) is (dy, -dr).
		ln := math.Hypot(dy, dr)
		if ln > 1e-12 {
			nr[i] = dy / ln
			ny[i] = -dr / ln
		} else {
			nr[i] = 1
			ny[i] = 0
		}
	}

	// Emit side quads per ring interval.
	for ri := 0; ri < len(rings)-1; ri++ {
		r0, r1 := rings[ri], rings[ri+1]
		avgR := 0.5 * (r0.R + r1.R)
		circumference := 2.0 * math.Pi * max(avgR, 1e-4)
		for si := range segs {
			a0 := 2.0 * math.Pi * float64(si) / float64(segs)
			a1 := 2.0 * math.Pi * float64(si+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Clockwise in (X, Z) so outward normal is (+cos, ny, -sin).
			p0 := [3]float64{r0.R * c0, r0.Y, -r0.R * s0}
			p1 := [3]float64{r0.R * c1, r0.Y, -r0.R * s1}
			p2 := [3]float64{r1.R * c1, r1.Y, -r1.R * s1}
			p3 := [3]float64{r1.R * c0, r1.Y, -r1.R * s0}

			n0 := scenescatter.CVecNormalize([3]float64{nr[ri] * c0, ny[ri], -nr[ri] * s0})
			n1 := scenescatter.CVecNormalize([3]float64{nr[ri] * c1, ny[ri], -nr[ri] * s1})
			n2 := scenescatter.CVecNormalize([3]float64{nr[ri+1] * c1, ny[ri+1], -nr[ri+1] * s1})
			n3 := scenescatter.CVecNormalize([3]float64{nr[ri+1] * c0, ny[ri+1], -nr[ri+1] * s0})

			u0 := float32(circumference * float64(si) / float64(segs))
			u1 := float32(circumference * float64(si+1) / float64(segs))
			v0 := float32(vCoord[ri])
			v1 := float32(vCoord[ri+1])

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
	}

	if capBottom && rings[0].R > 1e-6 {
		r := rings[0].R
		y := rings[0].Y
		for si := range segs {
			a0 := 2.0 * math.Pi * float64(si) / float64(segs)
			a1 := 2.0 * math.Pi * float64(si+1) / float64(segs)
			p0 := [3]float64{r * math.Cos(a0), y, -r * math.Sin(a0)}
			p1 := [3]float64{r * math.Cos(a1), y, -r * math.Sin(a1)}
			b.AddTri([3]float64{0, y, 0}, p1, p0, [3]float64{0, -1, 0})
		}
	}
	if capTop && rings[len(rings)-1].R > 1e-6 {
		r := rings[len(rings)-1].R
		y := rings[len(rings)-1].Y
		for si := range segs {
			a0 := 2.0 * math.Pi * float64(si) / float64(segs)
			a1 := 2.0 * math.Pi * float64(si+1) / float64(segs)
			p0 := [3]float64{r * math.Cos(a0), y, -r * math.Sin(a0)}
			p1 := [3]float64{r * math.Cos(a1), y, -r * math.Sin(a1)}
			b.AddTri([3]float64{0, y, 0}, p0, p1, [3]float64{0, 1, 0})
		}
	}
}

// addTorus emits a closed torus ring centered at center, lying in the plane spanned
// by orthonormal vectors (axisU, axisV) with plane normal axisN = cross(axisU, axisV).
func (b *PropMeshBuilder) AddTorus(center, axisU, axisV, axisN [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-9 || minorR <= 1e-9 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	majorCirc := 2.0 * math.Pi * majorR
	minorCirc := 2.0 * math.Pi * minorR

	eval := func(majIdx, minIdx int) (pos, nrm [3]float64) {
		theta := 2.0 * math.Pi * float64(majIdx) / float64(majorSegs)
		phi := 2.0 * math.Pi * float64(minIdx) / float64(minorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		radDir := PVecAdd(PVecScale(axisU, ct), PVecScale(axisV, st))
		nrm = scenescatter.CVecNormalize(PVecAdd(PVecScale(radDir, cp), PVecScale(axisN, sp)))
		ringCenter := PVecAdd(center, PVecScale(radDir, majorR))
		pos = PVecAdd(ringCenter, PVecScale(nrm, minorR))
		return pos, nrm
	}

	for i := range majorSegs {
		u0 := float32(majorCirc * float64(i) / float64(majorSegs))
		u1 := float32(majorCirc * float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := float32(minorCirc * float64(j) / float64(minorSegs))
			v1 := float32(minorCirc * float64(j+1) / float64(minorSegs))

			p00, n00 := eval(i, j)
			p10, n10 := eval(i+1, j)
			p11, n11 := eval(i+1, j+1)
			p01, n01 := eval(i, j+1)

			// Verify outward winding against average normal.
			e1 := [3]float64{p10[0] - p00[0], p10[1] - p00[1], p10[2] - p00[2]}
			e2 := [3]float64{p11[0] - p00[0], p11[1] - p00[1], p11[2] - p00[2]}
			if scenescatter.CVecDot(scenescatter.SVecCross(e1, e2), n00) < 0 {
				p10, p01 = p01, p10
				n10, n01 = n01, n10
				u1, v1 = v1, u1
			}

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
				math3d.Vec3{X: float32(p10[0]), Y: float32(p10[1]), Z: float32(p10[2])},
				math3d.Vec3{X: float32(p11[0]), Y: float32(p11[1]), Z: float32(p11[2])},
				math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
			)
			b.Nrm = append(b.Nrm,
				math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
				math3d.Vec3{X: float32(n10[0]), Y: float32(n10[1]), Z: float32(n10[2])},
				math3d.Vec3{X: float32(n11[0]), Y: float32(n11[1]), Z: float32(n11[2])},
				math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
			)
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// addVaultedArchX emits a closed barrel-vaulted prism along X in [x0, x1], spanning
// Z in [-halfZ, +halfZ], resting flat at yBase and arching up by archH.
func (b *PropMeshBuilder) AddVaultedArchX(x0, x1, yBase, halfZ, archH float64, segs int) {
	if x1 <= x0+1e-9 || halfZ <= 1e-9 || archH <= 1e-9 || segs < 4 {
		return
	}
	// Profile points along the upper arch from angle 0 (+Z) to pi (-Z).
	pts := make([][2]float64, segs+1) // [z, y]
	nrm := make([][2]float64, segs+1) // [nz, ny]
	arcV := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts[i] = [2]float64{halfZ * ca, yBase + archH*sa}
		// Outward normal to ellipse (z/halfZ)^2 + ((y-yBase)/archH)^2 = 1.
		nz := ca / halfZ
		ny := sa / archH
		ln := math.Hypot(nz, ny)
		nrm[i] = [2]float64{nz / ln, ny / ln}
		if i > 0 {
			arcV[i] = arcV[i-1] + math.Hypot(pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1])
		}
	}

	// Curved outer roof strips.
	for i := range segs {
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[i+1][0], pts[i+1][1]
		n0 := math3d.Vec3{X: 0, Y: float32(nrm[i][1]), Z: float32(nrm[i][0])}
		n1 := math3d.Vec3{X: 0, Y: float32(nrm[i+1][1]), Z: float32(nrm[i+1][0])}

		p0 := math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(y0), Z: float32(z0)}
		p2 := math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)}
		p3 := math3d.Vec3{X: float32(x0), Y: float32(y1), Z: float32(z1)}

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, p0, p1, p2, p3)
		b.Nrm = append(b.Nrm, n0, n0, n1, n1)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: float32(x0), Y: float32(arcV[i])},
			math3d.Vec2{X: float32(x1), Y: float32(arcV[i])},
			math3d.Vec2{X: float32(x1), Y: float32(arcV[i+1])},
			math3d.Vec2{X: float32(x0), Y: float32(arcV[i+1])},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)

		// End caps at x0 (-X) and x1 (+X), fanned from the arch's +Z foot so their bottom edge is the one edge between the feet that the bottom cap has too.
		if i == 0 {
			continue
		}
		b.AddTri(
			[3]float64{x0, pts[0][1], pts[0][0]},
			[3]float64{x0, y1, z1},
			[3]float64{x0, y0, z0},
			[3]float64{-1, 0, 0},
		)
		b.AddTri(
			[3]float64{x1, pts[0][1], pts[0][0]},
			[3]float64{x1, y0, z0},
			[3]float64{x1, y1, z1},
			[3]float64{1, 0, 0},
		)
	}

	// Flat bottom cap at yBase (-Y).
	b.AddQuad(
		[3]float64{x0, yBase, -halfZ},
		[3]float64{x1, yBase, -halfZ},
		[3]float64{x1, yBase, halfZ},
		[3]float64{x0, yBase, halfZ},
		[3]float64{0, -1, 0},
	)
}

// BuildProp generates a deterministic, bottom-center-pivoted game level-dressing prop
// with named material slots ("wood", "metal", "stone", "emissive"), world-scale UVs,
// unit normals, and glTF tangents.
func BuildProp(spec PropSpec) (*sceneclothedit1.Scene, PropStats, error) {
	norm, err := resolvePropSpec(spec)
	if err != nil {
		return nil, PropStats{}, err
	}

	rng := NewPropRNG(norm.seed)
	var woodB, metalB, stoneB, emissiveB PropMeshBuilder

	switch norm.propType {
	case PropTypeCrate:
		buildPropCrate(&woodB, &metalB, norm.scale, rng)
	case PropTypeBarrel:
		buildPropBarrel(&woodB, &metalB, norm.scale, rng)
	case PropTypeChest:
		buildPropChest(&woodB, &metalB, norm.scale, rng)
	case PropTypeTable:
		buildPropTable(&woodB, norm.scale, rng)
	case PropTypeBench:
		buildPropBench(&woodB, norm.scale, rng)
	case PropTypeLantern:
		buildPropLantern(&metalB, &emissiveB, norm.scale, rng)
	case PropTypeSignpost:
		buildPropSignpost(&woodB, &metalB, norm.scale, rng)
	case PropTypeColumnRuin:
		buildPropColumnRuin(&stoneB, norm.scale, rng)
	}

	type slotSpec struct {
		name      string
		builder   *PropMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []slotSpec{
		{name: "wood", builder: &woodB, color: norm.woodColor, roughness: propWoodRoughness, metallic: 0},
		{name: "metal", builder: &metalB, color: norm.metalColor, roughness: propMetalRoughness, metallic: propMetalMetallic},
		{name: "stone", builder: &stoneB, color: norm.stoneColor, roughness: propStoneRoughness, metallic: 0},
		{
			name:      "emissive",
			builder:   &emissiveB,
			color:     norm.emissiveColor,
			roughness: propEmissiveRoughness,
			metallic:  0,
			emissive: math3d.Vec3{
				X: norm.emissiveColor.X * propEmissiveStrength,
				Y: norm.emissiveColor.Y * propEmissiveStrength,
				Z: norm.emissiveColor.Z * propEmissiveStrength,
			},
		},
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
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, PropStats{}, fmt.Errorf("scene: prop %s %s tangents: %w", norm.propType, sl.name, err)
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
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, PropStats{}, fmt.Errorf("scene: prop %q produced no geometry", norm.propType)
	}

	nodeName := "prop_" + strings.ReplaceAll(norm.propType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, PropStats{}, err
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
	stats := PropStats{
		Type:        norm.propType,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// buildPropCrate builds a reinforced cargo crate with 12 outer frame beams,
// recessed plank faces, diagonal cross-braces, and corner metal brackets.
func buildPropCrate(wood, metal *PropMeshBuilder, s float64, rng *PropRNG) {
	half := 0.50 * s
	h := 1.00 * s
	beam := 0.095 * s
	recess := 0.045 * s

	// Recessed inner core box representing the planked interior faces.
	wood.AddBox(-half+recess, half-recess, recess, h-recess, -half+recess, half-recess)

	// 4 vertical corner frame beams.
	for _, sx := range []float64{-1, 1} {
		x0, x1 := sx*half-beam, sx*half
		if sx < 0 {
			x0, x1 = -half, -half+beam
		}
		for _, sz := range []float64{-1, 1} {
			z0, z1 := sz*half-beam, sz*half
			if sz < 0 {
				z0, z1 = -half, -half+beam
			}
			wood.AddBox(x0, x1, 0, h, z0, z1)
		}
	}

	// 8 horizontal perimeter frame beams (4 bottom, 4 top) spanning between corner posts.
	for _, yBand := range [][2]float64{{0, beam}, {h - beam, h}} {
		y0, y1 := yBand[0], yBand[1]
		// Front (+Z) and back (-Z) rails.
		wood.AddBox(-half+beam, half-beam, y0, y1, half-beam, half)
		wood.AddBox(-half+beam, half-beam, y0, y1, -half, -half+beam)
		// Right (+X) and left (-X) rails.
		wood.AddBox(half-beam, half, y0, y1, -half+beam, half-beam)
		wood.AddBox(-half, -half+beam, y0, y1, -half+beam, half-beam)
	}

	// Diagonal cross-braces on all 4 vertical sides inside the recessed panel.
	innerSpan := h - 2*beam
	braceLen := innerSpan * math.Sqrt2 * 0.94
	braceW := 0.075 * s
	braceT := 0.032 * s
	braceCenterY := h * 0.5
	braceInset := half - recess + braceT*0.45

	// +Z and -Z faces.
	for _, sz := range []float64{1, -1} {
		dir := 1.0
		if rng.Intn(2) == 1 {
			dir = -1.0
		}
		ax := scenescatter.CVecNormalize([3]float64{1, dir, 0})
		az := [3]float64{0, 0, sz}
		ay := scenescatter.CVecNormalize(scenescatter.SVecCross(az, ax))
		wood.AddOrientedBox([3]float64{0, braceCenterY, sz * braceInset}, ax, ay, az, braceLen, braceW, braceT)
	}
	// +X and -X faces.
	for _, sx := range []float64{1, -1} {
		dir := 1.0
		if rng.Intn(2) == 1 {
			dir = -1.0
		}
		ax := scenescatter.CVecNormalize([3]float64{0, dir, 1})
		az := [3]float64{sx, 0, 0}
		ay := scenescatter.CVecNormalize(scenescatter.SVecCross(az, ax))
		wood.AddOrientedBox([3]float64{sx * braceInset, braceCenterY, 0}, ax, ay, az, braceLen, braceW, braceT)
	}

	// Subtle iron corner brackets on the 4 top and 4 bottom corners (kept inside Y >= 0).
	bracketL := 0.11 * s
	bracketT := 0.008 * s
	for _, sx := range []float64{-1, 1} {
		x0, x1 := half-bracketL, half+bracketT
		if sx < 0 {
			x0, x1 = -half-bracketT, -half+bracketL
		}
		for _, sz := range []float64{-1, 1} {
			z0, z1 := half-bracketL, half+bracketT
			if sz < 0 {
				z0, z1 = -half-bracketT, -half+bracketL
			}
			metal.AddBox(x0, x1, 0, bracketL, z0, z1)
			metal.AddBox(x0, x1, h-bracketL, h, z0, z1)
		}
	}
}

// buildPropBarrel builds a bulged wooden staved barrel with top/bottom recessed heads
// and 3-4 iron hoops.
func buildPropBarrel(wood, metal *PropMeshBuilder, s float64, rng *PropRNG) {
	h := 0.90 * s
	rEnd := 0.25 * s
	rMid := 0.32 * s
	rimT := 0.024 * s
	headRecess := 0.045 * s
	segs := 20

	barrelRadius := func(t float64) float64 {
		bulge := math.Pow(math.Sin(math.Pi*t), 0.85)
		return rEnd + (rMid-rEnd)*bulge
	}

	// Outer bulged wooden shell plus recessed bottom/top chimes.
	const bodySteps = 10
	rings := make([]LatheRing, 0, bodySteps+5)
	// Bottom recessed head rim -> bottom chime -> outer bulged wall -> top chime -> top recessed head.
	rings = append(rings,
		LatheRing{Y: headRecess, R: rEnd - rimT},
		LatheRing{Y: 0, R: rEnd - rimT},
	)
	for i := 0; i <= bodySteps; i++ {
		t := float64(i) / float64(bodySteps)
		rings = append(rings, LatheRing{Y: t * h, R: barrelRadius(t)})
	}
	rings = append(rings,
		LatheRing{Y: h, R: rEnd - rimT},
		LatheRing{Y: h - headRecess, R: rEnd - rimT},
	)
	wood.AddLathe(rings, segs, true, true)

	// 3 or 4 iron hoops conforming tightly to the barrel bulge.
	hoopCount := 3 + rng.Intn(2)
	var hoopTs []float64
	if hoopCount == 3 {
		hoopTs = []float64{0.14, 0.50, 0.86}
	} else {
		hoopTs = []float64{0.12, 0.34, 0.66, 0.88}
	}

	hoopHalfH := 0.022 * s
	hoopThick := 0.010 * s
	for _, t := range hoopTs {
		yc := t * h
		t0 := max(0.01, (yc-hoopHalfH)/h)
		t1 := min(0.99, (yc+hoopHalfH)/h)
		rb0 := barrelRadius(t0)
		rb1 := barrelRadius(t1)
		y0 := t0 * h
		y1 := t1 * h
		hoopRings := []LatheRing{
			{Y: y0, R: rb0 - 0.002*s},
			{Y: y0, R: rb0 + hoopThick},
			{Y: y1, R: rb1 + hoopThick},
			{Y: y1, R: rb1 - 0.002*s},
		}
		metal.AddLathe(hoopRings, segs, false, false)
	}
}

// buildPropChest builds an RPG treasure chest with base box, vaulted curved lid,
// iron strap bands, and front lock plate.
func buildPropChest(wood, metal *PropMeshBuilder, s float64, rng *PropRNG) {
	halfW := 0.48 * s
	halfD := 0.28 * s
	baseH := 0.40 * s
	archH := 0.25 * s
	archSegs := 12

	// Base plinth trim and main chest body.
	wood.AddBox(-halfW-0.012*s, halfW+0.012*s, 0, 0.045*s, -halfD-0.012*s, halfD+0.012*s)
	wood.AddBox(-halfW, halfW, 0.045*s, baseH, -halfD, halfD)

	// Vaulted curved lid resting on top of the base box.
	wood.AddVaultedArchX(-halfW, halfW, baseH, halfD, archH, archSegs)

	// Iron rim collar at the lid seam.
	rimT := 0.012 * s
	rimH := 0.036 * s
	metal.AddBox(-halfW-rimT, halfW+rimT, baseH-rimH*0.5, baseH+rimH*0.5, -halfD-rimT, halfD+rimT)

	// 2 or 3 vertical iron strap bands wrapping the base and arching over the vaulted lid.
	bandW := 0.055 * s
	bandT := 0.014 * s
	bandXs := []float64{-halfW + 0.09*s, halfW - 0.09*s}
	if rng.Intn(2) == 0 {
		bandXs = []float64{-halfW + 0.09*s, 0, halfW - 0.09*s}
	}
	for _, bx := range bandXs {
		x0, x1 := bx-bandW*0.5, bx+bandW*0.5
		// Base strap wrapping front, back, and bottom corners.
		metal.AddBox(x0, x1, 0, baseH, halfD, halfD+bandT)
		metal.AddBox(x0, x1, 0, baseH, -halfD-bandT, -halfD)
		// Vaulted strap arching over the lid.
		metal.AddVaultedArchX(x0, x1, baseH, halfD+bandT, archH+bandT, archSegs)
	}

	// Front lock plate and raised hasp boss on +Z.
	lockW := 0.13 * s
	lockH := 0.16 * s
	lockD := 0.024 * s
	metal.AddBox(-lockW*0.5, lockW*0.5, baseH-lockH*0.55, baseH+lockH*0.45, halfD, halfD+lockD)
	metal.AddBox(-0.028*s, 0.028*s, baseH-0.045*s, baseH+0.035*s, halfD+lockD, halfD+lockD+0.016*s)

	// Side carrying handles on -X and +X.
	handleY := baseH * 0.56
	handleW := 0.12 * s
	handleT := 0.018 * s
	for _, sx := range []float64{-1, 1} {
		x0, x1 := halfW, halfW+0.032*s
		if sx < 0 {
			x0, x1 = -halfW-0.032*s, -halfW
		}
		metal.AddBox(x0, x1, handleY-handleT*0.5, handleY+handleT*0.5, -handleW*0.5, handleW*0.5)
	}
}

// buildPropTable builds a wooden table with planked tabletop, apron rails, and 4 legs.
func buildPropTable(wood *PropMeshBuilder, s float64, rng *PropRNG) {
	halfW := 0.70 * s
	halfD := 0.40 * s
	h := 0.76 * s
	topT := 0.05 * s
	topBot := h - topT

	// Planked tabletop: 4 or 5 longitudinal planks with narrow gaps.
	plankCount := 4 + rng.Intn(2)
	gap := 0.008 * s
	totalD := 2.0 * halfD
	plankD := (totalD - float64(plankCount-1)*gap) / float64(plankCount)
	for i := range plankCount {
		z0 := -halfD + float64(i)*(plankD+gap)
		z1 := z0 + plankD
		jitterY := rng.RangeF(-0.002, 0.002) * s
		wood.AddBox(-halfW, halfW, topBot+jitterY, h+jitterY, z0, z1)
	}

	// 4 sturdy legs inset from the tabletop edges.
	legW := 0.072 * s
	insetX := 0.09 * s
	insetZ := 0.07 * s
	lx0, lx1 := -halfW+insetX, halfW-insetX
	lz0, lz1 := -halfD+insetZ, halfD-insetZ

	legCenters := [4][2]float64{
		{lx0 + legW*0.5, lz0 + legW*0.5},
		{lx1 - legW*0.5, lz0 + legW*0.5},
		{lx0 + legW*0.5, lz1 - legW*0.5},
		{lx1 - legW*0.5, lz1 - legW*0.5},
	}
	for _, lc := range legCenters {
		wood.AddBox(lc[0]-legW*0.5, lc[0]+legW*0.5, 0, topBot, lc[1]-legW*0.5, lc[1]+legW*0.5)
	}

	// Apron rails connecting the 4 legs under the tabletop.
	apronH := 0.105 * s
	apronT := 0.032 * s
	apronY0 := topBot - apronH
	// Front (+Z) and back (-Z) aprons.
	wood.AddBox(lx0+legW, lx1-legW, apronY0, topBot, lz1-apronT, lz1)
	wood.AddBox(lx0+legW, lx1-legW, apronY0, topBot, lz0, lz0+apronT)
	// Left (-X) and right (+X) aprons.
	wood.AddBox(lx0, lx0+apronT, apronY0, topBot, lz0+legW, lz1-legW)
	wood.AddBox(lx1-apronT, lx1, apronY0, topBot, lz0+legW, lz1-legW)

	// Lower end stretchers tying each left/right pair of legs together.
	stretchY0 := 0.16 * s
	stretchY1 := 0.21 * s
	wood.AddBox(lx0+legW*0.2, lx0+legW*0.8, stretchY0, stretchY1, lz0+legW, lz1-legW)
	wood.AddBox(lx1-legW*0.8, lx1-legW*0.2, stretchY0, stretchY1, lz0+legW, lz1-legW)
}

// buildPropBench builds a low park/tavern bench with plank seat and end supports.
func buildPropBench(wood *PropMeshBuilder, s float64, rng *PropRNG) {
	halfW := 0.65 * s
	halfD := 0.20 * s
	h := 0.45 * s
	seatT := 0.048 * s
	seatBot := h - seatT

	// 2 or 3 seat planks.
	plankCount := 2 + rng.Intn(2)
	gap := 0.010 * s
	totalD := 2.0 * halfD
	plankD := (totalD - float64(plankCount-1)*gap) / float64(plankCount)
	for i := range plankCount {
		z0 := -halfD + float64(i)*(plankD+gap)
		z1 := z0 + plankD
		wood.AddBox(-halfW, halfW, seatBot, h, z0, z1)
	}

	// Two trestle end supports near X = +/- 0.48.
	supX := 0.48 * s
	supT := 0.065 * s
	footH := 0.055 * s
	cleatH := 0.055 * s
	legW := 0.065 * s
	legZ := halfD - 0.03*s

	for _, sx := range []float64{-supX, supX} {
		x0, x1 := sx-supT*0.5, sx+supT*0.5
		// Bottom foot resting on Y = 0.
		wood.AddBox(x0, x1, 0, footH, -halfD, halfD)
		// Top cleat under seat planks.
		wood.AddBox(x0, x1, seatBot-cleatH, seatBot, -halfD+0.015*s, halfD-0.015*s)
		// Front and back vertical support legs.
		wood.AddBox(x0, x1, footH, seatBot-cleatH, legZ-legW, legZ)
		wood.AddBox(x0, x1, footH, seatBot-cleatH, -legZ, -legZ+legW)
	}

	// Central horizontal stretcher connecting the two end supports.
	wood.AddBox(-supX+supT*0.5, supX-supT*0.5, 0.14*s, 0.20*s, -0.025*s, 0.025*s)
}

// buildPropLantern builds a metal-framed lantern with base plinth, 4 corner posts,
// pyramidal hood, top bail ring, and glowing emissive glass core.
func buildPropLantern(metal, emissive *PropMeshBuilder, s float64, _ *PropRNG) {
	// Stepped base plinth resting on Y = 0.
	baseHalf := 0.11 * s
	baseH1 := 0.040 * s
	baseH2 := 0.065 * s
	metal.AddBox(-baseHalf, baseHalf, 0, baseH1, -baseHalf, baseHalf)
	metal.AddBox(-0.088*s, 0.088*s, baseH1, baseH2, -0.088*s, 0.088*s)

	// Glowing emissive glass core inside the metal cage.
	glassTop := 0.275 * s
	emissive.AddCylinder(0, 0, baseH2, glassTop, 0.064*s, 12)

	// 4 vertical metal corner cage bars.
	cageTop := 0.285 * s
	barHalf := 0.010 * s
	barOff := 0.078 * s
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*barOff, sz*barOff
			metal.AddBox(cx-barHalf, cx+barHalf, baseH2, cageTop, cz-barHalf, cz+barHalf)
		}
	}

	// Mid-height horizontal guard frame around the glass.
	midY0, midY1 := 0.165*s, 0.180*s
	guardOut := barOff + barHalf
	guardIn := barOff - barHalf
	metal.AddBox(-guardOut, guardOut, midY0, midY1, guardIn, guardOut)
	metal.AddBox(-guardOut, guardOut, midY0, midY1, -guardOut, -guardIn)
	metal.AddBox(guardIn, guardOut, midY0, midY1, -guardIn, guardIn)
	metal.AddBox(-guardOut, -guardIn, midY0, midY1, -guardIn, guardIn)

	// Upper eaves collar and tapered lantern hood cap.
	eavesTop := 0.305 * s
	metal.AddBox(-0.105*s, 0.105*s, cageTop, eavesTop, -0.105*s, 0.105*s)
	hoodRings := []LatheRing{
		{Y: eavesTop, R: 0.095 * s},
		{Y: 0.350 * s, R: 0.048 * s},
		{Y: 0.368 * s, R: 0.022 * s},
	}
	metal.AddLathe(hoodRings, 8, false, true)

	// Top bail ring (torus standing in XY plane) for hanging the lantern.
	metal.AddTorus(
		[3]float64{0, 0.396 * s, 0},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		0.032*s,
		0.006*s,
		16,
		8,
	)
}

// buildPropSignpost builds an upright wooden post with 2-3 angled directional signboard planks.
func buildPropSignpost(wood, metal *PropMeshBuilder, s float64, rng *PropRNG) {
	postHalf := 0.055 * s
	postH := 2.10 * s

	// Base collar resting on Y = 0 and upright main post.
	wood.AddBox(-0.095*s, 0.095*s, 0, 0.085*s, -0.095*s, 0.095*s)
	wood.AddBox(-postHalf, postHalf, 0.085*s, postH, -postHalf, postHalf)

	// Small metal weather cap on top of the post.
	metal.AddBox(-postHalf-0.010*s, postHalf+0.010*s, postH, postH+0.030*s, -postHalf-0.010*s, postHalf+0.010*s)

	// 2 or 3 directional arrow-tipped signboard planks at staggered heights and yaw angles.
	signCount := 2 + rng.Intn(2)
	baseYaw := rng.RangeF(0, 2.0*math.Pi)
	heights := []float64{1.82 * s, 1.54 * s, 1.26 * s}

	for i := range signCount {
		// Space yaw angles well apart so signs point in distinct directions.
		yaw := baseYaw + float64(i)*(2.0*math.Pi/float64(signCount)) + rng.RangeF(-0.35, 0.35)
		tilt := rng.RangeF(-0.06, 0.06) // subtle natural tilt in radians

		dirX := [3]float64{math.Cos(yaw), 0, math.Sin(yaw)}
		dirZ := [3]float64{-math.Sin(yaw), 0, math.Cos(yaw)}
		// Apply subtle roll/tilt in the (dirX, Y) plane.
		ax := scenescatter.CVecNormalize([3]float64{dirX[0] * math.Cos(tilt), math.Sin(tilt), dirX[2] * math.Cos(tilt)})
		ay := scenescatter.CVecNormalize(scenescatter.SVecCross(dirZ, ax))
		az := scenescatter.CVecNormalize(scenescatter.SVecCross(ax, ay))

		plankLen := rng.RangeF(0.48, 0.64) * s
		backLen := 0.14 * s
		tipLen := 0.13 * s
		plankH := 0.155 * s
		plankT := 0.028 * s

		// Mount plank flush against the side of the post along +az.
		mountOff := postHalf + plankT*0.5
		origin := [3]float64{
			az[0] * mountOff,
			heights[i],
			az[2] * mountOff,
		}
		wood.addPointedPlank(origin, ax, ay, az, backLen, plankLen, tipLen, plankH, plankT)

		// Two small iron mounting bolt heads on the front face of the plank.
		for _, by := range []float64{-0.038 * s, 0.038 * s} {
			boltPos := PVecAdd(origin, PVecAdd(PVecScale(ay, by), PVecScale(az, plankT*0.5+0.005*s)))
			metal.AddOrientedBox(boltPos, ax, ay, az, 0.018*s, 0.018*s, 0.012*s)
		}
	}
}

// buildPropColumnRuin builds a fluted stone column with plinth base and a seeded
// jagged chipped broken top.
func buildPropColumnRuin(stone *PropMeshBuilder, s float64, rng *PropRNG) {
	// Two-step square plinth base resting on Y = 0.
	stone.AddBox(-0.40*s, 0.40*s, 0, 0.18*s, -0.40*s, 0.40*s)
	stone.AddBox(-0.34*s, 0.34*s, 0.18*s, 0.25*s, -0.34*s, 0.34*s)

	// Base torus molding between plinth and shaft.
	stone.AddTorus(
		[3]float64{0, 0.285 * s, 0},
		[3]float64{1, 0, 0},
		[3]float64{0, 0, 1},
		[3]float64{0, 1, 0},
		0.275*s,
		0.038*s,
		24,
		10,
	)

	// Fluted shaft with seeded jagged fracture height profile at the broken top.
	const (
		flutes   = 12
		segs     = 48
		vRings   = 8
		yBotFrac = 0.28
	)
	yBot := yBotFrac * s
	rShaft := 0.265 * s
	fluteDepth := 0.022 * s

	baseBreakH := rng.RangeF(1.65, 2.15) * s
	slopeAmp := rng.RangeF(0.22, 0.38) * s
	slopePhase := rng.RangeF(0, 2.0*math.Pi)
	harm2Amp := rng.RangeF(0.06, 0.12) * s
	harm2Phase := rng.RangeF(0, 2.0*math.Pi)
	harm3Amp := rng.RangeF(0.03, 0.07) * s
	harm3Phase := rng.RangeF(0, 2.0*math.Pi)

	// Per-segment radial profile and jagged broken top heights.
	rad := make([]float64, segs)
	topY := make([]float64, segs)
	for i := range segs {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		flute := max(0.0, math.Cos(float64(flutes)*theta))
		rad[i] = rShaft - fluteDepth*math.Pow(flute, 1.5)

		chip := rng.RangeF(-0.045, 0.045) * s
		h := baseBreakH +
			slopeAmp*math.Cos(theta-slopePhase) +
			harm2Amp*math.Cos(2*theta-harm2Phase) +
			harm3Amp*math.Cos(3*theta-harm3Phase) +
			chip
		topY[i] = max(yBot+0.45*s, h)
	}

	// Build fluted shaft quads with outward normals computed from adjacent ring points.
	circumference := 2.0 * math.Pi * rShaft
	ringPt := func(si, vi int) [3]float64 {
		idx := ((si % segs) + segs) % segs
		theta := 2.0 * math.Pi * float64(idx) / float64(segs)
		t := float64(vi) / float64(vRings)
		y := yBot + t*(topY[idx]-yBot)
		return [3]float64{rad[idx] * math.Cos(theta), y, -rad[idx] * math.Sin(theta)}
	}

	for vi := range vRings {
		for si := range segs {
			p0 := ringPt(si, vi)
			p1 := ringPt(si+1, vi)
			p2 := ringPt(si+1, vi+1)
			p3 := ringPt(si, vi+1)

			// Compute outward face normal from quad edges.
			e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
			e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
			n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))

			u0 := float32(circumference * float64(si) / float64(segs))
			u1 := float32(circumference * float64(si+1) / float64(segs))
			v0 := float32(p0[1])
			v1 := float32(p3[1])
			v2 := float32(p2[1])
			v3 := float32(p1[1])

			base := uint32(len(stone.Pos))
			nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
			stone.Pos = append(stone.Pos,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			stone.Nrm = append(stone.Nrm, nf, nf, nf, nf)
			stone.Uv = append(stone.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v3},
				math3d.Vec2{X: u1, Y: v2},
				math3d.Vec2{X: u0, Y: v1},
			)
			stone.Idx = append(stone.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}

	// Chipped broken top fracture cap: connect outer rim to a jagged inner ring and center apex.
	innerPts := make([][3]float64, segs)
	sumY := 0.0
	for si := range segs {
		theta := 2.0 * math.Pi * float64(si) / float64(segs)
		rIn := rad[si] * 0.48
		yIn := topY[si] + rng.RangeF(-0.04, 0.04)*s
		innerPts[si] = [3]float64{rIn * math.Cos(theta), yIn, -rIn * math.Sin(theta)}
		sumY += yIn
	}
	centerPt := [3]float64{
		rng.RangeF(-0.03, 0.03) * s,
		sumY/float64(segs) + rng.RangeF(-0.04, 0.06)*s,
		rng.RangeF(-0.03, 0.03) * s,
	}

	addFractureTri := func(a, b, c [3]float64) {
		e1 := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		if n[1] < 0 {
			n = PVecScale(n, -1)
		}
		stone.AddTri(a, b, c, n)
	}

	for si := range segs {
		next := (si + 1) % segs
		o0 := ringPt(si, vRings)
		o1 := ringPt(next, vRings)
		i0 := innerPts[si]
		i1 := innerPts[next]

		addFractureTri(o0, o1, i1)
		addFractureTri(o0, i1, i0)
		addFractureTri(i0, i1, centerPt)
	}
}
