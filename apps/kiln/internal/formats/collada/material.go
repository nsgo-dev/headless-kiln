package collada

import (
	"fmt"
	"math"
	"strings"
)

// Material is a Collada material's common-profile effect mapped to the metallic-roughness model (see effect).
type Material struct {
	Name string
	ID   string
	// Shading is the effect's technique: phong, blinn, lambert or constant.
	Shading string
	// BaseColor is linear RGBA; BaseColorMap, when set, multiplies it.
	BaseColor    [4]float64
	BaseColorMap *Texture
	// AlphaFromMap reports that the transparency reads the base colour map's alpha.
	AlphaFromMap bool
	Emissive     [3]float64
	EmissiveMap  *Texture
	Metallic     float64
	Roughness    float64
	NormalMap    *Texture
	// Unlit reports a constant effect, drawn in its emission colour without lighting.
	Unlit       bool
	DoubleSided bool
}

// Texture is an image an effect samples.
type Texture struct {
	// File is the image's path resolved against the document's directory.
	File string
	// UVSet is the texcoord semantic the effect names.
	UVSet string
	// Placement moves the coordinates of that set to where the image is read; nil leaves them as they are.
	Placement *Placement
}

// Placement is a transform of texture coordinates, v up: they are scaled, turned by Rotation degrees counter-clockwise about the origin, and then moved by Offset.
type Placement struct {
	Scale    [2]float64
	Rotation float64
	Offset   [2]float64
}

// pivot returns how far a turn by p.Rotation about the middle of the image moves coordinates beyond one about the origin.
func (p *Placement) pivot() [2]float64 {
	s, c := math.Sincos(p.Rotation * math.Pi / 180)
	return [2]float64{0.5 - (c*0.5 - s*0.5), 0.5 - (s*0.5 + c*0.5)}
}

// placement reads the 2D texture placement Maya writes in an extra technique of texture element t: the coordinates times repeatU and repeatV, turned by rotateUV degrees about the middle of the image and moved by offsetU and offsetV.
func (r *reader) placement(t *elem, label string) *Placement {
	p := &Placement{Scale: [2]float64{1, 1}}
	for _, x := range t.all("extra") {
		for _, tech := range x.all("technique") {
			p.Scale[0] = tech.child("repeatU").float(p.Scale[0])
			p.Scale[1] = tech.child("repeatV").float(p.Scale[1])
			p.Offset[0] = tech.child("offsetU").float(p.Offset[0])
			p.Offset[1] = tech.child("offsetV").float(p.Offset[1])
			p.Rotation = tech.child("rotateUV").float(p.Rotation)
			for _, k := range []string{"coverageU", "coverageV", "translateFrameU", "translateFrameV", "rotateFrame"} {
				def := 0.0
				if strings.HasPrefix(k, "coverage") {
					def = 1
				}
				if tech.child(k).float(def) != def {
					r.warn("uv_transform", label, "the texture placement's "+k+" is left out")
				}
			}
		}
	}
	if p.Scale[0] == 0 || p.Scale[1] == 0 {
		r.warn("uv_transform", label, "the texture placement repeats the image 0 times; it is left out")
		return nil
	}
	if p.Rotation != 0 {
		by := p.pivot()
		p.Offset[0] += by[0]
		p.Offset[1] += by[1]
	}
	if *p == (Placement{Scale: [2]float64{1, 1}}) {
		return nil
	}
	return p
}

// material returns the index of material id, reading it the first time; -1 when id names no material.
func (r *reader) material(id, label string) int {
	if i, ok := r.mats[id]; ok {
		return i
	}
	e := r.ids[id]
	if e == nil || e.name != "material" {
		r.warn("material", label, fmt.Sprintf("binds %s, which is not a material; drawn without one", id))
		r.mats[id] = -1
		return -1
	}
	m := &Material{Name: e.attr("name"), ID: id, Shading: "lambert", BaseColor: [4]float64{0.8, 0.8, 0.8, 1}, Roughness: 1}
	if m.Name == "" {
		m.Name = id
	}
	r.mats[id] = len(r.sc.Materials)
	r.sc.Materials = append(r.sc.Materials, m)
	fx := r.ids[urlID(e.child("instance_effect").attr("url"))]
	if fx == nil || fx.name != "effect" {
		r.warn("material", m.Name, "the material instances no effect; its default grey is used")
		return r.mats[id]
	}
	r.effect(fx, m)
	return r.mats[id]
}

// effect maps the common profile of effect fx to m, as Blender's and three.js's Collada importers approximate it:
//   - base colour is the diffuse colour, or white times the diffuse texture;
//   - alpha is read from transparent and transparency by the opaque mode (A_ONE by default: transparent's alpha times transparency); 0 is read as opaque, as exporters write it for materials that never set it, and a transparent texture that is the diffuse texture makes the base colour map's alpha the opacity;
//   - emission is the emissive colour or texture;
//   - roughness is 1 for lambert, or when the specular colour is black, else (2/(n+2))^¼ for the Blinn-Phong shininess n, the roughness whose GGX alpha (roughness squared) matches the exponent's lobe width, with a shininess of at most 1 read as a 0 to 1 glossiness scaled to 128;
//   - metallic is 0: Collada's reflective colour describes an environment reflection, not a metal;
//   - a bump texture in an extra technique (FCOLLADA, OpenCOLLADA, MAX3D) is the normal map; constant effects are unlit, their emission the colour.
func (r *reader) effect(fx *elem, m *Material) {
	prof := fx.child("profile_COMMON")
	if prof == nil {
		r.warn("material", m.Name, "the effect has no profile_COMMON; its default grey is used")
		return
	}
	params := map[string]*elem{}
	for _, scope := range []*elem{fx, prof} {
		for _, np := range scope.all("newparam") {
			params[np.attr("sid")] = np
		}
	}
	tech := prof.child("technique")
	if tech == nil {
		r.warn("material", m.Name, "the effect's profile_COMMON has no technique; its default grey is used")
		return
	}
	var model *elem
	for _, k := range tech.kids {
		switch k.name {
		case "phong", "blinn", "lambert", "constant":
			model = k
		}
		if model != nil {
			break
		}
	}
	if model == nil {
		r.warn("material", m.Name, "the effect's technique is not phong, blinn, lambert or constant; its default grey is used")
		return
	}
	m.Shading = model.name
	texture := func(t *elem) *Texture {
		if t == nil {
			return nil
		}
		file := r.samplerImage(t.attr("texture"), params, m.Name)
		if file == "" {
			return nil
		}
		return &Texture{File: file, UVSet: t.attr("texcoord"), Placement: r.placement(t, m.Name)}
	}
	color := func(name string) ([4]float64, *Texture, bool) {
		e := model.child(name)
		if e == nil {
			return [4]float64{}, nil, false
		}
		if t := e.child("texture"); t != nil {
			return [4]float64{1, 1, 1, 1}, texture(t), true
		}
		c := e.child("color")
		if c == nil {
			if p := params[e.path("param").attr("ref")]; p != nil {
				for _, k := range p.kids {
					c = k
				}
			}
		}
		v := c.floats()
		switch len(v) {
		case 3:
			return [4]float64{v[0], v[1], v[2], 1}, nil, true
		case 4:
			return [4]float64{v[0], v[1], v[2], v[3]}, nil, true
		}
		return [4]float64{}, nil, false
	}
	scalar := func(name string, def float64) (float64, bool) {
		e := model.child(name)
		if e == nil {
			return def, false
		}
		if f := e.child("float"); f != nil {
			return f.float(def), true
		}
		if p := params[e.path("param").attr("ref")]; p != nil {
			return p.child("float").float(def), true
		}
		return def, false
	}
	if c, t, ok := color("diffuse"); ok {
		m.BaseColor, m.BaseColorMap = c, t
		if t != nil {
			m.BaseColor = [4]float64{1, 1, 1, 1}
		}
	}
	em, emMap, hasEm := color("emission")
	if hasEm {
		m.Emissive, m.EmissiveMap = [3]float64{em[0], em[1], em[2]}, emMap
	}
	if model.name == "constant" {
		m.Unlit = true
		m.BaseColor, m.BaseColorMap = [4]float64{em[0], em[1], em[2], 1}, emMap
		if !hasEm {
			m.BaseColor = [4]float64{0, 0, 0, 1}
		}
		m.Emissive, m.EmissiveMap = [3]float64{}, nil
	}
	if model.name == "phong" || model.name == "blinn" {
		spec, specMap, _ := color("specular")
		if specMap != nil {
			r.warn("texture_slot", m.Name, "the specular map is left out; the shininess sets the roughness")
		}
		n, _ := scalar("shininess", 20)
		if n > 0 && n <= 1 {
			n *= 128
		}
		if specMap != nil || math.Max(spec[0], math.Max(spec[1], spec[2])) > 0 {
			m.Roughness = math.Min(1, math.Max(0, math.Pow(2/(math.Max(n, 0)+2), 0.25)))
		}
	}
	if tr := model.child("transparent"); tr != nil {
		mode := strings.ToUpper(tr.attr("opaque"))
		if mode == "" {
			mode = "A_ONE"
		}
		t, _ := scalar("transparency", 1)
		c, tm, _ := color("transparent")
		alpha := 1.0
		switch {
		case tm != nil:
			if m.BaseColorMap != nil && tm.File == m.BaseColorMap.File && (mode == "A_ONE" || mode == "") {
				m.AlphaFromMap = true
			} else {
				r.warn("texture_slot", m.Name, "a transparency map that is not the diffuse map's alpha is left out")
			}
		case mode == "A_ONE":
			alpha = c[3] * t
		case mode == "A_ZERO":
			alpha = 1 - c[3]*t
		case mode == "RGB_ZERO":
			alpha = 1 - t*luminance(c)
		case mode == "RGB_ONE":
			alpha = t * luminance(c)
		}
		alpha = math.Min(1, math.Max(0, alpha))
		if alpha <= 0 {
			r.warn("opacity", m.Name, "opacity 0 read as opaque, as exporters write it for materials that never set it")
			alpha = 1
		}
		m.BaseColor[3] *= alpha
	}
	var walk func(e *elem)
	walk = func(e *elem) {
		for _, k := range e.kids {
			switch k.name {
			case "bump":
				if t := texture(k.child("texture")); t != nil && m.NormalMap == nil {
					m.NormalMap = t
				}
			case "double_sided":
				if strings.TrimSpace(k.text) == "1" || strings.EqualFold(strings.TrimSpace(k.text), "true") {
					m.DoubleSided = true
				}
			}
			walk(k)
		}
	}
	for _, x := range fx.all("extra") {
		walk(x)
	}
	for _, x := range prof.all("extra") {
		walk(x)
	}
	for _, x := range tech.all("extra") {
		walk(x)
	}
	for _, slot := range []string{"ambient", "reflective"} {
		if e := model.child(slot); e != nil && e.child("texture") != nil {
			r.warn("texture_slot", m.Name, "the "+slot+" map is left out")
		}
	}
}

func luminance(c [4]float64) float64 { return 0.212671*c[0] + 0.715160*c[1] + 0.072169*c[2] }

// samplerImage returns the file of the image a texture element's sampler names: a sampler2D newparam leading, in 1.4, to a surface's init_from image or, in 1.5, to an instance_image; an image id directly, as some exporters write it.
func (r *reader) samplerImage(name string, params map[string]*elem, label string) string {
	img := ""
	if p := params[name]; p != nil {
		if s := p.child("sampler2D"); s != nil {
			if ii := s.child("instance_image"); ii != nil {
				img = urlID(ii.attr("url"))
			} else if surf := params[strings.TrimSpace(s.child("source").str())]; surf != nil {
				init := surf.path("surface", "init_from")
				img = strings.TrimSpace(init.str())
				if img == "" {
					img = strings.TrimSpace(init.child("ref").str())
				}
			}
		} else if surf := p.child("surface"); surf != nil {
			img = strings.TrimSpace(surf.child("init_from").str())
		}
	}
	if img == "" {
		img = name
	}
	e := r.ids[img]
	if e == nil || e.name != "image" {
		r.warn("texture", label, fmt.Sprintf("texture %s names no image; left out", name))
		return ""
	}
	init := e.child("init_from")
	uri := strings.TrimSpace(init.str())
	if ref := init.child("ref"); ref != nil {
		uri = strings.TrimSpace(ref.text)
	}
	if uri == "" {
		r.warn("texture", label, fmt.Sprintf("image %s is embedded or names no file; left out", img))
		return ""
	}
	return r.resolveImage(uri)
}
