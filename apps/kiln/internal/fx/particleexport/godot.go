package particleexport

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// Godot enum values, from the Godot 4 class reference (ParticleProcessMaterial.EmissionShape, BaseMaterial3D.Transparency, BlendMode, ShadingMode, CullMode and BillboardMode, GPUParticles3D.TransformAlign and DrawOrder, Curve.TangentMode).
const (
	godotEmitPoint  = 0
	godotEmitSphere = 1
	godotEmitBox    = 3
	godotEmitRing   = 6

	godotTransparencyAlpha = 1
	godotBlendMix          = 0
	godotBlendAdd          = 1
	godotBlendPremult      = 4
	godotUnshaded          = 0
	godotCullDisabled      = 2
	godotBillboardParticle = 3

	godotAlignZBillboardYToVelocity = 3
	godotDrawOrderViewDepth         = 3
	godotTangentLinear              = 1
)

// godotRes is one sub_resource: its type, id and property lines.
type godotRes struct {
	typ, id string
	props   []string
}

// Godot writes e as a Godot 4 text scene (https://docs.godotengine.org/en/stable/contributing/development/file_formats/tscn.html): a GPUParticles3D drawing a QuadMesh with an unshaded StandardMaterial3D through a ParticleProcessMaterial, its size and colour over life a CurveTexture and a GradientTexture1D, and a one-shot, fully explosive GPUParticles3D child named Burst for e.Burst, sharing both materials. Godot shares Kiln's axes and units, so positions, directions and gravity go over as they are; the emitter's offset and rotation are the node's transform. Property names follow the Godot 4 class reference of those classes. It returns the scene and the notes on what Godot approximates or drops.
func Godot(e *Effect) ([]byte, []string) {
	c := e.Config
	notes := append(append([]string(nil), e.Notes...), e.droppedNotes("Godot")...)
	note := func(format string, a ...any) { notes = append(notes, e.Name+": "+fmt.Sprintf(format, a...)) }

	var ext []string
	var subs []godotRes
	if e.Texture != "" {
		ext = append(ext, fmt.Sprintf("[ext_resource type=\"Texture2D\" path=%q id=\"1_texture\"]", e.Texture))
	}

	// Size over life: the curve normalized to a peak of 1, its peak folded into scale_min and scale_max.
	sizes, peak := e.sizeStops()
	ts := make([]float64, len(sizes))
	vs := make([]float64, len(sizes))
	for i, s := range sizes {
		ts[i], vs[i] = clamp01(float64(s.T)), float64(s.Value)
	}
	in, out := slopes(ts, vs)
	var pts []string
	for i := range ts {
		pts = append(pts, fmt.Sprintf("Vector2(%s, %s), %s, %s, %d, %d", fnum(ts[i]), fnum(vs[i]), fnum(in[i]), fnum(out[i]), godotTangentLinear, godotTangentLinear))
	}
	subs = append(subs,
		godotRes{"Curve", "Curve_scale", []string{"_data = [" + strings.Join(pts, ", ") + "]", fmt.Sprintf("point_count = %d", len(ts))}},
		godotRes{"CurveTexture", "CurveTexture_scale", []string{`curve = SubResource("Curve_scale")`}},
	)

	// Colour over life, multiplied by Emissive for additive particles so they glow past white.
	stops, sampled := e.colorStops()
	if sampled {
		note("the colour and alpha curves are multiplied at their stops into one gradient, which interpolates linearly between them")
	}
	glow := e.Emissive > 1 && c.Blend == particles.BlendAdditive
	var offs, cols []string
	for _, s := range stops {
		k := 1.0
		if glow {
			k = e.Emissive
		}
		offs = append(offs, fnum(s.T))
		cols = append(cols, fmt.Sprintf("%s, %s, %s, %s", fnum(s.RGBA[0]*k), fnum(s.RGBA[1]*k), fnum(s.RGBA[2]*k), fnum(s.RGBA[3])))
	}
	gradTex := []string{`gradient = SubResource("Gradient_color")`}
	if glow {
		gradTex = append(gradTex, "use_hdr = true")
	} else if e.Emissive > 1 {
		note("the emissive strength %s is not carried to alpha-blended particles; Godot multiplies only additive particles' colours by it", fnum(e.Emissive))
	}
	subs = append(subs,
		godotRes{"Gradient", "Gradient_color", []string{"offsets = PackedFloat32Array(" + strings.Join(offs, ", ") + ")", "colors = PackedColorArray(" + strings.Join(cols, ", ") + ")"}},
		godotRes{"GradientTexture1D", "GradientTexture1D_color", gradTex},
	)

	pm := e.godotProcess(peak, note)
	subs = append(subs, godotRes{"ParticleProcessMaterial", "ParticleProcessMaterial_1", pm})

	// Camera-facing quads billboard in the material; velocity-stretched ones through the node's transform_align, which needs the material's billboard off.
	velocity := c.Billboard == particles.BillboardStretched
	mat := []string{fmt.Sprintf("transparency = %d", godotTransparencyAlpha)}
	switch c.Blend {
	case particles.BlendAdditive:
		mat = append(mat, fmt.Sprintf("blend_mode = %d", godotBlendAdd))
	case particles.BlendPremultiplied:
		mat = append(mat, fmt.Sprintf("blend_mode = %d", godotBlendPremult))
	default:
		mat = append(mat, fmt.Sprintf("blend_mode = %d", godotBlendMix))
	}
	mat = append(mat, fmt.Sprintf("cull_mode = %d", godotCullDisabled), fmt.Sprintf("shading_mode = %d", godotUnshaded), "vertex_color_use_as_albedo = true", "vertex_color_is_srgb = true")
	if e.Texture != "" {
		mat = append(mat, `albedo_texture = ExtResource("1_texture")`)
	} else {
		note("no particle texture: the quads draw as solid squares; set the material's albedo_texture")
	}
	if !velocity {
		mat = append(mat, fmt.Sprintf("billboard_mode = %d", godotBillboardParticle), "billboard_keep_scale = true")
		if c.Billboard == particles.BillboardCylindrical {
			note("cylindrical billboards face the camera fully; Godot's particle billboard has no locked axis")
		}
	}
	if fb := c.Flipbook; fb.Active() {
		mat = append(mat, fmt.Sprintf("particles_anim_h_frames = %d", max(fb.Columns, 1)), fmt.Sprintf("particles_anim_v_frames = %d", max(fb.Rows, 1)), fmt.Sprintf("particles_anim_loop = %t", fb.Loop))
		if velocity {
			note("Godot plays a flipbook only on particle billboards, so the velocity-stretched quads keep the first frame")
		}
	}
	subs = append(subs, godotRes{"StandardMaterial3D", "StandardMaterial3D_1", mat})
	subs = append(subs, godotRes{"QuadMesh", "QuadMesh_1", []string{`material = SubResource("StandardMaterial3D_1")`, fmt.Sprintf("size = Vector2(1, %s)", fnum(e.aspect()))}})
	if velocity {
		note("Godot stretches quads to a fixed length of %s widths, the length at the mean speed, where Kiln lengthens each by its own speed", fnum(e.aspect()))
	}

	// Godot keeps a fixed pool of amount particles, each respawning when its lifetime ends, so it emits amount / lifetime per second.
	_, lhi := e.lifetime()
	maxP := e.maxParticles()
	rate := float64(c.Rate)
	amount := int(math.Round(rate * lhi))
	if amount > maxP {
		note("the rate of %s/s over a lifetime of %ss needs %d particles, more than the cap of %d; Godot emits %d per lifetime", fnum(rate), fnum(lhi), amount, maxP, maxP)
		amount = maxP
	}
	if rate > 0 {
		amount = max(amount, 1)
		if math.Abs(float64(amount)/lhi-rate) > 0.05*rate {
			note("Godot emits amount / lifetime = %s particles per second for the rate of %s", fnum(float64(amount)/lhi), fnum(rate))
		}
	}
	if rate > 0 && !e.Looping {
		note("the one-shot effect emits one lifetime's particles; Godot has no emission duration of %ss", fnum(e.duration()))
	}
	common := func(b *strings.Builder) {
		if e.Stopped {
			b.WriteString("emitting = false\n")
		}
		fmt.Fprintf(b, "lifetime = %s\n", fnum(lhi))
		if c.Space == particles.SpaceLocal {
			b.WriteString("local_coords = true\n")
		}
		if c.Blend == particles.BlendAlpha {
			fmt.Fprintf(b, "draw_order = %d\n", godotDrawOrderViewDepth)
		}
		if velocity {
			fmt.Fprintf(b, "transform_align = %d\n", godotAlignZBillboardYToVelocity)
		}
		if bb := e.Bounds; bb != nil {
			fmt.Fprintf(b, "visibility_aabb = AABB(%s, %s, %s, %s, %s, %s)\n", fnum(bb.Min[0]), fnum(bb.Min[1]), fnum(bb.Min[2]), fnum(bb.Max[0]-bb.Min[0]), fnum(bb.Max[1]-bb.Min[1]), fnum(bb.Max[2]-bb.Min[2]))
		}
		b.WriteString("process_material = SubResource(\"ParticleProcessMaterial_1\")\ndraw_pass_1 = SubResource(\"QuadMesh_1\")\n")
	}

	var body strings.Builder
	name := safeName(e.Name)
	fmt.Fprintf(&body, "[node name=%q type=\"GPUParticles3D\"]\n", name)
	if t := godotEmitterTransform(c); t != "" {
		fmt.Fprintf(&body, "transform = %s\n", t)
	}
	switch {
	case rate > 0:
		fmt.Fprintf(&body, "amount = %d\n", amount)
		if !e.Looping {
			body.WriteString("one_shot = true\n")
		}
	case e.Burst > 0:
		fmt.Fprintf(&body, "amount = %d\none_shot = true\nexplosiveness = 1\n", e.Burst)
	default:
		if !e.Stopped {
			body.WriteString("emitting = false\n")
		}
		body.WriteString("amount = 1\n")
		note("the effect has no rate and no burst, so it emits nothing until game code sets amount and emitting")
	}
	common(&body)
	if rate > 0 && e.Burst > 0 {
		fmt.Fprintf(&body, "\n[node name=\"Burst\" type=\"GPUParticles3D\" parent=\".\"]\namount = %d\none_shot = true\nexplosiveness = 1\n", e.Burst)
		common(&body)
		if e.Looping {
			note("the burst of %d fires once when the effect starts; restart the Burst node to fire it again", e.Burst)
		}
	}

	var outB strings.Builder
	fmt.Fprintf(&outB, "[gd_scene load_steps=%d format=3]\n\n", len(ext)+len(subs)+1)
	for _, l := range ext {
		outB.WriteString(l + "\n\n")
	}
	for _, r := range subs {
		fmt.Fprintf(&outB, "[sub_resource type=%q id=%q]\n", r.typ, r.id)
		for _, p := range r.props {
			outB.WriteString(p + "\n")
		}
		outB.WriteString("\n")
	}
	outB.WriteString(body.String())
	return []byte(outB.String()), notes
}

// godotProcess is the ParticleProcessMaterial's property lines: emission shape, direction and spread, speeds, gravity, damping, accelerations, turbulence, scale, colour, rotation and flipbook timing.
func (e *Effect) godotProcess(peak float64, note func(string, ...any)) []string {
	c := e.Config
	var p []string
	add := func(format string, a ...any) { p = append(p, fmt.Sprintf(format, a...)) }

	llo, lhi := e.lifetime()
	if lhi > 0 && llo < lhi {
		add("lifetime_randomness = %s", fnum(1-llo/lhi))
	}

	dir := vec(c.Direction)
	if c.Direction.LenSq() < 1e-12 {
		dir = [3]float64{0, 1, 0}
	}
	spread := float64(c.Spread)
	s := e.Shape
	switch s.Kind {
	case "point":
		add("emission_shape = %d", godotEmitPoint)
	case "sphere", "hemisphere":
		add("emission_shape = %d", godotEmitSphere)
		add("emission_sphere_radius = %s", fnum(s.Radius))
		if s.Kind == "hemisphere" {
			note("Godot has no hemisphere emission shape; particles start in the whole sphere")
		}
	case "box":
		add("emission_shape = %d", godotEmitBox)
		add("emission_box_extents = Vector3(%s, %s, %s)", fnum(s.Width/2), fnum(s.Height/2), fnum(s.Depth/2))
		if math.Abs(math.Abs(dir[1])-1) > 1e-6 && (s.Width != s.Height || s.Height != s.Depth) {
			note("the box's sides follow the emitter's axes, not the emission direction")
		}
	case "cone":
		// Godot's ring with no inner radius and no height is the cone's base disk, area-uniform as Kiln samples it.
		if s.Radius > 0 {
			add("emission_shape = %d", godotEmitRing)
			add("emission_ring_axis = Vector3(%s, %s, %s)", fnum(dir[0]), fnum(dir[1]), fnum(dir[2]))
			add("emission_ring_height = 0")
			add("emission_ring_radius = %s", fnum(s.Radius))
			add("emission_ring_inner_radius = 0")
		} else {
			add("emission_shape = %d", godotEmitPoint)
		}
		if s.Angle > 0 {
			spread += s.Angle
			note("the cone's outward fan of %s degrees is added to the spread, so directions no longer follow where a particle starts on the base", fnum(degrees(s.Angle)))
		}
	case "ring":
		add("emission_shape = %d", godotEmitRing)
		add("emission_ring_axis = Vector3(%s, %s, %s)", fnum(dir[0]), fnum(dir[1]), fnum(dir[2]))
		add("emission_ring_height = 0")
		add("emission_ring_radius = %s", fnum(s.Radius))
		add("emission_ring_inner_radius = %s", fnum(s.InnerRadius))
	default:
		add("emission_shape = %d", godotEmitPoint)
		note("the %s emission shape is not carried to Godot; particles start at the emitter's origin", s.Kind)
	}
	add("direction = Vector3(%s, %s, %s)", fnum(dir[0]), fnum(dir[1]), fnum(dir[2]))
	spreadDeg := math.Min(180, degrees(spread))
	add("spread = %s", fnum(spreadDeg))
	if spreadDeg > 0 && spreadDeg < 180 {
		note("Godot samples the spread angle its own way, so the %s-degree cone fills differently from Kiln's uniform one", fnum(spreadDeg))
	}
	vlo, vhi := e.speed()
	add("initial_velocity_min = %s", fnum(vlo))
	add("initial_velocity_max = %s", fnum(vhi))
	g := vec(c.Gravity)
	add("gravity = Vector3(%s, %s, %s)", fnum(g[0]), fnum(g[1]), fnum(g[2]))

	// Godot's damping takes off a fixed speed per second; Kiln's drag takes off a share of the speed, so it becomes the damping at the mean initial speed.
	damp, constant := curveMean(c.Damping)
	if !constant {
		note("the damping curve is carried as its mean, %s m/s²", fnum(damp))
	}
	if c.Drag > 0 {
		d := float64(c.Drag) * 0.5 * (vlo + vhi)
		damp += d
		note("the drag of %s/s, which slows each particle in proportion to its speed, is carried as a damping of %s m/s², its deceleration at the mean initial speed", fnum(float64(c.Drag)), fnum(d))
	}
	if damp > 0 {
		add("damping_min = %s", fnum(damp))
		add("damping_max = %s", fnum(damp))
	}
	if ra, constant := curveMean(c.RadialAccel); ra != 0 {
		add("radial_accel_min = %s", fnum(ra))
		add("radial_accel_max = %s", fnum(ra))
		if !constant {
			note("the radial acceleration curve is carried as its mean, %s m/s²", fnum(ra))
		}
	}
	if ta, constant := curveMean(c.TangentialAccel); ta != 0 {
		// NSGo Game accelerates along axis x offset; Godot along offset x gravity direction, so the sign follows gravity's side of the axis.
		axis := e.direction()
		gl := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2])
		sign := 0.0
		if gl > 1e-9 {
			sign = (g[0]*axis[0] + g[1]*axis[1] + g[2]*axis[2]) / gl
		}
		if math.Abs(sign) < 0.99 {
			note("Godot turns the tangential acceleration about the gravity direction, which is not the emission axis here, so the swirl turns about another axis or not at all")
		}
		gt := -ta
		if sign < 0 {
			gt = ta
		}
		add("tangential_accel_min = %s", fnum(gt))
		add("tangential_accel_max = %s", fnum(gt))
		if !constant {
			note("the tangential acceleration curve is carried as its mean, %s m/s²", fnum(ta))
		}
	}
	if t := c.Turbulence; t.Strength > 0 {
		scale := float64(t.Scale)
		if scale <= 0 {
			scale = 1
		}
		add("turbulence_enabled = true")
		add("turbulence_noise_scale = %s", fnum(math.Min(10, 1/scale)))
		inf := math.Max(0.01, math.Min(1, 0.1*float64(t.Strength)))
		add("turbulence_influence_min = %s", fnum(inf))
		add("turbulence_influence_max = %s", fnum(inf))
		note("Godot's turbulence is a different noise steering velocity by influence, set to %s from the strength of %s m/s²; tune it by eye", fnum(inf), fnum(float64(t.Strength)))
	}

	slo, shi := e.size()
	add("scale_min = %s", fnum(slo*peak))
	add("scale_max = %s", fnum(shi*peak))
	add(`scale_curve = SubResource("CurveTexture_scale")`)
	add(`color_ramp = SubResource("GradientTexture1D_color")`)
	if c.InitialRotationMin != 0 || c.InitialRotationMax != 0 {
		add("angle_min = %s", fnum(degrees(float64(c.InitialRotationMin))))
		add("angle_max = %s", fnum(degrees(float64(c.InitialRotationMax))))
	}
	if c.RotationSpeedMin != 0 || c.RotationSpeedMax != 0 {
		add("angular_velocity_min = %s", fnum(degrees(float64(c.RotationSpeedMin))))
		add("angular_velocity_max = %s", fnum(degrees(float64(c.RotationSpeedMax))))
	}
	if fb := c.Flipbook; fb.Active() {
		// anim_speed 1 plays the sheet once over a particle's life, NSGo Game's lifetime mode; an FPS becomes the speed at the mean lifetime.
		speed := 1.0
		if fb.FPS > 0 {
			speed = float64(fb.FPS) * 0.5 * (llo + lhi) / float64(fb.TotalFrames())
			note("the flipbook's %s frames per second become an animation speed of %s sheets per lifetime, exact only at the mean lifetime", fnum(float64(fb.FPS)), fnum(speed))
		}
		add("anim_speed_min = %s", fnum(speed))
		add("anim_speed_max = %s", fnum(speed))
		off := float64(fb.Offset) / float64(fb.TotalFrames())
		if fb.RandomStart {
			add("anim_offset_min = 0")
			add("anim_offset_max = 1")
		} else if off > 0 {
			add("anim_offset_min = %s", fnum(off))
			add("anim_offset_max = %s", fnum(off))
		}
	}
	return p
}

// godotEmitterTransform is the node's Transform3D, the emitter's rotation and offset, or "" for the identity.
func godotEmitterTransform(c particles.Emitter3DConfig) string {
	q := c.Rotation
	if q == (math3d.Quat{}) {
		q = math3d.QuatIdentity()
	}
	p := vec(c.Position)
	if q == math3d.QuatIdentity() && p == ([3]float64{}) {
		return ""
	}
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	// Basis rows of the rotation matrix, then the origin.
	m := []float64{
		1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w),
		2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w),
		2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y),
		p[0], p[1], p[2],
	}
	s := make([]string, len(m))
	for i, v := range m {
		s[i] = fnum(v)
	}
	return "Transform3D(" + strings.Join(s, ", ") + ")"
}
