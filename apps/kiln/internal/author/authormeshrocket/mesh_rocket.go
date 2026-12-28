package authormeshrocket

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshRocketStyle selects the aerospace silhouette and structural layout for BuildMeshRocket.
type MeshRocketStyle string

const (
	// MeshRocketRetro is a 1950s streamlined teardrop chrome-and-red rocketship with sweeping landing fins, round porthole, and nose antenna.
	MeshRocketRetro MeshRocketStyle = "retro"
	// MeshRocketOrbital is a multi-stage heavy-lift orbital launch vehicle with twin side SRBs, interstage rings, payload fairing, and 5-engine cluster.
	MeshRocketOrbital MeshRocketStyle = "orbital"
	// MeshRocketBooster is a reusable vertical-landing orbital booster with deployed carbon-fiber landing legs, top grid-fins, and engine skirt.
	MeshRocketBooster MeshRocketStyle = "booster"
	// MeshRocketLander is an Apollo-style octagonal lunar module with splayed spider landing-pad struts, gold-foil base, and faceted ascent cabin.
	MeshRocketLander MeshRocketStyle = "lander"
	// MeshRocketMissile is a tactical ballistic missile with conical warhead nosecone, cruciform tail control fins, and booster exhaust bell.
	MeshRocketMissile MeshRocketStyle = "missile"
)

const (
	mrktDefaultStyle = MeshRocketRetro
	mrktMinFins      = 3
	mrktMaxFins      = 6
	mrktAreaEps      = 1e-10
	mrktNormalEps    = 1e-12
)

// MeshRocketOptions configures BuildMeshRocket and WriteMeshRocketGLB.
type MeshRocketOptions struct {
	// Style selects the rocket silhouette (default "retro").
	Style MeshRocketStyle
	// Height is the overall rocket height in metres (0 uses style default: 12.0 retro/booster, 24.0 orbital, 6.5 lander, 8.0 missile).
	Height float64
	// Fins is the number of radial fins or landing legs (0 uses style default: 3 retro, 4 orbital/booster/lander/missile; otherwise 3..6).
	Fins int
	// Lit enables emissive thruster exhaust and viewport/porthole glow (default true).
	Lit bool
	// HullColor overrides the primary fuselage sRGB #RRGGBB colour when non-empty.
	HullColor string
	// TrimColor overrides the fins, nose band, foil, or landing-leg sRGB #RRGGBB colour when non-empty.
	TrimColor string
	// GlowColor overrides the thruster exhaust and viewport emissive sRGB #RRGGBB colour when non-empty.
	GlowColor string
}

// DefaultMeshRocketOptions returns the default procedural rocket generator options.
func DefaultMeshRocketOptions() MeshRocketOptions {
	return MeshRocketOptions{
		Style:  mrktDefaultStyle,
		Height: 0,
		Fins:   0,
		Lit:    true,
	}
}

// MeshRocketReport summarizes a BuildMeshRocket or WriteMeshRocketGLB run.
type MeshRocketReport struct {
	Output    string  `json:"output,omitempty"`
	Style     string  `json:"style"`
	Height    float64 `json:"height"`
	Fins      int     `json:"fins"`
	Lit       bool    `json:"lit"`
	HullColor string  `json:"hullColor"`
	TrimColor string  `json:"trimColor"`
	GlowColor string  `json:"glowColor"`
	Materials int     `json:"materials"`
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
	MinY      float64 `json:"minY"`
	MaxY      float64 `json:"maxY"`
}

type mrktStyleSpec struct {
	defaultHeight float64
	defaultFins   int
	hullHex       string
	trimHex       string
	engineHex     string
	glowHex       string
	hullRough     float32
	hullMetal     float32
	trimRough     float32
	trimMetal     float32
	engineRough   float32
	engineMetal   float32
	emissiveGain  float32
}

func mrktSpecForStyle(style MeshRocketStyle) (mrktStyleSpec, bool) {
	switch style {
	case MeshRocketRetro:
		return mrktStyleSpec{
			defaultHeight: 12.0,
			defaultFins:   3,
			hullHex:       "#DCE2EA",
			trimHex:       "#C82626",
			engineHex:     "#2A2E34",
			glowHex:       "#FF7A24",
			hullRough:     0.22,
			hullMetal:     0.85,
			trimRough:     0.32,
			trimMetal:     0.20,
			engineRough:   0.42,
			engineMetal:   0.80,
			emissiveGain:  2.4,
		}, true
	case MeshRocketOrbital:
		return mrktStyleSpec{
			defaultHeight: 24.0,
			defaultFins:   4,
			hullHex:       "#ECEFF3",
			trimHex:       "#D95B26",
			engineHex:     "#262A30",
			glowHex:       "#FF9A3C",
			hullRough:     0.35,
			hullMetal:     0.12,
			trimRough:     0.40,
			trimMetal:     0.18,
			engineRough:   0.38,
			engineMetal:   0.82,
			emissiveGain:  2.5,
		}, true
	case MeshRocketBooster:
		return mrktStyleSpec{
			defaultHeight: 12.0,
			defaultFins:   4,
			hullHex:       "#E2E6EA",
			trimHex:       "#22252A",
			engineHex:     "#30353D",
			glowHex:       "#FF8822",
			hullRough:     0.40,
			hullMetal:     0.15,
			trimRough:     0.45,
			trimMetal:     0.30,
			engineRough:   0.35,
			engineMetal:   0.85,
			emissiveGain:  2.4,
		}, true
	case MeshRocketLander:
		return mrktStyleSpec{
			defaultHeight: 6.5,
			defaultFins:   4,
			hullHex:       "#C9CED4",
			trimHex:       "#D4A12A",
			engineHex:     "#343940",
			glowHex:       "#FFBB44",
			hullRough:     0.38,
			hullMetal:     0.65,
			trimRough:     0.26,
			trimMetal:     0.88,
			engineRough:   0.42,
			engineMetal:   0.80,
			emissiveGain:  2.2,
		}, true
	case MeshRocketMissile:
		return mrktStyleSpec{
			defaultHeight: 8.0,
			defaultFins:   4,
			hullHex:       "#5E665E",
			trimHex:       "#C43228",
			engineHex:     "#24272B",
			glowHex:       "#FF5A1F",
			hullRough:     0.48,
			hullMetal:     0.35,
			trimRough:     0.42,
			trimMetal:     0.18,
			engineRough:   0.40,
			engineMetal:   0.82,
			emissiveGain:  2.6,
		}, true
	default:
		return mrktStyleSpec{}, false
	}
}

type mrktNormalizedOpts struct {
	style     MeshRocketStyle
	height    float64
	fins      int
	lit       bool
	hullHex   string
	trimHex   string
	glowHex   string
	hullLin   [3]float32
	trimLin   [3]float32
	engineLin [3]float32
	glowLin   [3]float32
	spec      mrktStyleSpec
}

func mrktIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrktParseHexColor(input, fallback, fieldName string) (string, [3]float32, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh rocket: %s %q must be #RRGGBB", fieldName, input)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh rocket: invalid hex %s %q", fieldName, input)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	norm := "#" + strings.ToUpper(hexStr)
	return norm, [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mrktNormalizeOptions(opts MeshRocketOptions) (mrktNormalizedOpts, error) {
	style := MeshRocketStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = mrktDefaultStyle
	}
	spec, ok := mrktSpecForStyle(style)
	if !ok {
		return mrktNormalizedOpts{}, diag.Usagef("-style must be retro, orbital, booster, lander, or missile, got %q", opts.Style)
	}
	height := opts.Height
	if !mrktIsFinite(height) || height < 0 {
		return mrktNormalizedOpts{}, fmt.Errorf("gen mesh rocket: height must be finite and >= 0 (0 = style default), got %v", opts.Height)
	}
	if height == 0 {
		height = spec.defaultHeight
	}
	fins := opts.Fins
	if fins == 0 {
		fins = spec.defaultFins
	}
	if fins < mrktMinFins || fins > mrktMaxFins {
		return mrktNormalizedOpts{}, fmt.Errorf("gen mesh rocket: fins must be 0 (style default) or in [%d, %d], got %d", mrktMinFins, mrktMaxFins, opts.Fins)
	}
	hullHex, hullLin, err := mrktParseHexColor(opts.HullColor, spec.hullHex, "hull-color")
	if err != nil {
		return mrktNormalizedOpts{}, err
	}
	trimHex, trimLin, err := mrktParseHexColor(opts.TrimColor, spec.trimHex, "trim-color")
	if err != nil {
		return mrktNormalizedOpts{}, err
	}
	_, engineLin, err := mrktParseHexColor("", spec.engineHex, "engine-color")
	if err != nil {
		return mrktNormalizedOpts{}, err
	}
	glowHex, glowLin, err := mrktParseHexColor(opts.GlowColor, spec.glowHex, "glow-color")
	if err != nil {
		return mrktNormalizedOpts{}, err
	}
	return mrktNormalizedOpts{
		style:     style,
		height:    height,
		fins:      fins,
		lit:       opts.Lit,
		hullHex:   hullHex,
		trimHex:   trimHex,
		glowHex:   glowHex,
		hullLin:   hullLin,
		trimLin:   trimLin,
		engineLin: engineLin,
		glowLin:   glowLin,
		spec:      spec,
	}, nil
}

// --- Geometry Builder Helpers ---

type mrktVec3 struct {
	x, y, z float64
}

func mrktSub(a, b mrktVec3) mrktVec3 { return mrktVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mrktAdd(a, b mrktVec3) mrktVec3 { return mrktVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mrktScale(a mrktVec3, s float64) mrktVec3 {
	return mrktVec3{a.x * s, a.y * s, a.z * s}
}

func mrktDot(a, b mrktVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mrktCross(a, b mrktVec3) mrktVec3 {
	return mrktVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mrktLen(a mrktVec3) float64 { return math.Sqrt(mrktDot(a, a)) }

func mrktNorm(a mrktVec3) mrktVec3 {
	l := mrktLen(a)
	if l < mrktNormalEps {
		return mrktVec3{0, 1, 0}
	}
	return mrktVec3{a.x / l, a.y / l, a.z / l}
}

func mrktRotY(p mrktVec3, angle float64) mrktVec3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return mrktVec3{
		x: p.x*c - p.z*s,
		y: p.y,
		z: p.x*s + p.z*c,
	}
}

type mrktPartBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mrktPartBuilder) AddVertex(p, n mrktVec3, u, v float64) uint32 {
	nn := mrktNorm(n)
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mrktPartBuilder) AddFlatTri(p0, p1, p2 mrktVec3, uv0, uv1, uv2 [2]float64) {
	c := mrktCross(mrktSub(p1, p0), mrktSub(p2, p0))
	if mrktDot(c, c) < mrktAreaEps {
		return
	}
	n := mrktNorm(c)
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mrktPartBuilder) AddFlatQuad(p0, p1, p2, p3 mrktVec3, u0, v0, u1, v1 float64) {
	b.AddFlatTri(p0, p1, p2, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
	b.AddFlatTri(p0, p2, p3, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
}

func (b *mrktPartBuilder) AddSmoothTri(p0, p1, p2, n0, n1, n2 mrktVec3, uv0, uv1, uv2 [2]float64) {
	c := mrktCross(mrktSub(p1, p0), mrktSub(p2, p0))
	if mrktDot(c, c) < mrktAreaEps {
		return
	}
	avgN := mrktAdd(mrktAdd(n0, n1), n2)
	if mrktDot(c, avgN) < 0 {
		p1, p2 = p2, p1
		n1, n2 = n2, n1
		uv1, uv2 = uv2, uv1
	}
	i0 := b.AddVertex(p0, n0, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n1, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n2, uv2[0], uv2[1])
	b.indices = append(b.indices, i0, i1, i2)
}

type mrktProfilePt struct {
	r, y float64
}

// mrktAddLathe revolves a 2D (radius, y) profile around the vertical axis at (cx, cz).
// Profile points must be ordered from bottom (lowest y) to top (highest y) with non-negative radii.
func mrktAddLathe(b *mrktPartBuilder, cx, cz float64, profile []mrktProfilePt, segs int, capBottom, capTop bool, smooth bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	// Compute per-ring radial/vertical smooth normals.
	ringNormals := make([][2]float64, len(profile))
	for i := range profile {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1].r - profile[0].r
			dy = profile[1].y - profile[0].y
		case i == len(profile)-1:
			dr = profile[i].r - profile[i-1].r
			dy = profile[i].y - profile[i-1].y
		default:
			dr = profile[i+1].r - profile[i-1].r
			dy = profile[i+1].y - profile[i-1].y
		}
		// Outward normal in (r, y) plane for upward profile is (dy, -dr).
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < mrktNormalEps {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}
		ringNormals[i] = [2]float64{nr, ny}
	}

	yMin, yMax := profile[0].y, profile[len(profile)-1].y
	ySpan := yMax - yMin
	if ySpan < 1e-6 {
		ySpan = 1.0
	}

	for i := 0; i < len(profile)-1; i++ {
		r0, y0 := profile[i].r, profile[i].y
		r1, y1 := profile[i+1].r, profile[i+1].y
		if r0 < 1e-7 && r1 < 1e-7 {
			continue
		}
		v0 := (y0 - yMin) / ySpan
		v1 := (y1 - yMin) / ySpan
		nr0, ny0 := ringNormals[i][0], ringNormals[i][1]
		nr1, ny1 := ringNormals[i+1][0], ringNormals[i+1][1]

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00 := mrktVec3{cx + r0*c0, y0, cz + r0*s0}
			p10 := mrktVec3{cx + r1*c0, y1, cz + r1*s0}
			p11 := mrktVec3{cx + r1*c1, y1, cz + r1*s1}
			p01 := mrktVec3{cx + r0*c1, y0, cz + r0*s1}

			if smooth {
				n00 := mrktNorm(mrktVec3{nr0 * c0, ny0, nr0 * s0})
				n10 := mrktNorm(mrktVec3{nr1 * c0, ny1, nr1 * s0})
				n11 := mrktNorm(mrktVec3{nr1 * c1, ny1, nr1 * s1})
				n01 := mrktNorm(mrktVec3{nr0 * c1, ny0, nr0 * s1})
				if r1 > 1e-7 {
					b.AddSmoothTri(p00, p10, p11, n00, n10, n11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
				}
				if r0 > 1e-7 {
					b.AddSmoothTri(p00, p11, p01, n00, n11, n01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
				}
			} else {
				if r1 > 1e-7 {
					b.AddFlatTri(p00, p10, p11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
				}
				if r0 > 1e-7 {
					b.AddFlatTri(p00, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
				}
			}
		}
	}

	if capBottom && profile[0].r > 1e-6 {
		r0, y0 := profile[0].r, profile[0].y
		center := mrktVec3{cx, y0, cz}
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			p0 := mrktVec3{cx + r0*math.Cos(t0), y0, cz + r0*math.Sin(t0)}
			p1 := mrktVec3{cx + r0*math.Cos(t1), y0, cz + r0*math.Sin(t1)}
			b.AddFlatTri(center, p0, p1,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)},
				[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)})
		}
	}

	if capTop && profile[len(profile)-1].r > 1e-6 {
		r1, y1 := profile[len(profile)-1].r, profile[len(profile)-1].y
		center := mrktVec3{cx, y1, cz}
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			p0 := mrktVec3{cx + r1*math.Cos(t0), y1, cz + r1*math.Sin(t0)}
			p1 := mrktVec3{cx + r1*math.Cos(t1), y1, cz + r1*math.Sin(t1)}
			b.AddFlatTri(center, p1, p0,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(t1), 0.5 + 0.5*math.Sin(t1)},
				[2]float64{0.5 + 0.5*math.Cos(t0), 0.5 + 0.5*math.Sin(t0)})
		}
	}
}

func mrktAddFrustum(b *mrktPartBuilder, cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop, smooth bool) {
	mrktAddLathe(b, cx, cz, []mrktProfilePt{{r: r0, y: y0}, {r: r1, y: y1}}, segs, capBottom, capTop, smooth)
}

// mrktAddEngineBell adds a flared rocket engine nozzle from yTop (throat) down to yBot (exit lip).
func mrktAddEngineBell(b *mrktPartBuilder, cx, cz, yBot, yTop, rThroat, rExit float64, segs int) {
	const steps = 6
	prof := make([]mrktProfilePt, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps) // 0 at bottom exit, 1 at top throat
		// Parabolic bell flare: widest at t=0, narrows quickly near t=0.75, then slight collar at t=1.
		y := yBot + t*(yTop-yBot)
		flare := math.Pow(1.0-t, 0.62)
		r := rThroat + (rExit-rThroat)*flare
		if i == steps {
			r = rThroat * 1.12
		}
		prof[i] = mrktProfilePt{r: r, y: y}
	}
	mrktAddLathe(b, cx, cz, prof, segs, true, true, true)
}

// mrktAddExhaustCore adds a teardrop glowing exhaust plume or recessed thruster glow disc.
func mrktAddExhaustCore(b *mrktPartBuilder, cx, cz, yBot, yTop, radius float64, lit bool, segs int) {
	if !lit {
		// Recessed dark nozzle throat disc.
		mrktAddFrustum(b, cx, cz, yTop-0.02*(yTop-yBot), yTop, radius*0.78, radius*0.78, segs, true, false, false)
		return
	}
	prof := []mrktProfilePt{
		{r: 0.0, y: yBot},
		{r: radius * 0.55, y: yBot + 0.25*(yTop-yBot)},
		{r: radius * 0.92, y: yBot + 0.62*(yTop-yBot)},
		{r: radius * 0.85, y: yTop},
	}
	mrktAddLathe(b, cx, cz, prof, segs, false, true, true)
}

// mrktAddStrut adds a closed cylindrical strut between points a and b.
func mrktAddStrut(b *mrktPartBuilder, a, pEnd mrktVec3, r0, r1 float64, segs int) {
	axis := mrktSub(pEnd, a)
	length := mrktLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mrktScale(axis, 1.0/length)
	ref := mrktVec3{0, 1, 0}
	if math.Abs(mrktDot(dir, ref)) > 0.92 {
		ref = mrktVec3{1, 0, 0}
	}
	uAxis := mrktNorm(mrktCross(ref, dir))
	vAxis := mrktCross(dir, uAxis)

	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		d0 := mrktAdd(mrktScale(uAxis, c0), mrktScale(vAxis, s0))
		d1 := mrktAdd(mrktScale(uAxis, c1), mrktScale(vAxis, s1))

		p00 := mrktAdd(a, mrktScale(d0, r0))
		p10 := mrktAdd(pEnd, mrktScale(d0, r1))
		p11 := mrktAdd(pEnd, mrktScale(d1, r1))
		p01 := mrktAdd(a, mrktScale(d1, r0))

		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		b.AddSmoothTri(p00, p11, p10, d0, d1, d0, [2]float64{u0, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		b.AddSmoothTri(p00, p01, p11, d0, d1, d1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})

		// End caps
		if r0 > 1e-6 {
			b.AddFlatTri(a, p01, p00, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		}
		if r1 > 1e-6 {
			b.AddFlatTri(pEnd, p10, p11, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
		}
	}
}

// mrktAddOrientedBox adds a box centered at center with local basis axes ux, uy, uz and half-extents hx, hy, hz.
// The basis (ux, uy, uz) must be right-handed orthonormal.
func mrktAddOrientedBox(b *mrktPartBuilder, center, ux, uy, uz mrktVec3, hx, hy, hz float64) {
	pt := func(sx, sy, sz float64) mrktVec3 {
		return mrktAdd(center, mrktAdd(mrktAdd(mrktScale(ux, sx*hx), mrktScale(uy, sy*hy)), mrktScale(uz, sz*hz)))
	}
	// +Z face
	b.AddFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, 1, 1)
	// -Z face
	b.AddFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, 1, 1)
	// +X face
	b.AddFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, 1, 1)
	// -X face
	b.AddFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, 1, 1)
	// +Y face
	b.AddFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, 1, 1)
	// -Y face
	b.AddFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, 1, 1)
}

func mrktAddBox(b *mrktPartBuilder, cx, cy, cz, sx, sy, sz float64) {
	mrktAddOrientedBox(b,
		mrktVec3{cx, cy, cz},
		mrktVec3{1, 0, 0}, mrktVec3{0, 1, 0}, mrktVec3{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5)
}

// mrktAddFinQuad extrudes a 4-point convex fin silhouette in the local (+X radial, +Y vertical) plane
// with thickness thick along Z, then rotates around Y by angle.
// Points p0..p3 must be ordered counter-clockwise in the (X, Y) plane.
func mrktAddFinQuad(b *mrktPartBuilder, p [4][2]float64, thick, angle float64) {
	hz := thick * 0.5
	front := [4]mrktVec3{}
	back := [4]mrktVec3{}
	for i := 0; i < 4; i++ {
		front[i] = mrktRotY(mrktVec3{p[i][0], p[i][1], hz}, angle)
		back[i] = mrktRotY(mrktVec3{p[i][0], p[i][1], -hz}, angle)
	}
	// Front (+Z before rotation, CCW in XY)
	b.AddFlatQuad(front[0], front[1], front[2], front[3], 0, 0, 1, 1)
	// Back (-Z before rotation, reversed winding)
	b.AddFlatQuad(back[0], back[3], back[2], back[1], 0, 0, 1, 1)
	// Side perimeter edges
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		b.AddFlatQuad(front[i], back[i], back[j], front[j], 0, 0, 1, 1)
	}
}

// mrktAddDiscZ adds a circular disc or ring facing +Z (oriented around a center on the +Z side).
func mrktAddPorthole(engine, glow *mrktPartBuilder, zCenter, yCenter, outerR, innerR, depth float64, segs int) {
	// Outer bezel ring extruded along +Z from zCenter-depth*0.5 to zCenter+depth*0.5
	zBack := zCenter - depth*0.5
	zFront := zCenter + depth*0.5
	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		ob0 := mrktVec3{outerR * c0, yCenter + outerR*s0, zBack}
		ob1 := mrktVec3{outerR * c1, yCenter + outerR*s1, zBack}
		of0 := mrktVec3{outerR * c0, yCenter + outerR*s0, zFront}
		of1 := mrktVec3{outerR * c1, yCenter + outerR*s1, zFront}
		if0 := mrktVec3{innerR * c0, yCenter + innerR*s0, zFront}
		if1 := mrktVec3{innerR * c1, yCenter + innerR*s1, zFront}

		// Outer cylinder wall (outward normal radial in XY)
		engine.AddFlatQuad(ob0, ob1, of1, of0, u0, 0, u1, 1)
		// Front bezel ring face (+Z normal)
		engine.AddFlatQuad(of0, of1, if1, if0, u0, 0, u1, 1)

		// Recessed glow viewport glass facing +Z
		zGlass := zFront - depth*0.22
		gc := mrktVec3{0, yCenter, zGlass}
		gp0 := mrktVec3{innerR * c0, yCenter + innerR*s0, zGlass}
		gp1 := mrktVec3{innerR * c1, yCenter + innerR*s1, zGlass}
		glow.AddFlatTri(gc, gp0, gp1,
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0},
			[2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
	}
}

// --- Style Builders ---

func mrktBuildRetro(hull, trim, engine, glow *mrktPartBuilder, cfg mrktNormalizedOpts) {
	H := cfg.height
	maxR := 0.142 * H
	segs := 28

	// Teardrop ogive fuselage from y = 0.16*H to y = 0.87*H.
	radiusAt := func(t float64) float64 {
		// t in [0, 1] along fuselage height.
		// Smooth teardrop: plump around t=0.42, tapered aft to 0.42*maxR, pointed at t=1.
		if t >= 1.0 {
			return 0.0
		}
		if t <= 0.0 {
			return 0.42 * maxR
		}
		return maxR * math.Sin(math.Pow(t, 0.72)*math.Pi*0.88+0.12*math.Pi) * (1.0 - 0.12*t)
	}

	yFuseBot := 0.16 * H
	yFuseTop := 0.87 * H
	ySpan := yFuseTop - yFuseBot

	// Split fuselage into lower hull, red waist trim band, upper hull, and red nosecone.
	buildFuseSlice := func(dst *mrktPartBuilder, tStart, tEnd float64, steps int, capBot, capTop bool) {
		prof := make([]mrktProfilePt, steps+1)
		for i := 0; i <= steps; i++ {
			t := tStart + (tEnd-tStart)*float64(i)/float64(steps)
			r := radiusAt(t)
			if i == steps && tEnd >= 0.999 {
				r = 0.012 * H
			}
			prof[i] = mrktProfilePt{r: r, y: yFuseBot + t*ySpan}
		}
		mrktAddLathe(dst, 0, 0, prof, segs, capBot, capTop, true)
	}

	buildFuseSlice(hull, 0.00, 0.36, 8, true, false)
	buildFuseSlice(trim, 0.36, 0.43, 3, false, false)
	buildFuseSlice(hull, 0.43, 0.80, 9, false, false)
	buildFuseSlice(trim, 0.80, 1.00, 7, false, true)

	// Nose antenna spike from 0.87*H to 1.00*H.
	mrktAddFrustum(engine, 0, 0, 0.87*H, 0.985*H, 0.012*H, 0.0035*H, 12, false, true, true)
	// Antenna tip sphere-like finial reaching exact 1.00*H.
	tipProf := []mrktProfilePt{
		{r: 0.0035 * H, y: 0.980 * H},
		{r: 0.011 * H, y: 0.990 * H},
		{r: 0.0, y: 1.000 * H},
	}
	mrktAddLathe(trim, 0, 0, tipProf, 12, false, false, true)

	// Round porthole window on +Z side at y = 0.62*H.
	tPort := (0.62*H - yFuseBot) / ySpan
	zPort := radiusAt(tPort) + 0.004*H
	mrktAddPorthole(engine, glow, zPort, 0.62*H, 0.044*H, 0.032*H, 0.016*H, 20)

	// Central thruster nozzle (y = 0.07*H..0.17*H) + glowing exhaust core.
	mrktAddEngineBell(engine, 0, 0, 0.075*H, 0.17*H, 0.038*H, 0.068*H, 20)
	mrktAddExhaustCore(glow, 0, 0, 0.015*H, 0.095*H, 0.048*H, cfg.lit, 16)

	// Sweeping retro landing fins (default 3) touching Y = 0 on streamlined landing pods.
	finThick := 0.018 * H
	for i := 0; i < cfg.fins; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(cfg.fins) + math.Pi/6.0
		// Upper swept fin blade from fuselage outward.
		mrktAddFinQuad(trim, [4][2]float64{
			{0.08 * H, 0.22 * H},
			{0.235 * H, 0.15 * H},
			{0.235 * H, 0.23 * H},
			{0.115 * H, 0.42 * H},
		}, finThick, ang)
		// Lower vertical leg extension connecting fin outer edge to landing pod.
		mrktAddFinQuad(trim, [4][2]float64{
			{0.185 * H, 0.05 * H},
			{0.245 * H, 0.05 * H},
			{0.235 * H, 0.16 * H},
			{0.175 * H, 0.18 * H},
		}, finThick*1.1, ang)
		// Streamlined bullet-shaped landing pod resting at Y = 0.
		podR := 0.225 * H
		px := podR * math.Cos(ang)
		pz := podR * math.Sin(ang)
		podProf := []mrktProfilePt{
			{r: 0.022 * H, y: 0.0},
			{r: 0.028 * H, y: 0.04 * H},
			{r: 0.026 * H, y: 0.13 * H},
			{r: 0.015 * H, y: 0.20 * H},
			{r: 0.0, y: 0.24 * H},
		}
		mrktAddLathe(trim, px, pz, podProf, 14, true, false, true)
	}
}

func mrktBuildOrbital(hull, trim, engine, glow *mrktPartBuilder, cfg mrktNormalizedOpts) {
	H := cfg.height
	segs := 24
	rCore1 := 0.068 * H
	rCore2 := 0.060 * H
	rFairing := 0.072 * H

	// Stage 1 core tank (0.07*H..0.44*H)
	mrktAddFrustum(hull, 0, 0, 0.07*H, 0.44*H, rCore1, rCore1, segs, true, true, true)
	// Aft engine thrust structure skirt
	mrktAddFrustum(engine, 0, 0, 0.045*H, 0.075*H, rCore1*1.06, rCore1*1.02, segs, true, true, true)
	// Interstage 1-2 ring (trim)
	mrktAddFrustum(trim, 0, 0, 0.44*H, 0.485*H, rCore1*1.02, rCore2*1.02, segs, true, true, true)
	// Stage 2 core tank (0.485*H..0.72*H)
	mrktAddFrustum(hull, 0, 0, 0.485*H, 0.72*H, rCore2, rCore2, segs, true, true, true)
	// Payload adapter / upper interstage collar (trim)
	mrktAddFrustum(trim, 0, 0, 0.72*H, 0.75*H, rCore2*1.02, rFairing, segs, true, true, true)

	// Payload fairing (0.75*H..0.96*H) + launch escape / telemetry tower to 1.00*H
	fairingProf := []mrktProfilePt{
		{r: rFairing, y: 0.75 * H},
		{r: rFairing, y: 0.835 * H},
		{r: rFairing * 0.86, y: 0.885 * H},
		{r: rFairing * 0.56, y: 0.930 * H},
		{r: rFairing * 0.22, y: 0.960 * H},
		{r: 0.008 * H, y: 0.970 * H},
	}
	mrktAddLathe(hull, 0, 0, fairingProf, segs, false, true, true)
	// Nose mast to exact H
	mrktAddFrustum(engine, 0, 0, 0.968*H, 1.00*H, 0.008*H, 0.0025*H, 10, false, true, true)

	// Cluster of 5 bell engine nozzles under Stage 1 (1 center + 4 surrounding)
	mrktAddEngineBell(engine, 0, 0, 0.004*H, 0.052*H, 0.015*H, 0.026*H, 16)
	mrktAddExhaustCore(glow, 0, 0, 0.002*H, 0.025*H, 0.019*H, cfg.lit, 12)
	ringR := 0.044 * H
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ex := ringR * math.Cos(ang)
		ez := ringR * math.Sin(ang)
		mrktAddEngineBell(engine, ex, ez, 0.004*H, 0.050*H, 0.012*H, 0.022*H, 14)
		mrktAddExhaustCore(glow, ex, ez, 0.002*H, 0.022*H, 0.016*H, cfg.lit, 10)
	}

	// Twin side Solid Rocket Boosters (SRBs) at +X and -X
	srbOffset := 0.125 * H
	srbR := 0.034 * H
	for _, side := range []float64{-1.0, 1.0} {
		sx := side * srbOffset
		mrktAddFrustum(hull, sx, 0, 0.06*H, 0.49*H, srbR, srbR, 18, true, true, true)
		// Orange SRB trim bands
		mrktAddFrustum(trim, sx, 0, 0.14*H, 0.17*H, srbR*1.03, srbR*1.03, 18, false, false, true)
		mrktAddFrustum(trim, sx, 0, 0.44*H, 0.47*H, srbR*1.03, srbR*1.03, 18, false, false, true)
		// Conical SRB nosecone
		mrktAddFrustum(trim, sx, 0, 0.49*H, 0.575*H, srbR, 0.0, 18, false, false, true)
		// SRB engine nozzle + exhaust glow
		mrktAddEngineBell(engine, sx, 0, 0.010*H, 0.062*H, 0.014*H, 0.028*H, 16)
		mrktAddExhaustCore(glow, sx, 0, 0.004*H, 0.028*H, 0.020*H, cfg.lit, 12)
		// Attachment struts to core
		mrktAddStrut(engine, mrktVec3{side * rCore1 * 0.95, 0.12 * H, 0}, mrktVec3{sx - side*srbR*0.9, 0.12 * H, 0}, 0.008*H, 0.008*H, 8)
		mrktAddStrut(engine, mrktVec3{side * rCore1 * 0.95, 0.45 * H, 0}, mrktVec3{sx - side*srbR*0.9, 0.45 * H, 0}, 0.008*H, 0.008*H, 8)
	}

	// Radial stabilizer tail fins on the aft skirt touching Y = 0 (count = cfg.fins)
	for i := 0; i < cfg.fins; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(cfg.fins) + math.Pi/float64(cfg.fins)
		mrktAddFinQuad(trim, [4][2]float64{
			{rCore1 * 0.95, 0.0},
			{rCore1 * 1.65, 0.0},
			{rCore1 * 1.45, 0.055 * H},
			{rCore1 * 0.95, 0.105 * H},
		}, 0.010*H, ang)
	}
}

func mrktBuildBooster(hull, trim, engine, glow *mrktPartBuilder, cfg mrktNormalizedOpts) {
	H := cfg.height
	segs := 24
	rBody := 0.078 * H

	// Main booster cylindrical tank (0.10*H..0.82*H)
	mrktAddFrustum(hull, 0, 0, 0.10*H, 0.82*H, rBody, rBody, segs, true, true, true)
	// Carbon-fiber dark interstage collar at top (0.82*H..1.00*H)
	mrktAddFrustum(trim, 0, 0, 0.82*H, 0.99*H, rBody*1.02, rBody*1.02, segs, true, true, true)
	// Top lip ring
	mrktAddFrustum(engine, 0, 0, 0.985*H, 1.00*H, rBody*1.05, rBody*1.05, segs, true, true, true)
	// Lower black raceway / thermal protection skirt (0.07*H..0.12*H)
	mrktAddFrustum(trim, 0, 0, 0.07*H, 0.12*H, rBody*1.04, rBody*1.02, segs, true, true, true)

	// Central engine skirt + cluster of 1 center + 6 outer engine bells
	mrktAddEngineBell(engine, 0, 0, 0.025*H, 0.075*H, 0.016*H, 0.026*H, 16)
	mrktAddExhaustCore(glow, 0, 0, 0.010*H, 0.040*H, 0.020*H, cfg.lit, 12)
	for i := 0; i < 6; i++ {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		ex := 0.048 * H * math.Cos(ang)
		ez := 0.048 * H * math.Sin(ang)
		mrktAddEngineBell(engine, ex, ez, 0.030*H, 0.072*H, 0.011*H, 0.019*H, 12)
	}

	// Deployed carbon-fiber landing legs + hydraulic struts + top grid-fins (count = cfg.fins)
	for i := 0; i < cfg.fins; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(cfg.fins) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Hinged lower fairing leg blade extending outward to footpad at Y = 0
		mrktAddFinQuad(trim, [4][2]float64{
			{0.235 * H, 0.008 * H},
			{0.265 * H, 0.008 * H},
			{rBody * 1.05, 0.165 * H},
			{rBody * 0.98, 0.105 * H},
		}, 0.028*H, ang)

		// Circular footpad resting flat at Y = 0
		fx := 0.250 * H * ca
		fz := 0.250 * H * sa
		mrktAddFrustum(engine, fx, fz, 0.0, 0.014*H, 0.032*H, 0.022*H, 12, true, true, false)

		// Upper telescoping hydraulic deployment strut from tank wall down to leg mid-point
		mrktAddStrut(engine,
			mrktVec3{rBody * 0.98 * ca, 0.31 * H, rBody * 0.98 * sa},
			mrktVec3{0.195 * H * ca, 0.065 * H, 0.195 * H * sa},
			0.009*H, 0.007*H, 8)

		// Top deployed grid-fin paddle near y = 0.87*H
		ux := mrktVec3{ca, 0, sa}
		uy := mrktVec3{0, 1, 0}
		uz := mrktVec3{-sa, 0, ca}
		// Hinge actuator block
		mrktAddOrientedBox(engine, mrktVec3{(rBody + 0.012*H) * ca, 0.87 * H, (rBody + 0.012*H) * sa}, ux, uy, uz, 0.014*H, 0.014*H, 0.016*H)
		// Waffle grid-fin frame (outer bars + inner cross-ribs)
		gfR := rBody + 0.062*H
		gfCenter := mrktVec3{gfR * ca, 0.87 * H, gfR * sa}
		// Left & right longitudinal rails
		mrktAddOrientedBox(engine, mrktAdd(gfCenter, mrktScale(uz, 0.028*H)), ux, uy, uz, 0.044*H, 0.007*H, 0.005*H)
		mrktAddOrientedBox(engine, mrktAdd(gfCenter, mrktScale(uz, -0.028*H)), ux, uy, uz, 0.044*H, 0.007*H, 0.005*H)
		// Center longitudinal rib
		mrktAddOrientedBox(engine, gfCenter, ux, uy, uz, 0.044*H, 0.006*H, 0.004*H)
		// Transverse grid bars
		for _, frac := range []float64{-0.040, -0.013, 0.013, 0.040} {
			mrktAddOrientedBox(engine, mrktAdd(gfCenter, mrktScale(ux, frac*H)), ux, uy, uz, 0.004*H, 0.007*H, 0.030*H)
		}
	}
}

func mrktBuildLander(hull, trim, engine, glow *mrktPartBuilder, cfg mrktNormalizedOpts) {
	H := cfg.height

	// Octagonal gold-foil descent stage (y = 0.24*H..0.52*H, 8-sided flat prism with beveled chamfers)
	descProf := []mrktProfilePt{
		{r: 0.235 * H, y: 0.24 * H},
		{r: 0.285 * H, y: 0.275 * H},
		{r: 0.285 * H, y: 0.495 * H},
		{r: 0.255 * H, y: 0.525 * H},
	}
	mrktAddLathe(trim, 0, 0, descProf, 8, true, true, false)

	// Dark equipment bay ribs around the octagonal base
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		ux := mrktVec3{ca, 0, sa}
		uy := mrktVec3{0, 1, 0}
		uz := mrktVec3{-sa, 0, ca}
		mrktAddOrientedBox(engine, mrktVec3{0.270 * H * ca, 0.385 * H, 0.270 * H * sa}, ux, uy, uz, 0.018*H, 0.085*H, 0.055*H)
	}

	// Central descent engine bell (y = 0.09*H..0.24*H) + optional glowing thruster core
	mrktAddEngineBell(engine, 0, 0, 0.095*H, 0.245*H, 0.042*H, 0.092*H, 18)
	mrktAddExhaustCore(glow, 0, 0, 0.035*H, 0.125*H, 0.065*H, cfg.lit, 14)

	// Splayed spider landing-pad struts (count = cfg.fins, default 4) resting flat at Y = 0
	for i := 0; i < cfg.fins; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(cfg.fins) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx, tz := -sa, ca

		footX := 0.49 * H * ca
		footZ := 0.49 * H * sa
		// Circular dish landing footpad resting cleanly at Y = 0
		mrktAddFrustum(trim, footX, footZ, 0.0, 0.022*H, 0.072*H, 0.056*H, 14, true, true, false)

		// Primary diagonal shock-absorber leg strut from upper descent corner to footpad
		topAnchor := mrktVec3{0.265 * H * ca, 0.47 * H, 0.265 * H * sa}
		midJoint := mrktVec3{0.395 * H * ca, 0.21 * H, 0.395 * H * sa}
		footAnchor := mrktVec3{footX, 0.020 * H, footZ}
		mrktAddStrut(engine, topAnchor, footAnchor, 0.015*H, 0.013*H, 10)

		// Twin lower V-brace struts from descent base sides to midJoint
		braceL := mrktVec3{0.255*H*ca + 0.085*H*tx, 0.27 * H, 0.255*H*sa + 0.085*H*tz}
		braceR := mrktVec3{0.255*H*ca - 0.085*H*tx, 0.27 * H, 0.255*H*sa - 0.085*H*tz}
		mrktAddStrut(engine, braceL, midJoint, 0.010*H, 0.010*H, 8)
		mrktAddStrut(engine, braceR, midJoint, 0.010*H, 0.010*H, 8)
	}

	// Faceted angular ascent cabin (y = 0.52*H..0.89*H)
	ascentProf := []mrktProfilePt{
		{r: 0.205 * H, y: 0.52 * H},
		{r: 0.235 * H, y: 0.59 * H},
		{r: 0.230 * H, y: 0.78 * H},
		{r: 0.175 * H, y: 0.89 * H},
	}
	mrktAddLathe(hull, 0, 0, ascentProf, 6, true, true, false)

	// Forward angular cockpit bulkhead on +Z face
	mrktAddBox(hull, 0, 0.71*H, 0.165*H, 0.255*H, 0.255*H, 0.155*H)
	// Side ascent propellant tank pods at +X and -X
	mrktAddFrustum(hull, 0.205*H, -0.02*H, 0.57*H, 0.78*H, 0.085*H, 0.075*H, 12, true, true, false)
	mrktAddFrustum(hull, -0.205*H, -0.02*H, 0.57*H, 0.78*H, 0.085*H, 0.075*H, 12, true, true, false)

	// Twin canted triangular viewport windows on the forward +Z bulkhead!
	zWin := 0.244 * H
	for _, side := range []float64{-1.0, 1.0} {
		// Dark triangular bezel frame slightly behind the glow pane
		bz0 := mrktVec3{side * 0.016 * H, 0.715 * H, zWin}
		bz1 := mrktVec3{side * 0.105 * H, 0.700 * H, zWin}
		bz2 := mrktVec3{side * 0.048 * H, 0.798 * H, zWin}
		if side < 0 {
			engine.AddFlatTri(bz0, bz2, bz1, [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
		} else {
			engine.AddFlatTri(bz0, bz1, bz2, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		}
		// Inner glowing triangular viewport glass facing +Z
		zG := zWin + 0.005*H
		g0 := mrktVec3{side * 0.024 * H, 0.722 * H, zG}
		g1 := mrktVec3{side * 0.093 * H, 0.710 * H, zG}
		g2 := mrktVec3{side * 0.049 * H, 0.786 * H, zG}
		if side < 0 {
			glow.AddFlatTri(g0, g2, g1, [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
		} else {
			glow.AddFlatTri(g0, g1, g2, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		}
	}

	// Forward square EVA hatch below windows
	mrktAddBox(engine, 0, 0.625*H, 0.244*H, 0.088*H, 0.085*H, 0.014*H)

	// Top docking hatch ring + steerable S-band radar dish + whip antenna reaching exact Y = H
	mrktAddFrustum(engine, 0, 0, 0.885*H, 0.930*H, 0.088*H, 0.080*H, 16, true, true, true)
	// Radar dish mast and dish
	mrktAddStrut(engine, mrktVec3{0.06 * H, 0.89 * H, 0.06 * H}, mrktVec3{0.10 * H, 0.96 * H, 0.08 * H}, 0.008*H, 0.007*H, 8)
	dishProf := []mrktProfilePt{
		{r: 0.012 * H, y: 0.945 * H},
		{r: 0.055 * H, y: 0.975 * H},
		{r: 0.062 * H, y: 0.985 * H},
	}
	mrktAddLathe(trim, 0.10*H, 0.08*H, dishProf, 14, true, true, true)
	// Vertical whip antenna to exact H
	mrktAddFrustum(engine, -0.07*H, -0.03*H, 0.89*H, 1.00*H, 0.006*H, 0.003*H, 8, false, true, true)
}

func mrktBuildMissile(hull, trim, engine, glow *mrktPartBuilder, cfg mrktNormalizedOpts) {
	H := cfg.height
	segs := 24
	rBody := 0.086 * H

	// Boat-tail aft taper (0.08*H..0.14*H)
	mrktAddFrustum(engine, 0, 0, 0.08*H, 0.14*H, rBody*0.76, rBody, segs, true, false, true)
	// Lower main airframe (0.14*H..0.44*H)
	mrktAddFrustum(hull, 0, 0, 0.14*H, 0.44*H, rBody, rBody, segs, false, false, true)
	// Mid-body stage collar ring
	mrktAddFrustum(engine, 0, 0, 0.44*H, 0.465*H, rBody*1.03, rBody*1.03, segs, true, true, true)
	// Upper airframe (0.465*H..0.68*H)
	mrktAddFrustum(hull, 0, 0, 0.465*H, 0.68*H, rBody, rBody, segs, false, false, true)
	// Warhead warning stripe band (trim, 0.68*H..0.73*H)
	mrktAddFrustum(trim, 0, 0, 0.68*H, 0.73*H, rBody, rBody*0.92, segs, false, false, true)
	// Conical warhead nosecone (0.73*H..0.96*H)
	noseProf := []mrktProfilePt{
		{r: rBody * 0.92, y: 0.73 * H},
		{r: rBody * 0.68, y: 0.82 * H},
		{r: rBody * 0.36, y: 0.91 * H},
		{r: rBody * 0.14, y: 0.96 * H},
	}
	mrktAddLathe(hull, 0, 0, noseProf, segs, false, false, true)
	// Hardened metallic warhead tip to exact Y = H
	mrktAddFrustum(engine, 0, 0, 0.96*H, 1.00*H, rBody*0.14, 0.0, segs, false, false, true)

	// External avionics cable raceway spine along +Z
	mrktAddBox(engine, 0, 0.41*H, rBody+0.008*H, 0.022*H, 0.50*H, 0.016*H)

	// Aft booster exhaust bell (0.02*H..0.09*H) + glowing exhaust core
	mrktAddEngineBell(engine, 0, 0, 0.022*H, 0.090*H, rBody*0.42, rBody*0.72, 20)
	mrktAddExhaustCore(glow, 0, 0, 0.005*H, 0.048*H, rBody*0.52, cfg.lit, 16)

	// Cruciform tail control fins (count = cfg.fins, default 4) grounded at Y = 0
	for i := 0; i < cfg.fins; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(cfg.fins)
		mrktAddFinQuad(trim, [4][2]float64{
			{rBody * 0.74, 0.0},
			{rBody * 2.35, 0.0},
			{rBody * 2.15, 0.10 * H},
			{rBody * 0.96, 0.28 * H},
		}, 0.014*H, ang)

		// Small forward guidance canards near y = 0.62*H
		mrktAddFinQuad(engine, [4][2]float64{
			{rBody * 0.96, 0.59 * H},
			{rBody * 1.48, 0.59 * H},
			{rBody * 1.38, 0.63 * H},
			{rBody * 0.96, 0.67 * H},
		}, 0.009*H, ang)
	}
}

// BuildMeshRocket constructs a deterministic multi-material procedural rocket in memory.
func BuildMeshRocket(opts MeshRocketOptions) (*scenemodel.Built, MeshRocketReport, error) {
	cfg, err := mrktNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRocketReport{}, err
	}

	hull := &mrktPartBuilder{}
	trim := &mrktPartBuilder{}
	engine := &mrktPartBuilder{}
	glow := &mrktPartBuilder{}

	switch cfg.style {
	case MeshRocketRetro:
		mrktBuildRetro(hull, trim, engine, glow, cfg)
	case MeshRocketOrbital:
		mrktBuildOrbital(hull, trim, engine, glow, cfg)
	case MeshRocketBooster:
		mrktBuildBooster(hull, trim, engine, glow, cfg)
	case MeshRocketLander:
		mrktBuildLander(hull, trim, engine, glow, cfg)
	case MeshRocketMissile:
		mrktBuildMissile(hull, trim, engine, glow, cfg)
	}

	builders := []*mrktPartBuilder{hull, trim, engine, glow}

	// Ground strictly at Y = 0 across all parts.
	rawMinY := math.Inf(1)
	for _, bk := range builders {
		for _, p := range bk.positions {
			if float64(p.Y) < rawMinY {
				rawMinY = float64(p.Y)
			}
		}
	}
	if mrktIsFinite(rawMinY) && math.Abs(rawMinY) > 1e-7 {
		shift := float32(rawMinY)
		for _, bk := range builders {
			for i := range bk.positions {
				bk.positions[i].Y -= shift
			}
		}
	}

	var glowMat scenemodel.Material
	if cfg.lit {
		g := cfg.spec.emissiveGain
		glowMat = scenemodel.Material{
			Name:      "rocket_glow",
			BaseColor: math3d.Vec4{X: cfg.glowLin[0], Y: cfg.glowLin[1], Z: cfg.glowLin[2], W: 1},
			Metallic:  0.0,
			Roughness: 0.15,
			Emissive: math3d.Vec3{
				X: cfg.glowLin[0] * g,
				Y: cfg.glowLin[1] * g,
				Z: cfg.glowLin[2] * g,
			},
		}
	} else {
		glowMat = scenemodel.Material{
			Name: "rocket_glow",
			BaseColor: math3d.Vec4{
				X: cfg.glowLin[0] * 0.20,
				Y: cfg.glowLin[1] * 0.20,
				Z: cfg.glowLin[2] * 0.20,
				W: 1,
			},
			Metallic:  0.15,
			Roughness: 0.45,
		}
	}

	type bucket struct {
		name    string
		builder *mrktPartBuilder
		mat     scenemodel.Material
	}
	buckets := []bucket{
		{
			name:    "rocket_hull",
			builder: hull,
			mat: scenemodel.Material{
				Name:      "rocket_hull",
				BaseColor: math3d.Vec4{X: cfg.hullLin[0], Y: cfg.hullLin[1], Z: cfg.hullLin[2], W: 1},
				Metallic:  cfg.spec.hullMetal,
				Roughness: cfg.spec.hullRough,
			},
		},
		{
			name:    "rocket_trim",
			builder: trim,
			mat: scenemodel.Material{
				Name:      "rocket_trim",
				BaseColor: math3d.Vec4{X: cfg.trimLin[0], Y: cfg.trimLin[1], Z: cfg.trimLin[2], W: 1},
				Metallic:  cfg.spec.trimMetal,
				Roughness: cfg.spec.trimRough,
			},
		},
		{
			name:    "rocket_engine",
			builder: engine,
			mat: scenemodel.Material{
				Name:      "rocket_engine",
				BaseColor: math3d.Vec4{X: cfg.engineLin[0], Y: cfg.engineLin[1], Z: cfg.engineLin[2], W: 1},
				Metallic:  cfg.spec.engineMetal,
				Roughness: cfg.spec.engineRough,
			},
		},
		{
			name:    "rocket_glow",
			builder: glow,
			mat:     glowMat,
		},
	}

	minY := math.Inf(1)
	maxY := math.Inf(-1)
	totalVerts := 0
	totalTris := 0
	parts := make([]scenemodel.Part, 0, len(buckets))
	matNames := make(map[uint32]string, len(buckets))

	for idx, bk := range buckets {
		if len(bk.builder.indices) == 0 {
			continue
		}
		for _, p := range bk.builder.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
		totalTris += len(bk.builder.indices) / 3

		id := uint32(idx + 1)
		matNames[id] = bk.name
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.builder.positions,
				Normals:   bk.builder.normals,
				UVs:       bk.builder.uvs,
				Indices:   bk.builder.indices,
			}),
			MeshID:     id,
			Material:   bk.mat,
			MaterialID: id,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
	}

	const nodeName = "mesh_rocket"
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshRocketReport{}, err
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

	report := MeshRocketReport{
		Style:     string(cfg.style),
		Height:    cfg.height,
		Fins:      cfg.fins,
		Lit:       cfg.lit,
		HullColor: cfg.hullHex,
		TrimColor: cfg.trimHex,
		GlowColor: cfg.glowHex,
		Materials: len(parts),
		Vertices:  totalVerts,
		Triangles: totalTris,
		MinY:      minY,
		MaxY:      maxY,
	}
	return built, report, nil
}

// WriteMeshRocketGLB generates a procedural rocket and writes it as a binary glTF (.glb) file.
func WriteMeshRocketGLB(outPath string, opts MeshRocketOptions) (MeshRocketReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshRocketReport{}, fmt.Errorf("gen mesh rocket: output path is empty")
	}
	built, report, err := BuildMeshRocket(opts)
	if err != nil {
		return MeshRocketReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRocketReport{}, fmt.Errorf("gen mesh rocket: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRocketReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshRocketReport{}, err
	}
	report.Output = outPath
	return report, nil
}
