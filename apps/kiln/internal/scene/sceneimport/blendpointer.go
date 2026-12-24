package sceneimport

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// pointerClip is the KHR_animation_pointer tracks an action of a light's, camera's or material's data makes.
type pointerClip struct {
	name   string
	tracks []scenecore4.PointerTrack
}

// pointerClips turns the actions that animate the data of the scene's lights and cameras into KHR_animation_pointer tracks, as Blender's glTF exporter writes them: a light's power and exposure as its intensity, its colour, and a spot's cone, and a camera's focal length and sensor as its vertical field of view and its clip range as its near and far planes. Each action is a clip of its name, sampled at every frame of its range as the object clips are; a property glTF has no pointer for is reported.
func (bi *blendImport) pointerClips() []pointerClip {
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	var out []pointerClip
	byName := map[string]int{}
	add := func(clip string, tr scenecore4.PointerTrack) {
		i, ok := byName[clip]
		if !ok {
			i = len(out)
			byName[clip] = i
			out = append(out, pointerClip{name: clip})
		}
		out[i].tracks = append(out[i].tracks, tr)
	}
	for _, o := range bi.sc.Objects {
		n := bi.nodes[o]
		if n == nil {
			continue
		}
		var anim *blend.AnimData
		idType, kind := "", ""
		switch {
		case o.Light != nil && n.light != nil:
			anim, idType, kind = o.Light.Anim, "LA", scenecore2.PointerLight
		case o.Camera != nil && n.camera != nil:
			anim, idType, kind = o.Camera.Anim, "CA", scenecore2.PointerCamera
		default:
			continue
		}
		for _, st := range anim.Actions() {
			s := st.Action.SlotFor(st.SlotHandle, idType)
			if s == nil || len(s.Curves) == 0 {
				continue
			}
			// A driver overrides the animation of its property, as in Blender (driveData).
			curves := slices.DeleteFunc(slices.Clone(s.Curves), func(c *blend.FCurve) bool {
				return slices.ContainsFunc(anim.Drivers, func(d *blend.FCurve) bool { return d.Path == c.Path && d.Index == c.Index })
			})
			frames, times := actionFrames(st.Action, fps)
			props := map[string][]float32{}
			var order []string
			put := func(prop string, v ...float64) {
				if _, ok := props[prop]; !ok {
					order = append(order, prop)
				}
				for _, x := range v {
					props[prop] = append(props[prop], float32(x))
				}
			}
			for _, f := range frames {
				if kind == scenecore2.PointerLight {
					bi.lightPointers(o, st.Action, curves, f, put)
				} else {
					bi.cameraPointers(o, st.Action, curves, f, put)
				}
			}
			for _, prop := range order {
				width := len(props[prop]) / len(frames)
				add(st.Action.Name, scenecore4.PointerTrack{Target: scenecore2.PointerTarget{Kind: kind, Name: n.name, Property: prop, Width: width}, Interpolation: "LINEAR", Times: times, Values: props[prop]})
			}
		}
	}
	bi.materialClips(fps, add)
	return out
}

// actionFrames returns the frames of a's range, one apart, and their times in seconds, as the object clips sample them.
func actionFrames(a *blend.Action, fps float64) ([]float64, []float32) {
	start, end := a.Range()
	zero := min(start, 0)
	var frames []float64
	var times []float32
	for f := start; f <= end+1e-6; f++ {
		frames = append(frames, f)
		times = append(times, float32((f-zero)/fps))
	}
	return frames, times
}

// socketPath matches the RNA path of the default value of a socket of a material's own node, which blendshader.Options.Socket sets.
var socketPath = regexp.MustCompile(`^nodes\[".*"\]\.(?:inputs|outputs)\[\d+\]\.default_value$`)

// propertyPath matches the RNA path of a property of a material's own node other than a socket's default value, which blendshader.Options.Property sets: a colour ramp stop's position or colour, a curves node's point, or a Mix, Map Range, Math or MixRGB node's clamp switch.
var propertyPath = regexp.MustCompile(`^nodes\[".*"\]\.(?:color_ramp\.elements\[\d+\]\.(position|color)|mapping\.curves\[\d+\]\.points\[\d+\]\.(location)|clamp_factor|clamp_result|clamp|use_clamp)$`)

// propertyWidth is the number of components of the property at path, which propertyPath matches: four for a colour, two for a point's location and one for the rest.
func propertyWidth(path string) int {
	m := propertyPath.FindStringSubmatch(path)
	switch {
	case m == nil:
		return 0
	case m[1] == "color":
		return 4
	case m[2] == "location":
		return 2
	}
	return 1
}

// nodeOfPath is the name of the node of the RNA path of a node tree's property, such as nodes["Color Ramp"].color_ramp.elements[1].position, "" for none.
func nodeOfPath(path string) string {
	m := nodeName.FindStringSubmatch(path)
	if m == nil {
		return ""
	}
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(m[1])
}

var nodeName = regexp.MustCompile(`^nodes\["((?:[^"\\]|\\.)*)"\]`)

// matFactors are a material's glTF factors at one frame.
type matFactors struct {
	base         [4]float32
	metal, rough float32
	emit         [3]float32
	// ext holds the values of extFactors, other the values glTF has no pointer for that kiln writes, by otherFactors.
	ext     [len(extFactors)][]float32
	other   [len(otherFactors)][3]float32
	uniform blendshader.Uniform
}

// extFactor is one entry of extFactors.
type extFactor struct {
	what, prop, varies string
	uniform            func(u blendshader.Uniform) bool
	get                func(r *blendshader.Result) []float32
}

// extFactors are the material values Factors gives that kiln writes KHR_animation_pointer channels for in the material extensions blendMaterial writes them in still: what the report calls each, its pointer property, whether Factors gives it for the whole surface and why it keeps its saved value where it does not, and its value as blendMaterial writes it.
var extFactors = [...]extFactor{
	{"IOR", "ior", "which varies over the surface, where glTF takes one IOR", func(u blendshader.Uniform) bool { return u.IOR }, func(r *blendshader.Result) []float32 { return []float32{r.IOR} }},
	{"transmission", "transmissionFactor", "which a baked map carries", func(u blendshader.Uniform) bool { return u.Transmission }, func(r *blendshader.Result) []float32 { return []float32{r.Transmission} }},
	{"coat", "clearcoatFactor", "which a baked map carries", func(u blendshader.Uniform) bool { return u.Coat }, func(r *blendshader.Result) []float32 { return []float32{r.Coat} }},
	{"coat roughness", "clearcoatRoughnessFactor", "which a baked map carries", func(u blendshader.Uniform) bool { return u.CoatRoughness }, func(r *blendshader.Result) []float32 { return []float32{r.CoatRoughness} }},
	// glTF's sheen colour stays within [0, 1], as blendMaterial clamps it.
	{"sheen", "sheenColorFactor", "which a baked map carries", func(u blendshader.Uniform) bool { return u.Sheen }, func(r *blendshader.Result) []float32 {
		return []float32{min(max(r.Sheen[0], 0), 1), min(max(r.Sheen[1], 0), 1), min(max(r.Sheen[2], 0), 1)}
	}},
	{"sheen roughness", "sheenRoughnessFactor", "which a baked map carries", func(u blendshader.Uniform) bool { return u.SheenRoughness }, func(r *blendshader.Result) []float32 { return []float32{r.SheenRoughness} }},
	{"specular", "specularFactor", variesOne, func(u blendshader.Uniform) bool { return u.Specular && u.SpecularTint }, func(r *blendshader.Result) []float32 { f, _ := specularFactors(r); return []float32{f} }},
	{"specular tint", "specularColorFactor", variesOne, func(u blendshader.Uniform) bool { return u.Specular && u.SpecularTint }, func(r *blendshader.Result) []float32 { _, c := specularFactors(r); return c[:] }},
	{"anisotropy", "anisotropyStrength", variesOne, func(u blendshader.Uniform) bool { return u.Anisotropy }, func(r *blendshader.Result) []float32 { return []float32{r.Anisotropy} }},
	{"anisotropic rotation", "anisotropyRotation", variesOne, func(u blendshader.Uniform) bool { return u.AnisotropyRotation }, func(r *blendshader.Result) []float32 { return []float32{anisotropyRotation(r)} }},
	{"thin film thickness", "iridescenceThicknessMaximum", variesOne, func(u blendshader.Uniform) bool { return u.ThinFilm }, func(r *blendshader.Result) []float32 { return []float32{r.ThinFilm} }},
	{"thin film IOR", "iridescenceIor", variesOne, func(u blendshader.Uniform) bool { return u.ThinFilmIOR }, func(r *blendshader.Result) []float32 { return []float32{r.ThinFilmIOR} }},
}

// variesOne is why a specular, anisotropy or thin film value that varies over the surface keeps its saved value: glTF takes one value for the surface, the average blendMaterial writes.
const variesOne = "which varies over the surface, where glTF takes one value"

func extOf(r *blendshader.Result) [len(extFactors)][]float32 {
	var out [len(extFactors)][]float32
	for k, e := range extFactors {
		out[k] = e.get(r)
	}
	return out
}

// otherFactors names the material values Factors gives that kiln writes no KHR_animation_pointer for: subsurface scattering, which ExportGLB writes as KHR_materials_diffuse_transmission coloured by the base colour and a volume when it is on.
var otherFactors = [...]string{"subsurface"}

func otherOf(r *blendshader.Result) [len(otherFactors)][3]float32 {
	return [len(otherFactors)][3]float32{{r.Subsurface}}
}

// materialClips adds the tracks of the actions that animate the materials of meshes: the default values of the sockets of a node tree's own nodes, evaluated as the material is at each frame, or the viewport colour, metallic and roughness of a material without nodes. Its base colour and alpha, metallic, roughness and emission, and its IOR, transmission, coat, sheen, specular, anisotropy and thin film (extFactors), are written to every glTF material kiln makes of it, where they stand for the whole surface; the rest is reported.
func (bi *blendImport) materialClips(fps float64, add func(string, scenecore4.PointerTrack)) {
	byMat := map[*blend.Material][]int{}
	var order []*blend.Material
	gpOnly := map[*blend.Material]bool{}
	for k, i := range bi.mats {
		if k.m == nil {
			continue
		}
		if k.gp != 0 {
			gpOnly[k.m] = true
			continue
		}
		if _, ok := byMat[k.m]; !ok {
			order = append(order, k.m)
		}
		byMat[k.m] = append(byMat[k.m], i)
	}
	for m := range gpOnly {
		if _, ok := byMat[m]; !ok && (len(m.Anim.Actions()) > 0 || len(m.NodeAnim.Actions()) > 0) {
			bi.bd.drop("animation", m.Name, "the material is animated and drawn only on Grease Pencil strokes, whose material animation kiln does not import; it keeps its saved values")
		}
	}
	for _, m := range order {
		slices.Sort(byMat[m])
	}
	slices.SortFunc(order, func(a, b *blend.Material) int { return cmp.Compare(byMat[a][0], byMat[b][0]) })
	for _, m := range order {
		bi.materialAnim(m, byMat[m], fps, add)
	}
}

// materialAnim adds the tracks of the actions that animate m, which the glTF materials idx are made of.
func (bi *blendImport) materialAnim(m *blend.Material, idx []int, fps float64, add func(string, scenecore4.PointerTrack)) {
	for _, st := range m.Anim.Actions() {
		s := st.Action.SlotFor(st.SlotHandle, "MA")
		if s == nil || len(s.Curves) == 0 {
			continue
		}
		var curves []*blend.FCurve
		for _, c := range s.Curves {
			if !m.Nodes && (c.Path == "diffuse_color" || c.Path == "metallic" || c.Path == "roughness") {
				curves = append(curves, c)
				continue
			}
			bi.bd.drop("animation", m.Name, fmt.Sprintf("the action %q animates the material's %s[%d], which kiln does not import", st.Action.Name, c.Path, c.Index))
		}
		if len(curves) == 0 {
			continue
		}
		frames, times := actionFrames(st.Action, fps)
		at := make([]matFactors, len(frames))
		for i, f := range frames {
			v := matFactors{base: m.BaseColor, metal: m.Metallic, rough: m.Roughness, uniform: blendshader.Uniform{BaseColor: true, Alpha: true, Metallic: true, Roughness: true, Emission: true}}
			for _, c := range curves {
				x := float32(c.Eval(f))
				switch {
				case c.Path == "metallic":
					v.metal = clamp32(x)
				case c.Path == "roughness":
					v.rough = clamp32(x)
				case c.Index >= 0 && c.Index < 4:
					v.base[c.Index] = x
				}
			}
			at[i] = v
		}
		bi.materialTracks(m, idx, st.Action, times, at, add)
	}
	if !m.Nodes {
		for _, st := range m.NodeAnim.Actions() {
			bi.bd.drop("animation", m.Name, fmt.Sprintf("the action %q animates the node tree of a material that does not use nodes, which draws in its viewport colour", st.Action.Name))
		}
		return
	}
	for _, st := range m.NodeAnim.Actions() {
		s := st.Action.SlotFor(st.SlotHandle, "NT")
		if s == nil || len(s.Curves) == 0 {
			continue
		}
		var curves, props, other []*blend.FCurve
		for _, c := range s.Curves {
			switch {
			case socketPath.MatchString(c.Path) && c.Index >= 0 && c.Index < 3:
				curves = append(curves, c)
			case socketPath.MatchString(c.Path) && c.Index == 3:
				// A colour socket's alpha, which Cycles does not read.
			case c.Index >= 0 && c.Index < propertyWidth(c.Path):
				props = append(props, c)
			default:
				other = append(other, c)
			}
		}
		// What a node that varies over the surface gives reaches only the maps baked at the saved frame, which glTF cannot animate.
		still := blendshader.Compile(m, bi.shaderOptions(m))
		for _, c := range slices.Concat(curves, props, other) {
			if reached, varies := still.Varies(nodeOfPath(c.Path)); reached && varies {
				bi.bd.drop("animation", m.Name, fmt.Sprintf("the action %q animates the material's node tree's %s[%d], which only its baked maps carry; they keep its saved value", st.Action.Name, c.Path, c.Index))
			} else if slices.Contains(other, c) {
				bi.bd.drop("animation", m.Name, fmt.Sprintf("the action %q animates the material's node tree's %s[%d], which kiln does not import", st.Action.Name, c.Path, c.Index))
			}
		}
		if len(curves) == 0 && len(props) == 0 {
			continue
		}
		frames, times := actionFrames(st.Action, fps)
		at := make([]matFactors, len(frames))
		for i, f := range frames {
			opts := bi.shaderOptions(m)
			// A socket's or property's driver overrides its animation, as in Blender.
			driven, drivenProp := opts.Socket, opts.Property
			opts.Socket = func(path string, v *[3]float32) {
				for _, c := range curves {
					if c.Path == path {
						v[c.Index] = float32(c.Eval(f))
					}
				}
				if driven != nil {
					driven(path, v)
				}
			}
			opts.Property = func(path string, v []float32) {
				for _, c := range props {
					if c.Path == path && c.Index < len(v) {
						v[c.Index] = float32(c.Eval(f))
					}
				}
				if drivenProp != nil {
					drivenProp(path, v)
				}
			}
			r, u := blendshader.Compile(m, opts).Factors()
			at[i] = matFactors{base: r.BaseColor, metal: r.Metallic, rough: r.Roughness, emit: r.Emission, ext: extOf(r), other: otherOf(r), uniform: u}
		}
		bi.materialTracks(m, idx, st.Action, times, at, add)
	}
}

// materialTracks adds the tracks of the factors at that change over a's frames to the glTF materials idx, and reports the changes it cannot write.
func (bi *blendImport) materialTracks(m *blend.Material, idx []int, a *blend.Action, times []float32, at []matFactors, add func(string, scenecore4.PointerTrack)) {
	changes := func(get func(v *matFactors) []float32) bool {
		first := get(&at[0])
		for i := range at[1:] {
			for k, x := range get(&at[i+1]) {
				if math.Abs(float64(x-first[k])) > 1e-6 {
					return true
				}
			}
		}
		return false
	}
	u := at[0].uniform
	drop := func(what, why string) {
		bi.bd.drop("animation", m.Name, fmt.Sprintf("the action %q animates the material's %s, %s; it keeps its saved value", a.Name, what, why))
	}
	base := changes(func(v *matFactors) []float32 { return v.base[:3] })
	alpha := changes(func(v *matFactors) []float32 { return v.base[3:] })
	metal := changes(func(v *matFactors) []float32 { return []float32{v.metal} })
	rough := changes(func(v *matFactors) []float32 { return []float32{v.rough} })
	emit := changes(func(v *matFactors) []float32 { return v.emit[:] })
	for _, pair := range []struct {
		changes, uniform bool
		what             string
	}{{base, u.BaseColor, "base colour"}, {alpha, u.Alpha, "alpha"}, {metal, u.Metallic, "metallic"}, {rough, u.Roughness, "roughness"}, {emit, u.Emission, "emission"}} {
		if pair.changes && !pair.uniform {
			drop(pair.what, "which a baked map carries")
		}
	}
	var ext [len(extFactors)]bool
	for k, e := range extFactors {
		if ext[k] = changes(func(v *matFactors) []float32 { return v.ext[k] }); ext[k] && !e.uniform(u) {
			drop(e.what, e.varies)
			ext[k] = false
		}
	}
	for k, what := range otherFactors {
		if changes(func(v *matFactors) []float32 { return v.other[k][:] }) {
			drop(what, "which glTF has no pointer for that kiln writes")
		}
	}
	base, alpha, metal, rough, emit = base && u.BaseColor, alpha && u.Alpha, metal && u.Metallic, rough && u.Roughness, emit && u.Emission
	for _, i := range idx {
		mat := &bi.ix.mats[i]
		track := func(prop string, width int, get func(v *matFactors) []float32) {
			var vals []float32
			for k := range at {
				vals = append(vals, get(&at[k])...)
			}
			add(a.Name, scenecore4.PointerTrack{Target: scenecore2.PointerTarget{Kind: scenecore2.PointerMaterial, Name: mat.Name, Property: prop, Width: width}, Interpolation: "LINEAR", Times: times, Values: vals})
		}
		if base || alpha {
			still := mat.BaseColor
			track("baseColorFactor", 4, func(v *matFactors) []float32 {
				c := []float32{still.X, still.Y, still.Z, still.W}
				if base {
					copy(c, v.base[:3])
				}
				if alpha {
					c[3] = v.base[3]
				}
				return c
			})
			// A material whose alpha the animation lowers blends, as Blender's exporter writes it.
			if alpha && mat.AlphaMode == render3d.AlphaOpaque {
				mat.AlphaMode = render3d.AlphaBlend
			}
		}
		if metal {
			track("metallicFactor", 1, func(v *matFactors) []float32 { return []float32{v.metal} })
		}
		if rough {
			track("roughnessFactor", 1, func(v *matFactors) []float32 { return []float32{v.rough} })
		}
		if emit {
			// The emission is split as ExportGLB splits a still one: a colour at most one and KHR_materials_emissive_strength above it.
			split := func(v *matFactors) ([3]float32, float32) {
				e := v.emit
				if k := max(e[0], e[1], e[2]); k > 1 {
					return [3]float32{e[0] / k, e[1] / k, e[2] / k}, k
				}
				return e, 1
			}
			track("emissiveFactor", 3, func(v *matFactors) []float32 { c, _ := split(v); return c[:] })
			track("emissiveStrength", 1, func(v *matFactors) []float32 { _, k := split(v); return []float32{k} })
		}
		for k, e := range extFactors {
			if !ext[k] {
				continue
			}
			track(e.prop, len(at[0].ext[k]), func(v *matFactors) []float32 { return v.ext[k] })
			// A film the saved frame leaves at no thickness has no KHR_materials_iridescence, whose factor glTF takes as 0 without it; the film the animation grows covers the surface, as Blender's exporter keeps it.
			if strings.HasPrefix(e.prop, "iridescence") && mat.Iridescence.Factor == 0 {
				ior := slices.IndexFunc(extFactors[:], func(f extFactor) bool { return f.prop == "iridescenceIor" })
				mat.Iridescence.Factor, mat.Iridescence.IOR = 1, at[0].ext[ior][0]
			}
		}
	}
}

// lightPointers puts the glTF light properties the curves animate on o's light at frame f.
func (bi *blendImport) lightPointers(o *blend.Object, a *blend.Action, curves []*blend.FCurve, f float64, put func(string, ...float64)) {
	l := *o.Light
	var power, color, cone bool
	for _, c := range curves {
		v := c.Eval(f)
		switch c.Path {
		case "energy":
			l.Energy, power = v, true
		case "exposure":
			l.Exposure, power = v, true
		case "color":
			if c.Index >= 0 && c.Index < 3 {
				l.Color[c.Index], color = v, true
			}
		case "spot_size":
			l.SpotSize, cone = v, true
		case "spot_blend":
			l.SpotBlend, cone = v, true
		default:
			bi.bd.drop("animation", o.Name, fmt.Sprintf("the action %q animates the light's %s[%d], which glTF has no pointer for", a.Name, c.Path, c.Index))
		}
	}
	lo := *o
	lo.Light = &l
	doc := bi.lightDoc(&lo)
	if doc == nil {
		return
	}
	if power || color {
		put("intensity", float64(*doc.Intensity))
	}
	if color {
		col, _ := bi.lightColour(&lo)
		put("color", col[:]...)
	}
	if cone && l.Type == "spot" {
		put("spot.innerConeAngle", float64(doc.InnerCone)*math.Pi/180)
		put("spot.outerConeAngle", float64(*doc.OuterCone)*math.Pi/180)
	}
}

// cameraPointers puts the glTF camera properties the curves animate on o's camera at frame f.
func (bi *blendImport) cameraPointers(o *blend.Object, a *blend.Action, curves []*blend.FCurve, f float64, put func(string, ...float64)) {
	c := *o.Camera
	var fov, near, far bool
	for _, fc := range curves {
		v := fc.Eval(f)
		switch fc.Path {
		case "lens":
			c.Lens, fov = v, true
		case "sensor_width":
			c.SensorX, fov = v, true
		case "sensor_height":
			c.SensorY, fov = v, true
		case "clip_start":
			c.ClipStart, near = v, true
		case "clip_end":
			c.ClipEnd, far = v, true
		default:
			bi.bd.drop("animation", o.Name, fmt.Sprintf("the action %q animates the camera's %s[%d], which glTF has no pointer for", a.Name, fc.Path, fc.Index))
		}
	}
	if fov && !c.Ortho {
		put("yfov", c.YFov(bi.sc.Width, bi.sc.Height))
	}
	if near {
		put("znear", c.ClipStart)
	}
	if far {
		put("zfar", c.ClipEnd)
	}
}

// addPointerClips writes clips, the light, camera and material clips of a scene, into glb: each into the first clip of its name, or into a new clip that carries actions' custom properties of the action of its name. In a GLB of several glTF scenes, scope holds the nodes of the scene's own: a clip goes into the clip of its name that animates its nodes, and each target is looked for among those nodes and the materials their meshes draw with, where a material renamed for another scene's of the same name (Name.001) is found by its own name.
func addPointerClips(glb []byte, clips []pointerClip, scope map[int]bool, actions map[string]json.RawMessage) ([]byte, error) {
	for _, c := range clips {
		c.tracks = slices.DeleteFunc(c.tracks, func(t scenecore4.PointerTrack) bool { return len(t.Times) == 0 })
		if len(c.tracks) == 0 {
			continue
		}
		g, err := splitGLB(glb)
		if err != nil {
			return nil, err
		}
		var doc pointerScope
		for key, dst := range map[string]any{"nodes": &doc.Nodes, "meshes": &doc.Meshes, "materials": &doc.Materials, "animations": &doc.Animations} {
			if raw, ok := g.doc[key]; ok {
				if err := json.Unmarshal(raw, dst); err != nil {
					return nil, fmt.Errorf("GLB %s: %w", key, err)
				}
			}
		}
		tracks := c.tracks
		if scope != nil {
			tracks = doc.scoped(tracks, scope)
		}
		if glb, _, err = scenecore8.WritePointerAnimationGLBAt(glb, doc.clip(c.name, scope), c.name, actions[c.name], tracks); err != nil {
			return nil, err
		}
	}
	return glb, nil
}

// pointerScope holds what addPointerClips looks a clip and its targets up by in a GLB.
type pointerScope struct {
	Nodes []struct {
		Name string
		Mesh *int
	}
	Meshes []struct {
		Primitives []struct{ Material *int }
	}
	Materials []struct{ Name string }
	// Animations holds the clips' names and the nodes their channels animate.
	Animations []struct {
		Name     string
		Channels []struct {
			Target struct{ Node *int }
		}
	}
}

// clip returns the index of the first clip named name, among those that animate a node of scope when it is not nil, -1 for none.
func (d *pointerScope) clip(name string, scope map[int]bool) int {
	for i, a := range d.Animations {
		if a.Name != name {
			continue
		}
		if scope == nil {
			return i
		}
		for _, c := range a.Channels {
			if c.Target.Node != nil && scope[*c.Target.Node] {
				return i
			}
		}
	}
	return -1
}

// renamed matches the name ExportGLB gives a material whose name another took first, its own with a dot and three digits.
var renamed = regexp.MustCompile(`\.[0-9]{3}$`)

// scoped returns tracks with each target that one node of scope, or one material its meshes draw with, answers to named by its index, as scenecore2.PickByName reads "#<index>"; a target that none or several answer to keeps its name.
func (d *pointerScope) scoped(tracks []scenecore4.PointerTrack, scope map[int]bool) []scenecore4.PointerTrack {
	mats := map[int]bool{}
	for i := range scope {
		if i < len(d.Nodes) && d.Nodes[i].Mesh != nil && *d.Nodes[i].Mesh < len(d.Meshes) {
			for _, p := range d.Meshes[*d.Nodes[i].Mesh].Primitives {
				if p.Material != nil {
					mats[*p.Material] = true
				}
			}
		}
	}
	// one returns the only index of set whose name name gives answers to, -1 when none or several do.
	one := func(set map[int]bool, name func(int) string, match func(string) bool) int {
		found := -1
		for _, i := range slices.Sorted(maps.Keys(set)) {
			if match(name(i)) {
				if found >= 0 {
					return -1
				}
				found = i
			}
		}
		return found
	}
	out := slices.Clone(tracks)
	for k, tr := range out {
		i := -1
		switch tr.Target.Kind {
		case scenecore2.PointerMaterial:
			name := func(i int) string {
				if i < len(d.Materials) {
					return d.Materials[i].Name
				}
				return ""
			}
			if i = one(mats, name, func(s string) bool { return s == tr.Target.Name }); i < 0 {
				i = one(mats, name, func(s string) bool { return renamed.MatchString(s) && s[:len(s)-4] == tr.Target.Name })
			}
		case scenecore2.PointerLight, scenecore2.PointerCamera:
			i = one(scope, func(i int) string {
				if i < len(d.Nodes) {
					return d.Nodes[i].Name
				}
				return ""
			}, func(s string) bool { return s == tr.Target.Name })
		}
		if i >= 0 {
			out[k].Target.Name = "#" + strconv.Itoa(i)
		}
	}
	return out
}

// driveData sets on the data of the scene's lights, cameras and materials the values their drivers give at frame, as Blender's exporter evaluates them: a light's power, exposure, colour and spot cone, a camera's focal length, sensor and clip range, the viewport colour, metallic and roughness of a material without nodes, and the default values of the sockets of a material's own nodes, which its node tree is then evaluated with. Other driven data and drivers kiln cannot evaluate are reported, keeping their saved values.
func (bi *blendImport) driveData(frame float64) {
	var st *blend.State
	value := func(target string, c *blend.FCurve) (float64, bool) {
		if st == nil {
			st = bi.sc.Evaluate(frame)
		}
		v, err := st.DriverValue(c)
		if err != nil {
			bi.bd.drop("driver", target, fmt.Sprintf("the driver of %s[%d] is not evaluated: %v", c.Path, c.Index, err))
			return 0, false
		}
		return v, true
	}
	unread := func(target, what string, c *blend.FCurve) {
		bi.bd.drop("driver", target, fmt.Sprintf("the %s's driven %s[%d] is not imported; it keeps its saved value", what, c.Path, c.Index))
	}
	lights := map[*blend.Light]*blend.Light{}
	cams := map[*blend.Camera]*blend.Camera{}
	mats := map[*blend.Material]bool{}
	for _, o := range bi.sc.Objects {
		if o.Light != nil && o.Light.Anim != nil && len(o.Light.Anim.Drivers) > 0 {
			if l, ok := lights[o.Light]; ok {
				o.Light = l
			} else {
				l := *o.Light
				for _, c := range o.Light.Anim.Drivers {
					v, ok := value(o.Name, c)
					if !ok {
						continue
					}
					switch {
					case c.Path == "energy":
						l.Energy = v
					case c.Path == "exposure":
						l.Exposure = v
					case c.Path == "color" && c.Index >= 0 && c.Index < 3:
						l.Color[c.Index] = v
					case c.Path == "spot_size":
						l.SpotSize = v
					case c.Path == "spot_blend":
						l.SpotBlend = v
					default:
						unread(o.Name, "light", c)
					}
				}
				lights[o.Light] = &l
				o.Light = &l
			}
		}
		if o.Camera != nil && o.Camera.Anim != nil && len(o.Camera.Anim.Drivers) > 0 {
			if c, ok := cams[o.Camera]; ok {
				o.Camera = c
			} else {
				cam := *o.Camera
				for _, c := range o.Camera.Anim.Drivers {
					v, ok := value(o.Name, c)
					if !ok {
						continue
					}
					switch c.Path {
					case "lens":
						cam.Lens = v
					case "sensor_width":
						cam.SensorX = v
					case "sensor_height":
						cam.SensorY = v
					case "clip_start":
						cam.ClipStart = v
					case "clip_end":
						cam.ClipEnd = v
					default:
						unread(o.Name, "camera", c)
					}
				}
				cams[o.Camera] = &cam
				o.Camera = &cam
			}
		}
		for _, m := range o.Materials {
			if m == nil || mats[m] {
				continue
			}
			mats[m] = true
			if m.Anim != nil {
				for _, c := range m.Anim.Drivers {
					v, ok := value(m.Name, c)
					if !ok {
						continue
					}
					switch {
					case !m.Nodes && c.Path == "diffuse_color" && c.Index >= 0 && c.Index < 4:
						m.BaseColor[c.Index] = float32(v)
					case !m.Nodes && c.Path == "metallic":
						m.Metallic = float32(v)
					case !m.Nodes && c.Path == "roughness":
						m.Roughness = float32(v)
					default:
						unread(m.Name, "material", c)
					}
				}
			}
			if m.NodeAnim == nil || len(m.NodeAnim.Drivers) == 0 {
				continue
			}
			if !m.Nodes {
				bi.bd.drop("driver", m.Name, "the material's node tree has drivers, but the material does not use nodes and draws in its viewport colour")
				continue
			}
			sockets := map[blend.Channel]float32{}
			for _, c := range m.NodeAnim.Drivers {
				socket := socketPath.MatchString(c.Path) && c.Index >= 0 && c.Index <= 3
				if !socket && (c.Index < 0 || c.Index >= propertyWidth(c.Path)) {
					unread(m.Name, "material's node tree", c)
					continue
				}
				if v, ok := value(m.Name, c); ok && (!socket || c.Index < 3) {
					sockets[blend.Channel{Path: c.Path, Index: c.Index}] = float32(v)
				}
			}
			if len(sockets) > 0 {
				bi.drivenSockets[m] = sockets
			}
		}
	}
}
