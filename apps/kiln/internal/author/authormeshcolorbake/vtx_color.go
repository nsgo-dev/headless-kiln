package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultVtxColorOpacity is the default blend opacity for vertex color painting.
	DefaultVtxColorOpacity = 1.0
	// DefaultVtxColorScale is the default spatial frequency scale for noise and checker modes.
	DefaultVtxColorScale = 1.0
	// DefaultVtxColorPower is the default gamma curve exponent.
	DefaultVtxColorPower = 1.0
	// DefaultVtxColorContrast is the default contrast multiplier around 0.5.
	DefaultVtxColorContrast = 1.0
	// DefaultVtxColorSeed is the default deterministic seed for 3D noise.
	DefaultVtxColorSeed int64 = 1
	// DefaultVtxColorHexA is the default low-end hex color (t = 0).
	DefaultVtxColorHexA = "#000000"
	// DefaultVtxColorHexB is the default high-end hex color (t = 1).
	DefaultVtxColorHexB = "#ffffff"
)

// VtxColorMode selects how the procedural per-vertex scalar mask t in [0..1] is computed.
type VtxColorMode string

const (
	VtxColorModeHeight  VtxColorMode = "height"
	VtxColorModeRadial  VtxColorMode = "radial"
	VtxColorModeSlope   VtxColorMode = "slope"
	VtxColorModeNoise   VtxColorMode = "noise"
	VtxColorModeSolid   VtxColorMode = "solid"
	VtxColorModeChecker VtxColorMode = "checker"
)

// ListVtxColorModes returns all supported procedural vertex color modes in canonical order.
func ListVtxColorModes() []VtxColorMode {
	return []VtxColorMode{
		VtxColorModeHeight,
		VtxColorModeRadial,
		VtxColorModeSlope,
		VtxColorModeNoise,
		VtxColorModeSolid,
		VtxColorModeChecker,
	}
}

// ParseVtxColorMode validates and normalizes a vertex color mode string.
func ParseVtxColorMode(s string) (VtxColorMode, error) {
	switch VtxColorMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", VtxColorModeHeight:
		return VtxColorModeHeight, nil
	case VtxColorModeRadial:
		return VtxColorModeRadial, nil
	case VtxColorModeSlope:
		return VtxColorModeSlope, nil
	case VtxColorModeNoise:
		return VtxColorModeNoise, nil
	case VtxColorModeSolid:
		return VtxColorModeSolid, nil
	case VtxColorModeChecker:
		return VtxColorModeChecker, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want height, radial, slope, noise, solid or checker)", s)
	}
}

// VtxColorChannel selects which COLOR_0 channel(s) receive the painted values.
type VtxColorChannel string

const (
	VtxColorChannelRGBA VtxColorChannel = "rgba"
	VtxColorChannelRGB  VtxColorChannel = "rgb"
	VtxColorChannelR    VtxColorChannel = "r"
	VtxColorChannelG    VtxColorChannel = "g"
	VtxColorChannelB    VtxColorChannel = "b"
	VtxColorChannelA    VtxColorChannel = "a"
)

// ListVtxColorChannels returns all supported COLOR_0 target channels in canonical order.
func ListVtxColorChannels() []VtxColorChannel {
	return []VtxColorChannel{
		VtxColorChannelRGBA,
		VtxColorChannelRGB,
		VtxColorChannelR,
		VtxColorChannelG,
		VtxColorChannelB,
		VtxColorChannelA,
	}
}

// ParseVtxColorChannel validates and normalizes a COLOR_0 target channel string.
func ParseVtxColorChannel(s string) (VtxColorChannel, error) {
	switch VtxColorChannel(strings.ToLower(strings.TrimSpace(s))) {
	case "", VtxColorChannelRGBA:
		return VtxColorChannelRGBA, nil
	case VtxColorChannelRGB:
		return VtxColorChannelRGB, nil
	case VtxColorChannelR:
		return VtxColorChannelR, nil
	case VtxColorChannelG:
		return VtxColorChannelG, nil
	case VtxColorChannelB:
		return VtxColorChannelB, nil
	case VtxColorChannelA:
		return VtxColorChannelA, nil
	default:
		return "", fmt.Errorf("unknown channel %q (want rgba, rgb, r, g, b or a)", s)
	}
}

// VtxColorBlend selects how newly painted colors combine with existing COLOR_0 values.
type VtxColorBlend string

const (
	VtxColorBlendReplace  VtxColorBlend = "replace"
	VtxColorBlendMultiply VtxColorBlend = "multiply"
	VtxColorBlendAdd      VtxColorBlend = "add"
	VtxColorBlendLerp     VtxColorBlend = "lerp"
)

// ListVtxColorBlends returns all supported vertex color blend modes in canonical order.
func ListVtxColorBlends() []VtxColorBlend {
	return []VtxColorBlend{
		VtxColorBlendReplace,
		VtxColorBlendMultiply,
		VtxColorBlendAdd,
		VtxColorBlendLerp,
	}
}

// ParseVtxColorBlend validates and normalizes a vertex color blend mode string.
func ParseVtxColorBlend(s string) (VtxColorBlend, error) {
	switch VtxColorBlend(strings.ToLower(strings.TrimSpace(s))) {
	case "", VtxColorBlendReplace:
		return VtxColorBlendReplace, nil
	case VtxColorBlendMultiply:
		return VtxColorBlendMultiply, nil
	case VtxColorBlendAdd:
		return VtxColorBlendAdd, nil
	case VtxColorBlendLerp:
		return VtxColorBlendLerp, nil
	default:
		return "", fmt.Errorf("unknown blend %q (want replace, multiply, add or lerp)", s)
	}
}

// VtxColorAxis selects the primary axis for height, radial, and slope modes.
type VtxColorAxis string

const (
	VtxColorAxisX VtxColorAxis = "x"
	VtxColorAxisY VtxColorAxis = "y"
	VtxColorAxisZ VtxColorAxis = "z"
)

// ParseVtxColorAxis validates and normalizes an axis string (x, y or z).
func ParseVtxColorAxis(s string) (VtxColorAxis, error) {
	switch VtxColorAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", VtxColorAxisY:
		return VtxColorAxisY, nil
	case VtxColorAxisX:
		return VtxColorAxisX, nil
	case VtxColorAxisZ:
		return VtxColorAxisZ, nil
	default:
		return "", fmt.Errorf("unknown axis %q (want x, y or z)", s)
	}
}

// ParseVtxColorHex parses a hex color string (#RGB, #RGBA, #RRGGBB, or #RRGGBBAA) into RGBA in [0..1].
func ParseVtxColorHex(s string) ([4]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], 'f', 'f'})
	case 4:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], raw[3], raw[3]})
	case 6:
		raw += "ff"
	case 8:
	default:
		return [4]float64{}, fmt.Errorf("invalid hex color %q (want #RGB, #RGBA, #RRGGBB or #RRGGBBAA)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [4]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [4]float64{
		float64((v>>24)&0xff) / 255.0,
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

// VtxColorOptions configures PaintVtxColorBuilt and PaintVtxColorGLB.
type VtxColorOptions struct {
	Mode        VtxColorMode
	Channel     VtxColorChannel
	Blend       VtxColorBlend
	Opacity     float64
	OpacitySet  bool
	Axis        VtxColorAxis
	ColorA      [4]float64
	ColorASet   bool
	ColorB      [4]float64
	ColorBSet   bool
	Scale       float64
	Power       float64
	Contrast    float64
	ContrastSet bool
	Clamp       bool
	ClampSet    bool
	Invert      bool
	Seed        int64
}

// DefaultVtxColorOptions returns the default procedural vertex color painter options.
func DefaultVtxColorOptions() VtxColorOptions {
	return VtxColorOptions{
		Mode:        VtxColorModeHeight,
		Channel:     VtxColorChannelRGBA,
		Blend:       VtxColorBlendReplace,
		Opacity:     DefaultVtxColorOpacity,
		OpacitySet:  true,
		Axis:        VtxColorAxisY,
		ColorA:      [4]float64{0, 0, 0, 1},
		ColorB:      [4]float64{1, 1, 1, 1},
		Scale:       DefaultVtxColorScale,
		Power:       DefaultVtxColorPower,
		Contrast:    DefaultVtxColorContrast,
		ContrastSet: true,
		Clamp:       true,
		ClampSet:    true,
		Invert:      false,
		Seed:        DefaultVtxColorSeed,
	}
}

func (o *VtxColorOptions) vcolPaintNormalize() error {
	mode, err := ParseVtxColorMode(string(o.Mode))
	if err != nil {
		return fmt.Errorf("vtxcolor: %w", err)
	}
	o.Mode = mode

	ch, err := ParseVtxColorChannel(string(o.Channel))
	if err != nil {
		return fmt.Errorf("vtxcolor: %w", err)
	}
	o.Channel = ch

	blend, err := ParseVtxColorBlend(string(o.Blend))
	if err != nil {
		return fmt.Errorf("vtxcolor: %w", err)
	}
	o.Blend = blend

	axis, err := ParseVtxColorAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("vtxcolor: %w", err)
	}
	o.Axis = axis

	if !o.OpacitySet && o.Opacity == 0 {
		o.Opacity = DefaultVtxColorOpacity
	}
	if math.IsNaN(o.Opacity) || math.IsInf(o.Opacity, 0) || o.Opacity < 0 || o.Opacity > 1 {
		return fmt.Errorf("vtxcolor: opacity must be in [0, 1], got %v", o.Opacity)
	}

	if !o.ColorASet {
		o.ColorA = [4]float64{0, 0, 0, 1}
	}
	if !o.ColorBSet {
		o.ColorB = [4]float64{1, 1, 1, 1}
	}

	if o.Scale == 0 {
		o.Scale = DefaultVtxColorScale
	}
	if math.IsNaN(o.Scale) || math.IsInf(o.Scale, 0) || o.Scale <= 0 {
		return fmt.Errorf("vtxcolor: scale must be > 0, got %v", o.Scale)
	}

	if o.Power == 0 {
		o.Power = DefaultVtxColorPower
	}
	if math.IsNaN(o.Power) || math.IsInf(o.Power, 0) || o.Power <= 0 {
		return fmt.Errorf("vtxcolor: power must be > 0, got %v", o.Power)
	}

	if !o.ContrastSet && o.Contrast == 0 {
		o.Contrast = DefaultVtxColorContrast
	}
	if math.IsNaN(o.Contrast) || math.IsInf(o.Contrast, 0) || o.Contrast < 0 {
		return fmt.Errorf("vtxcolor: contrast must be >= 0, got %v", o.Contrast)
	}

	if !o.ClampSet {
		o.Clamp = true
	}

	if o.Seed == 0 {
		o.Seed = DefaultVtxColorSeed
	}
	return nil
}

// VtxColorReport summarizes the COLOR_0 attributes painted onto a scene or GLB.
type VtxColorReport struct {
	Input      string     `json:"input,omitempty"`
	Output     string     `json:"output,omitempty"`
	Mode       string     `json:"mode"`
	Channel    string     `json:"channel"`
	Blend      string     `json:"blend"`
	Vertices   int        `json:"vertices"`
	Primitives int        `json:"primitives"`
	MinRGBA    [4]float64 `json:"minRGBA"`
	MaxRGBA    [4]float64 `json:"maxRGBA"`
	MeanRGBA   [4]float64 `json:"meanRGBA"`
}

type vcolPaintPartData struct {
	part  *scenemodel.Part
	wPos  [][3]float64
	wNorm [][3]float64
}

// PaintVtxColorGLB loads a GLB file from inPath, paints procedural vertex colors into COLOR_0
// according to opts, and atomically writes the resulting GLB to outPath while preserving
// positions, normals, UVs, tangents, materials, skinning, and animations.
func PaintVtxColorGLB(inPath, outPath string, opts VtxColorOptions) (VtxColorReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return VtxColorReport{}, errors.New("vtxcolor: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return VtxColorReport{}, errors.New("vtxcolor: output path is required")
	}
	if err := opts.vcolPaintNormalize(); err != nil {
		return VtxColorReport{}, err
	}

	built, err := vcolPaintLoadGLB(inPath)
	if err != nil {
		return VtxColorReport{}, fmt.Errorf("vtxcolor: load %s: %w", inPath, err)
	}

	rep, err := PaintVtxColorBuilt(built, opts)
	if err != nil {
		return VtxColorReport{}, err
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	outBytes, _, err := sceneexportglb.ExportGLB(built, modelAnims)
	if err != nil {
		return VtxColorReport{}, fmt.Errorf("vtxcolor: export %s: %w", outPath, err)
	}

	if err := vcolPaintWriteAtomic(outPath, outBytes); err != nil {
		return VtxColorReport{}, fmt.Errorf("vtxcolor: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// PaintVtxColorBuilt paints a procedural COLOR_0 attribute onto every primitive of b
// according to opts, preserving untouched channels when existing COLOR_0 is present
// as well as all other mesh attributes, materials, and skinning.
func PaintVtxColorBuilt(b *scenemodel.Built, opts VtxColorOptions) (VtxColorReport, error) {
	if b == nil {
		return VtxColorReport{}, errors.New("vtxcolor: nil built scene")
	}
	if err := opts.vcolPaintNormalize(); err != nil {
		return VtxColorReport{}, err
	}

	parts, bMin, bMax, totalVerts := vcolPaintCollectParts(b)
	rep := VtxColorReport{
		Mode:       string(opts.Mode),
		Channel:    string(opts.Channel),
		Blend:      string(opts.Blend),
		Vertices:   totalVerts,
		Primitives: len(parts),
	}
	if len(parts) == 0 || totalVerts == 0 {
		return rep, nil
	}

	center := [3]float64{
		0.5 * (bMin[0] + bMax[0]),
		0.5 * (bMin[1] + bMax[1]),
		0.5 * (bMin[2] + bMax[2]),
	}
	axisIdx := vcolPaintAxisIndex(opts.Axis)

	maxRadial := 0.0
	if opts.Mode == VtxColorModeRadial {
		for pi := range parts {
			for _, pt := range parts[pi].wPos {
				d := vcolPaintRadialDist(pt, center, axisIdx)
				if d > maxRadial {
					maxRadial = d
				}
			}
		}
	}

	upVec := [3]float64{0, 1, 0}
	switch opts.Axis {
	case VtxColorAxisX:
		upVec = [3]float64{1, 0, 0}
	case VtxColorAxisZ:
		upVec = [3]float64{0, 0, 1}
	}

	spanAxis := bMax[axisIdx] - bMin[axisIdx]
	chMask := vcolPaintChannelMask(opts.Channel)
	singleCh := vcolPaintSingleChannelIndex(opts.Channel)

	minRGBA := [4]float64{math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)}
	maxRGBA := [4]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var sumRGBA [4]float64

	for pi := range parts {
		pd := &parts[pi]
		p := pd.part
		m := &p.Mesh
		n := len(m.Positions)

		existing, hasExisting := vcolPaintReadExistingColors(p, m)
		hadPacked := len(m.Colors) == n
		dst := make([]math3d.Vec4, n)

		for vi := range n {
			var t float64
			switch opts.Mode {
			case VtxColorModeHeight:
				if spanAxis > 1e-12 {
					t = (pd.wPos[vi][axisIdx] - bMin[axisIdx]) / spanAxis
				} else {
					t = 0.5
				}
			case VtxColorModeRadial:
				if maxRadial > 1e-12 {
					t = vcolPaintRadialDist(pd.wPos[vi], center, axisIdx) / maxRadial
				} else {
					t = 0.0
				}
			case VtxColorModeSlope:
				nrm := pd.wNorm[vi]
				t = vcolPaintClamp01(nrm[0]*upVec[0] + nrm[1]*upVec[1] + nrm[2]*upVec[2])
			case VtxColorModeNoise:
				objPos := m.Positions[vi]
				t = vcolPaintFBM3D(
					float64(objPos.X)*opts.Scale,
					float64(objPos.Y)*opts.Scale,
					float64(objPos.Z)*opts.Scale,
					opts.Seed,
				)
			case VtxColorModeSolid:
				t = 1.0
			case VtxColorModeChecker:
				objPos := m.Positions[vi]
				t = vcolPaintChecker3D(
					float64(objPos.X)*opts.Scale,
					float64(objPos.Y)*opts.Scale,
					float64(objPos.Z)*opts.Scale,
				)
			}

			t = vcolPaintShapeMask(t, opts)

			var src [4]float64
			if singleCh >= 0 && !opts.ColorASet && !opts.ColorBSet {
				src = [4]float64{t, t, t, t}
			} else {
				for k := range 4 {
					src[k] = vcolPaintLerp(opts.ColorA[k], opts.ColorB[k], t)
				}
			}

			base := [4]float64{1, 1, 1, 1}
			if hasExisting {
				ec := existing[vi]
				base = [4]float64{float64(ec.X), float64(ec.Y), float64(ec.Z), float64(ec.W)}
			}

			out := base
			for k := range 4 {
				if !chMask[k] {
					continue
				}
				out[k] = vcolPaintBlendValue(base[k], src[k], opts.Blend, opts.Opacity)
				if opts.Clamp {
					out[k] = vcolPaintClamp01(out[k])
				}
			}

			c := math3d.Vec4{
				X: float32(vcolPaintClamp01(out[0])),
				Y: float32(vcolPaintClamp01(out[1])),
				Z: float32(vcolPaintClamp01(out[2])),
				W: float32(vcolPaintClamp01(out[3])),
			}
			dst[vi] = c

			vals := [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
			for k := range 4 {
				if vals[k] < minRGBA[k] {
					minRGBA[k] = vals[k]
				}
				if vals[k] > maxRGBA[k] {
					maxRGBA[k] = vals[k]
				}
				sumRGBA[k] += vals[k]
			}
		}

		p.VertexColors = dst
		m.LinearColors = slices.Clone(dst)
		if hadPacked {
			for vi, c := range dst {
				m.Colors[vi] = vcolPaintPackColor(c)
			}
		}
	}

	invN := 1.0 / float64(totalVerts)
	for k := range 4 {
		rep.MinRGBA[k] = minRGBA[k]
		rep.MaxRGBA[k] = maxRGBA[k]
		rep.MeanRGBA[k] = sumRGBA[k] * invN
	}
	return rep, nil
}

func vcolPaintShapeMask(t float64, opts VtxColorOptions) float64 {
	if opts.Clamp {
		t = vcolPaintClamp01(t)
	}
	if opts.Invert {
		t = 1.0 - t
	}
	if opts.Power != 1.0 {
		if t <= 0 {
			t = 0
		} else {
			t = math.Pow(t, opts.Power)
		}
	}
	if opts.Contrast != 1.0 {
		t = (t-0.5)*opts.Contrast + 0.5
	}
	if opts.Clamp {
		t = vcolPaintClamp01(t)
	}
	return t
}

func vcolPaintBlendValue(base, src float64, mode VtxColorBlend, opacity float64) float64 {
	switch mode {
	case VtxColorBlendMultiply:
		return vcolPaintLerp(base, base*src, opacity)
	case VtxColorBlendAdd:
		return base + src*opacity
	case VtxColorBlendLerp:
		return vcolPaintLerp(base, src, opacity)
	default: // VtxColorBlendReplace
		return vcolPaintLerp(base, src, opacity)
	}
}

func vcolPaintAxisIndex(ax VtxColorAxis) int {
	switch ax {
	case VtxColorAxisX:
		return 0
	case VtxColorAxisZ:
		return 2
	default:
		return 1
	}
}

func vcolPaintRadialDist(pt, center [3]float64, axisIdx int) float64 {
	switch axisIdx {
	case 0: // YZ plane
		dy := pt[1] - center[1]
		dz := pt[2] - center[2]
		return math.Hypot(dy, dz)
	case 2: // XY plane
		dx := pt[0] - center[0]
		dy := pt[1] - center[1]
		return math.Hypot(dx, dy)
	default: // XZ plane (axis y)
		dx := pt[0] - center[0]
		dz := pt[2] - center[2]
		return math.Hypot(dx, dz)
	}
}

func vcolPaintChannelMask(ch VtxColorChannel) [4]bool {
	switch ch {
	case VtxColorChannelRGB:
		return [4]bool{true, true, true, false}
	case VtxColorChannelR:
		return [4]bool{true, false, false, false}
	case VtxColorChannelG:
		return [4]bool{false, true, false, false}
	case VtxColorChannelB:
		return [4]bool{false, false, true, false}
	case VtxColorChannelA:
		return [4]bool{false, false, false, true}
	default:
		return [4]bool{true, true, true, true}
	}
}

func vcolPaintSingleChannelIndex(ch VtxColorChannel) int {
	switch ch {
	case VtxColorChannelR:
		return 0
	case VtxColorChannelG:
		return 1
	case VtxColorChannelB:
		return 2
	case VtxColorChannelA:
		return 3
	default:
		return -1
	}
}

// vcolPaintFBM3D evaluates a deterministic 3-octave 3D value-noise fBM in [0..1].
func vcolPaintFBM3D(x, y, z float64, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range 3 {
		sum += amp * vcolPaintValueNoise3D(x*freq, y*freq, z*freq, seed+int64(oct)*1013)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return vcolPaintClamp01(sum / norm)
}

func vcolPaintValueNoise3D(x, y, z float64, seed int64) float64 {
	fx := math.Floor(x)
	fy := math.Floor(y)
	fz := math.Floor(z)
	ix := int64(fx)
	iy := int64(fy)
	iz := int64(fz)

	tx := vcolPaintFade(x - fx)
	ty := vcolPaintFade(y - fy)
	tz := vcolPaintFade(z - fz)

	c000 := vcolPaintHash3(ix, iy, iz, seed)
	c100 := vcolPaintHash3(ix+1, iy, iz, seed)
	c010 := vcolPaintHash3(ix, iy+1, iz, seed)
	c110 := vcolPaintHash3(ix+1, iy+1, iz, seed)
	c001 := vcolPaintHash3(ix, iy, iz+1, seed)
	c101 := vcolPaintHash3(ix+1, iy, iz+1, seed)
	c011 := vcolPaintHash3(ix, iy+1, iz+1, seed)
	c111 := vcolPaintHash3(ix+1, iy+1, iz+1, seed)

	x00 := vcolPaintLerp(c000, c100, tx)
	x10 := vcolPaintLerp(c010, c110, tx)
	x01 := vcolPaintLerp(c001, c101, tx)
	x11 := vcolPaintLerp(c011, c111, tx)

	y0 := vcolPaintLerp(x00, x10, ty)
	y1 := vcolPaintLerp(x01, x11, ty)
	return vcolPaintLerp(y0, y1, tz)
}

func vcolPaintFade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func vcolPaintHash3(x, y, z, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^
		uint64(y)*0xbf58476d1ce4e5b9 ^
		uint64(z)*0x94d049bb133111eb ^
		uint64(seed)*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func vcolPaintChecker3D(x, y, z float64) float64 {
	const eps = 1e-5
	ix := int64(math.Floor(x + eps))
	iy := int64(math.Floor(y + eps))
	iz := int64(math.Floor(z + eps))
	if ((ix + iy + iz) & 1) == 0 {
		return 1.0
	}
	return 0.0
}

func vcolPaintCollectParts(b *scenemodel.Built) ([]vcolPaintPartData, [3]float64, [3]float64, int) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var parts []vcolPaintPartData
	totalVerts := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		nmat, flip := vcolPaintNormalMatrix(wm)

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}

			wPos := make([][3]float64, n)
			for i, v := range p.Mesh.Positions {
				wp := wm.TransformPoint(v)
				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wPos[i] = pt
				for k := range 3 {
					if pt[k] < bMin[k] {
						bMin[k] = pt[k]
					}
					if pt[k] > bMax[k] {
						bMax[k] = pt[k]
					}
				}
			}

			wNorm := make([][3]float64, n)
			hasNormals := len(p.Mesh.Normals) == n
			if hasNormals {
				for i, nm := range p.Mesh.Normals {
					tn := vcolPaintMulMat3Vec(nmat, [3]float64{float64(nm.X), float64(nm.Y), float64(nm.Z)})
					if vcolPaintVecLen(tn) > 1e-12 {
						wNorm[i] = vcolPaintVecNorm(tn)
					}
				}
			}

			needFallback := !hasNormals
			if !needFallback {
				for i := range n {
					if vcolPaintVecLen(wNorm[i]) < 1e-12 {
						needFallback = true
						break
					}
				}
			}
			if needFallback {
				vcolPaintFallbackNormals(wPos, p.Mesh.Indices, flip, wNorm)
			}

			parts = append(parts, vcolPaintPartData{
				part:  p,
				wPos:  wPos,
				wNorm: wNorm,
			})
			totalVerts += n
		}
	}

	return parts, bMin, bMax, totalVerts
}

func vcolPaintFallbackNormals(wPos [][3]float64, indices []uint32, flip bool, out [][3]float64) {
	n := len(wPos)
	accum := make([][3]float64, n)
	triCount := len(indices) / 3
	if len(indices) == 0 {
		triCount = n / 3
	}
	for ti := range triCount {
		var i0, i1, i2 int
		if len(indices) > 0 {
			i0 = int(indices[ti*3])
			i1 = int(indices[ti*3+1])
			i2 = int(indices[ti*3+2])
		} else {
			i0, i1, i2 = ti*3, ti*3+1, ti*3+2
		}
		if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
			continue
		}
		a, b, c := wPos[i0], wPos[i1], wPos[i2]
		if flip {
			b, c = c, b
		}
		fn := vcolPaintVecCross(vcolPaintVecSub(b, a), vcolPaintVecSub(c, a))
		accum[i0] = vcolPaintVecAdd(accum[i0], fn)
		accum[i1] = vcolPaintVecAdd(accum[i1], fn)
		accum[i2] = vcolPaintVecAdd(accum[i2], fn)
	}
	for i := range n {
		if vcolPaintVecLen(out[i]) < 1e-12 {
			if vcolPaintVecLen(accum[i]) > 1e-12 {
				out[i] = vcolPaintVecNorm(accum[i])
			} else {
				out[i] = [3]float64{0, 1, 0}
			}
		}
	}
}

func vcolPaintReadExistingColors(p *scenemodel.Part, m *render3d.Mesh) ([]math3d.Vec4, bool) {
	n := len(m.Positions)
	if len(p.VertexColors) == n {
		return p.VertexColors, true
	}
	if len(m.LinearColors) == n {
		return m.LinearColors, true
	}
	if len(m.Colors) == n {
		out := make([]math3d.Vec4, n)
		for i, c := range m.Colors {
			out[i] = vcolPaintUnpackColor(c)
		}
		return out, true
	}
	return nil, false
}

func vcolPaintUnpackColor(c core.Color) math3d.Vec4 {
	return math3d.Vec4{
		X: float32((c>>24)&0xff) / 255.0,
		Y: float32((c>>16)&0xff) / 255.0,
		Z: float32((c>>8)&0xff) / 255.0,
		W: float32(c&0xff) / 255.0,
	}
}

func vcolPaintPackColor(v math3d.Vec4) core.Color {
	toByte := func(x float32) core.Color {
		return core.Color(math.Round(vcolPaintClamp01(float64(x)) * 255.0))
	}
	return (toByte(v.X) << 24) | (toByte(v.Y) << 16) | (toByte(v.Z) << 8) | toByte(v.W)
}

func vcolPaintLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_vtxcolor_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML("asset", "asset", base), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, errors.New(d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, errors.New("empty built scene")
	}
	return sc.Built, nil
}

func vcolPaintWriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-vtxcolor-*.tmp")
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

func vcolPaintClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func vcolPaintLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func vcolPaintNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
	a00, a01, a02 := float64(m[0]), float64(m[4]), float64(m[8])
	a10, a11, a12 := float64(m[1]), float64(m[5]), float64(m[9])
	a20, a21, a22 := float64(m[2]), float64(m[6]), float64(m[10])

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20
	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)
	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10

	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) < 1e-12 {
		return [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, false
	}
	invDet := 1.0 / det
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}, det < 0
}

func vcolPaintMulMat3Vec(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func vcolPaintVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vcolPaintVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vcolPaintVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vcolPaintVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vcolPaintVecNorm(a [3]float64) [3]float64 {
	l := vcolPaintVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
