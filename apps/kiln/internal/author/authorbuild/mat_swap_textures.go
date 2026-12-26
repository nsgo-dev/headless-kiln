package authorbuild

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // glTF embeds JPEG and PNG images.
	_ "image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// MatSwapTexture is an image SwapGLBMaterials embeds as a map of the picked slots.
type MatSwapTexture struct {
	// Name names the glTF image.
	Name string
	// MIME is image/png or image/jpeg, the image types glTF 2.0 embeds.
	MIME string
	// Data is the encoded image, embedded as it is.
	Data []byte
}

// LoadMatSwapTexture reads the PNG or JPEG image at path, decoding it so that a broken file fails here rather than in the engine that loads the model.
func LoadMatSwapTexture(path string) (*MatSwapTexture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	_, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode texture %s: %w", path, err)
	}
	if format != "png" && format != "jpeg" {
		return nil, fmt.Errorf("texture %s is a %s image; glTF embeds PNG and JPEG", path, format)
	}
	return &MatSwapTexture{Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), MIME: "image/" + format, Data: data}, nil
}

// matSwapMaps are the glTF textures mswapEmbedTextures gave the maps of one MatSwapOptions, each one more than its index, or 0 for none.
type matSwapMaps struct {
	baseColor, normal, orm int
}

// mswapEmbedTextures adds the images of every opts that sets a map to c, each distinct image once with a texture that repeats and filters it linearly, and records their texture indices in the opts.
func mswapEmbedTextures(c *mswapGLBContainer, all ...*MatSwapOptions) error {
	type embedded struct {
		data   []byte
		number int
	}
	var done []embedded
	var views, images, textures, samplers []json.RawMessage
	var buffers []map[string]json.RawMessage
	var bin *mswapChunk
	open := func() error {
		if bin != nil {
			return nil
		}
		for key, dst := range map[string]any{"bufferViews": &views, "images": &images, "textures": &textures, "samplers": &samplers, "buffers": &buffers} {
			if raw, ok := c.doc[key]; ok {
				if err := json.Unmarshal(raw, dst); err != nil {
					return fmt.Errorf("parse %s: %w", key, err)
				}
			}
		}
		i := slices.IndexFunc(c.extraChunks, func(ch mswapChunk) bool { return ch.ChunkType == mswapChunkBIN })
		if i < 0 {
			if len(buffers) > 0 {
				return errors.New("cannot embed a texture: the GLB keeps its data in a separate file; kiln convert writes it into one .glb")
			}
			c.extraChunks = slices.Insert(c.extraChunks, 0, mswapChunk{ChunkType: mswapChunkBIN})
			i = 0
		}
		if len(buffers) == 0 {
			buffers = append(buffers, map[string]json.RawMessage{})
		}
		bin = &c.extraChunks[i]
		// glTF filters: linear, and linear mipmaps of the nearest two levels; both axes repeat.
		samplers = append(samplers, json.RawMessage(`{"magFilter":9729,"minFilter":9987,"wrapS":10497,"wrapT":10497}`))
		return nil
	}
	embed := func(t *MatSwapTexture) (number int, err error) {
		if t == nil {
			return 0, nil
		}
		if err := open(); err != nil {
			return 0, err
		}
		for _, d := range done {
			if bytes.Equal(d.data, t.Data) {
				return d.number, nil
			}
		}
		bin.Data = mswapPadChunk(bin.Data, 0)
		view, err := json.Marshal(map[string]int{"buffer": 0, "byteOffset": len(bin.Data), "byteLength": len(t.Data)})
		if err != nil {
			return 0, err
		}
		bin.Data = append(bin.Data, t.Data...)
		img, err := json.Marshal(map[string]any{"name": t.Name, "mimeType": t.MIME, "bufferView": len(views)})
		if err != nil {
			return 0, err
		}
		tex, err := json.Marshal(map[string]int{"source": len(images), "sampler": len(samplers) - 1})
		if err != nil {
			return 0, err
		}
		views, images, textures = append(views, view), append(images, img), append(textures, tex)
		done = append(done, embedded{t.Data, len(textures)})
		return len(textures), nil
	}
	for _, o := range all {
		var err error
		if o.maps.baseColor, err = embed(o.BaseColorTex); err != nil {
			return err
		}
		if o.maps.normal, err = embed(o.NormalTex); err != nil {
			return err
		}
		if o.maps.orm, err = embed(o.ORMTex); err != nil {
			return err
		}
	}
	if bin == nil {
		return nil
	}
	size, err := json.Marshal(len(bin.Data))
	if err != nil {
		return err
	}
	buffers[0]["byteLength"] = size
	for key, v := range map[string]any{"bufferViews": views, "images": images, "textures": textures, "samplers": samplers, "buffers": buffers} {
		if c.doc[key], err = json.Marshal(v); err != nil {
			return err
		}
	}
	return nil
}

// mswapSetMap points the glTF texture reference key of obj at texture number, counted from 1. A reference it already has keeps its UV set, transform, scale and strength, so the new image takes the place of the old one.
func mswapSetMap(obj map[string]json.RawMessage, key string, number int) error {
	ref := mvarObject(obj[key])
	b, err := json.Marshal(number - 1)
	if err != nil {
		return err
	}
	ref["index"] = b
	obj[key], err = json.Marshal(ref)
	return err
}

// mswapSetMaps gives mat, whose pbrMetallicRoughness object is pbr, the maps of m. An occlusion, roughness and metallic image is both the metallic-roughness and the occlusion map, and the occlusion is read where the metallic-roughness is, since it is one image.
func mswapSetMaps(mat, pbr map[string]json.RawMessage, m matSwapMaps) error {
	if m.baseColor > 0 {
		if err := mswapSetMap(pbr, "baseColorTexture", m.baseColor); err != nil {
			return err
		}
	}
	if m.normal > 0 {
		if err := mswapSetMap(mat, "normalTexture", m.normal); err != nil {
			return err
		}
	}
	if m.orm == 0 {
		return nil
	}
	if err := mswapSetMap(pbr, "metallicRoughnessTexture", m.orm); err != nil {
		return err
	}
	occ := mvarObject(pbr["metallicRoughnessTexture"])
	if s, ok := mvarObject(mat["occlusionTexture"])["strength"]; ok {
		occ["strength"] = s
	}
	b, err := json.Marshal(occ)
	mat["occlusionTexture"] = b
	return err
}

// mswapTextureSlots names the maps of the glTF material mat, such as baseColor and normal, sorted.
func mswapTextureSlots(mat map[string]json.RawMessage) []string {
	var out []string
	add := func(obj map[string]json.RawMessage) {
		for key := range obj {
			if name, ok := strings.CutSuffix(key, "Texture"); ok && !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	add(mat)
	add(mswapReadPBR(mat))
	for _, ext := range mvarObject(mat["extensions"]) {
		add(mvarObject(ext))
	}
	slices.Sort(out)
	return out
}
