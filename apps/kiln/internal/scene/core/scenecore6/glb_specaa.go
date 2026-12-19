package scenecore6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// GLBSpecularAAPairs pairs the metallic-roughness image of each material of the glTF document doc, which has n images, with its normal image, keyed by the metallic-roughness image. A pair needs both textures sampled through the same UV set and texture transform, a metallic-roughness image no colour or normal slot samples too (occlusion may share it, since its red channel is left alone), and every material that samples the image to agree on the normal image and scale. materials lists every material with either texture, with the reason when it has no pair.
func GLBSpecularAAPairs(doc map[string]json.RawMessage, n int) (pairs map[int]scenecore2.SpecularAAPair, materials []scenecore2.SpecularAAMaterial) {
	var textures []struct {
		Source *int `json:"source"`
	}
	_ = json.Unmarshal(doc["textures"], &textures)
	type ref struct {
		Index      *int                       `json:"index"`
		TexCoord   int                        `json:"texCoord"`
		Scale      *float64                   `json:"scale"`
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	var mats []struct {
		Name string `json:"name"`
		PBR  *struct {
			MetallicRoughness *ref `json:"metallicRoughnessTexture"`
		} `json:"pbrMetallicRoughness"`
		Normal *ref `json:"normalTexture"`
	}
	_ = json.Unmarshal(doc["materials"], &mats)
	image := func(r *ref) int {
		if r == nil || r.Index == nil || *r.Index < 0 || *r.Index >= len(textures) {
			return -1
		}
		if src := textures[*r.Index].Source; src != nil && *src >= 0 && *src < n {
			return *src
		}
		return -1
	}
	transform := func(r *ref) string {
		raw, ok := r.Extensions["KHR_texture_transform"]
		if !ok {
			return ""
		}
		var buf bytes.Buffer
		if json.Compact(&buf, raw) != nil {
			return string(raw)
		}
		return buf.String()
	}
	uses := scenecore4.GLBImageUses(doc, n)
	claims := map[int]scenecore2.SpecularAAPair{}
	conflict, blocked := map[int]bool{}, map[int]bool{}
	for i, m := range mats {
		var mr *ref
		if m.PBR != nil {
			mr = m.PBR.MetallicRoughness
		}
		rec := scenecore2.SpecularAAMaterial{Material: i, Name: m.Name, Roughness: image(mr), Normal: image(m.Normal)}
		switch {
		case mr == nil && m.Normal == nil:
			continue
		case rec.Roughness < 0 && rec.Normal < 0:
			rec.Reason = "its textures name no image"
		case rec.Roughness < 0:
			rec.Reason = "it has no metallic-roughness texture to carry the variance"
		case rec.Normal < 0:
			rec.Reason = "it has no normal texture"
		case mr.TexCoord != m.Normal.TexCoord || transform(mr) != transform(m.Normal):
			rec.Reason = "its normal and metallic-roughness textures use different UVs"
		case rec.Roughness == rec.Normal:
			rec.Reason = "its normal and metallic-roughness textures are one image"
		default:
			if other := slices.DeleteFunc(slices.Clone(uses[rec.Roughness].Slots), func(s string) bool {
				return s == "metallicRoughnessTexture" || s == "occlusionTexture"
			}); len(other) > 0 {
				rec.Reason = fmt.Sprintf("its metallic-roughness image is also sampled as %s", strings.Join(other, ", "))
				break
			}
			p := scenecore2.SpecularAAPair{Normal: rec.Normal, Scale: 1}
			if m.Normal.Scale != nil {
				p.Scale = *m.Normal.Scale
			}
			if c, ok := claims[rec.Roughness]; ok && c != p {
				conflict[rec.Roughness] = true
			}
			claims[rec.Roughness] = p
		}
		if rec.Reason != "" && rec.Roughness >= 0 {
			blocked[rec.Roughness] = true
		}
		materials = append(materials, rec)
	}
	pairs = map[int]scenecore2.SpecularAAPair{}
	for img, p := range claims {
		if !conflict[img] && !blocked[img] {
			pairs[img] = p
		}
	}
	for i := range materials {
		switch img := materials[i].Roughness; {
		case materials[i].Reason != "":
		case conflict[img]:
			materials[i].Reason = "materials sharing its metallic-roughness image use different normal maps"
		case blocked[img]:
			materials[i].Reason = "another material samples its metallic-roughness image without this normal map"
		}
	}
	return pairs, materials
}
