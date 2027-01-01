package sceneexportglb

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// LightmapExtension is the material extension AttachLightmap writes: MOZ_lightmap, which the Mozilla Hubs Blender add-on writes and Hubs' three.js loader reads, and which NSGo Game's gltf.Document.MaterialLightmap checks first. EXT_lightmap, the other name NSGo Game reads, has no published specification.
const LightmapExtension = gltf.ExtMOZLightmap

// glTF sampler enums for a linear clamp-to-edge lightmap.
const (
	glLinear      = 9729
	glClampToEdge = 33071
)

// AttachLightmap embeds the PNG lightmap png in glb as an image in its binary chunk, with a texture on a linear clamp-to-edge sampler, and points every material a drawn mesh uses at it with a MOZ_lightmap extension on texCoord 1 carrying intensity and NSGo Game's encoding hint (encoding is "srgb" or "linear"), keeping the rest of the file as it is. It then loads the result with NSGo Game's gltf package and checks that every drawn primitive has TEXCOORD_1 and a material whose lightmap reads back the texture, texCoord 1 and intensity.
func AttachLightmap(glb, png []byte, intensity float32, encoding string) ([]byte, error) {
	if len(png) == 0 {
		return nil, errors.New("lightmap: empty PNG")
	}
	doc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, fmt.Errorf("lightmap: %w", err)
	}
	arrays := map[string][]map[string]json.RawMessage{}
	for _, key := range []string{"buffers", "bufferViews", "images", "samplers", "textures", "materials"} {
		if raw, ok := doc[key]; ok {
			var a []map[string]json.RawMessage
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, fmt.Errorf("lightmap: %s: %w", key, err)
			}
			arrays[key] = a
		}
	}
	if len(arrays["materials"]) == 0 {
		return nil, errors.New("lightmap: the model has no materials to carry a lightmap")
	}

	src, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("lightmap: %w", err)
	}
	collision := undrawnMaterials(src)

	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	offset := len(bin)
	bin = append(bin, png...)
	if len(arrays["buffers"]) == 0 {
		arrays["buffers"] = []map[string]json.RawMessage{{}}
	}
	arrays["buffers"][0]["byteLength"] = mustJSON(len(bin))

	view := len(arrays["bufferViews"])
	arrays["bufferViews"] = append(arrays["bufferViews"], map[string]json.RawMessage{"buffer": mustJSON(0), "byteOffset": mustJSON(offset), "byteLength": mustJSON(len(png))})
	image := len(arrays["images"])
	arrays["images"] = append(arrays["images"], map[string]json.RawMessage{"name": mustJSON("lightmap"), "bufferView": mustJSON(view), "mimeType": mustJSON("image/png")})
	sampler := len(arrays["samplers"])
	arrays["samplers"] = append(arrays["samplers"], map[string]json.RawMessage{"magFilter": mustJSON(glLinear), "minFilter": mustJSON(glLinear), "wrapS": mustJSON(glClampToEdge), "wrapT": mustJSON(glClampToEdge)})
	texture := len(arrays["textures"])
	arrays["textures"] = append(arrays["textures"], map[string]json.RawMessage{"name": mustJSON("lightmap"), "source": mustJSON(image), "sampler": mustJSON(sampler)})

	ext := mustJSON(map[string]any{"index": texture, "texCoord": 1, "intensity": intensity, "encoding": encoding})
	for i, m := range arrays["materials"] {
		if collision[i] {
			continue
		}
		exts := map[string]json.RawMessage{}
		if raw, ok := m["extensions"]; ok {
			if err := json.Unmarshal(raw, &exts); err != nil || exts == nil {
				return nil, fmt.Errorf("lightmap: material %d has extensions that are not a JSON object", i)
			}
		}
		exts[LightmapExtension] = ext
		m["extensions"] = mustJSON(exts)
	}
	for key, a := range arrays {
		doc[key] = mustJSON(a)
	}

	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return nil, fmt.Errorf("lightmap: extensionsUsed: %w", err)
		}
	}
	if !slices.Contains(used, LightmapExtension) {
		used = append(used, LightmapExtension)
	}
	doc["extensionsUsed"] = mustJSON(used)

	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	out := scenecore1.PackGLB(jb, bin)
	if err := checkLightmap(out, texture, intensity); err != nil {
		return nil, fmt.Errorf("lightmap: verify output: %w", err)
	}
	return out, nil
}

// checkLightmap loads glb with NSGo Game's gltf package and requires every primitive a node draws to have TEXCOORD_1 and a material whose lightmap is texture on texCoord 1 at intensity.
func checkLightmap(glb []byte, texture int, intensity float32) error {
	d, err := modelfile.Load(glb, nil)
	if err != nil {
		return err
	}
	if _, err := d.DecodeImage(d.Textures[texture].Source); err != nil {
		return fmt.Errorf("lightmap image: %w", err)
	}
	undrawn := undrawnMeshIndices(d)
	for mi, mesh := range d.Meshes {
		if undrawn[mi] {
			continue
		}
		for pi, prim := range mesh.Primitives {
			if len(prim.TexCoords1) == 0 {
				return fmt.Errorf("mesh %d primitive %d has no TEXCOORD_1 for the lightmap", mi, pi)
			}
			if prim.Material < 0 {
				return fmt.Errorf("mesh %d primitive %d has no material to carry the lightmap", mi, pi)
			}
			ref, err := d.MaterialLightmap(prim.Material)
			if err != nil {
				return err
			}
			if ref == nil || ref.Texture.TextureIndex != texture || ref.Texture.EffectiveTexCoord() != 1 || ref.Intensity != intensity {
				return fmt.Errorf("material %d reads back lightmap %+v, want texture %d on texCoord 1 at intensity %v", prim.Material, ref, texture, intensity)
			}
		}
	}
	return nil
}

// undrawnMeshIndices returns the meshes of d only nodes that draw nothing use, such as collision-only nodes, which take no lightmap UVs.
func undrawnMeshIndices(d *gltf.Document) map[int]bool {
	undrawn, drawn := map[int]bool{}, map[int]bool{}
	for _, n := range d.Nodes {
		if n.IsDrawable() {
			drawn[n.Mesh] = true
		} else if n.Mesh >= 0 {
			undrawn[n.Mesh] = true
		}
	}
	for mi := range drawn {
		delete(undrawn, mi)
	}
	return undrawn
}

// undrawnMaterials returns the materials of d only the meshes of undrawnMeshIndices use.
func undrawnMaterials(d *gltf.Document) map[int]bool {
	meshes := undrawnMeshIndices(d)
	undrawn, drawn := map[int]bool{}, map[int]bool{}
	for mi, mesh := range d.Meshes {
		for _, prim := range mesh.Primitives {
			if meshes[mi] {
				undrawn[prim.Material] = true
			} else {
				drawn[prim.Material] = true
			}
		}
	}
	for i := range drawn {
		delete(undrawn, i)
	}
	return undrawn
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
