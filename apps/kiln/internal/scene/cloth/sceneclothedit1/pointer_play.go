package sceneclothedit1

import (
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PointerPlayer plays the KHR_animation_pointer channels of a scene's models (see PointerChannel) on the built materials, lights and cameras: the material factors, the base color texture's offset and scale, light intensity and color and camera yfov. A cutscene's player calls Begin, Add for each glTF clip it plays and Flush, so every pose is a function of time alone.
type PointerPlayer struct {
	clips  map[scenefbx.PointerClipKey][]*scenefbx.InternalPointerTrack
	length map[scenefbx.PointerClipKey]time.Duration
	mats   []*scenefbx.InternalPointerMaterial
	lights []*scenefbx.InternalPointerLight
	cams   []*scenefbx.InternalPointerCamera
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
		s.pointer = &PointerPlayer{clips: map[scenefbx.PointerClipKey][]*scenefbx.InternalPointerTrack{}, length: map[scenefbx.PointerClipKey]time.Duration{}}
	}
	return s.pointer
}

// Has reports whether the clip of the model object id has channels the player plays.
func (p *PointerPlayer) Has(id, clip string) bool {
	return p != nil && len(p.clips[scenefbx.PointerClipKey{Object: id, Clip: clip}]) > 0
}

// Length is the clip's length as glTF defines it, its last key on any channel, pointer channels included.
func (p *PointerPlayer) Length(id, clip string) time.Duration {
	return p.length[scenefbx.PointerClipKey{Object: id, Clip: clip}]
}

// Begin puts every animated value back to the model's own.
func (p *PointerPlayer) Begin() {
	for _, k := range p.clips {
		for _, tr := range k {
			copy(tr.Dst, tr.Rest)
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
	for _, tr := range p.clips[scenefbx.PointerClipKey{Object: id, Clip: clip}] {
		v := scenefbx.SamplePointer(tr.Ch, sec)
		for i := range tr.Dst {
			tr.Dst[i] += (v[i] - tr.Dst[i]) * w
		}
	}
}

// Flush writes the values into the built materials, lights and cameras.
func (p *PointerPlayer) Flush() {
	for _, m := range p.mats {
		m.Flush()
	}
	for _, l := range p.lights {
		// glTF light colors are linear and may exceed 1, while LightDoc.Color is an 8-bit sRGB color, so the brightest channel above 1 moves into the intensity, as scenemodel builds model lights.
		color, scale := l.Color, float32(1)
		if peak := max(color[0], color[1], color[2]); peak > 1 {
			scale = peak
			for i := range color {
				color[i] /= peak
			}
		}
		l.Light.Doc.Color = scenefbx.LinearRGBHex(color)
		in := max(l.Intensity[0], 0) * scale * l.Mult
		l.Light.Doc.Intensity = &in
	}
	for _, c := range p.cams {
		fov := min(max(math3d.RadToDeg(c.Yfov[0]), 0.001), 179.999)
		c.Cam.Doc.FOV = &fov
	}
}

// bind binds the channels of the model object o and returns how many it plays.
func (p *PointerPlayer) Bind(s *Scene, o *sceneformat.ObjectDoc, chans []scenefbx.PointerChannel) int {
	model := s.Built.Models[o.ID]
	if model == nil || model.Doc == nil {
		return 0
	}
	doc := model.Doc
	mats := map[int]*scenefbx.InternalPointerMaterial{}
	lights := map[int]*scenefbx.InternalPointerLight{}
	cams := map[int]*scenefbx.InternalPointerCamera{}
	played := 0
	for _, ch := range chans {
		dst, rest := p.Target(s, o, model, ch.Pointer, mats, lights, cams)
		if dst == nil || len(dst) != ch.Width {
			continue
		}
		key := scenefbx.PointerClipKey{Object: o.ID, Clip: ch.Clip}
		p.clips[key] = append(p.clips[key], &scenefbx.InternalPointerTrack{Ch: ch, Dst: dst, Rest: rest})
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
func (p *PointerPlayer) Target(s *Scene, o *sceneformat.ObjectDoc, model *scenemodel.Model, ptr string, mats map[int]*scenefbx.InternalPointerMaterial, lights map[int]*scenefbx.InternalPointerLight, cams map[int]*scenefbx.InternalPointerCamera) (dst, rest []float32) {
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
			m.Set[0] = true
			return m.Factor[:], rest3(m.RestVals.Factor)
		case "extensions/KHR_materials_emissive_strength/emissiveStrength":
			m.Set[0] = true
			return m.Strength[:], m.RestVals.Strength[:]
		case "pbrMetallicRoughness/baseColorFactor":
			m.Set[1] = true
			return m.Base[:], m.RestVals.Base[:]
		case "pbrMetallicRoughness/metallicFactor":
			m.Set[2] = true
			return m.Metallic[:], m.RestVals.Metallic[:]
		case "pbrMetallicRoughness/roughnessFactor":
			m.Set[3] = true
			return m.Rough[:], m.RestVals.Rough[:]
		case "alphaCutoff":
			m.Set[4] = true
			return m.Cutoff[:], m.RestVals.Cutoff[:]
		case "pbrMetallicRoughness/baseColorTexture/extensions/KHR_texture_transform/offset":
			if m.RestRot != 0 || doc.Materials[mi].BaseColorTexture == nil {
				return nil, nil
			}
			m.Set[5] = true
			return m.Offset[:], m.RestVals.Offset[:]
		case "pbrMetallicRoughness/baseColorTexture/extensions/KHR_texture_transform/scale":
			if m.RestRot != 0 || doc.Materials[mi].BaseColorTexture == nil {
				return nil, nil
			}
			m.Set[5] = true
			return m.Scale[:], m.RestVals.Scale[:]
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
			return l.Intensity[:], []float32{l.RestInt}
		case "color":
			return l.Color[:], rest3(l.RestColor)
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
						c = &scenefbx.InternalPointerCamera{Cam: bc, RestYFov: doc.Cameras[ci].YFOV}
					}
				}
			}
			if c == nil {
				return nil, nil
			}
			cams[ci] = c
			p.cams = append(p.cams, c)
		}
		return c.Yfov[:], []float32{c.RestYFov}
	}
	return nil, nil
}

// bindMaterial finds the parts the model draws with its glTF material mi: the triangle primitives of each built node's mesh, in the order Build makes their parts.
func (s *Scene) bindMaterial(model *scenemodel.Model, mi int) *scenefbx.InternalPointerMaterial {
	doc := model.Doc
	byNode := map[*scene3d.Node]*scenemodel.Drawable{}
	for _, d := range s.Built.Drawables {
		byNode[d.Node] = d
	}
	m := &scenefbx.InternalPointerMaterial{}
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
				m.Parts = append(m.Parts, &d.Parts[j])
			}
		}
	}
	if len(m.Parts) == 0 {
		return nil
	}
	gm := &doc.Materials[mi]
	strength, err := gm.EmissiveStrength()
	if err != nil {
		strength = 1
	}
	v := scenefbx.PointerMaterialValues{
		Factor:   [3]float32{gm.EmissiveFactor.X, gm.EmissiveFactor.Y, gm.EmissiveFactor.Z},
		Strength: [1]float32{strength},
		Base:     [4]float32{gm.BaseColorFactor.X, gm.BaseColorFactor.Y, gm.BaseColorFactor.Z, gm.BaseColorFactor.W},
		Metallic: [1]float32{gm.MetallicFactor},
		Rough:    [1]float32{gm.RoughnessFactor},
		Cutoff:   [1]float32{gm.AlphaCutoff},
		Offset:   [2]float32{0, 0},
		Scale:    [2]float32{1, 1},
	}
	if tr := gm.BaseColorTexture; tr != nil && tr.Transform != nil {
		v.Offset, v.Scale, m.RestRot = tr.Transform.Offset, tr.Transform.Scale, tr.Transform.Rotation
	}
	m.RestVals, m.RestOff, m.RestScl = v, v.Offset, v.Scale
	m.Factor, m.Strength, m.Base, m.Metallic, m.Rough, m.Cutoff, m.Offset, m.Scale = v.Factor, v.Strength, v.Base, v.Metallic, v.Rough, v.Cutoff, v.Offset, v.Scale
	return m
}

// bindLight finds the light Build made for the glTF light li on a node of the model, which it does only when the object sets modelLights.
func (s *Scene) bindLight(o *sceneformat.ObjectDoc, model *scenemodel.Model, li int) *scenefbx.InternalPointerLight {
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
				return &scenefbx.InternalPointerLight{Light: bl, Color: gl.Color, Intensity: [1]float32{gl.Intensity}, RestColor: gl.Color, RestInt: gl.Intensity, Mult: mult}
			}
		}
	}
	return nil
}
