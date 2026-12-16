package scene

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// PointerPlayer plays the KHR_animation_pointer channels Kiln set aside from a scene's models (see PointerChannel) on the built materials, lights and cameras: the material factors, the base color texture's offset and scale, light intensity and color and camera yfov. A cutscene's player calls Begin, Add for each glTF clip it plays and Flush, so every pose is a function of time alone.
type PointerPlayer struct {
	clips  map[pointerClipKey][]*pointerTrack
	length map[pointerClipKey]time.Duration
	mats   []*pointerMaterial
	lights []*pointerLight
	cams   []*pointerCamera
}

type pointerClipKey struct{ object, clip string }

// pointerTrack is a channel bound to the value it drives.
type pointerTrack struct {
	ch   PointerChannel
	dst  []float32 // the current value, Width floats, written by Add
	rest []float32
}

// pointerMaterial is one glTF material of one model object: the parts drawing it and the glTF values its channels animate.
type pointerMaterial struct {
	parts    []*scenemodel.Part
	factor   [3]float32 // emissiveFactor
	strength [1]float32 // KHR_materials_emissive_strength
	base     [4]float32
	metallic [1]float32
	rough    [1]float32
	cutoff   [1]float32
	offset   [2]float32 // the base color texture's KHR_texture_transform
	scale    [2]float32
	restRot  float32
	restOff  [2]float32
	restScl  [2]float32
	// set marks the fields a channel drives: emissive, base, metallic, rough, cutoff, uv.
	set [6]bool
	// restVals are the glTF values above as loaded.
	restVals pointerMaterialValues
}

type pointerMaterialValues struct {
	factor   [3]float32
	strength [1]float32
	base     [4]float32
	metallic [1]float32
	rough    [1]float32
	cutoff   [1]float32
	offset   [2]float32
	scale    [2]float32
}

type pointerLight struct {
	light     *scenemodel.Light
	color     [3]float32
	intensity [1]float32
	restColor [3]float32
	restInt   float32
	mult      float32
}

type pointerCamera struct {
	cam      *scenemodel.Camera
	yfov     [1]float32
	restYFov float32
}

// PointerPlayer returns the scene's pointer channel player, or nil when no model of the scene has channels Kiln plays.
func (s *Scene) PointerPlayer() *PointerPlayer {
	if s == nil || s.pointer == nil || len(s.pointer.clips) == 0 {
		return nil
	}
	return s.pointer
}

func (s *Scene) pointerPlayer() *PointerPlayer {
	if s.pointer == nil {
		s.pointer = &PointerPlayer{clips: map[pointerClipKey][]*pointerTrack{}, length: map[pointerClipKey]time.Duration{}}
	}
	return s.pointer
}

// Has reports whether the clip of the model object id has channels the player plays.
func (p *PointerPlayer) Has(id, clip string) bool {
	return p != nil && len(p.clips[pointerClipKey{id, clip}]) > 0
}

// Length is the clip's length as glTF defines it, its last key on any channel, pointer channels included.
func (p *PointerPlayer) Length(id, clip string) time.Duration {
	return p.length[pointerClipKey{id, clip}]
}

// Begin puts every animated value back to the model's own.
func (p *PointerPlayer) Begin() {
	for _, k := range p.clips {
		for _, tr := range k {
			copy(tr.dst, tr.rest)
		}
	}
}

// Add blends the clip of the model object id, sampled at at, into the values with weight in [0, 1]; a later clip on the same value wins in proportion to its weight.
func (p *PointerPlayer) Add(id, clip string, at time.Duration, weight float64) {
	if weight <= 0 {
		return
	}
	w := float32(min(weight, 1))
	sec := float32(at.Seconds())
	for _, tr := range p.clips[pointerClipKey{id, clip}] {
		v := samplePointer(tr.ch, sec)
		for i := range tr.dst {
			tr.dst[i] += (v[i] - tr.dst[i]) * w
		}
	}
}

// Flush writes the values into the built materials, lights and cameras.
func (p *PointerPlayer) Flush() {
	for _, m := range p.mats {
		m.flush()
	}
	for _, l := range p.lights {
		// glTF light colors are linear and may exceed 1, while LightDoc.Color is an 8-bit sRGB color, so the brightest channel above 1 moves into the intensity, as scenemodel builds model lights.
		color, scale := l.color, float32(1)
		if peak := max(color[0], color[1], color[2]); peak > 1 {
			scale = peak
			for i := range color {
				color[i] /= peak
			}
		}
		l.light.Doc.Color = linearRGBHex(color)
		in := max(l.intensity[0], 0) * scale * l.mult
		l.light.Doc.Intensity = &in
	}
	for _, c := range p.cams {
		fov := min(max(math3d.RadToDeg(c.yfov[0]), 0.001), 179.999)
		c.cam.Doc.FOV = &fov
	}
}

func (m *pointerMaterial) flush() {
	for _, part := range m.parts {
		mat := part.Material
		if m.set[0] {
			s := max(m.strength[0], 0)
			mat.Emissive = math3d.Vec3{X: max(m.factor[0], 0) * s, Y: max(m.factor[1], 0) * s, Z: max(m.factor[2], 0) * s}
		}
		if m.set[1] {
			mat.BaseColor = math3d.Vec4{X: unit32(m.base[0]), Y: unit32(m.base[1]), Z: unit32(m.base[2]), W: unit32(m.base[3])}
		}
		if m.set[2] {
			mat.Metallic = unit32(m.metallic[0])
		}
		if m.set[3] {
			mat.Roughness = unit32(m.rough[0])
		}
		if m.set[4] {
			mat.AlphaCutoff = m.cutoff[0]
		}
		if m.set[5] && m.restScl[0] != 0 && m.restScl[1] != 0 {
			// Build bakes the base color texture's own transform into the UVs (uv*S0 + O0), so the change from it is applied on top: uv' = (uv - O0)*S/S0 + O.
			sx, sy := m.scale[0]/m.restScl[0], m.scale[1]/m.restScl[1]
			mat.UVTransform = render3d.UVTransform{Scale: [2]float32{sx, sy}, Offset: [2]float32{m.offset[0] - m.restOff[0]*sx, m.offset[1] - m.restOff[1]*sy}}
		}
		part.Material = mat
	}
}

func unit32(v float32) float32 { return min(max(v, 0), 1) }

// bind binds the channels of the model object o and returns how many it plays.
func (p *PointerPlayer) bind(s *Scene, o *sceneformat.ObjectDoc, chans []PointerChannel) int {
	model := s.Built.Models[o.ID]
	if model == nil || model.Doc == nil {
		return 0
	}
	doc := model.Doc
	mats := map[int]*pointerMaterial{}
	lights := map[int]*pointerLight{}
	cams := map[int]*pointerCamera{}
	played := 0
	for _, ch := range chans {
		dst, rest := p.target(s, o, model, ch.Pointer, mats, lights, cams)
		if dst == nil || len(dst) != ch.Width {
			continue
		}
		key := pointerClipKey{o.ID, ch.Clip}
		p.clips[key] = append(p.clips[key], &pointerTrack{ch: ch, dst: dst, rest: rest})
		length := ch.Duration()
		for i := range doc.Animations {
			if doc.Animations[i].Name == ch.Clip {
				length = max(length, time.Duration(float64(doc.Animations[i].Duration)*float64(time.Second)))
			}
		}
		p.length[key] = max(p.length[key], length)
		played++
	}
	return played
}

// target resolves a JSON pointer of the model to the value it animates and that value as loaded, or nil when Kiln does not play it.
func (p *PointerPlayer) target(s *Scene, o *sceneformat.ObjectDoc, model *scenemodel.Model, ptr string, mats map[int]*pointerMaterial, lights map[int]*pointerLight, cams map[int]*pointerCamera) (dst, rest []float32) {
	doc := model.Doc
	segs := strings.Split(strings.TrimPrefix(ptr, "/"), "/")
	for i, sg := range segs {
		segs[i] = strings.ReplaceAll(strings.ReplaceAll(sg, "~1", "/"), "~0", "~")
	}
	index := func(i int, n int) int {
		if i >= len(segs) {
			return -1
		}
		v, err := strconv.Atoi(segs[i])
		if err != nil || v < 0 || v >= n {
			return -1
		}
		return v
	}
	rest3 := func(v [3]float32) []float32 { return v[:] }
	switch {
	case len(segs) >= 3 && segs[0] == "materials":
		mi := index(1, len(doc.Materials))
		if mi < 0 || o.Material != "" {
			return nil, nil
		}
		m := mats[mi]
		if m == nil {
			if m = s.bindMaterial(model, mi); m == nil {
				return nil, nil
			}
			mats[mi] = m
			p.mats = append(p.mats, m)
		}
		switch strings.Join(segs[2:], "/") {
		case "emissiveFactor":
			m.set[0] = true
			return m.factor[:], rest3(m.restVals.factor)
		case "extensions/KHR_materials_emissive_strength/emissiveStrength":
			m.set[0] = true
			return m.strength[:], m.restVals.strength[:]
		case "pbrMetallicRoughness/baseColorFactor":
			m.set[1] = true
			return m.base[:], m.restVals.base[:]
		case "pbrMetallicRoughness/metallicFactor":
			m.set[2] = true
			return m.metallic[:], m.restVals.metallic[:]
		case "pbrMetallicRoughness/roughnessFactor":
			m.set[3] = true
			return m.rough[:], m.restVals.rough[:]
		case "alphaCutoff":
			m.set[4] = true
			return m.cutoff[:], m.restVals.cutoff[:]
		case "pbrMetallicRoughness/baseColorTexture/extensions/KHR_texture_transform/offset":
			if m.restRot != 0 || doc.Materials[mi].BaseColorTexture == nil {
				return nil, nil
			}
			m.set[5] = true
			return m.offset[:], m.restVals.offset[:]
		case "pbrMetallicRoughness/baseColorTexture/extensions/KHR_texture_transform/scale":
			if m.restRot != 0 || doc.Materials[mi].BaseColorTexture == nil {
				return nil, nil
			}
			m.set[5] = true
			return m.scale[:], m.restVals.scale[:]
		}
	case len(segs) == 5 && segs[0] == "extensions" && segs[1] == "KHR_lights_punctual" && segs[2] == "lights":
		li := index(3, len(doc.Lights))
		if li < 0 {
			return nil, nil
		}
		l := lights[li]
		if l == nil {
			if l = s.bindLight(o, model, li); l == nil {
				return nil, nil
			}
			lights[li] = l
			p.lights = append(p.lights, l)
		}
		switch segs[4] {
		case "intensity":
			return l.intensity[:], []float32{l.restInt}
		case "color":
			return l.color[:], rest3(l.restColor)
		}
	case len(segs) == 4 && segs[0] == "cameras" && segs[2] == "perspective" && segs[3] == "yfov":
		ci := index(1, len(doc.Cameras))
		if ci < 0 || doc.Cameras[ci].Type != gltf.CameraPerspective {
			return nil, nil
		}
		c := cams[ci]
		if c == nil {
			for ni, node := range model.Nodes {
				if node == nil || doc.Nodes[ni].Camera != ci {
					continue
				}
				for _, bc := range s.Built.Cameras {
					if bc != nil && bc.Node == node {
						c = &pointerCamera{cam: bc, restYFov: doc.Cameras[ci].YFOV}
					}
				}
			}
			if c == nil {
				return nil, nil
			}
			cams[ci] = c
			p.cams = append(p.cams, c)
		}
		return c.yfov[:], []float32{c.restYFov}
	}
	return nil, nil
}

// bindMaterial finds the parts the model draws with its glTF material mi: the triangle primitives of each built node's mesh, in the order Build makes their parts.
func (s *Scene) bindMaterial(model *scenemodel.Model, mi int) *pointerMaterial {
	doc := model.Doc
	byNode := map[*scene3d.Node]*scenemodel.Drawable{}
	for _, d := range s.Built.Drawables {
		byNode[d.Node] = d
	}
	m := &pointerMaterial{}
	for ni, node := range model.Nodes {
		if node == nil || doc.Nodes[ni].Mesh < 0 || doc.Nodes[ni].Mesh >= len(doc.Meshes) {
			continue
		}
		d := byNode[node]
		if d == nil {
			continue
		}
		var prims []int
		for _, pr := range doc.Meshes[doc.Nodes[ni].Mesh].Primitives {
			if pr.Mode == gltf.ModeTriangles || pr.Mode == gltf.ModeTriangleStrip || pr.Mode == gltf.ModeTriangleFan {
				prims = append(prims, pr.Material)
			}
		}
		if len(prims) != len(d.Parts) {
			continue
		}
		for j, pm := range prims {
			if pm == mi {
				m.parts = append(m.parts, &d.Parts[j])
			}
		}
	}
	if len(m.parts) == 0 {
		return nil
	}
	gm := &doc.Materials[mi]
	strength, err := gm.EmissiveStrength()
	if err != nil {
		strength = 1
	}
	v := pointerMaterialValues{
		factor:   [3]float32{gm.EmissiveFactor.X, gm.EmissiveFactor.Y, gm.EmissiveFactor.Z},
		strength: [1]float32{strength},
		base:     [4]float32{gm.BaseColorFactor.X, gm.BaseColorFactor.Y, gm.BaseColorFactor.Z, gm.BaseColorFactor.W},
		metallic: [1]float32{gm.MetallicFactor},
		rough:    [1]float32{gm.RoughnessFactor},
		cutoff:   [1]float32{gm.AlphaCutoff},
		offset:   [2]float32{0, 0},
		scale:    [2]float32{1, 1},
	}
	if tr := gm.BaseColorTexture; tr != nil && tr.Transform != nil {
		v.offset, v.scale, m.restRot = tr.Transform.Offset, tr.Transform.Scale, tr.Transform.Rotation
	}
	m.restVals, m.restOff, m.restScl = v, v.offset, v.scale
	m.factor, m.strength, m.base, m.metallic, m.rough, m.cutoff, m.offset, m.scale = v.factor, v.strength, v.base, v.metallic, v.rough, v.cutoff, v.offset, v.scale
	return m
}

// bindLight finds the light Build made for the glTF light li on a node of the model, which it does only when the object sets modelLights.
func (s *Scene) bindLight(o *sceneformat.ObjectDoc, model *scenemodel.Model, li int) *pointerLight {
	doc := model.Doc
	mult := float32(1)
	if o.ModelLightIntensity != nil {
		mult = *o.ModelLightIntensity
	}
	gl := doc.Lights[li]
	for ni, node := range model.Nodes {
		if node == nil || doc.Nodes[ni].Light != li {
			continue
		}
		for _, bl := range s.Built.Lights {
			if bl != nil && bl.Node == node {
				return &pointerLight{light: bl, color: gl.Color, intensity: [1]float32{gl.Intensity}, restColor: gl.Color, restInt: gl.Intensity, mult: mult}
			}
		}
	}
	return nil
}

// samplePointer evaluates the channel at t seconds, held at its first and last keys.
func samplePointer(ch PointerChannel, t float32) []float32 {
	w := ch.Width
	key := func(k int) []float32 {
		if ch.Interpolation == "CUBICSPLINE" {
			return ch.Values[(3*k+1)*w : (3*k+2)*w]
		}
		return ch.Values[k*w : (k+1)*w]
	}
	n := len(ch.Times)
	if t <= ch.Times[0] || n == 1 {
		return key(0)
	}
	if t >= ch.Times[n-1] {
		return key(n - 1)
	}
	k := 0
	for k+1 < n && ch.Times[k+1] <= t {
		k++
	}
	t0, t1 := ch.Times[k], ch.Times[k+1]
	dt := t1 - t0
	u := (t - t0) / dt
	out := make([]float32, w)
	switch ch.Interpolation {
	case "STEP":
		copy(out, key(k))
	case "CUBICSPLINE":
		p0, p1 := key(k), key(k+1)
		m0 := ch.Values[(3*k+2)*w : (3*k+3)*w]   // out-tangent of k
		m1 := ch.Values[(3*(k+1))*w : (3*k+4)*w] // in-tangent of k+1
		u2, u3 := u*u, u*u*u
		for i := range out {
			out[i] = (2*u3-3*u2+1)*p0[i] + (u3-2*u2+u)*dt*m0[i] + (-2*u3+3*u2)*p1[i] + (u3-u2)*dt*m1[i]
		}
	default:
		a, b := key(k), key(k+1)
		for i := range out {
			out[i] = a[i] + (b[i]-a[i])*u
		}
	}
	return out
}

// linearRGBHex is scenemodel's conversion of a linear glTF color in [0, 1] to the sRGB CSS color a LightDoc holds.
func linearRGBHex(c [3]float32) string {
	toSRGB := func(v float32) int {
		v = unit32(v)
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*float32(math.Pow(float64(v), 1/2.4)) - 0.055
		}
		return int(v*255 + 0.5)
	}
	const digits = "0123456789abcdef"
	b := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range c {
		x := toSRGB(v)
		b[1+2*i], b[2+2*i] = digits[x>>4], digits[x&15]
	}
	return string(b)
}
