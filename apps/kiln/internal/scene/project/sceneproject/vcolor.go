package sceneproject

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeVertexColors bakes geometric fields and/or packs RGBA channels into COLOR_0
// on every visible mesh part of built, then applies optional smoothing, levels and inversion.
func BakeVertexColors(built *scenemodel.Built, opts scenevetclinic.VColorOptions) (scenevetclinic.VColorReport, error) {
	if built == nil {
		return scenevetclinic.VColorReport{}, errors.New("vcolor: nil built scene")
	}
	if opts.Bake != scenevetclinic.VColorNone && opts.Channels.Any() {
		return scenevetclinic.VColorReport{}, errors.New("vcolor: cannot combine bake mode with per-channel RGBA packing")
	}
	for _, f := range []scenevetclinic.VColorField{opts.Bake, opts.Channels.R, opts.Channels.G, opts.Channels.B, opts.Channels.A} {
		if !scenevetclinic.IsValidVColorField(f) {
			return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: unknown field %q", f)
		}
	}
	hasGamma := opts.Gamma != 0 && opts.Gamma != 1
	hasPostOp := opts.Smooth > 0 || opts.Invert || opts.HasLevels || hasGamma || opts.HasContrast
	if opts.Bake == scenevetclinic.VColorNone && !opts.Channels.Any() && !hasPostOp {
		return scenevetclinic.VColorReport{}, errors.New("vcolor: specify a bake field, channel flags (-r/-g/-b/-a), or a post-op (-smooth, -levels, -gamma, -contrast, -invert)")
	}
	if math.IsNaN(opts.Gamma) || math.IsInf(opts.Gamma, 0) || opts.Gamma < 0 {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: gamma must be positive, got %v", opts.Gamma)
	}
	if opts.Ramp != nil && !scenevetclinic.IsScalarVColorField(opts.Bake) {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: ramp tints a grey -bake field (ao, ao-height, curvature, dirty, height, slope or radial), not %q", cmp.Or(string(opts.Bake), "channel packing"))
	}
	if opts.HasMix && (math.IsNaN(opts.Mix) || opts.Mix < 0 || opts.Mix > 1) {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: mix must be in [0, 1], got %v", opts.Mix)
	}
	if opts.Smooth < 0 {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: smooth iterations must be non-negative, got %d", opts.Smooth)
	}
	axis, err := scenevetclinic.ParseVColorAxis(opts.Axis)
	if err != nil {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: axis: %w", err)
	}
	blend, err := scenevetclinic.ParseVColorBlend(string(opts.Blend))
	if err != nil {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: blend: %w", err)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale < 0 {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: scale must be positive, got %v", opts.Scale)
	}
	if opts.HasContrast && (math.IsNaN(opts.Contrast) || math.IsInf(opts.Contrast, 0) || opts.Contrast < 0) {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: contrast must be non-negative, got %v", opts.Contrast)
	}
	if math.IsNaN(opts.AODistance) || math.IsInf(opts.AODistance, 0) || opts.AODistance < 0 {
		return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: ao-distance must be non-negative, got %v", opts.AODistance)
	}
	if opts.HasLevels {
		if math.IsNaN(opts.LevelsMin) || math.IsNaN(opts.LevelsMax) ||
			math.IsInf(opts.LevelsMin, 0) || math.IsInf(opts.LevelsMax, 0) ||
			opts.LevelsMin >= opts.LevelsMax {
			return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: levels min (%v) must be less than max (%v)", opts.LevelsMin, opts.LevelsMax)
		}
	}

	samples := opts.Samples
	if samples == 0 {
		samples = scenevetclinic.DefaultVColorAOSamples
	}

	bakeField := scenevetclinic.NormalizeVColorField(opts.Bake, opts.Dirty != nil)
	chFields := [4]scenevetclinic.VColorField{
		scenevetclinic.NormalizeVColorField(opts.Channels.R, opts.Dirty != nil),
		scenevetclinic.NormalizeVColorField(opts.Channels.G, opts.Dirty != nil),
		scenevetclinic.NormalizeVColorField(opts.Channels.B, opts.Dirty != nil),
		scenevetclinic.NormalizeVColorField(opts.Channels.A, opts.Dirty != nil),
	}

	needField := func(target scenevetclinic.VColorField) bool {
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
	needAO := needField(scenevetclinic.VColorAO) || needField(scenevetclinic.VColorAOHeight)
	needRadial := needField(scenevetclinic.VColorRadial)
	needCurv := needField(scenevetclinic.VColorCurvature)
	needDirty := needField(scenevetclinic.VColorDirty)
	needBase := needField(scenevetclinic.VColorBaseColor)
	needRandom := needField(scenevetclinic.VColorRandom)
	needTopo := needAO || needCurv || needRandom || opts.Smooth > 0

	if needAO || opts.Samples != 0 {
		if samples < scenevetclinic.MinVColorAOSamples || samples > scenevetclinic.MaxVColorAOSamples {
			return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: samples must be between %d and %d, got %d", scenevetclinic.MinVColorAOSamples, scenevetclinic.MaxVColorAOSamples, samples)
		}
	}

	defaultSolid := scenevetclinic.VColorSolidValue{Color: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, HasAlpha: true}
	if opts.SolidColor != nil {
		defaultSolid = *opts.SolidColor
	}

	var parts []scenevetclinic.VcolorPartData
	var allTris [][3][3]float64
	globalMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	globalMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := scenecore1.Mat3Det(wm) < 0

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

			wNorm := scenevetclinic.ComputeWorldNormals(m, wPos, normalMat, flip)

			if needDirty && len(opts.Dirty[p]) != n {
				return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: node %q part %d has %d dirty values for %d vertices", d.Node.Name, pi, len(opts.Dirty[p]), n)
			}
			var base []math3d.Vec4
			if needBase {
				var err error
				if base, err = vcolorBaseColors(p); err != nil {
					return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: basecolor: node %q part %d: %w", d.Node.Name, pi, err)
				}
			}

			if needAO {
				scenecore2.ForEachTriangle(*m, func(i0, i1, i2 int) {
					if flip {
						i1, i2 = i2, i1
					}
					allTris = append(allTris, [3][3]float64{wPos[i0], wPos[i1], wPos[i2]})
				})
			}

			parts = append(parts, scenevetclinic.VcolorPartData{
				Part:      p,
				WPos:      wPos,
				WNorm:     wNorm,
				ObjMin:    objMin,
				ObjMax:    objMax,
				Flip:      flip,
				PartIndex: len(parts),
				Base:      base,
				Dirty:     opts.Dirty[p],
			})
		}
	}

	report := scenevetclinic.VColorReport{
		Smooth: opts.Smooth,
		Invert: opts.Invert,
	}
	if axis != 1 {
		report.Axis = string("xyz"[axis])
	}
	if blend != scenevetclinic.VColorBlendReplace {
		report.Blend = string(blend)
	}
	if opts.Bake != scenevetclinic.VColorNone {
		report.Mode = string(opts.Bake)
	} else if opts.Channels.Any() {
		report.Mode = "pack"
		report.Channels = make(map[string]string, 4)
		names := [4]string{"r", "g", "b", "a"}
		rawFields := [4]scenevetclinic.VColorField{opts.Channels.R, opts.Channels.G, opts.Channels.B, opts.Channels.A}
		for i, rf := range rawFields {
			if rf != scenevetclinic.VColorNone {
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

	if needRadial {
		vcolorRadial(parts, globalMin, globalMax, axis)
	}

	var bvh *scenecore7.SurfaceBVH
	var tracer *sceneassembly.AOTracer
	var aoEps, aoMaxDist float64
	if needAO {
		diag := scenevetclinic.VcolorVec3Len(scenecore3.Sub3(globalMax, globalMin))
		aoEps = max(1e-4, diag*1e-4)
		aoMaxDist = opts.AODistance
		if aoMaxDist <= 0 {
			aoMaxDist = math.Inf(1)
		}
		report.Device = rendercore.CPUDeviceInfo(opts.Device, "")
		if opts.Device != "" && opts.Device != rendercore.DeviceCPU {
			var err error
			tracer, err = sceneassembly.OpenAOTracer(opts.Device, sceneassembly.NewTriangleBVH(allTris))
			if err != nil {
				return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: %w", err)
			}
			defer tracer.Close()
			report.Device = tracer.Device
			if tracer.Device.Device == rendercore.DeviceCPU {
				// Without a GPU, auto keeps the CPU's own traversal, bit-exact per GOARCH.
				tracer.Close()
				tracer = nil
			}
		}
		if tracer == nil {
			bvh = scenecore8.NewSurfaceBVH(allTris)
		}
	}

	frame := scenevetclinic.VColorFrame{Axis: axis, Min: globalMin[axis], Span: globalMax[axis] - globalMin[axis], Scale: opts.Scale, Seed: opts.Seed}

	minCol := [4]float64{math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)}
	maxCol := [4]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := range parts {
		pd := &parts[i]
		p := pd.Part
		m := &p.Mesh
		n := len(m.Positions)
		report.PartsProcessed++
		report.TotalVertices += n

		hadLinearColors := len(m.LinearColors) == n
		hadPackedColors := len(m.Colors) == n
		existing, hadExisting := scenemesh.ReadPartLinearColors(p, m)

		var topo *scenevetclinic.WeldedTopo
		if needTopo {
			topo = scenevetclinic.BuildWeldedTopology(pd.WPos, *m, pd.Flip)
		}

		var aoVals []float64
		if needAO {
			if tracer != nil {
				var err error
				if aoVals, err = traceVertexAO(tracer, pd.WPos, pd.WNorm, topo, samples, aoEps, aoMaxDist, pd.PartIndex); err != nil {
					return scenevetclinic.VColorReport{}, fmt.Errorf("vcolor: %w", err)
				}
			} else {
				aoVals = scenevetclinic.ComputeVertexAO(bvh, pd.WPos, pd.WNorm, topo, samples, aoEps, aoMaxDist, pd.PartIndex)
			}
		}

		var curvVals []float64
		if needCurv {
			curvVals = scenevetclinic.ComputeVertexCurvature(topo, n)
		}

		if needRandom {
			var islands int
			pd.Random, islands = scenevetclinic.VcolorIslandRandom(topo, opts.Seed, pd.PartIndex)
			report.Islands += islands
		}

		dst := make([]math3d.Vec4, n)
		if opts.Bake != scenevetclinic.VColorNone {
			for vi := range n {
				dst[vi] = scenevetclinic.EvalBakeRGB(bakeField, vi, pd, frame, aoVals, curvVals, defaultSolid)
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
					if chFields[ch] == scenevetclinic.VColorNone {
						continue
					}
					solid := defaultSolid
					if opts.ChannelSolid[ch] != nil {
						solid = *opts.ChannelSolid[ch]
					}
					vals[ch] = float32(scenevetclinic.EvalChannelScalar(chFields[ch], ch, vi, pd, frame, aoVals, curvVals, solid))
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
			scenevetclinic.SmoothVertexColors(dst, topo, opts.Smooth)
		}

		if opts.HasLevels {
			invSpan := 1.0 / (opts.LevelsMax - opts.LevelsMin)
			applyAlpha := chFields[3] != scenevetclinic.VColorNone
			for vi := range n {
				c := dst[vi]
				c.X = float32(scenevetclinic.VcolorClamp01((float64(c.X) - opts.LevelsMin) * invSpan))
				c.Y = float32(scenevetclinic.VcolorClamp01((float64(c.Y) - opts.LevelsMin) * invSpan))
				c.Z = float32(scenevetclinic.VcolorClamp01((float64(c.Z) - opts.LevelsMin) * invSpan))
				if applyAlpha {
					c.W = float32(scenevetclinic.VcolorClamp01((float64(c.W) - opts.LevelsMin) * invSpan))
				}
				dst[vi] = c
			}
		}

		if hasGamma {
			applyAlpha := chFields[3] != scenevetclinic.VColorNone
			for vi := range n {
				c := dst[vi]
				c.X = float32(math.Pow(scenevetclinic.VcolorClamp01(float64(c.X)), opts.Gamma))
				c.Y = float32(math.Pow(scenevetclinic.VcolorClamp01(float64(c.Y)), opts.Gamma))
				c.Z = float32(math.Pow(scenevetclinic.VcolorClamp01(float64(c.Z)), opts.Gamma))
				if applyAlpha {
					c.W = float32(math.Pow(scenevetclinic.VcolorClamp01(float64(c.W)), opts.Gamma))
				}
				dst[vi] = c
			}
		}

		if opts.HasContrast {
			applyAlpha := chFields[3] != scenevetclinic.VColorNone
			k := float32(opts.Contrast)
			for vi := range n {
				c := dst[vi]
				c.X = (c.X-0.5)*k + 0.5
				c.Y = (c.Y-0.5)*k + 0.5
				c.Z = (c.Z-0.5)*k + 0.5
				if applyAlpha {
					c.W = (c.W-0.5)*k + 0.5
				}
				dst[vi] = c
			}
		}

		if opts.Invert {
			for vi := range n {
				c := dst[vi]
				c.X = float32(scenevetclinic.VcolorClamp01(1.0 - float64(c.X)))
				c.Y = float32(scenevetclinic.VcolorClamp01(1.0 - float64(c.Y)))
				c.Z = float32(scenevetclinic.VcolorClamp01(1.0 - float64(c.Z)))
				dst[vi] = c
			}
		}

		if opts.Ramp != nil {
			lo, hi := opts.Ramp[0], opts.Ramp[1]
			for vi := range n {
				t := float32(scenevetclinic.VcolorClamp01(float64(dst[vi].X)))
				dst[vi] = lo.Add(hi.Sub(lo).Scale(t))
			}
		}

		if opts.HasMix || blend != scenevetclinic.VColorBlendReplace {
			mix := float32(1)
			if opts.HasMix {
				mix = float32(opts.Mix)
			}
			for vi := range n {
				base := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
				if hadExisting {
					base = existing[vi]
				}
				switch blend {
				case scenevetclinic.VColorBlendMultiply:
					prod := math3d.Vec4{X: base.X * dst[vi].X, Y: base.Y * dst[vi].Y, Z: base.Z * dst[vi].Z, W: base.W * dst[vi].W}
					if dst[vi] = prod; mix != 1 || bakeField != scenevetclinic.VColorDirty {
						dst[vi] = base.Add(prod.Sub(base).Scale(mix))
					}
				case scenevetclinic.VColorBlendAdd:
					dst[vi] = base.Add(dst[vi].Scale(mix))
				default:
					dst[vi] = base.Add(dst[vi].Sub(base).Scale(mix))
				}
			}
		}

		if bakeField == scenevetclinic.VColorDirty && opts.Ramp == nil && hadExisting {
			// The mask is a paint-over, so what the alpha channel holds stays.
			for vi := range n {
				dst[vi].W = existing[vi].W
			}
		}

		for vi := range n {
			c := math3d.Vec4{
				X: float32(scenevetclinic.VcolorClamp01(float64(dst[vi].X))),
				Y: float32(scenevetclinic.VcolorClamp01(float64(dst[vi].Y))),
				Z: float32(scenevetclinic.VcolorClamp01(float64(dst[vi].Z))),
				W: float32(scenevetclinic.VcolorClamp01(float64(dst[vi].W))),
			}
			dst[vi] = c
			ch := [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
			for k := range 4 {
				minCol[k] = min(minCol[k], ch[k])
				maxCol[k] = max(maxCol[k], ch[k])
			}
		}

		p.VertexColors = dst
		if bakeField == scenevetclinic.VColorBaseColor {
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
				m.Colors[vi] = scenemesh.PackLinearColor(c)
			}
		}
	}

	report.MinColor = minCol
	report.MaxColor = maxCol
	return report, nil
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
		if _, err := scenecore5.NewBakeTex(tex); err != nil {
			return nil, fmt.Errorf("base colour texture: %w", err)
		}
	}
	return OriginalVertexColors(p), nil
}

// vcolorRadial fills the radial field of parts: each vertex's distance from the axis line through the centre of the bounds lo..hi, divided by the largest such distance.
func vcolorRadial(parts []scenevetclinic.VcolorPartData, lo, hi [3]float64, axis int) {
	// a and b are the two axes across the up axis, in their order.
	a, b := (axis+1)%3, (axis+2)%3
	if a > b {
		a, b = b, a
	}
	ca, cb := 0.5*(lo[a]+hi[a]), 0.5*(lo[b]+hi[b])
	maxR := 0.0
	for i := range parts {
		parts[i].Radial = make([]float64, len(parts[i].WPos))
		for vi, p := range parts[i].WPos {
			r := math.Hypot(p[a]-ca, p[b]-cb)
			parts[i].Radial[vi] = r
			maxR = max(maxR, r)
		}
	}
	if maxR <= 1e-12 {
		for i := range parts {
			clear(parts[i].Radial)
		}
		return
	}
	for i := range parts {
		for vi, r := range parts[i].Radial {
			parts[i].Radial[vi] = scenevetclinic.VcolorClamp01(r / maxR)
		}
	}
}

// traceVertexAO is scenevetclinic.ComputeVertexAO with its rays traced by tr, which may trace them on the GPU.
func traceVertexAO(tr *sceneassembly.AOTracer, wPos, wNorm [][3]float64, topo *scenevetclinic.WeldedTopo, samples int, eps, maxDist float64, partIndex int) ([]float64, error) {
	// No hit lies farther from a ray's origin, which sits within eps of the surface, than the surface's diagonal plus eps, so an unlimited ray stops there and reaches the GPU finite.
	tMax := min(maxDist, 2*(tr.Diag()+eps))
	ao := make([]float64, len(wPos))
	err := tr.Each(context.Background(), len(wPos), func(vi int, trace sceneassembly.AOTrace) {
		dirs := make([][3]float64, samples)
		origin := scenevetclinic.VertexAORays(wPos, wNorm, topo, eps, partIndex, vi, dirs)
		ao[vi] = float64(samples-trace.Occluded(origin, dirs, 1e-6, tMax)) / float64(samples)
	})
	return ao, err
}
