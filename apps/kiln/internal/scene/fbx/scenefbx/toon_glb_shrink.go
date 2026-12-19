package scenefbx

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"slices"
)

// shrinkGLBToon stores what the exporter writes for the toon materials of doc, by material index, in fewer bytes, and returns the binary chunk rebuilt to match: the base colour images of toon materials re-encoded at png.BestCompression, kept only when smaller, and the COLOR_0 of the primitives of the materials in masked, white with an outline width in its alpha, written as normalized unsigned bytes rather than floats, which glTF allows and every reader expands back. Nothing it reads changes: the pixels are the same, and a colour whose red, green or blue is not exactly 1 stays float. Buffer views keep their order, each aligned to 4 bytes; bytes no view refers to are dropped.
func shrinkGLBToon(doc map[string]json.RawMessage, bin []byte, toon, masked map[int]bool) ([]byte, error) {
	var (
		views     []map[string]json.RawMessage
		accessors []map[string]json.RawMessage
		meshes    []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
				Material   *int           `json:"material"`
			} `json:"primitives"`
		}
		materials []map[string]json.RawMessage
		textures  []struct {
			Source *int `json:"source"`
		}
		images []struct {
			BufferView *int   `json:"bufferView"`
			MimeType   string `json:"mimeType"`
		}
	)
	for _, f := range []struct {
		key string
		dst any
	}{{"bufferViews", &views}, {"accessors", &accessors}, {"meshes", &meshes}, {"materials", &materials}, {"textures", &textures}, {"images", &images}} {
		if raw, ok := doc[f.key]; ok {
			if err := json.Unmarshal(raw, f.dst); err != nil {
				return nil, fmt.Errorf("shrink glb toon: %s: %w", f.key, err)
			}
		}
	}
	type viewInfo struct {
		buffer, offset, length, stride int
	}
	info := make([]viewInfo, len(views))
	for i, v := range views {
		for key, dst := range map[string]*int{"buffer": &info[i].buffer, "byteOffset": &info[i].offset, "byteLength": &info[i].length, "byteStride": &info[i].stride} {
			if raw, ok := v[key]; ok {
				if err := json.Unmarshal(raw, dst); err != nil {
					return nil, fmt.Errorf("shrink glb toon: bufferView %d %s: %w", i, key, err)
				}
			}
		}
		if info[i].buffer != 0 || info[i].offset < 0 || info[i].length < 0 || info[i].offset+info[i].length > len(bin) {
			// A view outside the one binary chunk: leave the file as it is.
			return bin, nil
		}
	}
	// users counts what reads each view, so only a view one accessor or image reads alone is rewritten.
	users := make([]int, len(views))
	for _, a := range accessors {
		var acc struct {
			BufferView *int            `json:"bufferView"`
			Sparse     json.RawMessage `json:"sparse"`
		}
		_ = json.Unmarshal(mustJSON(a), &acc)
		if acc.BufferView != nil && *acc.BufferView < len(views) {
			users[*acc.BufferView]++
		}
		if len(acc.Sparse) > 0 {
			var sp struct {
				Indices struct {
					BufferView int `json:"bufferView"`
				} `json:"indices"`
				Values struct {
					BufferView int `json:"bufferView"`
				} `json:"values"`
			}
			if json.Unmarshal(acc.Sparse, &sp) == nil {
				for _, v := range []int{sp.Indices.BufferView, sp.Values.BufferView} {
					if v >= 0 && v < len(views) {
						users[v] += 2
					}
				}
			}
		}
	}
	for _, im := range images {
		if im.BufferView != nil && *im.BufferView < len(views) {
			users[*im.BufferView]++
		}
	}
	replace := map[int][]byte{}

	// Base colour images of toon materials.
	for mi, m := range materials {
		if !toon[mi] {
			continue
		}
		var ti struct {
			Index *int `json:"index"`
		}
		if json.Unmarshal(baseColorTextureInfo(m), &ti) != nil || ti.Index == nil || *ti.Index >= len(textures) || textures[*ti.Index].Source == nil || *textures[*ti.Index].Source >= len(images) {
			continue
		}
		im := images[*textures[*ti.Index].Source]
		if im.BufferView == nil || im.MimeType != "image/png" || users[*im.BufferView] != 1 {
			continue
		}
		vi := *im.BufferView
		if _, done := replace[vi]; done {
			continue
		}
		old := bin[info[vi].offset : info[vi].offset+info[vi].length]
		img, err := png.Decode(bytes.NewReader(old))
		if err != nil {
			continue
		}
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
			return nil, err
		}
		if buf.Len() < len(old) {
			replace[vi] = buf.Bytes()
		}
	}

	// COLOR_0 of the masked materials' primitives.
	for _, me := range meshes {
		for _, p := range me.Primitives {
			ai, ok := p.Attributes["COLOR_0"]
			if !ok || p.Material == nil || !masked[*p.Material] || ai >= len(accessors) {
				continue
			}
			a := accessors[ai]
			var acc struct {
				BufferView    *int            `json:"bufferView"`
				ByteOffset    int             `json:"byteOffset"`
				ComponentType int             `json:"componentType"`
				Count         int             `json:"count"`
				Type          string          `json:"type"`
				Sparse        json.RawMessage `json:"sparse"`
			}
			if json.Unmarshal(mustJSON(a), &acc) != nil || acc.BufferView == nil || acc.ComponentType != 5126 || acc.Type != "VEC4" || len(acc.Sparse) > 0 || users[*acc.BufferView] != 1 {
				continue
			}
			vi := *acc.BufferView
			stride := info[vi].stride
			if stride == 0 {
				stride = 16
			}
			if _, done := replace[vi]; done || acc.ByteOffset+(acc.Count-1)*stride+16 > info[vi].length {
				continue
			}
			src := bin[info[vi].offset+acc.ByteOffset:]
			out := make([]byte, 4*acc.Count)
			white := true
			for v := 0; v < acc.Count && white; v++ {
				for c := range 4 {
					f := math.Float32frombits(binary.LittleEndian.Uint32(src[v*stride+4*c:]))
					if c < 3 && f != 1 {
						white = false
						break
					}
					out[4*v+c] = uint8(math.Round(float64(min(max(f, 0), 1)) * 255))
				}
			}
			if !white {
				continue
			}
			replace[vi] = out
			a["componentType"] = json.RawMessage("5121")
			a["normalized"] = json.RawMessage("true")
			delete(a, "byteOffset")
			delete(a, "min")
			delete(a, "max")
			delete(views[vi], "byteStride")
		}
	}
	if len(replace) == 0 {
		return bin, nil
	}
	order := make([]int, len(views))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return info[a].offset - info[b].offset })
	var out []byte
	for _, vi := range order {
		data, ok := replace[vi]
		if !ok {
			data = bin[info[vi].offset : info[vi].offset+info[vi].length]
		}
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		views[vi]["byteOffset"] = json.RawMessage(fmt.Sprint(len(out)))
		views[vi]["byteLength"] = json.RawMessage(fmt.Sprint(len(data)))
		out = append(out, data...)
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	var buffers []map[string]json.RawMessage
	if err := json.Unmarshal(doc["buffers"], &buffers); err != nil || len(buffers) != 1 {
		return bin, nil
	}
	buffers[0]["byteLength"] = json.RawMessage(fmt.Sprint(len(out)))
	for key, v := range map[string]any{"bufferViews": views, "accessors": accessors, "buffers": buffers} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		doc[key] = raw
	}
	return out, nil
}

// mustJSON is m marshalled back, which a map of raw messages always is.
func mustJSON(m map[string]json.RawMessage) []byte {
	b, _ := json.Marshal(m)
	return b
}
