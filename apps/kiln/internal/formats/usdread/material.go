package usdread

import (
	"fmt"
	"strings"
)

// maxConnections bounds how many connections an input is followed through.
const maxConnections = 32

// source is what a shader input resolves to: a value, a texture output, or a primvar reader's variable, with the UsdTransform2d between it and the input.
type source struct {
	val     *Value
	tex     *Texture
	primvar string
	xf      *Texture // UV transform fields only
}

// material returns the index of the Material at path, reading it the first time; -1 when path is empty or names no Material (warned for user, the prim binding it).
func (f *flattener) material(path, user string) int {
	if path == "" {
		return -1
	}
	if i, ok := f.mats[path]; ok {
		return i
	}
	p := f.prims[path]
	if p == nil || p.Type != "Material" {
		f.warn("material", user, fmt.Sprintf("binds %s, which is not a Material of the stage; drawn without a material", path))
		f.mats[path] = -1
		return -1
	}
	name := p.Name
	m := &Material{Name: name, Path: path, Diffuse: [3]float64{0.18, 0.18, 0.18}, Opacity: 1, Roughness: 0.5}
	f.mats[path] = len(f.sc.Materials)
	f.sc.Materials = append(f.sc.Materials, m)
	surf := p.Attr("outputs:surface")
	if surf == nil || len(surf.Connect) == 0 {
		if p.Attr("outputs:mtlx:surface") != nil {
			f.warn("material", path, "only a MaterialX surface is authored, which the reader does not evaluate; the UsdPreviewSurface fallbacks are used")
		} else {
			f.warn("material", path, "no surface output is connected; the UsdPreviewSurface fallbacks are used")
		}
		return f.mats[path]
	}
	// The surface may pass through node graph outputs before it reaches its shader.
	var sh *Prim
	var shPath string
	for cur, hops := surf, 0; cur != nil && len(cur.Connect) > 0 && hops < maxConnections; hops++ {
		tp, prop := splitProp(cur.Connect[0])
		t := f.prims[tp]
		if t == nil {
			break
		}
		if t.Type == "Shader" {
			sh, shPath = t, tp
			break
		}
		cur = t.Attr(prop)
	}
	if sh == nil {
		f.warn("material", path, "its surface output connects to no shader; the UsdPreviewSurface fallbacks are used")
		return f.mats[path]
	}
	if id := sh.Attr("info:id").Value().Text(); id != "UsdPreviewSurface" {
		f.warn("material", path, fmt.Sprintf("its surface is a %q shader, not UsdPreviewSurface; the UsdPreviewSurface fallbacks are used", id))
		return f.mats[path]
	}
	color := func(input string, dst *[3]float64) *Texture {
		s := f.input(sh, shPath, input, 0)
		if s.tex != nil {
			return s.tex
		}
		if v := s.val.Floats(); len(v) == 3 {
			*dst = [3]float64(v)
		}
		return nil
	}
	scalar := func(input string, dst *float64) *Texture {
		s := f.input(sh, shPath, input, 0)
		if s.tex != nil {
			return s.tex
		}
		if v := s.val.Floats(); len(v) == 1 {
			*dst = v[0]
		}
		return nil
	}
	if s := f.input(sh, shPath, "diffuseColor", 0); s.primvar == "displayColor" {
		m.DisplayColor = true
	} else if s.tex != nil {
		m.DiffuseMap = s.tex
	} else if v := s.val.Floats(); len(v) == 3 {
		m.Diffuse = [3]float64(v)
	}
	m.EmissiveMap = color("emissiveColor", &m.Emissive)
	m.MetallicMap = scalar("metallic", &m.Metallic)
	m.RoughnessMap = scalar("roughness", &m.Roughness)
	if s := f.input(sh, shPath, "opacity", 0); s.tex != nil {
		m.OpacityMap = s.tex
	} else if s.primvar == "displayOpacity" {
		m.DisplayColor = true
	} else if v := s.val.Floats(); len(v) == 1 {
		m.Opacity = v[0]
	}
	scalar("opacityThreshold", &m.OpacityThreshold)
	scalar("ior", &m.IOR)
	if s := f.input(sh, shPath, "normal", 0); s.tex != nil {
		m.NormalMap = s.tex
	}
	if s := f.input(sh, shPath, "occlusion", 0); s.tex != nil {
		m.OcclusionMap = s.tex
	}
	var spec float64
	scalar("useSpecularWorkflow", &spec)
	if spec != 0 {
		m.SpecularWorkflow = true
		f.warn("specular_workflow", path, "useSpecularWorkflow's specularColor is left out; metallic and roughness are read as authored")
	}
	for _, in := range []string{"clearcoat", "clearcoatRoughness", "displacement"} {
		if a := sh.Attr("inputs:" + in); a != nil {
			f.warn("material_input", path, in+" is left out")
		}
	}
	return f.mats[path]
}

// splitProp splits a property path into its prim path and property name.
func splitProp(p string) (string, string) {
	i := strings.LastIndexByte(p, '.')
	slash := strings.LastIndexByte(p, '/')
	if i < 0 || i < slash {
		return p, ""
	}
	return p[:i], p[i+1:]
}

// input resolves input name of shader sh at path, following connections through other inputs (a material's interface) and node graph outputs.
func (f *flattener) input(sh *Prim, path, name string, depth int) source {
	return f.resolveAttr(sh, path, "inputs:"+name, depth)
}

func (f *flattener) resolveAttr(p *Prim, path, attr string, depth int) source {
	a := p.Attr(attr)
	if a == nil {
		return source{}
	}
	if len(a.Connect) == 0 || depth >= maxConnections {
		return source{val: a.Value()}
	}
	tp, prop := splitProp(a.Connect[0])
	t := f.prims[tp]
	if t == nil || prop == "" {
		f.warn("connection", path, fmt.Sprintf("%s connects to %s, which is not in the stage; its value is used", attr, a.Connect[0]))
		return source{val: a.Value()}
	}
	if t.Type != "Shader" || !strings.HasPrefix(prop, "outputs:") {
		return f.resolveAttr(t, tp, prop, depth+1)
	}
	out := strings.TrimPrefix(prop, "outputs:")
	switch id := t.Attr("info:id").Value().Text(); {
	case id == "UsdUVTexture":
		tex := f.texture(t, tp, depth)
		tex.Channel = out
		return source{tex: tex}
	case strings.HasPrefix(id, "UsdPrimvarReader_"):
		return source{primvar: f.input(t, tp, "varname", depth+1).val.Text()}
	case id == "UsdTransform2d":
		s := f.input(t, tp, "in", depth+1)
		xf := &Texture{UVScale: [2]float64{1, 1}}
		if v := f.input(t, tp, "scale", depth+1).val.Floats(); len(v) == 2 {
			xf.UVScale = [2]float64(v)
		}
		if v := f.input(t, tp, "translation", depth+1).val.Floats(); len(v) == 2 {
			xf.UVTranslation = [2]float64(v)
		}
		if v := f.input(t, tp, "rotation", depth+1).val.Floats(); len(v) == 1 {
			xf.UVRotation = v[0]
		}
		s.xf = xf
		return s
	default:
		f.warn("shader", tp, fmt.Sprintf("a %q shader feeds %s, which the reader does not evaluate; its value is used", id, attr))
		return source{val: a.Value()}
	}
}

// texture reads UsdUVTexture shader t at path.
func (f *flattener) texture(t *Prim, path string, depth int) *Texture {
	tex := &Texture{Scale: [4]float64{1, 1, 1, 1}, WrapS: "useMetadata", WrapT: "useMetadata", ColorSpace: "auto", UVScale: [2]float64{1, 1}}
	if v := f.input(t, path, "file", depth+1).val; v != nil && v.Kind == KindAsset {
		tex.File = v.Asset
	}
	if tex.File == "" {
		f.warn("texture", path, "the texture names no file")
	}
	if v := f.input(t, path, "scale", depth+1).val.Floats(); len(v) == 4 {
		tex.Scale = [4]float64(v)
	}
	if v := f.input(t, path, "bias", depth+1).val.Floats(); len(v) == 4 {
		tex.Bias = [4]float64(v)
	}
	if v := f.input(t, path, "wrapS", depth+1).val.Text(); v != "" {
		tex.WrapS = v
	}
	if v := f.input(t, path, "wrapT", depth+1).val.Text(); v != "" {
		tex.WrapT = v
	}
	if v := f.input(t, path, "sourceColorSpace", depth+1).val.Text(); v != "" {
		tex.ColorSpace = v
	}
	st := f.input(t, path, "st", depth+1)
	tex.UVSet = st.primvar
	if st.xf != nil {
		tex.UVScale, tex.UVRotation, tex.UVTranslation = st.xf.UVScale, st.xf.UVRotation, st.xf.UVTranslation
	}
	return tex
}
