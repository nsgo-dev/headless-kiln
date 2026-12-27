package scenevetclinic

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// VColorField identifies a geometric field that BakeVertexColors can bake into COLOR_0.
type VColorField string

const (
	VColorNone      VColorField = ""
	VColorAO        VColorField = "ao"
	VColorCurvature VColorField = "curvature"
	VColorDirty     VColorField = "dirty"
	VColorHeight    VColorField = "height"
	VColorSlope     VColorField = "slope"
	VColorPosition  VColorField = "position"
	VColorNormal    VColorField = "normal"
	VColorSolid     VColorField = "solid"
	// VColorBaseColor is the colour the part's material draws at each vertex: base colour factor times existing vertex colours times the base colour texture read at the vertex's UV, so a textured asset can ship as vertex colours alone.
	VColorBaseColor VColorField = "basecolor"
	// VColorRandom is one deterministic random value per loose part (connected after welding UV and hard-edge splits), as Blender's Random per Island, for per-instance shader variation.
	VColorRandom VColorField = "random"
	// VColorRadial is the horizontal distance from the vertical axis through the centre of the model's bounds, 1 at the farthest vertex: with height and random, the inputs of a foliage wind shader.
	VColorRadial VColorField = "radial"
	// VColorAOHeight is ambient occlusion times height, darkening what is both occluded and low.
	VColorAOHeight VColorField = "ao-height"
	// VColorNoise is a 3-octave 3D value noise of the object-space position times -scale, varied by -seed.
	VColorNoise VColorField = "noise"
	// VColorChecker is a 3D checkerboard of unit cells in object space times -scale, 1 and 0.
	VColorChecker VColorField = "checker"
	// VColorMaterialID is one distinct colour per mesh part, from a 12-colour palette and then golden-ratio hues, for ID masks.
	VColorMaterialID VColorField = "material-id"
)

// IsScalarVColorField reports whether f bakes one grey value per vertex, which -ramp can tint.
func IsScalarVColorField(f VColorField) bool {
	switch f {
	case VColorAO, VColorCurvature, VColorDirty, VColorHeight, VColorSlope, VColorRadial, VColorAOHeight, VColorNoise, VColorChecker:
		return true
	default:
		return false
	}
}

const (
	DefaultVColorAOSamples = 32
	MinVColorAOSamples     = 16
	MaxVColorAOSamples     = 128
)

// VColorSolidValue holds a parsed solid RGBA color and whether alpha was explicitly provided.
type VColorSolidValue struct {
	Color    math3d.Vec4
	HasAlpha bool
}

// VColorChannels maps individual RGBA channels of COLOR_0 to geometric fields.
type VColorChannels struct {
	R VColorField
	G VColorField
	B VColorField
	A VColorField
}

// Any reports whether at least one channel is assigned a field.
func (c VColorChannels) Any() bool {
	return c.R != VColorNone || c.G != VColorNone || c.B != VColorNone || c.A != VColorNone
}

// VColorOptions configures vertex color baking, per-channel RGBA packing and post-ops.
type VColorOptions struct {
	// Bake fills RGB (and A for solid, else A=1) with one geometric field.
	// Mutually exclusive with Channels.
	Bake VColorField
	// Channels packs independent geometric fields into R, G, B and/or A.
	Channels VColorChannels
	// SolidColor is the uniform RGBA color used when Bake or a channel is VColorSolid.
	// When nil, defaults to opaque white (1, 1, 1, 1).
	SolidColor *VColorSolidValue
	// ChannelSolid optionally overrides SolidColor per channel (0=R, 1=G, 2=B, 3=A)
	// when inline solid:#hex specifications are used.
	ChannelSolid [4]*VColorSolidValue
	// Samples is the hemisphere ray count per vertex for AO (16..128, default 32).
	Samples int
	// AODistance limits AO ray length in world units; 0 means unlimited.
	AODistance float64
	// Smooth is the number of Laplacian vertex color smoothing iterations (>= 0).
	Smooth int
	// Invert inverts RGB channels (1 - c) while preserving A.
	Invert bool
	// HasLevels enables contrast remapping from [LevelsMin, LevelsMax] to [0, 1].
	HasLevels bool
	LevelsMin float64
	LevelsMax float64
	// Seed varies the per-island values of the random field.
	Seed int64
	// Gamma raises each channel levels covers to this power after levels; 0 or 1 leaves the values as they are.
	Gamma float64
	// Ramp, when set, tints a scalar Bake field after inversion from Ramp[0] at 0 to Ramp[1] at 1, alpha included.
	Ramp *[2]math3d.Vec4
	// Device traces the ao rays: cpu (bit-exact per GOARCH, the default when empty), gpu or auto.
	Device string
	// Mix, when HasMix, blends the result with the existing COLOR_0 (opaque white where there is none): 0 keeps the existing colours and 1 the baked ones.
	Mix    float64
	HasMix bool
	// Blend is how the result combines with the existing COLOR_0 at Mix: empty or replace fades to it, multiply to its product with the existing colours, and add adds it times Mix.
	Blend VColorBlend
	// Axis is the up axis of the height, slope, radial and ao-height fields: x, y or z, empty being y.
	Axis string
	// Scale multiplies object-space positions for the noise and checker fields; 0 means 1.
	Scale float64
	// Contrast, when HasContrast, scales each channel levels covers around 0.5 after Gamma.
	Contrast    float64
	HasContrast bool
	// Dirty is the dirty field of each part, a value per vertex, as authormeshcolorbake.DirtyVertexColors computes it. Without it dirty is curvature.
	Dirty map[*scenemodel.Part][]float64
}

// VColorReport summarizes what BakeVertexColors computed and wrote.
type VColorReport struct {
	Mode           string            `json:"mode"`
	Channels       map[string]string `json:"channels,omitempty"`
	PartsProcessed int               `json:"partsProcessed"`
	TotalVertices  int               `json:"totalVertices"`
	Samples        int               `json:"samples,omitempty"`
	Smooth         int               `json:"smooth,omitempty"`
	Invert         bool              `json:"invert,omitempty"`
	Levels         *[2]float64       `json:"levels,omitempty"`
	Islands        int               `json:"islands,omitempty"`
	MaterialsBaked int               `json:"materialsBaked,omitempty"`
	// Axis is the up axis of the height, slope, radial and ao-height fields when it is not y.
	Axis string `json:"axis,omitempty"`
	// Blend is how the colours combined with the existing ones when not by replacing them.
	Blend    string     `json:"blend,omitempty"`
	MinColor [4]float64 `json:"minColor"`
	MaxColor [4]float64 `json:"maxColor"`
	// Device is the device that traced the ao rays, empty without them.
	Device rendercore.DeviceInfo `json:"-"`
}

// ParseVColorField parses a field name (ao, ao-height, curvature, dirty, height, slope, radial, noise, checker, position, normal, basecolor, random, material-id, solid, solid:#rrggbb[aa], or #rrggbb[aa]).
func ParseVColorField(raw string) (VColorField, *VColorSolidValue, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return VColorNone, nil, errors.New("empty vertex color field")
	}
	if strings.HasPrefix(s, "#") {
		col, err := ParseHexColor(s)
		if err != nil {
			return VColorNone, nil, err
		}
		return VColorSolid, &col, nil
	}
	lower := strings.ToLower(s)
	if after, ok := strings.CutPrefix(lower, "solid:"); ok {
		col, err := ParseHexColor(after)
		if err != nil {
			return VColorNone, nil, fmt.Errorf("solid color: %w", err)
		}
		return VColorSolid, &col, nil
	}
	switch VColorField(lower) {
	case VColorAO, VColorAOHeight, VColorCurvature, VColorDirty, VColorHeight, VColorSlope, VColorRadial, VColorNoise, VColorChecker, VColorPosition, VColorNormal, VColorBaseColor, VColorRandom, VColorMaterialID, VColorSolid:
		return VColorField(lower), nil, nil
	default:
		return VColorNone, nil, fmt.Errorf("unknown vertex color field %q (want ao, ao-height, curvature, dirty, height, slope, radial, noise, checker, position, normal, basecolor, random, material-id or solid)", s)
	}
}

// ParseHexColor parses #rgb, #rgba, #rrggbb or #rrggbbaa (leading # optional) into linear [0, 1] RGBA.
func ParseHexColor(raw string) (VColorSolidValue, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	switch len(s) {
	case 3, 4:
		var exp strings.Builder
		exp.Grow(len(s) * 2)
		for i := range len(s) {
			exp.WriteByte(s[i])
			exp.WriteByte(s[i])
		}
		s = exp.String()
	case 6, 8:
	default:
		return VColorSolidValue{}, fmt.Errorf("invalid hex color %q (want #rrggbb or #rrggbbaa)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return VColorSolidValue{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	if len(s) == 6 {
		r := float32((v>>16)&0xFF) / 255.0
		g := float32((v>>8)&0xFF) / 255.0
		b := float32(v&0xFF) / 255.0
		return VColorSolidValue{
			Color:    math3d.Vec4{X: r, Y: g, Z: b, W: 1},
			HasAlpha: false,
		}, nil
	}
	r := float32((v>>24)&0xFF) / 255.0
	g := float32((v>>16)&0xFF) / 255.0
	b := float32((v>>8)&0xFF) / 255.0
	a := float32(v&0xFF) / 255.0
	return VColorSolidValue{
		Color:    math3d.Vec4{X: r, Y: g, Z: b, W: a},
		HasAlpha: true,
	}, nil
}

// ParseVColorLevels parses a "min,max" contrast remap range.
func ParseVColorLevels(raw string) (float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("want min,max (for example 0.2,0.8), got %q", raw)
	}
	lo, errLo := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	hi, errHi := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errLo != nil || errHi != nil || math.IsNaN(lo) || math.IsNaN(hi) || math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		return 0, 0, fmt.Errorf("invalid levels %q (want finite min,max)", raw)
	}
	if lo >= hi {
		return 0, 0, fmt.Errorf("levels min (%v) must be less than max (%v)", lo, hi)
	}
	return lo, hi, nil
}

func IsValidVColorField(f VColorField) bool {
	switch f {
	case VColorNone, VColorAO, VColorAOHeight, VColorCurvature, VColorDirty, VColorHeight, VColorSlope, VColorRadial, VColorNoise, VColorChecker, VColorPosition, VColorNormal, VColorBaseColor, VColorRandom, VColorMaterialID, VColorSolid:
		return true
	default:
		return false
	}
}

// NormalizeVColorField returns the field that computes f: without a mask of its own, hasDirty, dirty is curvature.
func NormalizeVColorField(f VColorField, hasDirty bool) VColorField {
	if f == VColorDirty && !hasDirty {
		return VColorCurvature
	}
	return f
}

type VcolorPartData struct {
	Part      *scenemodel.Part `json:"-" yaml:"-" xml:"-"`
	WPos      [][3]float64     `json:"-" yaml:"-" xml:"-"`
	WNorm     [][3]float64
	ObjMin    [3]float64
	ObjMax    [3]float64 `json:"-" yaml:"-" xml:"-"`
	Flip      bool       `json:"-" yaml:"-" xml:"-"`
	PartIndex int
	// base holds the linear basecolor field per vertex.
	Base []math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	// random holds the random field per vertex: one RGB triple per island, R doubling as its scalar.
	Random [][3]float64 `json:"-" yaml:"-" xml:"-"`
	// Radial holds the radial field per vertex.
	Radial []float64 `json:"-" yaml:"-" xml:"-"`
	// Dirty holds the dirty field per vertex.
	Dirty []float64 `json:"-" yaml:"-" xml:"-"`
}

func EvalBakeRGB(
	field VColorField,
	vi int,
	pd *VcolorPartData,
	fr VColorFrame,
	aoVals, curvVals []float64,
	solid VColorSolidValue,
) math3d.Vec4 {
	switch field {
	case VColorAO:
		v := float32(VcolorClamp01(aoVals[vi]))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorCurvature:
		v := float32(VcolorClamp01(curvVals[vi]))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorDirty:
		v := float32(VcolorClamp01(pd.Dirty[vi]))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorHeight:
		v := float32(evalHeight(pd.WPos[vi][fr.Axis], fr.Min, fr.Span))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorSlope:
		v := float32(VcolorClamp01(pd.WNorm[vi][fr.Axis]))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorNoise, VColorChecker:
		v := float32(evalPattern(field, vi, pd, fr))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorMaterialID:
		c := vcolorMaterialID(pd.PartIndex)
		return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
	case VColorRadial:
		v := float32(pd.Radial[vi])
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorAOHeight:
		v := float32(VcolorClamp01(aoVals[vi]) * evalHeight(pd.WPos[vi][fr.Axis], fr.Min, fr.Span))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorPosition:
		pos := pd.Part.Mesh.Positions[vi]
		return math3d.Vec4{
			X: float32(normAxis(float64(pos.X), pd.ObjMin[0], pd.ObjMax[0])),
			Y: float32(normAxis(float64(pos.Y), pd.ObjMin[1], pd.ObjMax[1])),
			Z: float32(normAxis(float64(pos.Z), pd.ObjMin[2], pd.ObjMax[2])),
			W: 1,
		}
	case VColorNormal:
		wn := pd.WNorm[vi]
		return math3d.Vec4{
			X: float32(VcolorClamp01(0.5*wn[0] + 0.5)),
			Y: float32(VcolorClamp01(0.5*wn[1] + 0.5)),
			Z: float32(VcolorClamp01(0.5*wn[2] + 0.5)),
			W: 1,
		}
	case VColorBaseColor:
		return pd.Base[vi]
	case VColorRandom:
		r := pd.Random[vi]
		return math3d.Vec4{X: float32(r[0]), Y: float32(r[1]), Z: float32(r[2]), W: 1}
	case VColorSolid:
		return solid.Color
	default:
		return math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
}

func EvalChannelScalar(
	field VColorField,
	ch int,
	vi int,
	pd *VcolorPartData,
	fr VColorFrame,
	aoVals, curvVals []float64,
	solid VColorSolidValue,
) float64 {
	switch field {
	case VColorAO:
		return VcolorClamp01(aoVals[vi])
	case VColorCurvature:
		return VcolorClamp01(curvVals[vi])
	case VColorDirty:
		return VcolorClamp01(pd.Dirty[vi])
	case VColorHeight:
		return evalHeight(pd.WPos[vi][fr.Axis], fr.Min, fr.Span)
	case VColorSlope:
		return VcolorClamp01(pd.WNorm[vi][fr.Axis])
	case VColorNoise, VColorChecker:
		return evalPattern(field, vi, pd, fr)
	case VColorMaterialID:
		if ch == 3 {
			return 1
		}
		return vcolorMaterialID(pd.PartIndex)[ch]
	case VColorRadial:
		return pd.Radial[vi]
	case VColorAOHeight:
		return VcolorClamp01(aoVals[vi]) * evalHeight(pd.WPos[vi][fr.Axis], fr.Min, fr.Span)
	case VColorPosition:
		pos := pd.Part.Mesh.Positions[vi]
		nx := normAxis(float64(pos.X), pd.ObjMin[0], pd.ObjMax[0])
		ny := normAxis(float64(pos.Y), pd.ObjMin[1], pd.ObjMax[1])
		nz := normAxis(float64(pos.Z), pd.ObjMin[2], pd.ObjMax[2])
		switch ch {
		case 0:
			return nx
		case 1:
			return ny
		case 2:
			return nz
		default:
			return (nx + ny + nz) / 3.0
		}
	case VColorNormal:
		wn := pd.WNorm[vi]
		switch ch {
		case 0:
			return VcolorClamp01(0.5*wn[0] + 0.5)
		case 1:
			return VcolorClamp01(0.5*wn[1] + 0.5)
		case 2:
			return VcolorClamp01(0.5*wn[2] + 0.5)
		default:
			return VcolorClamp01(0.5*wn[1] + 0.5)
		}
	case VColorBaseColor:
		c := pd.Base[vi]
		return VcolorClamp01(float64([4]float32{c.X, c.Y, c.Z, c.W}[ch]))
	case VColorRandom:
		return pd.Random[vi][0]
	case VColorSolid:
		switch ch {
		case 0:
			return float64(solid.Color.X)
		case 1:
			return float64(solid.Color.Y)
		case 2:
			return float64(solid.Color.Z)
		default:
			if solid.HasAlpha {
				return float64(solid.Color.W)
			}
			return float64(solid.Color.X+solid.Color.Y+solid.Color.Z) / 3.0
		}
	default:
		return 0
	}
}

// evalPattern evaluates the noise or checker field at vertex vi.
func evalPattern(field VColorField, vi int, pd *VcolorPartData, fr VColorFrame) float64 {
	scale := fr.Scale
	if scale == 0 {
		scale = 1
	}
	x, y, z := vcolorObjectPos(pd, vi, scale)
	if field == VColorChecker {
		return vcolorChecker(x, y, z)
	}
	return vcolorNoise(x, y, z, fr.Seed)
}

func evalHeight(y, minY, spanY float64) float64 {
	if spanY <= 1e-12 {
		return 0
	}
	return VcolorClamp01((y - minY) / spanY)
}

func normAxis(v, lo, hi float64) float64 {
	span := hi - lo
	if span <= 1e-12 {
		return 0
	}
	return VcolorClamp01((v - lo) / span)
}

func VcolorClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func VcolorVec3Len(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func ComputeWorldNormals(m *render3d.Mesh, wPos [][3]float64, normalMat math3d.Mat3, flip bool) [][3]float64 {
	n := len(wPos)
	out := make([][3]float64, n)
	if len(m.Normals) == n {
		for i, nrm := range m.Normals {
			wn := normalMat.MulVec3(nrm)
			if wn.LenSq() > 1e-12 {
				wn = wn.Norm()
				out[i] = [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}
			} else {
				out[i] = [3]float64{0, 1, 0}
			}
		}
		return out
	}
	scenecore2.ForEachTriangle(*m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		fn := scenecore3.Cross3(scenecore3.Sub3(wPos[i1], wPos[i0]), scenecore3.Sub3(wPos[i2], wPos[i0]))
		out[i0] = scenecore1.Add3(out[i0], fn)
		out[i1] = scenecore1.Add3(out[i1], fn)
		out[i2] = scenecore1.Add3(out[i2], fn)
	})
	for i := range out {
		out[i] = scenecore2.UnitVec3(out[i])
	}
	return out
}

// computeVertexAO traces deterministic cosine-weighted hemisphere rays per vertex against bvh, the vertices in parallel; each vertex's value depends only on its own rays.
func ComputeVertexAO(bvh *scenecore7.SurfaceBVH, wPos, wNorm [][3]float64, topo *WeldedTopo, samples int, eps, maxDist float64, partIndex int) []float64 {
	n := len(wPos)
	ao := make([]float64, n)
	invSamples := 1.0 / float64(samples)
	scenesculpt.Parallel(n, func(vi int) {
		dirs := make([][3]float64, samples)
		origin := VertexAORays(wPos, wNorm, topo, eps, partIndex, vi, dirs)
		unoccluded := 0
		for _, dir := range dirs {
			if !bvh.AnyHit(origin, dir, 1e-6, maxDist, -1) {
				unoccluded++
			}
		}
		ao[vi] = float64(unoccluded) * invSamples
	})
	return ao
}

// VertexAORays fills dirs with the cosine-weighted hemisphere directions ComputeVertexAO traces from vertex vi and returns the origin they share.
func VertexAORays(wPos, wNorm [][3]float64, topo *WeldedTopo, eps float64, partIndex, vi int, dirs [][3]float64) [3]float64 {
	invSamples := 1.0 / float64(len(dirs))
	p := wPos[vi]
	nrm := wNorm[vi]
	t, b := vcolorOrthoBasis(nrm)
	// Offset along the welded smooth normal so rays at hard-edged concave creases start strictly off all incident faces instead of lying on an adjacent perpendicular wall.
	biasNorm := nrm
	if topo != nil && vi < len(topo.vertToWeld) {
		wn := topo.weldNorm[topo.vertToWeld[vi]]
		if scenecore3.Dot3(wn, nrm) > 0 {
			biasNorm = wn
		}
	}
	origin := scenecore1.Add3(p, scenesculpt.Scale3(biasNorm, eps))
	phi0 := vcolorHashAngle(partIndex, vi)
	for s := range dirs {
		u1 := (float64(s) + 0.5) * invSamples
		u2 := radicalInverseVdC(uint32(s))
		r := math.Sqrt(u1)
		theta := 2.0*math.Pi*u2 + phi0
		lx := r * math.Cos(theta)
		ly := r * math.Sin(theta)
		lz := math.Sqrt(max(0.0, 1.0-u1))
		dirs[s] = scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(t, lx), scenesculpt.Scale3(b, ly)), scenesculpt.Scale3(nrm, lz))
	}
	return origin
}

func vcolorOrthoBasis(n [3]float64) (t, b [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.99 {
		up = [3]float64{1, 0, 0}
	}
	t = scenecore2.UnitVec3(scenecore3.Cross3(up, n))
	b = scenecore3.Cross3(n, t)
	return t, b
}

// radicalInverseVdC computes the base-2 Van der Corput radical inverse of bits in [0, 1).
func radicalInverseVdC(bits uint32) float64 {
	bits = (bits << 16) | (bits >> 16)
	bits = ((bits & 0x55555555) << 1) | ((bits & 0xAAAAAAAA) >> 1)
	bits = ((bits & 0x33333333) << 2) | ((bits & 0xCCCCCCCC) >> 2)
	bits = ((bits & 0x0F0F0F0F) << 4) | ((bits & 0xF0F0F0F0) >> 4)
	bits = ((bits & 0x00FF00FF) << 8) | ((bits & 0xFF00FF00) >> 8)
	return float64(bits) * (1.0 / 4294967296.0)
}

// vcolorHashAngle returns a deterministic azimuthal rotation in [0, 2*pi) for Cranley-Patterson decorrelation.
func vcolorHashAngle(partIndex, vi int) float64 {
	h := uint32(partIndex)*2654435761 ^ uint32(vi)*2246822519
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return (float64(h) / 4294967296.0) * 2.0 * math.Pi
}

// weldedTopo stores spatially welded vertex IDs, smoothed normals and sorted neighbor lists
// so curvature and Laplacian smoothing work seamlessly across UV and hard-edge splits.
type WeldedTopo struct {
	vertToWeld []int
	weldPos    [][3]float64
	weldNorm   [][3]float64
	neighbors  [][]int
}

func BuildWeldedTopology(wPos [][3]float64, m render3d.Mesh, flip bool) *WeldedTopo {
	n := len(wPos)
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range wPos {
		for a := range 3 {
			lo[a] = min(lo[a], p[a])
			hi[a] = max(hi[a], p[a])
		}
	}
	diag := VcolorVec3Len(scenecore3.Sub3(hi, lo))
	cell := max(1e-6, diag*1e-5)
	invCell := 1.0 / cell

	type gridKey [3]int64
	keyToWeld := make(map[gridKey]int, n)
	vertToWeld := make([]int, n)
	var weldPos [][3]float64

	for vi, p := range wPos {
		k := gridKey{
			int64(math.Round(p[0] * invCell)),
			int64(math.Round(p[1] * invCell)),
			int64(math.Round(p[2] * invCell)),
		}
		wid, ok := keyToWeld[k]
		if !ok {
			wid = len(weldPos)
			keyToWeld[k] = wid
			weldPos = append(weldPos, p)
		}
		vertToWeld[vi] = wid
	}

	numW := len(weldPos)
	weldNorm := make([][3]float64, numW)
	nbrSets := make([]map[int]struct{}, numW)

	addEdge := func(a, b int) {
		if a == b {
			return
		}
		if nbrSets[a] == nil {
			nbrSets[a] = make(map[int]struct{}, 6)
		}
		nbrSets[a][b] = struct{}{}
		if nbrSets[b] == nil {
			nbrSets[b] = make(map[int]struct{}, 6)
		}
		nbrSets[b][a] = struct{}{}
	}

	scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		w0, w1, w2 := vertToWeld[i0], vertToWeld[i1], vertToWeld[i2]
		if w0 == w1 || w1 == w2 || w2 == w0 {
			return
		}
		fn := scenecore3.Cross3(scenecore3.Sub3(weldPos[w1], weldPos[w0]), scenecore3.Sub3(weldPos[w2], weldPos[w0]))
		weldNorm[w0] = scenecore1.Add3(weldNorm[w0], fn)
		weldNorm[w1] = scenecore1.Add3(weldNorm[w1], fn)
		weldNorm[w2] = scenecore1.Add3(weldNorm[w2], fn)
		addEdge(w0, w1)
		addEdge(w1, w2)
		addEdge(w2, w0)
	})

	neighbors := make([][]int, numW)
	for w := range numW {
		weldNorm[w] = scenecore2.UnitVec3(weldNorm[w])
		if len(nbrSets[w]) == 0 {
			continue
		}
		list := make([]int, 0, len(nbrSets[w]))
		for nb := range nbrSets[w] {
			list = append(list, nb)
		}
		slices.Sort(list)
		neighbors[w] = list
	}

	return &WeldedTopo{
		vertToWeld: vertToWeld,
		weldPos:    weldPos,
		weldNorm:   weldNorm,
		neighbors:  neighbors,
	}
}

// computeVertexCurvature implements Blender's Dirty Vertex Colors: mean angle between the
// smoothed vertex normal and each incident edge direction, mapped to [0, 1] where 0.5 is flat,
// < 0.5 is concave (crevice dirt) and > 0.5 is convex (ridge / edge wear).
func ComputeVertexCurvature(topo *WeldedTopo, numVerts int) []float64 {
	numW := len(topo.weldPos)
	weldCurv := make([]float64, numW)
	for w := range numW {
		nbrs := topo.neighbors[w]
		if len(nbrs) == 0 {
			weldCurv[w] = 0.5
			continue
		}
		nrm := topo.weldNorm[w]
		pos := topo.weldPos[w]
		sumAngle := 0.0
		count := 0
		for _, nb := range nbrs {
			edge := scenecore3.Sub3(topo.weldPos[nb], pos)
			l := VcolorVec3Len(edge)
			if l <= 1e-12 {
				continue
			}
			dir := scenesculpt.Scale3(edge, 1.0/l)
			d := scenecore3.Dot3(nrm, dir)
			if d < -1 {
				d = -1
			} else if d > 1 {
				d = 1
			}
			sumAngle += math.Acos(d)
			count++
		}
		if count == 0 {
			weldCurv[w] = 0.5
		} else {
			weldCurv[w] = VcolorClamp01((sumAngle / float64(count)) / math.Pi)
		}
	}

	out := make([]float64, numVerts)
	for vi := range numVerts {
		out[vi] = weldCurv[topo.vertToWeld[vi]]
	}
	return out
}

// smoothVertexColors runs damped Laplacian smoothing across welded mesh neighbors.
func SmoothVertexColors(colors []math3d.Vec4, topo *WeldedTopo, iterations int) {
	numW := len(topo.weldPos)
	if numW == 0 || iterations <= 0 {
		return
	}
	cur := make([][4]float64, numW)
	counts := make([]int, numW)
	for vi, c := range colors {
		w := topo.vertToWeld[vi]
		cur[w][0] += float64(c.X)
		cur[w][1] += float64(c.Y)
		cur[w][2] += float64(c.Z)
		cur[w][3] += float64(c.W)
		counts[w]++
	}
	for w := range numW {
		if counts[w] > 0 {
			inv := 1.0 / float64(counts[w])
			for k := range 4 {
				cur[w][k] *= inv
			}
		}
	}

	next := make([][4]float64, numW)
	for range iterations {
		for w := range numW {
			nbrs := topo.neighbors[w]
			if len(nbrs) == 0 {
				next[w] = cur[w]
				continue
			}
			var sum [4]float64
			for _, nb := range nbrs {
				for k := range 4 {
					sum[k] += cur[nb][k]
				}
			}
			inv := 1.0 / float64(len(nbrs))
			for k := range 4 {
				next[w][k] = 0.5*cur[w][k] + 0.5*(sum[k]*inv)
			}
		}
		cur, next = next, cur
	}

	for vi := range colors {
		c := cur[topo.vertToWeld[vi]]
		colors[vi] = math3d.Vec4{
			X: float32(c[0]),
			Y: float32(c[1]),
			Z: float32(c[2]),
			W: float32(c[3]),
		}
	}
}

// vcolorIslandRandom labels the loose parts of topo in order of their lowest welded vertex and returns, per vertex, its island's three random values in [0, 1) and the island count. The values hash seed, partIndex and the island label, so they hold across runs and platforms.
func VcolorIslandRandom(topo *WeldedTopo, seed int64, partIndex int) ([][3]float64, int) {
	numW := len(topo.weldPos)
	label := make([]int, numW)
	for w := range label {
		label[w] = -1
	}
	islands := 0
	stack := make([]int, 0, 64)
	for w := range numW {
		if label[w] >= 0 {
			continue
		}
		label[w] = islands
		stack = append(stack[:0], w)
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, nb := range topo.neighbors[cur] {
				if label[nb] < 0 {
					label[nb] = islands
					stack = append(stack, nb)
				}
			}
		}
		islands++
	}
	values := make([][3]float64, islands)
	for i := range values {
		for k := range 3 {
			h := VcolorSplitMix64(uint64(seed) ^ uint64(partIndex)<<40 ^ uint64(i)<<4 ^ uint64(k))
			values[i][k] = float64(h>>11) / (1 << 53)
		}
	}
	out := make([][3]float64, len(topo.vertToWeld))
	for vi, w := range topo.vertToWeld {
		out[vi] = values[label[w]]
	}
	return out, islands
}

func VcolorSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}
