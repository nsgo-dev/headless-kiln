package sceneimport

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
)

// imageMime is the glTF mime type of an encoded PNG or JPEG image, "" for any other format, which glTF's core does not carry.
func imageMime(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	}
	return ""
}

// keepSourceImages works around ExportGLB re-encoding every PNG and JPEG texture as PNG (https://github.com/nsgo-dev/nsgo-game/issues/4820); drop it once scenemodel.Texture carries its encoded bytes.
//
// keepSourceImages puts back, in a GLB scenemodel.ExportGLB wrote, the bytes each PNG or JPEG texture was read from in place of the PNG the exporter encoded from its decoded pixels, so a JPEG stays the same JPEG. sources holds those bytes by texture name, which the exporter writes as the image's name; an image of another name, or one a texture of another format made, stays as written.
func keepSourceImages(glb []byte, sources map[string][]byte) ([]byte, error) {
	if len(sources) == 0 {
		return glb, nil
	}
	const (
		magic     = 0x46546C67
		chunkJSON = 0x4E4F534A
		chunkBIN  = 0x004E4942
	)
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb) != magic {
		return nil, errors.New("not a GLB")
	}
	var chunks [][]byte
	var types []uint32
	for off := 12; off+8 <= len(glb); {
		n := int(binary.LittleEndian.Uint32(glb[off:]))
		if off+8+n > len(glb) {
			return nil, errors.New("truncated GLB chunk")
		}
		types = append(types, binary.LittleEndian.Uint32(glb[off+4:]))
		chunks = append(chunks, glb[off+8:off+8+n])
		off += 8 + n
	}
	if len(chunks) < 2 || types[0] != chunkJSON || types[1] != chunkBIN {
		return glb, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(chunks[0], &doc); err != nil {
		return nil, err
	}
	var images, views, buffers []map[string]json.RawMessage
	for key, dst := range map[string]*[]map[string]json.RawMessage{"images": &images, "bufferViews": &views, "buffers": &buffers} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("GLB %s: %w", key, err)
			}
		}
	}
	replace := map[int][]byte{}
	for _, img := range images {
		var name string
		var view int
		if json.Unmarshal(img["name"], &name) != nil || json.Unmarshal(img["bufferView"], &view) != nil {
			continue
		}
		src, ok := sources[name]
		mime := imageMime(src)
		if !ok || mime == "" || view < 0 || view >= len(views) {
			continue
		}
		replace[view] = src
		img["mimeType"], _ = json.Marshal(mime)
	}
	if len(replace) == 0 {
		return glb, nil
	}
	// Every view of the binary chunk is copied in order, each 4-byte aligned, the replaced ones with their new bytes.
	old, bin := chunks[1], []byte{}
	for i, v := range views {
		var buf, off, n int
		_ = json.Unmarshal(v["buffer"], &buf)
		_ = json.Unmarshal(v["byteOffset"], &off)
		if err := json.Unmarshal(v["byteLength"], &n); err != nil || buf != 0 {
			continue
		}
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		data, ok := replace[i]
		if !ok {
			if off < 0 || n < 0 || off+n > len(old) {
				return nil, fmt.Errorf("GLB bufferView %d lies outside the binary chunk", i)
			}
			data = old[off : off+n]
		}
		v["byteOffset"], _ = json.Marshal(len(bin))
		v["byteLength"], _ = json.Marshal(len(data))
		bin = append(bin, data...)
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	if len(buffers) > 0 {
		buffers[0]["byteLength"], _ = json.Marshal(len(bin))
	}
	for key, v := range map[string]any{"images": images, "bufferViews": views, "buffers": buffers} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		doc[key] = raw
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	out := make([]byte, 12, 12+8+len(js)+8+len(bin))
	binary.LittleEndian.PutUint32(out, magic)
	binary.LittleEndian.PutUint32(out[4:], 2)
	for i, c := range [][]byte{js, bin} {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(c)))
		out = binary.LittleEndian.AppendUint32(out, []uint32{chunkJSON, chunkBIN}[i])
		out = append(out, c...)
	}
	for i := 2; i < len(chunks); i++ {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(chunks[i])))
		out = binary.LittleEndian.AppendUint32(out, types[i])
		out = append(out, chunks[i]...)
	}
	binary.LittleEndian.PutUint32(out[8:], uint32(len(out)))
	return out, nil
}
