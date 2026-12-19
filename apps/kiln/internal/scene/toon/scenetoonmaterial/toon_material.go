package scenetoonmaterial

import (
	"bytes"
	"fmt"
	"image/png"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// partToonLooks returns, by MaterialID, the looks the parts of b draw with: those of extra, which a caller gave parts it made itself (ToonCharacter), and those of the models' glTF materials, for the parts that still draw with them. A part whose object names a material file, or whose shading a later step changed, draws something else and is left out.
func PartToonLooks(b *scenemodel.Built, extra map[uint32]scenefbx.ToonLook) map[uint32]scenefbx.ToonMaterial {
	out := map[uint32]scenefbx.ToonMaterial{}
	scenefbx.ForEachModelPartLook(b, nil, func(d *scenemodel.Drawable, pi int, l scenefbx.ToonLook, name string) {
		p := &d.Parts[pi]
		if _, done := out[p.MaterialID]; done || !scenefbx.DrawsLook(p.Material, l) {
			return
		}
		if p.Material.Name != "" {
			name = p.Material.Name
		}
		out[p.MaterialID] = scenefbx.ToonMaterial{Look: l, Name: name}
	})
	if b != nil {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if l, ok := extra[p.MaterialID]; ok && scenefbx.DrawsLook(p.Material, l) {
					out[p.MaterialID] = scenefbx.ToonMaterial{Look: l, Name: p.Material.Name}
					continue
				}
				// The face decals the vrm preset adds and the face parts carry the look of the face they lie on or replace, the template body the look of the skin it replaces and the outfit's pieces the clothing's, which no glTF material of the model holds yet.
				if _, done := out[p.MaterialID]; !done && (strings.HasPrefix(p.Material.Name, scenecore1.FaceDecalsName) || strings.HasPrefix(p.Material.Name, scenecore1.FacePartsName) || scenecore6.IsBodyMaterial(p.Material.Name) || scenegarments.IsGarmentMaterial(p.Material.Name)) && p.Material.Shading == scenemodel.MaterialToon {
					l := scenefbx.ToonLookOfMaterial(p.Material)
					l.Part = "face"
					switch {
					case scenecore6.IsBodyMaterial(p.Material.Name):
						l.Part = "skin"
					case scenegarments.IsGarmentMaterial(p.Material.Name):
						pr := scenefbx.ToonPresets[scenefbx.ToonCloth]
						l.Part, l.Ramp, l.RimColor = "cloth", pr.Ramp, pr.RimColor
					}
					if scenefbx.DrawsLook(p.Material, l) {
						out[p.MaterialID] = scenefbx.ToonMaterial{Look: l, Name: p.Material.Name}
					}
				}
			}
		}
	}
	return out
}

// EncodeGLBToon runs encode, which writes b to a binary glTF, and writes into the result the looks b's parts draw with (partToonLooks of extra): each exported material gets its part's look in its extras and as VRMC_materials_mtoon, with the outline width mask of a look that has one baked from its parts' vertex colours (outlineMaskImage). The exporter writes no material extras and renames materials that share a name, so the parts are exported under names that carry their MaterialID, matched to their looks by those, then given back their own names, a material that shares one taking the next free ".001", ".002", ... suffix as the exporter does. An encode nested in another keeps the names the outer one gave, which writes the looks.
//
// A cel-shaded part draws neither metalness, roughness nor a normal map, so while encode runs those parts lose them and the tangents only a normal map reads, and the file carries none of them; b keeps them.
func EncodeGLBToon(b *scenemodel.Built, extra map[uint32]scenefbx.ToonLook, encode func() ([]byte, error)) ([]byte, error) {
	looks := PartToonLooks(b, extra)
	if len(looks) == 0 {
		return encode()
	}
	type saved struct {
		p    *scenemodel.Part
		name string
		mat  scenemodel.Material
		tan  []math3d.Vec4
		lods [][]math3d.Vec4
	}
	var restore []saved
	byName := map[string]scenefbx.ToonLook{}
	rename := map[string]string{}
	masked := map[string][]*scenemodel.Part{}
	var maskNames []string
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tm, ok := looks[p.MaterialID]
			if !ok || strings.Contains(p.Material.Name, scenefbx.ToonNameMark) {
				continue
			}
			base := tm.Name
			if base == "" {
				base = fmt.Sprintf("material_%d", p.MaterialID)
			}
			marked := fmt.Sprintf("%s%s%d", base, scenefbx.ToonNameMark, p.MaterialID)
			sv := saved{p: p, name: p.Material.Name, mat: p.Material, tan: p.Mesh.Tangents}
			for li := range p.LODs {
				sv.lods = append(sv.lods, p.LODs[li].Mesh.Tangents)
				p.LODs[li].Mesh.Tangents = nil
			}
			restore = append(restore, sv)
			p.Material.Name = marked
			p.Material.MetallicRoughnessTexture, p.Material.RoughnessTexture = nil, nil
			p.Material.NormalTexture, p.Material.NormalScale = nil, 0
			p.Mesh.Tangents = nil
			byName[marked], rename[marked] = tm.Look, base
			if tm.Look.OutlineMask != nil {
				if _, ok := masked[marked]; !ok {
					maskNames = append(maskNames, marked)
				}
				masked[marked] = append(masked[marked], p)
			}
		}
	}
	defer func() {
		for _, s := range restore {
			s.mat.Name = s.name
			s.p.Material = s.mat
			s.p.Mesh.Tangents = s.tan
			for li, t := range s.lods {
				s.p.LODs[li].Mesh.Tangents = t
			}
		}
	}()
	glb, err := encode()
	if err != nil || len(byName) == 0 {
		return glb, err
	}
	masks := map[string][]byte{}
	for _, name := range maskNames {
		img := scenefbx.OutlineMaskImage(masked[name], scenefbx.OutlineMaskSize)
		if img == nil {
			continue
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		masks[name] = buf.Bytes()
	}
	return scenefbx.InternalWriteGLBToon(glb, byName, rename, masks)
}
