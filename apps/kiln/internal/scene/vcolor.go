package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
)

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
	MinColor       [4]float64        `json:"minColor"`
	MaxColor       [4]float64        `json:"maxColor"`
}

// ParseVColorField parses a field name (ao, curvature, dirty, height, slope, position, normal, basecolor, random, solid, solid:#rrggbb[aa], or #rrggbb[aa]).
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
	case VColorAO, VColorCurvature, VColorDirty, VColorHeight, VColorSlope, VColorPosition, VColorNormal, VColorBaseColor, VColorRandom, VColorSolid:
		return VColorField(lower), nil, nil
	default:
		return VColorNone, nil, fmt.Errorf("unknown vertex color field %q (want ao, curvature, dirty, height, slope, position, normal, basecolor, random or solid)", s)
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

func isValidVColorField(f VColorField) bool {
	switch f {
	case VColorNone, VColorAO, VColorCurvature, VColorDirty, VColorHeight, VColorSlope, VColorPosition, VColorNormal, VColorBaseColor, VColorRandom, VColorSolid:
		return true
	default:
		return false
	}
}

func normalizeVColorField(f VColorField) VColorField {
	if f == VColorDirty {
		return VColorCurvature
	}
	return f
}

// BakeVertexColors bakes geometric fields and/or packs RGBA channels into COLOR_0
// on every visible mesh part of built, then applies optional smoothing, levels and inversion.
func BakeVertexColors(built *scenemodel.Built, opts VColorOptions) (VColorReport, error) {
	if built == nil {
		return VColorReport{}, errors.New("vcolor: nil built scene")
	}
	if opts.Bake != VColorNone && opts.Channels.Any() {
		return VColorReport{}, errors.New("vcolor: cannot combine bake mode with per-channel RGBA packing")
	}
	for _, f := range []VColorField{opts.Bake, opts.Channels.R, opts.Channels.G, opts.Channels.B, opts.Channels.A} {
		if !isValidVColorField(f) {
			return VColorReport{}, fmt.Errorf("vcolor: unknown field %q", f)
		}
	}
	hasPostOp := opts.Smooth > 0 || opts.Invert || opts.HasLevels
	if opts.Bake == VColorNone && !opts.Channels.Any() && !hasPostOp {
		return VColorReport{}, errors.New("vcolor: specify a bake field, channel flags (-r/-g/-b/-a), or a post-op (-smooth, -levels, -invert)")
	}
	if opts.Smooth < 0 {
		return VColorReport{}, fmt.Errorf("vcolor: smooth iterations must be non-negative, got %d", opts.Smooth)
	}
	if math.IsNaN(opts.AODistance) || math.IsInf(opts.AODistance, 0) || opts.AODistance < 0 {
		return VColorReport{}, fmt.Errorf("vcolor: ao-distance must be non-negative, got %v", opts.AODistance)
	}
	if opts.HasLevels {
		if math.IsNaN(opts.LevelsMin) || math.IsNaN(opts.LevelsMax) ||
			math.IsInf(opts.LevelsMin, 0) || math.IsInf(opts.LevelsMax, 0) ||
			opts.LevelsMin >= opts.LevelsMax {
			return VColorReport{}, fmt.Errorf("vcolor: levels min (%v) must be less than max (%v)", opts.LevelsMin, opts.LevelsMax)
		}
	}

	samples := opts.Samples
	if samples == 0 {
		samples = DefaultVColorAOSamples
	}

	bakeField := normalizeVColorField(opts.Bake)
	chFields := [4]VColorField{
		normalizeVColorField(opts.Channels.R),
		normalizeVColorField(opts.Channels.G),
		normalizeVColorField(opts.Channels.B),
		normalizeVColorField(opts.Channels.A),
	}

	needField := func(target VColorField) bool {
		if bakeField == target {
			return true
		}
		for _, cf := range chFields {
			if cf == target {
				return true
			}
		}
		return false
	}
	needAO := needField(VColorAO)
	needCurv := needField(VColorCurvature)
	needBase := needField(VColorBaseColor)
	needRandom := needField(VColorRandom)
	needTopo := needAO || needCurv || needRandom || opts.Smooth > 0

	if needAO || opts.Samples != 0 {
		if samples < MinVColorAOSamples || samples > MaxVColorAOSamples {
			return VColorReport{}, fmt.Errorf("vcolor: samples must be between %d and %d, got %d", MinVColorAOSamples, MaxVColorAOSamples, samples)
		}
	}

	defaultSolid := VColorSolidValue{Color: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, HasAlpha: true}
	if opts.SolidColor != nil {
		defaultSolid = *opts.SolidColor
	}

	var parts []vcolorPartData
	var allTris [][3][3]float64
	globalMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	globalMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := mat3Det(wm) < 0

		// Compute drawable-level object-space bounds for normalized position baking.
		objMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		objMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for pi := range d.Parts {
			for _, pos := range d.Parts[pi].Mesh.Positions {
				objMin[0], objMax[0] = min(objMin[0], float64(pos.X)), max(objMax[0], float64(pos.X))
				objMin[1], objMax[1] = min(objMin[1], float64(pos.Y)), max(objMax[1], float64(pos.Y))
				objMin[2], objMax[2] = min(objMin[2], float64(pos.Z)), max(objMax[2], float64(pos.Z))
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n == 0 {
				continue
			}

			wPos := make([][3]float64, n)
			for i, pos := range m.Positions {
				w := wm.TransformPoint(pos)
				wp := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				wPos[i] = wp
				for a := range 3 {
					globalMin[a] = min(globalMin[a], wp[a])
					globalMax[a] = max(globalMax[a], wp[a])
				}
			}

			wNorm := computeWorldNormals(m, wPos, normalMat, flip)

			var base []math3d.Vec4
			if needBase {
				var err error
				if base, err = vcolorBaseColors(p); err != nil {
					return VColorReport{}, fmt.Errorf("vcolor: basecolor: node %q part %d: %w", d.Node.Name, pi, err)
				}
			}

			if needAO {
				forEachTriangle(*m, func(i0, i1, i2 int) {
					if flip {
						i1, i2 = i2, i1
					}
					allTris = append(allTris, [3][3]float64{wPos[i0], wPos[i1], wPos[i2]})
				})
			}

			parts = append(parts, vcolorPartData{
				part:      p,
				wPos:      wPos,
				wNorm:     wNorm,
				objMin:    objMin,
				objMax:    objMax,
				flip:      flip,
				partIndex: len(parts),
				base:      base,
			})
		}
	}

	report := VColorReport{
		Smooth: opts.Smooth,
		Invert: opts.Invert,
	}
	if opts.Bake != VColorNone {
		report.Mode = string(opts.Bake)
	} else if opts.Channels.Any() {
		report.Mode = "pack"
		report.Channels = make(map[string]string, 4)
		names := [4]string{"r", "g", "b", "a"}
		rawFields := [4]VColorField{opts.Channels.R, opts.Channels.G, opts.Channels.B, opts.Channels.A}
		for i, rf := range rawFields {
			if rf != VColorNone {
				report.Channels[names[i]] = string(rf)
			}
		}
	} else {
		report.Mode = "post"
	}
	if needAO {
		report.Samples = samples
	}
	if opts.HasLevels {
		lv := [2]float64{opts.LevelsMin, opts.LevelsMax}
		report.Levels = &lv
	}

	if len(parts) == 0 {
		return report, nil
	}

	var bvh *surfaceBVH
	var aoEps, aoMaxDist float64
	if needAO {
		bvh = newSurfaceBVH(allTris)
		diag := vcolorVec3Len(sub3(globalMax, globalMin))
		aoEps = max(1e-4, diag*1e-4)
		aoMaxDist = opts.AODistance
		if aoMaxDist <= 0 {
			aoMaxDist = math.Inf(1)
		}
	}

	globalSpanY := globalMax[1] - globalMin[1]

	minCol := [4]float64{math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)}
	maxCol := [4]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := range parts {
		pd := &parts[i]
		p := pd.part
		m := &p.Mesh
		n := len(m.Positions)
		report.PartsProcessed++
		report.TotalVertices += n

		hadLinearColors := len(m.LinearColors) == n
		hadPackedColors := len(m.Colors) == n
		existing, hadExisting := readPartLinearColors(p, m)

		var topo *weldedTopo
		if needTopo {
			topo = buildWeldedTopology(pd.wPos, *m, pd.flip)
		}

		var aoVals []float64
		if needAO {
			aoVals = computeVertexAO(bvh, pd.wPos, pd.wNorm, topo, samples, aoEps, aoMaxDist, pd.partIndex)
		}

		var curvVals []float64
		if needCurv {
			curvVals = computeVertexCurvature(topo, n)
		}

		if needRandom {
			var islands int
			pd.random, islands = vcolorIslandRandom(topo, opts.Seed, pd.partIndex)
			report.Islands += islands
		}

		dst := make([]math3d.Vec4, n)
		if opts.Bake != VColorNone {
			for vi := range n {
				dst[vi] = evalBakeRGB(bakeField, vi, pd, globalMin[1], globalSpanY, aoVals, curvVals, defaultSolid)
			}
		} else if opts.Channels.Any() {
			for vi := range n {
				var base math3d.Vec4
				if hadExisting {
					base = existing[vi]
				} else {
					base = math3d.Vec4{X: 0, Y: 0, Z: 0, W: 1}
				}
				vals := [4]float32{base.X, base.Y, base.Z, base.W}
				for ch := range 4 {
					if chFields[ch] == VColorNone {
						continue
					}
					solid := defaultSolid
					if opts.ChannelSolid[ch] != nil {
						solid = *opts.ChannelSolid[ch]
					}
					vals[ch] = float32(evalChannelScalar(chFields[ch], ch, vi, pd, globalMin[1], globalSpanY, aoVals, curvVals, solid))
				}
				dst[vi] = math3d.Vec4{X: vals[0], Y: vals[1], Z: vals[2], W: vals[3]}
			}
		} else {
			if hadExisting {
				copy(dst, existing)
			} else {
				for vi := range n {
					dst[vi] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
				}
			}
		}

		if opts.Smooth > 0 {
			smoothVertexColors(dst, topo, opts.Smooth)
		}

		if opts.HasLevels {
			invSpan := 1.0 / (opts.LevelsMax - opts.LevelsMin)
			applyAlpha := chFields[3] != VColorNone
			for vi := range n {
				c := dst[vi]
				c.X = float32(vcolorClamp01((float64(c.X) - opts.LevelsMin) * invSpan))
				c.Y = float32(vcolorClamp01((float64(c.Y) - opts.LevelsMin) * invSpan))
				c.Z = float32(vcolorClamp01((float64(c.Z) - opts.LevelsMin) * invSpan))
				if applyAlpha {
					c.W = float32(vcolorClamp01((float64(c.W) - opts.LevelsMin) * invSpan))
				}
				dst[vi] = c
			}
		}

		if opts.Invert {
			for vi := range n {
				c := dst[vi]
				c.X = float32(vcolorClamp01(1.0 - float64(c.X)))
				c.Y = float32(vcolorClamp01(1.0 - float64(c.Y)))
				c.Z = float32(vcolorClamp01(1.0 - float64(c.Z)))
				dst[vi] = c
			}
		}

		for vi := range n {
			c := math3d.Vec4{
				X: float32(vcolorClamp01(float64(dst[vi].X))),
				Y: float32(vcolorClamp01(float64(dst[vi].Y))),
				Z: float32(vcolorClamp01(float64(dst[vi].Z))),
				W: float32(vcolorClamp01(float64(dst[vi].W))),
			}
			dst[vi] = c
			ch := [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
			for k := range 4 {
				minCol[k] = min(minCol[k], ch[k])
				maxCol[k] = max(maxCol[k], ch[k])
			}
		}

		p.VertexColors = dst
		if bakeField == VColorBaseColor {
			// COLOR_0 now carries the material's colour, so the factor and texture are cleared to keep the drawn colour from being applied twice.
			p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			p.Material.BaseColorTexture = nil
			report.MaterialsBaked++
		}
		if hadLinearColors {
			m.LinearColors = append(m.LinearColors[:0], dst...)
		}
		if hadPackedColors {
			for vi, c := range dst {
				m.Colors[vi] = packLinearColor(c)
			}
		}
	}

	report.MinColor = minCol
	report.MaxColor = maxCol
	return report, nil
}

type vcolorPartData struct {
	part      *scenemodel.Part
	wPos      [][3]float64
	wNorm     [][3]float64
	objMin    [3]float64
	objMax    [3]float64
	flip      bool
	partIndex int
	// base holds the linear basecolor field per vertex.
	base []math3d.Vec4
	// random holds the random field per vertex: one RGB triple per island, R doubling as its scalar.
	random [][3]float64
}

func evalBakeRGB(
	field VColorField,
	vi int,
	pd *vcolorPartData,
	globalMinY, globalSpanY float64,
	aoVals, curvVals []float64,
	solid VColorSolidValue,
) math3d.Vec4 {
	switch field {
	case VColorAO:
		v := float32(vcolorClamp01(aoVals[vi]))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorCurvature, VColorDirty:
		v := float32(vcolorClamp01(curvVals[vi]))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorHeight:
		v := float32(evalHeight(pd.wPos[vi][1], globalMinY, globalSpanY))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorSlope:
		v := float32(vcolorClamp01(pd.wNorm[vi][1]))
		return math3d.Vec4{X: v, Y: v, Z: v, W: 1}
	case VColorPosition:
		pos := pd.part.Mesh.Positions[vi]
		return math3d.Vec4{
			X: float32(normAxis(float64(pos.X), pd.objMin[0], pd.objMax[0])),
			Y: float32(normAxis(float64(pos.Y), pd.objMin[1], pd.objMax[1])),
			Z: float32(normAxis(float64(pos.Z), pd.objMin[2], pd.objMax[2])),
			W: 1,
		}
	case VColorNormal:
		wn := pd.wNorm[vi]
		return math3d.Vec4{
			X: float32(vcolorClamp01(0.5*wn[0] + 0.5)),
			Y: float32(vcolorClamp01(0.5*wn[1] + 0.5)),
			Z: float32(vcolorClamp01(0.5*wn[2] + 0.5)),
			W: 1,
		}
	case VColorBaseColor:
		return pd.base[vi]
	case VColorRandom:
		r := pd.random[vi]
		return math3d.Vec4{X: float32(r[0]), Y: float32(r[1]), Z: float32(r[2]), W: 1}
	case VColorSolid:
		return solid.Color
	default:
		return math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
}

func evalChannelScalar(
	field VColorField,
	ch int,
	vi int,
	pd *vcolorPartData,
	globalMinY, globalSpanY float64,
	aoVals, curvVals []float64,
	solid VColorSolidValue,
) float64 {
	switch field {
	case VColorAO:
		return vcolorClamp01(aoVals[vi])
	case VColorCurvature, VColorDirty:
		return vcolorClamp01(curvVals[vi])
	case VColorHeight:
		return evalHeight(pd.wPos[vi][1], globalMinY, globalSpanY)
	case VColorSlope:
		return vcolorClamp01(pd.wNorm[vi][1])
	case VColorPosition:
		pos := pd.part.Mesh.Positions[vi]
		nx := normAxis(float64(pos.X), pd.objMin[0], pd.objMax[0])
		ny := normAxis(float64(pos.Y), pd.objMin[1], pd.objMax[1])
		nz := normAxis(float64(pos.Z), pd.objMin[2], pd.objMax[2])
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
		wn := pd.wNorm[vi]
		switch ch {
		case 0:
			return vcolorClamp01(0.5*wn[0] + 0.5)
		case 1:
			return vcolorClamp01(0.5*wn[1] + 0.5)
		case 2:
			return vcolorClamp01(0.5*wn[2] + 0.5)
		default:
			return vcolorClamp01(0.5*wn[1] + 0.5)
		}
	case VColorBaseColor:
		c := pd.base[vi]
		return vcolorClamp01(float64([4]float32{c.X, c.Y, c.Z, c.W}[ch]))
	case VColorRandom:
		return pd.random[vi][0]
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

func evalHeight(y, minY, spanY float64) float64 {
	if spanY <= 1e-12 {
		return 0
	}
	return vcolorClamp01((y - minY) / spanY)
}

func normAxis(v, lo, hi float64) float64 {
	span := hi - lo
	if span <= 1e-12 {
		return 0
	}
	return vcolorClamp01((v - lo) / span)
}

func vcolorClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func vcolorVec3Len(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func computeWorldNormals(m *render3d.Mesh, wPos [][3]float64, normalMat math3d.Mat3, flip bool) [][3]float64 {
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
	forEachTriangle(*m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		fn := cross3(sub3(wPos[i1], wPos[i0]), sub3(wPos[i2], wPos[i0]))
		out[i0] = add3(out[i0], fn)
		out[i1] = add3(out[i1], fn)
		out[i2] = add3(out[i2], fn)
	})
	for i := range out {
		out[i] = unitVec3(out[i])
	}
	return out
}

// computeVertexAO traces deterministic cosine-weighted hemisphere rays per vertex against bvh.
func computeVertexAO(bvh *surfaceBVH, wPos, wNorm [][3]float64, topo *weldedTopo, samples int, eps, maxDist float64, partIndex int) []float64 {
	n := len(wPos)
	ao := make([]float64, n)
	invSamples := 1.0 / float64(samples)
	for vi := range n {
		p := wPos[vi]
		nrm := wNorm[vi]
		t, b := vcolorOrthoBasis(nrm)
		// Offset along the welded smooth normal so rays at hard-edged concave creases start
		// strictly off all incident faces instead of lying on an adjacent perpendicular wall.
		biasNorm := nrm
		if topo != nil && vi < len(topo.vertToWeld) {
			wn := topo.weldNorm[topo.vertToWeld[vi]]
			if dot3(wn, nrm) > 0 {
				biasNorm = wn
			}
		}
		origin := add3(p, scale3(biasNorm, eps))
		phi0 := vcolorHashAngle(partIndex, vi)

		unoccluded := 0
		for s := range samples {
			u1 := (float64(s) + 0.5) * invSamples
			u2 := radicalInverseVdC(uint32(s))
			r := math.Sqrt(u1)
			theta := 2.0*math.Pi*u2 + phi0
			lx := r * math.Cos(theta)
			ly := r * math.Sin(theta)
			lz := math.Sqrt(max(0.0, 1.0-u1))
			dir := add3(add3(scale3(t, lx), scale3(b, ly)), scale3(nrm, lz))
			if !bvh.anyHit(origin, dir, 1e-6, maxDist, -1) {
				unoccluded++
			}
		}
		ao[vi] = float64(unoccluded) * invSamples
	}
	return ao
}

func vcolorOrthoBasis(n [3]float64) (t, b [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.99 {
		up = [3]float64{1, 0, 0}
	}
	t = unitVec3(cross3(up, n))
	b = cross3(n, t)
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
type weldedTopo struct {
	vertToWeld []int
	weldPos    [][3]float64
	weldNorm   [][3]float64
	neighbors  [][]int
}

func buildWeldedTopology(wPos [][3]float64, m render3d.Mesh, flip bool) *weldedTopo {
	n := len(wPos)
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range wPos {
		for a := range 3 {
			lo[a] = min(lo[a], p[a])
			hi[a] = max(hi[a], p[a])
		}
	}
	diag := vcolorVec3Len(sub3(hi, lo))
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

	forEachTriangle(m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		w0, w1, w2 := vertToWeld[i0], vertToWeld[i1], vertToWeld[i2]
		if w0 == w1 || w1 == w2 || w2 == w0 {
			return
		}
		fn := cross3(sub3(weldPos[w1], weldPos[w0]), sub3(weldPos[w2], weldPos[w0]))
		weldNorm[w0] = add3(weldNorm[w0], fn)
		weldNorm[w1] = add3(weldNorm[w1], fn)
		weldNorm[w2] = add3(weldNorm[w2], fn)
		addEdge(w0, w1)
		addEdge(w1, w2)
		addEdge(w2, w0)
	})

	neighbors := make([][]int, numW)
	for w := range numW {
		weldNorm[w] = unitVec3(weldNorm[w])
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

	return &weldedTopo{
		vertToWeld: vertToWeld,
		weldPos:    weldPos,
		weldNorm:   weldNorm,
		neighbors:  neighbors,
	}
}

// computeVertexCurvature implements Blender's Dirty Vertex Colors: mean angle between the
// smoothed vertex normal and each incident edge direction, mapped to [0, 1] where 0.5 is flat,
// < 0.5 is concave (crevice dirt) and > 0.5 is convex (ridge / edge wear).
func computeVertexCurvature(topo *weldedTopo, numVerts int) []float64 {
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
			edge := sub3(topo.weldPos[nb], pos)
			l := vcolorVec3Len(edge)
			if l <= 1e-12 {
				continue
			}
			dir := scale3(edge, 1.0/l)
			d := dot3(nrm, dir)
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
			weldCurv[w] = vcolorClamp01((sumAngle / float64(count)) / math.Pi)
		}
	}

	out := make([]float64, numVerts)
	for vi := range numVerts {
		out[vi] = weldCurv[topo.vertToWeld[vi]]
	}
	return out
}

// smoothVertexColors runs damped Laplacian smoothing across welded mesh neighbors.
func smoothVertexColors(colors []math3d.Vec4, topo *weldedTopo, iterations int) {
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

// vcolorBaseColors returns the basecolor field of p. It refuses a base colour texture it cannot read per vertex (triplanar, or a mesh without one UV per vertex), since baking only the factor would silently drop the texture's colour.
func vcolorBaseColors(p *scenemodel.Part) ([]math3d.Vec4, error) {
	if tex := p.Material.BaseColorTexture; tex != nil {
		if p.Material.Triplanar {
			return nil, errors.New("the base colour texture is triplanar, not read through UVs")
		}
		if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
			return nil, errors.New("the base colour texture needs one UV per vertex")
		}
		if _, err := newBakeTex(tex); err != nil {
			return nil, fmt.Errorf("base colour texture: %w", err)
		}
	}
	return originalVertexColors(p), nil
}

// vcolorIslandRandom labels the loose parts of topo in order of their lowest welded vertex and returns, per vertex, its island's three random values in [0, 1) and the island count. The values hash seed, partIndex and the island label, so they hold across runs and platforms.
func vcolorIslandRandom(topo *weldedTopo, seed int64, partIndex int) ([][3]float64, int) {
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
			h := vcolorSplitMix64(uint64(seed) ^ uint64(partIndex)<<40 ^ uint64(i)<<4 ^ uint64(k))
			values[i][k] = float64(h>>11) / (1 << 53)
		}
	}
	out := make([][3]float64, len(topo.vertToWeld))
	for vi, w := range topo.vertToWeld {
		out[vi] = values[label[w]]
	}
	return out, islands
}

func vcolorSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}
