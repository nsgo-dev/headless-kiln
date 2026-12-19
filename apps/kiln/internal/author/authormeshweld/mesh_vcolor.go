package authormeshweld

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
	// DefaultMeshVColorMode is the default vertex color painting mode.
	DefaultMeshVColorMode = "solid"
	// DefaultMeshVColorBlend is the default blend mode against existing COLOR_0.
	DefaultMeshVColorBlend = "replace"
	// DefaultMeshVColorAxis is the default axis for linear gradient mode.
	DefaultMeshVColorAxis = "y"
	// DefaultMeshVColorColorA is the default primary sRGB hex color.
	DefaultMeshVColorColorA = "#ffffff"
	// DefaultMeshVColorColorB is the default secondary sRGB hex color.
	DefaultMeshVColorColorB = "#000000"
	// DefaultMeshVColorPower is the default gradient power curve exponent.
	DefaultMeshVColorPower = 1.0
	// DefaultMeshVColorMix is the default blend factor for blend operations.
	DefaultMeshVColorMix = 1.0
	// DefaultMeshVColorChannels is the default channel write mask.
	DefaultMeshVColorChannels = "rgba"

	mvclGoldenRatio = 0.6180339887498949
)

// MeshVColorOptions configures EditMeshVColorBuilt and EditMeshVColorGLB.
type MeshVColorOptions struct {
	Mode     string
	Blend    string
	Axis     string
	ColorA   string
	ColorB   string
	Power    float64
	Mix      float64
	MixSet   bool
	Channels string
}

// DefaultMeshVColorOptions returns the default vertex color editor options.
func DefaultMeshVColorOptions() MeshVColorOptions {
	return MeshVColorOptions{
		Mode:     DefaultMeshVColorMode,
		Blend:    DefaultMeshVColorBlend,
		Axis:     DefaultMeshVColorAxis,
		ColorA:   DefaultMeshVColorColorA,
		ColorB:   DefaultMeshVColorColorB,
		Power:    DefaultMeshVColorPower,
		Mix:      DefaultMeshVColorMix,
		MixSet:   true,
		Channels: DefaultMeshVColorChannels,
	}
}

// MeshVColorReport summarizes the COLOR_0 vertex color edit applied to a mesh.
type MeshVColorReport struct {
	Input     string     `json:"input,omitempty"`
	Output    string     `json:"output,omitempty"`
	Mode      string     `json:"mode"`
	Blend     string     `json:"blend"`
	Axis      string     `json:"axis"`
	Channels  string     `json:"channels"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	MeanRGBA  [4]float64 `json:"meanRGBA"`
}

type mvclNormalizedOpts struct {
	mode     string
	blend    string
	axis     string
	axisIdx  int
	colorA   [4]float64
	colorB   [4]float64
	power    float64
	mix      float64
	channels string
	mask     [4]bool
}

func mvclNormalizeOptions(opts MeshVColorOptions) (mvclNormalizedOpts, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = DefaultMeshVColorMode
	}
	switch mode {
	case "solid", "gradient", "radial", "material-id", "invert":
	default:
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: unknown mode %q (want solid, gradient, radial, material-id or invert)", opts.Mode)
	}

	blend := strings.ToLower(strings.TrimSpace(opts.Blend))
	if blend == "" {
		blend = DefaultMeshVColorBlend
	}
	switch blend {
	case "replace", "multiply", "add", "lerp":
	default:
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: unknown blend %q (want replace, multiply, add or lerp)", opts.Blend)
	}

	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = DefaultMeshVColorAxis
	}
	var axisIdx int
	switch axis {
	case "x":
		axisIdx = 0
	case "y":
		axisIdx = 1
	case "z":
		axisIdx = 2
	default:
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: unknown axis %q (want x, y or z)", opts.Axis)
	}

	hexA := strings.TrimSpace(opts.ColorA)
	if hexA == "" {
		hexA = DefaultMeshVColorColorA
	}
	colA, err := mvclParseHexColor(hexA)
	if err != nil {
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: color-a: %w", err)
	}

	hexB := strings.TrimSpace(opts.ColorB)
	if hexB == "" {
		hexB = DefaultMeshVColorColorB
	}
	colB, err := mvclParseHexColor(hexB)
	if err != nil {
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: color-b: %w", err)
	}

	power := opts.Power
	if power == 0 {
		power = DefaultMeshVColorPower
	}
	if math.IsNaN(power) || math.IsInf(power, 0) || power <= 0 {
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: power must be finite and > 0, got %v", opts.Power)
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = DefaultMeshVColorMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: mix must be in [0.0, 1.0], got %v", mix)
	}

	chStr := strings.TrimSpace(opts.Channels)
	if chStr == "" {
		chStr = DefaultMeshVColorChannels
	}
	mask, normCh, err := mvclParseChannels(chStr)
	if err != nil {
		return mvclNormalizedOpts{}, fmt.Errorf("meshvcolor: %w", err)
	}

	return mvclNormalizedOpts{
		mode:     mode,
		blend:    blend,
		axis:     axis,
		axisIdx:  axisIdx,
		colorA:   colA,
		colorB:   colB,
		power:    power,
		mix:      mix,
		channels: normCh,
		mask:     mask,
	}, nil
}

// mvclParseHexColor parses #RRGGBB or #RRGGBBAA sRGB hex into linear RGBA [0, 1].
func mvclParseHexColor(s string) ([4]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 6:
		v, err := strconv.ParseUint(raw, 16, 32)
		if err != nil {
			return [4]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
		}
		return [4]float64{
			mvclSRGBToLinear(float64((v>>16)&0xff) / 255.0),
			mvclSRGBToLinear(float64((v>>8)&0xff) / 255.0),
			mvclSRGBToLinear(float64(v&0xff) / 255.0),
			1.0,
		}, nil
	case 8:
		v, err := strconv.ParseUint(raw, 16, 32)
		if err != nil {
			return [4]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
		}
		return [4]float64{
			mvclSRGBToLinear(float64((v>>24)&0xff) / 255.0),
			mvclSRGBToLinear(float64((v>>16)&0xff) / 255.0),
			mvclSRGBToLinear(float64((v>>8)&0xff) / 255.0),
			float64(v&0xff) / 255.0,
		}, nil
	default:
		return [4]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", s)
	}
}

func mvclParseChannels(s string) ([4]bool, string, error) {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return [4]bool{}, "", errors.New("channels must be a non-empty subset of r, g, b, a")
	}
	var mask [4]bool
	for _, r := range low {
		switch r {
		case 'r':
			mask[0] = true
		case 'g':
			mask[1] = true
		case 'b':
			mask[2] = true
		case 'a':
			mask[3] = true
		default:
			return [4]bool{}, "", fmt.Errorf("invalid channel %q in %q (want subset of rgba)", string(r), s)
		}
	}
	const names = "rgba"
	var b strings.Builder
	for i, on := range mask {
		if on {
			b.WriteByte(names[i])
		}
	}
	if b.Len() == 0 {
		return [4]bool{}, "", errors.New("channels must be a non-empty subset of r, g, b, a")
	}
	return mask, b.String(), nil
}

type mvclPartData struct {
	part *scenemodel.Part
	wPos [][3]float64
	tris int
}

// EditMeshVColorGLB loads a GLB file from inPath, paints or edits COLOR_0 vertex
// colors according to opts, and atomically writes the result to outPath while
// preserving positions, normals, UVs, tangents, materials, skinning, and animations.
func EditMeshVColorGLB(inPath, outPath string, opts MeshVColorOptions) (MeshVColorReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshVColorReport{}, errors.New("meshvcolor: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshVColorReport{}, errors.New("meshvcolor: output path is required")
	}
	if _, err := mvclNormalizeOptions(opts); err != nil {
		return MeshVColorReport{}, err
	}

	built, err := mvclLoadGLB(inPath)
	if err != nil {
		return MeshVColorReport{}, fmt.Errorf("meshvcolor: load %s: %w", inPath, err)
	}

	rep, err := EditMeshVColorBuilt(built, opts)
	if err != nil {
		return MeshVColorReport{}, err
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}
	outBytes, _, err := sceneexportglb.ExportGLB(built, modelAnims)
	if err != nil {
		return MeshVColorReport{}, fmt.Errorf("meshvcolor: export %s: %w", outPath, err)
	}

	if err := mvclWriteAtomic(outPath, outBytes); err != nil {
		return MeshVColorReport{}, fmt.Errorf("meshvcolor: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// EditMeshVColorBuilt paints or edits a VEC4 float32 COLOR_0 attribute on every
// primitive of b according to opts, preserving all other mesh attributes, materials,
// and skinning.
func EditMeshVColorBuilt(b *scenemodel.Built, opts MeshVColorOptions) (MeshVColorReport, error) {
	if b == nil {
		return MeshVColorReport{}, errors.New("meshvcolor: nil built scene")
	}
	cfg, err := mvclNormalizeOptions(opts)
	if err != nil {
		return MeshVColorReport{}, err
	}

	parts, bMin, bMax, totalVerts, totalTris := mvclCollectParts(b)
	rep := MeshVColorReport{
		Mode:      cfg.mode,
		Blend:     cfg.blend,
		Axis:      cfg.axis,
		Channels:  cfg.channels,
		Vertices:  totalVerts,
		Triangles: totalTris,
	}
	if len(parts) == 0 || totalVerts == 0 {
		return rep, nil
	}

	spanAxis := bMax[cfg.axisIdx] - bMin[cfg.axisIdx]
	center := [3]float64{
		0.5 * (bMin[0] + bMax[0]),
		0.5 * (bMin[1] + bMax[1]),
		0.5 * (bMin[2] + bMax[2]),
	}
	maxRadius := mvclVecLen(mvclVecSub(bMax, center))

	var sumRGBA [4]float64

	for pi := range parts {
		pd := &parts[pi]
		p := pd.part
		m := &p.Mesh
		n := len(m.Positions)

		existing, hasExisting := mvclReadExistingColors(p, m)
		hadPacked := len(m.Colors) == n
		dst := make([]math3d.Vec4, n)

		var matIDColor [4]float64
		if cfg.mode == "material-id" {
			matIDColor = mvclMaterialIDColor(pi)
		}

		for vi := range n {
			base := [4]float64{1, 1, 1, 1}
			if hasExisting {
				ec := existing[vi]
				base = [4]float64{float64(ec.X), float64(ec.Y), float64(ec.Z), float64(ec.W)}
			}

			var painted [4]float64
			switch cfg.mode {
			case "solid":
				painted = cfg.colorA
			case "gradient":
				t := 0.5
				if spanAxis > 1e-12 {
					t = mvclClamp01((pd.wPos[vi][cfg.axisIdx] - bMin[cfg.axisIdx]) / spanAxis)
				}
				if cfg.power != 1.0 {
					if t <= 0 {
						t = 0
					} else {
						t = math.Pow(t, cfg.power)
					}
				}
				t = mvclClamp01(t)
				for c := range 4 {
					painted[c] = mvclLerp(cfg.colorA[c], cfg.colorB[c], t)
				}
			case "radial":
				t := 0.0
				if maxRadius > 1e-12 {
					t = mvclClamp01(mvclVecLen(mvclVecSub(pd.wPos[vi], center)) / maxRadius)
				}
				if cfg.power != 1.0 {
					if t <= 0 {
						t = 0
					} else {
						t = math.Pow(t, cfg.power)
					}
				}
				t = mvclClamp01(t)
				for c := range 4 {
					painted[c] = mvclLerp(cfg.colorA[c], cfg.colorB[c], t)
				}
			case "material-id":
				painted = matIDColor
			case "invert":
				painted = [4]float64{
					mvclClamp01(1.0 - base[0]),
					mvclClamp01(1.0 - base[1]),
					mvclClamp01(1.0 - base[2]),
					mvclClamp01(base[3]),
				}
			}

			var out [4]float64
			for c := range 4 {
				if !cfg.mask[c] {
					out[c] = mvclClamp01(base[c])
					continue
				}
				switch cfg.blend {
				case "replace":
					out[c] = mvclClamp01(painted[c])
				case "multiply":
					out[c] = mvclClamp01(mvclLerp(base[c], base[c]*painted[c], cfg.mix))
				case "add":
					out[c] = mvclClamp01(mvclLerp(base[c], mvclClamp01(base[c]+painted[c]), cfg.mix))
				case "lerp":
					out[c] = mvclClamp01(mvclLerp(base[c], painted[c], cfg.mix))
				}
			}

			for c := range 4 {
				sumRGBA[c] += out[c]
			}

			dst[vi] = math3d.Vec4{
				X: float32(out[0]),
				Y: float32(out[1]),
				Z: float32(out[2]),
				W: float32(out[3]),
			}
		}

		p.VertexColors = dst
		m.LinearColors = slices.Clone(dst)
		if hadPacked {
			for vi, c := range dst {
				m.Colors[vi] = mvclPackColor(c)
			}
		}
	}

	invV := 1.0 / float64(totalVerts)
	rep.MeanRGBA = [4]float64{
		sumRGBA[0] * invV,
		sumRGBA[1] * invV,
		sumRGBA[2] * invV,
		sumRGBA[3] * invV,
	}
	return rep, nil
}

func mvclCollectParts(b *scenemodel.Built) ([]mvclPartData, [3]float64, [3]float64, int, int) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var parts []mvclPartData
	totalVerts := 0
	totalTris := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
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
			tris := len(p.Mesh.Indices) / 3
			if len(p.Mesh.Indices) == 0 {
				tris = n / 3
			}
			parts = append(parts, mvclPartData{
				part: p,
				wPos: wPos,
				tris: tris,
			})
			totalVerts += n
			totalTris += tris
		}
	}

	return parts, bMin, bMax, totalVerts, totalTris
}

// mvclMaterialIDPalette provides high-contrast sRGB colors for the first 12 IDs.
var mvclMaterialIDPalette = [][3]float64{
	{0.90, 0.15, 0.15}, // red
	{0.15, 0.80, 0.25}, // green
	{0.15, 0.40, 0.95}, // blue
	{0.95, 0.85, 0.10}, // yellow
	{0.10, 0.85, 0.90}, // cyan
	{0.85, 0.15, 0.85}, // magenta
	{0.95, 0.50, 0.10}, // orange
	{0.55, 0.20, 0.95}, // purple
	{0.60, 0.90, 0.15}, // lime
	{0.10, 0.65, 0.55}, // teal
	{0.95, 0.45, 0.65}, // pink
	{0.85, 0.65, 0.20}, // gold
}

func mvclMaterialIDColor(index int) [4]float64 {
	var srgb [3]float64
	if index >= 0 && index < len(mvclMaterialIDPalette) {
		srgb = mvclMaterialIDPalette[index]
	} else {
		h := math.Mod(float64(index)*mvclGoldenRatio, 1.0)
		srgb = mvclHSVToRGB(h, 0.85, 0.95)
	}
	return [4]float64{
		mvclSRGBToLinear(srgb[0]),
		mvclSRGBToLinear(srgb[1]),
		mvclSRGBToLinear(srgb[2]),
		1.0,
	}
}

func mvclHSVToRGB(h, s, v float64) [3]float64 {
	h = math.Mod(h, 1.0)
	if h < 0 {
		h += 1.0
	}
	c := v * s
	x := c * (1.0 - math.Abs(math.Mod(h*6.0, 2.0)-1.0))
	m := v - c
	var r, g, b float64
	switch int(h * 6.0) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return [3]float64{r + m, g + m, b + m}
}

func mvclSRGBToLinear(s float64) float64 {
	s = mvclClamp01(s)
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

func mvclReadExistingColors(p *scenemodel.Part, m *render3d.Mesh) ([]math3d.Vec4, bool) {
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
			out[i] = mvclUnpackColor(c)
		}
		return out, true
	}
	return nil, false
}

func mvclUnpackColor(c core.Color) math3d.Vec4 {
	return math3d.Vec4{
		X: float32((c>>24)&0xff) / 255.0,
		Y: float32((c>>16)&0xff) / 255.0,
		Z: float32((c>>8)&0xff) / 255.0,
		W: float32(c&0xff) / 255.0,
	}
}

func mvclPackColor(v math3d.Vec4) core.Color {
	toByte := func(x float32) core.Color {
		return core.Color(math.Round(mvclClamp01(float64(x)) * 255.0))
	}
	return (toByte(v.X) << 24) | (toByte(v.Y) << 16) | (toByte(v.Z) << 8) | toByte(v.W)
}

func mvclLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_meshvcolor_wrapper.scene.yaml")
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

func mvclWriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-meshvcolor-*.tmp")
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

func mvclClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mvclLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mvclVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mvclVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}
