package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// ToonExtrasKey is the key of a glTF material's extras that carries its ToonLook. NSGo Game's material overlay is one material file per scene object, so a model whose skin, hair and clothes shade differently carries the look of each material in the file itself: Kiln draws it from there, and every .glb Kiln writes keeps it.
const ToonExtrasKey = "kilnToon"

// extMToon is the VRM 1.0 toon material extension, which Kiln writes beside the extras so VRM and MToon renderers draw the same look.
const extMToon = "VRMC_materials_mtoon"

// ToonLook is the cel shading of one glTF material, in the terms of an NSGo Game material file's shading: toon, toon and outline blocks.
type ToonLook struct {
	// Part names what the material covers, such as face, skin, hair or cloth.
	Part    string       `json:"part,omitempty"`
	Toon    ToonBands    `json:"toon"`
	Outline *ToonOutline `json:"outline,omitempty"`
}

// ToonBands is a material file's toon block.
type ToonBands struct {
	Bands      int     `json:"bands"`
	Smoothness float32 `json:"smoothness,omitempty"`
	// Threshold is the N·L at which the darkest band ends.
	Threshold float32 `json:"threshold"`
	// ShadowColor is the sRGB share of each light the darkest band still receives, as #rrggbb.
	ShadowColor string  `json:"shadowColor,omitempty"`
	Rim         float32 `json:"rim,omitempty"`
}

// ToonOutline is a material file's outline block, its width in pixels at the render target's height.
type ToonOutline struct {
	Color string  `json:"color"`
	Width float32 `json:"width"`
}

// apply gives m the look's toon shading and outline, leaving its colours, textures and alpha as they are.
func (l ToonLook) apply(m *scenemodel.Material) {
	m.Shading = scenemodel.MaterialToon
	th := l.Toon.Threshold
	m.Toon = scenemodel.ToonShading{
		Bands:      l.Toon.Bands,
		Rim:        clamp32(l.Toon.Rim, 0, 1),
		Smoothness: clamp32(l.Toon.Smoothness, 0, 0.5),
		Threshold:  &th,
	}
	if c, ok := linearRGB(l.Toon.ShadowColor); ok {
		m.Toon.ShadowColor = math3d.Vec3{X: c[0], Y: c[1], Z: c[2]}
	}
	m.OutlineColor, m.OutlineWidth, m.OutlineScreen = math3d.Vec4{}, 0, false
	if o := l.Outline; o != nil && o.Width > 0 {
		if c, ok := linearRGB(o.Color); ok {
			m.OutlineColor = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1}
			m.OutlineWidth, m.OutlineScreen = o.Width, true
		}
	}
}

// linearRGB parses a CSS colour into linear RGB.
func linearRGB(s string) ([3]float32, bool) {
	if s == "" {
		return [3]float32{}, false
	}
	c, err := core.ParseColor(s)
	if err != nil {
		return [3]float32{}, false
	}
	r, g, b, _ := c.Components()
	return [3]float32{srgbToLinear32(float32(r)), srgbToLinear32(float32(g)), srgbToLinear32(float32(b))}, true
}

func srgbToLinear32(v float32) float32 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return float32(math.Pow((float64(v)+0.055)/1.055, 2.4))
}

func clamp32(v, lo, hi float32) float32 {
	return min(max(v, lo), hi)
}

// toonLookOf returns the ToonLook a glTF material's extras carry.
func toonLookOf(m *gltf.Material) (ToonLook, bool) {
	if m == nil || len(bytes.TrimSpace(m.Extras)) == 0 {
		return ToonLook{}, false
	}
	var ex map[string]json.RawMessage
	if json.Unmarshal(m.Extras, &ex) != nil {
		return ToonLook{}, false
	}
	raw, ok := ex[ToonExtrasKey]
	if !ok {
		return ToonLook{}, false
	}
	var l ToonLook
	if json.Unmarshal(raw, &l) != nil || l.Toon.Bands == 0 {
		return ToonLook{}, false
	}
	return l, true
}

// HasToonMaterials reports whether doc has a material, and every one of its materials has, a ToonLook in its extras.
func HasToonMaterials(doc *gltf.Document) bool {
	if doc == nil || len(doc.Materials) == 0 {
		return false
	}
	for i := range doc.Materials {
		if _, ok := toonLookOf(&doc.Materials[i]); !ok {
			return false
		}
	}
	return true
}

// ApplyModelToon gives the parts of every model object that names no material file the ToonLook their glTF material's extras carry, and returns how many parts took one. A material file, laid over the model or replacing its materials, is the scene's own choice and wins.
func ApplyModelToon(b *scenemodel.Built, doc *sceneformat.SceneDoc) int {
	if b == nil || len(b.Models) == 0 {
		return 0
	}
	withMaterial := map[string]bool{}
	modelNode := map[string]string{}
	if doc != nil {
		walkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
			if o.Material != "" {
				withMaterial[o.ID] = true
			}
			if o.ModelNode != "" {
				modelNode[o.ID] = o.ModelNode
			}
		})
	}
	n := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || withMaterial[d.Object] {
			continue
		}
		m := b.Models[d.Object]
		if m == nil || m.Doc == nil || len(m.Doc.Materials) == 0 {
			continue
		}
		ni := slices.Index(m.Nodes, d.Node)
		if ni < 0 && modelNode[d.Object] != "" && b.Objects[d.Object] == d.Node {
			ni = scenemodel.FindNode(m.Doc, modelNode[d.Object])
		}
		if ni < 0 || ni >= len(m.Doc.Nodes) || m.Doc.Nodes[ni].Mesh < 0 || m.Doc.Nodes[ni].Mesh >= len(m.Doc.Meshes) {
			continue
		}
		var mats []int
		for _, p := range m.Doc.Meshes[m.Doc.Nodes[ni].Mesh].Primitives {
			if p.Mode == gltf.ModeTriangles || p.Mode == gltf.ModeTriangleStrip || p.Mode == gltf.ModeTriangleFan {
				mats = append(mats, p.Material)
			}
		}
		// Build makes one part per triangle primitive, in order; a drawable that does not match is left alone rather than given another primitive's look.
		if len(mats) != len(d.Parts) {
			continue
		}
		for pi, mi := range mats {
			if mi < 0 || mi >= len(m.Doc.Materials) {
				continue
			}
			if l, ok := toonLookOf(&m.Doc.Materials[mi]); ok {
				l.apply(&d.Parts[pi].Material)
				n++
			}
		}
	}
	return n
}

// ModelToonLooks returns the ToonLook of every named glTF material of b's models, by material name, the first model naming one winning.
func ModelToonLooks(b *scenemodel.Built) map[string]ToonLook {
	if b == nil {
		return nil
	}
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var out map[string]ToonLook
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for i := range m.Doc.Materials {
			gm := &m.Doc.Materials[i]
			if gm.Name == "" {
				continue
			}
			if l, ok := toonLookOf(gm); ok {
				if out == nil {
					out = map[string]ToonLook{}
				}
				if _, dup := out[gm.Name]; !dup {
					out[gm.Name] = l
				}
			}
		}
	}
	return out
}

// WriteGLBToon writes looks into the binary glTF glb, by material name: each named material gets the look in its extras, merged with the extras it has, and a VRMC_materials_mtoon extension, so it keeps its look through Kiln and draws the same in MToon renderers. Materials without a look, and every other part of the file, stay as they are.
func WriteGLBToon(glb []byte, looks map[string]ToonLook) ([]byte, error) {
	if len(looks) == 0 {
		return glb, nil
	}
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("write glb toon: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("write glb toon: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("write glb toon: malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("write glb toon: %w", err)
	}
	var materials []map[string]json.RawMessage
	if raw, ok := doc["materials"]; ok {
		if err := json.Unmarshal(raw, &materials); err != nil {
			return nil, fmt.Errorf("write glb toon: materials: %w", err)
		}
	}
	changed := false
	for _, m := range materials {
		var name string
		if raw, ok := m["name"]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		l, ok := looks[name]
		if !ok {
			continue
		}
		extras := map[string]json.RawMessage{}
		if raw, ok := m["extras"]; ok {
			// Extras that are not an object cannot hold the look beside them; they give way to it.
			_ = json.Unmarshal(raw, &extras)
			if extras == nil {
				extras = map[string]json.RawMessage{}
			}
		}
		lb, err := json.Marshal(l)
		if err != nil {
			return nil, err
		}
		extras[ToonExtrasKey] = lb
		if m["extras"], err = json.Marshal(extras); err != nil {
			return nil, err
		}
		exts := map[string]json.RawMessage{}
		if raw, ok := m["extensions"]; ok {
			_ = json.Unmarshal(raw, &exts)
			if exts == nil {
				exts = map[string]json.RawMessage{}
			}
		}
		if exts[extMToon], err = json.Marshal(mtoonOf(l, baseColorTextureInfo(m))); err != nil {
			return nil, err
		}
		if m["extensions"], err = json.Marshal(exts); err != nil {
			return nil, err
		}
		changed = true
	}
	if !changed {
		return glb, nil
	}
	var err error
	if doc["materials"], err = json.Marshal(materials); err != nil {
		return nil, err
	}
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		_ = json.Unmarshal(raw, &used)
	}
	if !slices.Contains(used, extMToon) {
		used = append(used, extMToon)
		if doc["extensionsUsed"], err = json.Marshal(used); err != nil {
			return nil, err
		}
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return packGLB(js, bin), nil
}

// baseColorTextureInfo returns the textureInfo of a glTF material's base colour texture, or nil.
func baseColorTextureInfo(m map[string]json.RawMessage) json.RawMessage {
	var pbr struct {
		BaseColorTexture json.RawMessage `json:"baseColorTexture"`
	}
	if raw, ok := m["pbrMetallicRoughness"]; ok && json.Unmarshal(raw, &pbr) == nil && len(pbr.BaseColorTexture) > 0 {
		return pbr.BaseColorTexture
	}
	return nil
}

// mtoon is the part of VRMC_materials_mtoon 1.0 a ToonLook sets.
type mtoon struct {
	SpecVersion                     string          `json:"specVersion"`
	ShadeColorFactor                [3]float32      `json:"shadeColorFactor"`
	ShadeMultiplyTexture            json.RawMessage `json:"shadeMultiplyTexture,omitempty"`
	ShadingShiftFactor              float32         `json:"shadingShiftFactor"`
	ShadingToonyFactor              float32         `json:"shadingToonyFactor"`
	GIEqualizationFactor            float32         `json:"giEqualizationFactor"`
	MatcapFactor                    [3]float32      `json:"matcapFactor"`
	ParametricRimColorFactor        [3]float32      `json:"parametricRimColorFactor"`
	ParametricRimFresnelPowerFactor float32         `json:"parametricRimFresnelPowerFactor"`
	ParametricRimLiftFactor         float32         `json:"parametricRimLiftFactor"`
	RimLightingMixFactor            float32         `json:"rimLightingMixFactor"`
	OutlineWidthMode                string          `json:"outlineWidthMode"`
	OutlineWidthFactor              float32         `json:"outlineWidthFactor,omitempty"`
	OutlineColorFactor              [3]float32      `json:"outlineColorFactor"`
	OutlineLightingMixFactor        float32         `json:"outlineLightingMixFactor"`
}

// mtoonReferenceHeight is the screen height in pixels a ToonOutline's width is converted at: MToon's screen-coordinate outline width is a share of the screen height, where NSGo Game's is pixels.
const mtoonReferenceHeight = 1080

// mtoonOf is l in MToon's terms. MToon's shade colour replaces the lit colour where NSGo Game's shadow colour scales the light, so the base colour texture multiplies the shade colour; MToon's lit-to-shade edge sits at N·L = -shadingShift, and its width, 2(1 - toony) in N·L, follows the band smoothness.
func mtoonOf(l ToonLook, baseTex json.RawMessage) mtoon {
	shade, ok := linearRGB(l.Toon.ShadowColor)
	if !ok {
		shade = [3]float32{}
	}
	bands := max(l.Toon.Bands, 2)
	toony := 1 - clamp32(l.Toon.Smoothness, 0, 0.5)*2/float32(bands)
	rim := clamp32(l.Toon.Rim, 0, 1)
	mt := mtoon{
		SpecVersion:                     "1.0",
		ShadeColorFactor:                shade,
		ShadeMultiplyTexture:            baseTex,
		ShadingShiftFactor:              clamp32(-l.Toon.Threshold, -1, 1),
		ShadingToonyFactor:              clamp32(toony, 0, 1),
		GIEqualizationFactor:            0.9,
		ParametricRimColorFactor:        [3]float32{rim, rim, rim},
		ParametricRimFresnelPowerFactor: 5,
		RimLightingMixFactor:            1,
		OutlineWidthMode:                "none",
		OutlineLightingMixFactor:        1,
	}
	if o := l.Outline; o != nil && o.Width > 0 {
		if c, ok := linearRGB(o.Color); ok {
			mt.OutlineWidthMode = "screenCoordinates"
			mt.OutlineWidthFactor = o.Width / mtoonReferenceHeight
			mt.OutlineColorFactor = c
		}
	}
	return mt
}
