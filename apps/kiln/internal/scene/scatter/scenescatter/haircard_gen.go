package scenescatter

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Supported modes and hairstyle presets for kiln haircard.
const (
	HairCardModeCards     = "cards"
	HairCardModeFurShells = "fur-shells"

	HairStyleBob      = "bob"
	HairStyleLong     = "long"
	HairStyleSpiky    = "spiky"
	HairStylePonytail = "ponytail"
	HairStyleMohawk   = "mohawk"
)

// Hair-card and fur-shell defaults and bounds.
const (
	DefaultHairCardStrands   = 32
	MaxHairCardStrands       = 1024
	DefaultHairCardSegments  = 8
	MinHairCardSegments      = 2
	MaxHairCardSegments      = 64
	DefaultHairCardSeed      = int64(42)
	DefaultHairCardColor     = "#3b2618"
	DefaultHairCardRoughness = 0.45
	MaxHairCardAtlasTiles    = 16

	DefaultFurShellLayers = 8
	MinFurShellLayers     = 2
	MaxFurShellLayers     = 64
	DefaultFurShellLength = 0.04
)

// HairCardSpec configures procedural real-time game hair-card strip generation.
type HairCardSpec struct {
	Name     string   `json:"name,omitempty"`
	Style    string   `json:"style,omitempty"`
	HeadPath string   `json:"headPath,omitempty"`
	Strands  int      `json:"strands,omitempty"`
	Width    float64  `json:"width,omitempty"`
	Length   float64  `json:"length,omitempty"`
	Segments int      `json:"segments,omitempty"`
	Curl     *float64 `json:"curl,omitempty"`
	Gravity  *float64 `json:"gravity,omitempty"`
	Seed     int64    `json:"seed,omitempty"`
	Color    string   `json:"color,omitempty"`
	// AtlasTiles splits U into that many equal tiles, matching texhaircard -tiles, and gives each strand one of them; 0 or 1 keeps U across the whole texture.
	AtlasTiles int `json:"atlasTiles,omitempty"`
	// AtlasPath is a hair-card atlas PNG or JPEG embedded as the alpha-masked base colour texture.
	AtlasPath string `json:"atlasPath,omitempty"`
}

// HairCardStats summarizes a generated hair-card mesh.
type HairCardStats struct {
	Mode            string         `json:"mode"`
	Style           string         `json:"style"`
	CustomHead      bool           `json:"customHead"`
	Strands         int            `json:"strands"`
	Segments        int            `json:"segments"`
	Width           float64        `json:"width"`
	Length          float64        `json:"length"`
	Curl            float64        `json:"curl"`
	Gravity         float64        `json:"gravity"`
	Seed            int64          `json:"seed"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasTangents     bool           `json:"hasTangents"`
	HasVertexColors bool           `json:"hasVertexColors"`
	DoubleSided     bool           `json:"doubleSided"`
	AtlasTiles      int            `json:"atlasTiles,omitempty"`
	// TileStrands counts the strands mapped onto each atlas tile.
	TileStrands []int  `json:"tileStrands,omitempty"`
	Atlas       string `json:"atlas,omitempty"`
}

// FurShellSpec configures real-time concentric fur-shell layer generation over an input mesh.
type FurShellSpec struct {
	Name         string  `json:"name,omitempty"`
	Layers       int     `json:"layers,omitempty"`
	Length       float64 `json:"length,omitempty"`
	GravityDroop float64 `json:"gravityDroop,omitempty"`
	Color        string  `json:"color,omitempty"`
}

// FurShellStats summarizes a generated fur-shell mesh.
type FurShellStats struct {
	Mode            string         `json:"mode"`
	Layers          int            `json:"layers"`
	Length          float64        `json:"length"`
	GravityDroop    float64        `json:"gravityDroop"`
	SourceVertices  int            `json:"sourceVertices"`
	SourceTriangles int            `json:"sourceTriangles"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasTangents     bool           `json:"hasTangents"`
	HasVertexColors bool           `json:"hasVertexColors"`
	DoubleSided     bool           `json:"doubleSided"`
}

// hairRNG is a deterministic splitmix64/xorshift64* PRNG with no global state.
type hairRNG struct {
	state uint64
}

func NewHairRNG(seed int64) *hairRNG {
	s := uint64(seed) + 0x9e3779b97f4a7c15
	s = (s ^ (s >> 30)) * 0xbf58476d1ce4e5b9
	s = (s ^ (s >> 27)) * 0x94d049bb133111eb
	s ^= s >> 31
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &hairRNG{state: s}
}

func (r *hairRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

// float64 returns a deterministic value uniformly distributed in [0, 1).
func (r *hairRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

// rangeF returns a deterministic value in [lo, hi).
func (r *hairRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

// scalpSurface represents either the default human head ellipsoid or a custom mesh backed by surfaceBVH.
type ScalpSurface struct {
	Custom     bool       `json:"-" yaml:"-" xml:"-"`
	Center     [3]float64 `json:"-" yaml:"-" xml:"-"`
	Radii      [3]float64 `json:"-" yaml:"-" xml:"-"`
	MeanR      float64
	MaxR       float64
	Lo, Hi     [3]float64             `json:"-" yaml:"-" xml:"-"`
	Bvh        *scenecore7.SurfaceBVH `json:"-" yaml:"-" xml:"-"`
	TriNormals [][3]float64           `json:"-" yaml:"-" xml:"-"`
}

func NewDefaultScalp() *ScalpSurface {
	rx, ry, rz := 0.088, 0.112, 0.102
	return &ScalpSurface{
		Custom: false,
		Center: [3]float64{0, 0, 0},
		Radii:  [3]float64{rx, ry, rz},
		MeanR:  (rx + ry + rz) / 3.0,
		MaxR:   max(rx, max(ry, rz)),
		Lo:     [3]float64{-rx, -ry, -rz},
		Hi:     [3]float64{rx, ry, rz},
	}
}

// projectRoot conforms a spherical scalp direction (az, el) onto the head surface with radial offset.
// az = 0 faces +Z (front), az = ±pi faces -Z (back), el = pi/2 is +Y (crown).
func (s *ScalpSurface) projectRoot(az, el, offset float64) (pos, normal [3]float64) {
	ce := math.Cos(el)
	dir := [3]float64{ce * math.Sin(az), math.Sin(el), ce * math.Cos(az)}

	if !s.Custom {
		p := [3]float64{
			s.Center[0] + s.Radii[0]*dir[0],
			s.Center[1] + s.Radii[1]*dir[1],
			s.Center[2] + s.Radii[2]*dir[2],
		}
		n := HcNormalize([3]float64{
			dir[0] / s.Radii[0],
			dir[1] / s.Radii[1],
			dir[2] / s.Radii[2],
		})
		return HcAddScaled(p, n, offset), n
	}

	// Raycast inward from outside the bounding sphere to find the outermost scalp hit.
	rayOrigin := HcAddScaled(s.Center, dir, 3.0*s.MaxR)
	rayDir := [3]float64{-dir[0], -dir[1], -dir[2]}
	bestT := math.Inf(1)
	bestTri := int32(-1)
	s.Bvh.Walk(rayOrigin, rayDir, 0, 6.0*s.MaxR, func(ti int32) bool {
		if t, ok := scenecore6.RayTri(rayOrigin, rayDir, &s.Bvh.Tris[ti]); ok && t > 0 && t < bestT {
			bestT = t
			bestTri = ti
		}
		return true
	})
	if bestTri >= 0 {
		hit := HcAddScaled(rayOrigin, rayDir, bestT)
		n := s.TriNormals[bestTri]
		if scenecore3.Dot3(n, dir) < 0 {
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		return HcAddScaled(hit, n, offset), n
	}

	// Fallback: project from the ellipsoid approximation onto the closest BVH triangle.
	probe := [3]float64{
		s.Center[0] + s.Radii[0]*dir[0],
		s.Center[1] + s.Radii[1]*dir[1],
		s.Center[2] + s.Radii[2]*dir[2],
	}
	ti, _ := s.Bvh.Closest(probe, nil)
	if ti >= 0 {
		t := &s.Bvh.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(probe, t[0], t[1], t[2])
		n := s.TriNormals[ti]
		return HcAddScaled(q, n, offset), n
	}
	return HcAddScaled(probe, dir, offset), dir
}

// pushOutside keeps p cleanly outside the scalp surface by at least clearance metres.
func (s *ScalpSurface) pushOutside(p [3]float64, clearance float64) ([3]float64, bool) {
	if !s.Custom {
		u := [3]float64{
			(p[0] - s.Center[0]) / s.Radii[0],
			(p[1] - s.Center[1]) / s.Radii[1],
			(p[2] - s.Center[2]) / s.Radii[2],
		}
		r := HcLen(u)
		if r < 1e-9 {
			return [3]float64{s.Center[0], s.Center[1] + s.Radii[1] + clearance, s.Center[2]}, true
		}
		dir := [3]float64{u[0] / r, u[1] / r, u[2] / r}
		q := [3]float64{
			s.Center[0] + s.Radii[0]*dir[0],
			s.Center[1] + s.Radii[1]*dir[1],
			s.Center[2] + s.Radii[2]*dir[2],
		}
		n := HcNormalize([3]float64{
			dir[0] / s.Radii[0],
			dir[1] / s.Radii[1],
			dir[2] / s.Radii[2],
		})
		signed := scenecore3.Dot3(scenecore3.Sub3(p, q), n)
		if r < 1.0 || signed < clearance {
			return HcAddScaled(q, n, clearance), true
		}
		return p, false
	}

	ti, dist := s.Bvh.Closest(p, nil)
	if ti < 0 {
		return p, false
	}
	t := &s.Bvh.Tris[ti]
	q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	n := s.TriNormals[ti]
	signed := scenecore3.Dot3(scenecore3.Sub3(p, q), n)
	if dist < clearance || (signed < 0 && p[1] >= s.Lo[1] && dist < 0.75*s.MaxR) {
		return HcAddScaled(q, n, clearance), true
	}
	return p, false
}

// isOutside reports whether p lies outside the scalp surface (used in tests and validation).
func (s *ScalpSurface) IsOutside(p [3]float64, tol float64) bool {
	if !s.Custom {
		u := [3]float64{
			(p[0] - s.Center[0]) / s.Radii[0],
			(p[1] - s.Center[1]) / s.Radii[1],
			(p[2] - s.Center[2]) / s.Radii[2],
		}
		return HcLen(u) >= 1.0-tol
	}
	ti, dist := s.Bvh.Closest(p, nil)
	if ti < 0 {
		return true
	}
	t := &s.Bvh.Tris[ti]
	q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	n := s.TriNormals[ti]
	signed := scenecore3.Dot3(scenecore3.Sub3(p, q), n)
	if signed >= -tol {
		return true
	}
	return p[1] < s.Lo[1] || dist >= 0.75*s.MaxR
}

type styleDefaults struct {
	WidthRatio  float64 `json:"-" yaml:"-" xml:"-"`
	LengthRatio float64
	Curl        float64
	Gravity     float64 `json:"-" yaml:"-" xml:"-"`
	TipTaper    float64 `json:"-" yaml:"-" xml:"-"`
}

func HairStyleDefaults(style string) (styleDefaults, error) {
	switch style {
	case HairStyleBob:
		return styleDefaults{WidthRatio: 0.48, LengthRatio: 2.20, Curl: 0.08, Gravity: 1.0, TipTaper: 0.14}, nil
	case HairStyleLong:
		return styleDefaults{WidthRatio: 0.46, LengthRatio: 4.20, Curl: 0.16, Gravity: 1.0, TipTaper: 0.10}, nil
	case HairStyleSpiky:
		return styleDefaults{WidthRatio: 0.42, LengthRatio: 1.15, Curl: 0.0, Gravity: 0.12, TipTaper: 0.05}, nil
	case HairStylePonytail:
		return styleDefaults{WidthRatio: 0.44, LengthRatio: 3.20, Curl: 0.12, Gravity: 1.0, TipTaper: 0.09}, nil
	case HairStyleMohawk:
		return styleDefaults{WidthRatio: 0.36, LengthRatio: 1.35, Curl: 0.0, Gravity: 0.08, TipTaper: 0.05}, nil
	default:
		return styleDefaults{}, fmt.Errorf("scene: unsupported hair style %q (want bob, long, spiky, ponytail or mohawk)", style)
	}
}

type StrandPlan struct {
	RootPos     [3]float64 `json:"-" yaml:"-" xml:"-"`
	RootNormal  [3]float64 `json:"-" yaml:"-" xml:"-"`
	az          float64
	el          float64
	layer       int
	StrandID    float64 `json:"-" yaml:"-" xml:"-"`
	LengthScale float64 `json:"-" yaml:"-" xml:"-"`
	WidthScale  float64 `json:"-" yaml:"-" xml:"-"`
	curlPhase   float64
	isTail      bool // ponytail tail strands vs scalp-wrap strands
	tiePoint    [3]float64
}

func PlanHairStrands(style string, count int, scalp *ScalpSurface, rng *hairRNG) []StrandPlan {
	plans := make([]StrandPlan, 0, count)
	const goldenAngle = 2.39996322972865332

	switch style {
	case HairStyleMohawk:
		for i := range count {
			u := 0.5
			if count > 1 {
				u = float64(i) / float64(count-1)
			}
			// Sweep along sagittal arch from forehead hairline (angle ~ 0.35) over crown (pi/2) to nape (pi + 0.12).
			arch := 0.38 + u*(math.Pi-0.25)
			subRow := (i % 3) - 1 // -1, 0, +1
			latOff := float64(subRow) * 0.14 * scalp.Radii[0]
			// Direction in YZ plane with slight lateral offset.
			dirY := math.Sin(arch)
			dirZ := math.Cos(arch)
			az := math.Atan2(latOff, dirZ*scalp.Radii[2]+1e-6)
			if math.Abs(dirZ) < 1e-4 {
				az = math.Copysign(math.Pi/2, latOff)
			}
			el := math.Asin(max(-0.98, min(0.98, dirY)))
			layer := 0
			if subRow == 0 {
				layer = 2
			} else {
				layer = 1
			}
			offset := (0.008 + float64(layer)*0.012) * scalp.MeanR
			pos, nrm := scalp.projectRoot(az, el, offset)
			// Center crest is tallest; front/nape taper slightly for silhouette.
			env := 0.72 + 0.38*math.Sin(u*math.Pi)
			if subRow != 0 {
				env *= 0.78
			}
			plans = append(plans, StrandPlan{
				RootPos:     pos,
				RootNormal:  nrm,
				az:          az,
				el:          el,
				layer:       layer,
				StrandID:    rng.Float64(),
				LengthScale: env * rng.RangeF(0.90, 1.10),
				WidthScale:  rng.RangeF(0.85, 1.15),
				curlPhase:   rng.RangeF(0, 2*math.Pi),
			})
		}

	case HairStylePonytail:
		// Tie point positioned behind the upper-back of the head.
		tiePos, tieNrm := scalp.projectRoot(math.Pi, 0.22, 0.10*scalp.MeanR)
		tiePoint := HcAddScaled(tiePos, tieNrm, 0.04*scalp.MeanR)

		tailCount := max(1, (count*45)/100)
		wrapCount := count - tailCount

		// Scalp wrap strands converging toward the tie point.
		for i := range wrapCount {
			az, el, layer := sampleScalpPoint(i, wrapCount, rng)
			offset := (0.008 + float64(layer)*0.014) * scalp.MeanR
			pos, nrm := scalp.projectRoot(az, el, offset)
			plans = append(plans, StrandPlan{
				RootPos:     pos,
				RootNormal:  nrm,
				az:          az,
				el:          el,
				layer:       layer,
				StrandID:    rng.Float64(),
				LengthScale: rng.RangeF(0.95, 1.05),
				WidthScale:  rng.RangeF(0.95, 1.20),
				curlPhase:   rng.RangeF(0, 2*math.Pi),
				isTail:      false,
				tiePoint:    tiePoint,
			})
		}

		// Cascading ponytail strands originating from a tight ring around the tie point.
		for i := range tailCount {
			ang := float64(i)*goldenAngle + rng.RangeF(-0.15, 0.15)
			rad := scalp.MeanR * (0.06 + 0.10*math.Sqrt((float64(i)+0.5)/float64(tailCount)))
			layer := i % 3
			pos := [3]float64{
				tiePoint[0] + rad*math.Cos(ang),
				tiePoint[1] + rad*math.Sin(ang),
				tiePoint[2] - 0.02*scalp.MeanR*float64(layer),
			}
			pos, _ = scalp.pushOutside(pos, 0.02*scalp.MeanR)
			nrm := HcNormalize([3]float64{math.Cos(ang) * 0.45, math.Sin(ang)*0.35 + 0.15, -0.85})
			plans = append(plans, StrandPlan{
				RootPos:     pos,
				RootNormal:  nrm,
				az:          math.Pi + 0.35*math.Cos(ang),
				el:          0.15 + 0.25*math.Sin(ang),
				layer:       layer,
				StrandID:    rng.Float64(),
				LengthScale: rng.RangeF(0.82, 1.12),
				WidthScale:  rng.RangeF(0.80, 1.10),
				curlPhase:   rng.RangeF(0, 2*math.Pi),
				isTail:      true,
				tiePoint:    tiePoint,
			})
		}

	default:
		// bob, long, spiky: 3-layer Fibonacci-stratified coverage over the scalp dome (excluding face).
		for i := range count {
			az, el, layer := sampleScalpPoint(i, count, rng)
			offset := (0.008 + float64(layer)*0.016) * scalp.MeanR
			pos, nrm := scalp.projectRoot(az, el, offset)

			lenScale := rng.RangeF(0.88, 1.12)
			// Shorten front hairline bangs slightly for bob and long so they frame the face.
			if (style == HairStyleBob || style == HairStyleLong) && math.Abs(az) < 0.85 && el < 0.75 {
				lenScale *= 0.62
			}
			// Outer layer strands are slightly narrower and more varied for silhouette breakup.
			wScale := rng.RangeF(0.85, 1.15)
			if layer == 0 {
				wScale *= 1.15
			} else if layer == 2 {
				wScale *= 0.85
			}
			plans = append(plans, StrandPlan{
				RootPos:     pos,
				RootNormal:  nrm,
				az:          az,
				el:          el,
				layer:       layer,
				StrandID:    rng.Float64(),
				LengthScale: lenScale,
				WidthScale:  wScale,
				curlPhase:   rng.RangeF(0, 2*math.Pi),
			})
		}
	}
	return plans
}

// sampleScalpPoint deterministically places strand i of count across 3 concentric scalp layers,
// skipping the front face region (|az| < 0.90 && el < 0.48).
func sampleScalpPoint(i, count int, rng *hairRNG) (az, el float64, layer int) {
	const goldenAngle = 2.39996322972865332
	layer = i % 3
	// Stratified elevation from lower nape/sides (el ~ 0.08) up to crown (el ~ 1.46).
	frac := (float64(i) + 0.5) / float64(max(count, 1))
	sinEl := 0.08 + 0.91*frac
	el = math.Asin(max(-0.99, min(0.99, sinEl)))
	az = wrapAnglePi(float64(i)*goldenAngle + rng.RangeF(-0.12, 0.12))

	// Exclude the face zone: remap front-lower roots to the sides/back or higher forehead hairline.
	if math.Abs(az) < 0.92 && el < 0.52 {
		if i%4 == 0 {
			el = 0.54 + rng.RangeF(0.0, 0.25)
		} else {
			sign := 1.0
			if az < 0 {
				sign = -1.0
			}
			az = wrapAnglePi(sign * (0.95 + rng.RangeF(0.0, 1.9)))
		}
	}
	return az, el, layer
}

func TraceHairStrand(
	plan StrandPlan,
	style string,
	scalp *ScalpSurface,
	strandLen float64,
	segments int,
	curl, gravity float64,
	rng *hairRNG,
) [][3]float64 {
	spine := make([][3]float64, segments+1)
	spine[0] = plan.RootPos

	clearance := (0.008 + float64(plan.layer)*0.014) * scalp.MeanR

	// Special case: ponytail scalp-wrap strands smoothly hug the scalp from root to tie point.
	if style == HairStylePonytail && !plan.isTail {
		for k := 1; k <= segments; k++ {
			t := float64(k) / float64(segments)
			p := scenecore1.CVecLerp(plan.RootPos, plan.tiePoint, t)
			// Arch slightly outward mid-way before gathering tightly into the tie.
			arch := math.Sin(t*math.Pi) * (0.04 + 0.02*float64(plan.layer)) * scalp.MeanR
			p = HcAddScaled(p, HcNormalize(scenecore3.Sub3(p, scalp.Center)), arch)
			p, _ = scalp.pushOutside(p, clearance)
			spine[k] = p
		}
		return spine
	}

	stepLen := strandLen / float64(segments)
	if stepLen < 1e-6 {
		stepLen = 1e-6
	}

	// Initial tangent direction based on style.
	var dir [3]float64
	switch style {
	case HairStyleSpiky:
		dir = HcNormalize([3]float64{
			plan.RootNormal[0]*0.85 + rng.RangeF(-0.15, 0.15),
			plan.RootNormal[1]*0.85 + 0.35,
			plan.RootNormal[2]*0.85 - 0.18,
		})
	case HairStyleMohawk:
		dir = HcNormalize([3]float64{
			plan.RootNormal[0]*0.35 + rng.RangeF(-0.04, 0.04),
			plan.RootNormal[1]*0.95 + 0.25,
			plan.RootNormal[2] * 0.90,
		})
	case HairStylePonytail:
		// Tail strand: fans out slightly from tie then cascades down and back.
		dir = HcNormalize([3]float64{
			plan.RootNormal[0] * 0.55,
			plan.RootNormal[1]*0.40 + 0.15,
			-0.75,
		})
	default:
		// bob / long: emerge radially + slightly outward/back from face, then drape down.
		sideSweep := 0.0
		if math.Abs(plan.az) < 1.15 {
			sideSweep = math.Copysign(0.32, plan.az)
			if plan.az == 0 {
				sideSweep = 0.32
			}
		}
		dir = HcNormalize([3]float64{
			plan.RootNormal[0]*0.65 + sideSweep,
			plan.RootNormal[1]*0.35 - 0.15,
			plan.RootNormal[2]*0.65 - 0.12,
		})
	}

	gravVec := [3]float64{0, -1, 0}
	curlFreq := 2.0 * math.Pi * rng.RangeF(1.2, 2.2)

	for k := 1; k <= segments; k++ {
		t := float64(k) / float64(segments)

		// Apply gravity pull along -Y.
		gPull := gravity * (0.28 + 0.65*t)
		if style == HairStyleSpiky || style == HairStyleMohawk {
			gPull = gravity * (0.12 * t)
		}
		nextDir := HcAddScaled(dir, gravVec, gPull)

		// Bob curls gently inward near the tips to form a clean chin-length silhouette.
		if style == HairStyleBob && t > 0.65 {
			toCenterXZ := HcNormalize([3]float64{
				scalp.Center[0] - spine[k-1][0],
				0,
				scalp.Center[2] - spine[k-1][2],
			})
			nextDir = HcAddScaled(nextDir, toCenterXZ, 0.28*(t-0.65)/0.35)
		}

		// Optional helical/S-wave curl orthogonal to the strand direction.
		if curl > 0 {
			lat := scenecore3.Cross3(nextDir, [3]float64{0, 1, 0})
			if HcLen(lat) < 1e-5 {
				lat = scenecore3.Cross3(nextDir, [3]float64{1, 0, 0})
			}
			lat = HcNormalize(lat)
			out := HcNormalize(scenecore3.Cross3(lat, nextDir))
			amp := curl * (0.25 + 0.75*t)
			ang := t*curlFreq + plan.curlPhase
			nextDir = HcAddScaled(nextDir, lat, amp*math.Sin(ang))
			nextDir = HcAddScaled(nextDir, out, amp*0.55*math.Cos(ang))
		}

		nextDir = HcNormalize(nextDir)
		p := HcAddScaled(spine[k-1], nextDir, stepLen)
		p, pushed := scalp.pushOutside(p, clearance)
		spine[k] = p

		// Update tangent from the realized segment so the strand glides smoothly over the scalp.
		seg := scenecore3.Sub3(spine[k], spine[k-1])
		if HcLen(seg) > 1e-7 {
			if pushed {
				dir = HcNormalize(seg)
			} else {
				dir = nextDir
			}
		}
	}
	return spine
}

func EmitHairRibbon(
	spine [][3]float64,
	plan StrandPlan,
	scalp *ScalpSurface,
	width, tipTaper float64,
	positions, normals *[]math3d.Vec3,
	uvs *[]math3d.Vec2,
	vcolors *[]math3d.Vec4,
	indices *[]uint32,
	boundsMin, boundsMax *scenecore2.Vec,
) {
	n := len(spine)
	if n < 2 {
		return
	}
	baseVert := uint32(len(*positions))
	const across = 3
	uCoords := [across]float64{0.0, 0.5, 1.0}
	xOffsets := [across]float64{-0.5, 0.0, 0.5}
	archOffsets := [across]float64{0.0, 0.16, 0.0}
	edgeTilts := [across]float64{-0.22, 0.0, 0.22}

	var prevW [3]float64
	hasPrevW := false

	for k := range n {
		t := float64(k) / float64(n-1)

		// Spine tangent T.
		var T [3]float64
		switch {
		case k == 0:
			T = scenecore3.Sub3(spine[1], spine[0])
		case k == n-1:
			T = scenecore3.Sub3(spine[n-1], spine[n-2])
		default:
			T = scenecore3.Sub3(spine[k+1], spine[k-1])
		}
		if HcLen(T) < 1e-9 {
			T = [3]float64{0, -1, 0}
		} else {
			T = HcNormalize(T)
		}

		// Outward canopy direction O from head center.
		O := scenecore3.Sub3(spine[k], scalp.Center)
		if HcLen(O) < 1e-9 {
			O = plan.RootNormal
		} else {
			O = HcNormalize(O)
		}

		// Ribbon width vector W perpendicular to T and O so the card faces outward.
		W := scenecore3.Cross3(T, O)
		if HcLen(W) < 1e-5 {
			if hasPrevW {
				// Gram-Schmidt previous W against T.
				W = HcAddScaled(prevW, T, -scenecore3.Dot3(prevW, T))
			}
			if HcLen(W) < 1e-5 {
				ref := [3]float64{1, 0, 0}
				if math.Abs(scenecore3.Dot3(T, ref)) > 0.9 {
					ref = [3]float64{0, 0, 1}
				}
				W = scenecore3.Cross3(T, ref)
			}
		}
		W = HcNormalize(W)
		if hasPrevW && scenecore3.Dot3(W, prevW) < 0 {
			W = [3]float64{-W[0], -W[1], -W[2]}
		}
		prevW = W
		hasPrevW = true

		// Geometric ribbon normal Ngeom = W x T, oriented outward toward O.
		Ngeom := HcNormalize(scenecore3.Cross3(W, T))
		if scenecore3.Dot3(Ngeom, O) < 0 {
			W = [3]float64{-W[0], -W[1], -W[2]}
			prevW = W
			Ngeom = [3]float64{-Ngeom[0], -Ngeom[1], -Ngeom[2]}
		}

		// Outward canopy-blended smooth normal.
		Ncanopy := HcNormalize([3]float64{
			0.45*Ngeom[0] + 0.55*O[0],
			0.45*Ngeom[1] + 0.55*O[1],
			0.45*Ngeom[2] + 0.55*O[2],
		})

		// Smooth width taper: slightly tucked at root, full at mid, tapered cleanly at tip.
		wFactor := strandWidthProfile(t, tipTaper)
		curWidth := width * wFactor

		// Root AO mask in the third channel: darker at scalp root & inner layer, brighter toward tips.
		aoRoot := 0.25 + 0.75*smoothstep01(0.0, 0.45, t)
		aoLayer := 0.80 + 0.10*float64(plan.layer)
		ao := max(0.0, min(1.0, aoRoot*aoLayer))

		for j := range across {
			px := spine[k][0] + W[0]*(xOffsets[j]*curWidth) + Ngeom[0]*(archOffsets[j]*curWidth)
			py := spine[k][1] + W[1]*(xOffsets[j]*curWidth) + Ngeom[1]*(archOffsets[j]*curWidth)
			pz := spine[k][2] + W[2]*(xOffsets[j]*curWidth) + Ngeom[2]*(archOffsets[j]*curWidth)

			nrm := HcNormalize([3]float64{
				Ncanopy[0] + W[0]*edgeTilts[j],
				Ncanopy[1] + W[1]*edgeTilts[j],
				Ncanopy[2] + W[2]*edgeTilts[j],
			})

			*positions = append(*positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			*normals = append(*normals, math3d.Vec3{X: float32(nrm[0]), Y: float32(nrm[1]), Z: float32(nrm[2])})
			*uvs = append(*uvs, math3d.Vec2{X: float32(uCoords[j]), Y: float32(t)})
			*vcolors = append(*vcolors, math3d.Vec4{
				X: float32(t),
				Y: float32(plan.StrandID),
				Z: float32(ao),
				W: 1.0,
			})

			ExpandBounds(boundsMin, boundsMax, [3]float64{px, py, pz})
		}
	}

	// Stitch quads along the ribbon.
	// With W = T x O and N = W x T, triangles (v00, v01, v11) and (v00, v11, v10) have CCW normal +N.
	for k := 0; k < n-1; k++ {
		row0 := baseVert + uint32(k*across)
		row1 := baseVert + uint32((k+1)*across)
		for j := 0; j < across-1; j++ {
			v00 := row0 + uint32(j)
			v01 := row0 + uint32(j+1)
			v10 := row1 + uint32(j)
			v11 := row1 + uint32(j+1)
			*indices = append(*indices, v00, v01, v11, v00, v11, v10)
		}
	}
}

func strandWidthProfile(t, tipTaper float64) float64 {
	// Root swell from 0.85 -> 1.0 over t in [0, 0.2], then smooth cosine taper to tipTaper at t=1.
	if t < 0.2 {
		u := t / 0.2
		return 0.85 + 0.15*(u*(2-u))
	}
	u := (t - 0.2) / 0.8
	smooth := 0.5 * (1.0 + math.Cos(u*math.Pi))
	return tipTaper + (1.0-tipTaper)*smooth
}

func HcLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func HcNormalize(v [3]float64) [3]float64 {
	l := HcLen(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func HcAddScaled(a, b [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] + b[0]*s, a[1] + b[1]*s, a[2] + b[2]*s}
}

func wrapAnglePi(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

func smoothstep01(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := max(0.0, min(1.0, (x-edge0)/(edge1-edge0)))
	return t * t * (3.0 - 2.0*t)
}

func ExpandBounds(lo, hi *scenecore2.Vec, p [3]float64) {
	for a := range 3 {
		if p[a] < lo[a] {
			lo[a] = p[a]
		}
		if p[a] > hi[a] {
			hi[a] = p[a]
		}
	}
}

func RoundVec(v scenecore2.Vec) scenecore2.Vec {
	return scenecore2.Vec{Round6(v[0]), Round6(v[1]), Round6(v[2])}
}
