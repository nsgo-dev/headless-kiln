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
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// partToonLooks returns, by MaterialID, the looks the parts of b, and their coarser detail levels, draw with: those of extra, which a caller gave parts it made itself (ToonCharacter), and those of the models' glTF materials, for the parts that still draw with them. A part whose object names a material file, or whose shading a later step changed, draws something else and is left out.
func PartToonLooks(b *scenemodel.Built, extra map[uint32]scenefbx.ToonLook) map[uint32]scenefbx.ToonMaterial {
	out := map[uint32]scenefbx.ToonMaterial{}
	scenefbx.ForEachModelPartLook(b, nil, func(d *scenemodel.Drawable, pi int, l scenefbx.ToonLook, name string) {
		for _, s := range partSurfaces(&d.Parts[pi]) {
			if _, done := out[s.id]; done || !scenefbx.DrawsLook(*s.mat, l) {
				continue
			}
			tm := scenefbx.ToonMaterial{Look: l, Name: name}
			if s.mat.Name != "" {
				tm.Name = s.mat.Name
			}
			out[s.id] = tm
		}
	})
	if b != nil {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for _, s := range drawableSurfaces(d) {
				if l, ok := extra[s.id]; ok && scenefbx.DrawsLook(*s.mat, l) {
					out[s.id] = scenefbx.ToonMaterial{Look: l, Name: s.mat.Name}
					continue
				}
				// The face decals the vrm preset adds and the face parts carry the look of the face they lie on or replace, the template body the look of the skin it replaces and the outfit's pieces the clothing's, which no glTF material of the model holds yet.
				if _, done := out[s.id]; !done && (strings.HasPrefix(s.mat.Name, scenecore1.FaceDecalsName) || strings.HasPrefix(s.mat.Name, scenecore1.FacePartsName) || scenecore6.IsBodyMaterial(s.mat.Name) || scenegarments.IsGarmentMaterial(s.mat.Name)) && s.mat.Shading == scenemodel.MaterialToon {
					l := scenefbx.ToonLookOfMaterial(*s.mat)
					l.Part = "face"
					switch {
					case scenecore6.IsBodyMaterial(s.mat.Name):
						l.Part = "skin"
					case scenegarments.IsGarmentMaterial(s.mat.Name):
						pr := scenefbx.ToonPresets[scenefbx.ToonCloth]
						l.Part, l.Ramp, l.RimColor = "cloth", pr.Ramp, pr.RimColor
					}
					if scenefbx.DrawsLook(*s.mat, l) {
						out[s.id] = scenefbx.ToonMaterial{Look: l, Name: s.mat.Name}
					}
				}
			}
		}
	}
	return out
}

// surface is geometry that draws with one material: a part of a drawable, or what the part draws at a coarser detail level (scenemodel.Part.LODs).
type surface struct {
	mat    *scenemodel.Material
	id     uint32
	mesh   *render3d.Mesh
	colors []math3d.Vec4
}

// partSurfaces returns the surfaces of p: the part, then its coarser levels.
func partSurfaces(p *scenemodel.Part) []surface {
	out := []surface{{&p.Material, p.MaterialID, &p.Mesh, p.VertexColors}}
	add := func(lv *scenemodel.PartLOD) {
		if len(lv.Mesh.Positions) == 0 {
			return
		}
		s := surface{&p.Material, p.MaterialID, &lv.Mesh, lv.VertexColors}
		if lv.Material != nil {
			s.mat, s.id = lv.Material, lv.MaterialID
		}
		out = append(out, s)
	}
	for k := 1; k < len(p.LODs); k++ {
		add(&p.LODs[k])
		for x := range p.LODs[k].Extra {
			add(&p.LODs[k].Extra[x])
		}
	}
	return out
}

// drawableSurfaces returns the surfaces of d's parts, the parts themselves before any coarser level.
func drawableSurfaces(d *scenemodel.Drawable) []surface {
	var out, levels []surface
	for pi := range d.Parts {
		ss := partSurfaces(&d.Parts[pi])
		out, levels = append(out, ss[0]), append(levels, ss[1:]...)
	}
	return append(out, levels...)
}

// EncodeGLBToon runs encode, which writes b to a binary glTF, and writes into the result the looks b's parts draw with (partToonLooks of extra): each exported material gets its part's look in its extras and as VRMC_materials_mtoon, with the outline width mask of a look that has one baked from its parts' vertex colours (outlineMaskImage). The exporter writes no material extras and renames materials that share a name, so the parts are exported under names that carry their MaterialID, matched to their looks by those, then given back their own names, a material that shares one taking the next free ".001", ".002", ... suffix as the exporter does. An encode nested in another keeps the names the outer one gave, which writes the looks.
//
// A cel-shaded part draws neither metalness, roughness nor a normal map, so while encode runs those parts lose them and the tangents only a normal map reads, and the file carries none of them; b keeps them.
func EncodeGLBToon(b *scenemodel.Built, extra map[uint32]scenefbx.ToonLook, encode func() ([]byte, error)) ([]byte, error) {
	looks := PartToonLooks(b, extra)
	if len(looks) == 0 {
		return encode()
	}
	type savedMaterial struct {
		p   *scenemodel.Material
		mat scenemodel.Material
	}
	type savedTangents struct {
		m   *render3d.Mesh
		tan []math3d.Vec4
	}
	var mats []savedMaterial
	var tans []savedTangents
	marks := map[*scenemodel.Material]string{}
	byName := map[string]scenefbx.ToonLook{}
	rename := map[string]string{}
	masked := map[string][]*scenemodel.Part{}
	var maskNames []string
	// The finest parts of every drawable come before any coarser level, so a texel both cover takes the finest one's outline width.
	var surfaces, levels []surface
	for _, d := range b.Drawables {
		if d != nil {
			ss := drawableSurfaces(d)
			surfaces, levels = append(surfaces, ss[:len(d.Parts)]...), append(levels, ss[len(d.Parts):]...)
		}
	}
	for _, s := range append(surfaces, levels...) {
		marked, ok := marks[s.mat]
		if !ok {
			tm, ok := looks[s.id]
			if !ok || strings.Contains(s.mat.Name, scenefbx.ToonNameMark) {
				continue
			}
			base := tm.Name
			if base == "" {
				base = fmt.Sprintf("material_%d", s.id)
			}
			marked = fmt.Sprintf("%s%s%d", base, scenefbx.ToonNameMark, s.id)
			marks[s.mat] = marked
			mats = append(mats, savedMaterial{s.mat, *s.mat})
			s.mat.Name = marked
			s.mat.MetallicRoughnessTexture, s.mat.RoughnessTexture = nil, nil
			s.mat.NormalTexture, s.mat.NormalScale = nil, 0
			byName[marked], rename[marked] = tm.Look, base
		}
		tans = append(tans, savedTangents{s.mesh, s.mesh.Tangents})
		s.mesh.Tangents = nil
		if byName[marked].OutlineMask != nil {
			if _, ok := masked[marked]; !ok {
				maskNames = append(maskNames, marked)
			}
			masked[marked] = append(masked[marked], &scenemodel.Part{Mesh: *s.mesh, VertexColors: s.colors})
		}
	}
	defer func() {
		for _, s := range mats {
			*s.p = s.mat
		}
		for _, s := range tans {
			s.m.Tangents = s.tan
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
