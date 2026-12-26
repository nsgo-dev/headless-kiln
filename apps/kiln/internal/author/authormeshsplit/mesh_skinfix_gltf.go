package authormeshsplit

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// mskfSelfContained returns the glTF file data, whose files are under dir, as a GLB with every buffer in its BIN chunk. It works on the JSON, since a glTF loader rejects the broken joints and weights FixMeshSkinGLB repairs. A GLB that is already so is returned as it is.
func mskfSelfContained(data []byte, dir string) ([]byte, error) {
	g := &mskfGLB{}
	if strings.HasPrefix(string(data), "glTF") {
		var err error
		if g, _, err = mskfUnpackGLB(data); err != nil {
			return nil, err
		}
	} else if err := json.Unmarshal(data, &g.doc); err != nil {
		return nil, fmt.Errorf("neither a .glb nor .gltf JSON: %w; fix: re-export or re-download the model as glTF (.glb or .gltf)", err)
	}

	var buffers []mskfBuffer
	if err := mskfDecodeField(g.doc, "buffers", &buffers); err != nil {
		return nil, err
	}
	if g.hasBin && len(buffers) <= 1 && (len(buffers) == 0 || buffers[0].URI == "") {
		return data, nil
	}

	var bin []byte
	add := func(b []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		at := len(bin)
		bin = append(bin, b...)
		return at
	}
	starts := make([]int, len(buffers))
	for i, b := range buffers {
		raw := g.bin
		if b.URI != "" {
			var err error
			if raw, err = mskfReadURI(b.URI, dir); err != nil {
				return nil, fmt.Errorf("buffer %d: %w", i, err)
			}
		} else if i > 0 || !g.hasBin {
			return nil, fmt.Errorf("buffer %d has no uri", i)
		}
		if len(raw) < b.ByteLength {
			return nil, fmt.Errorf("buffer %d holds %d bytes, fewer than its byteLength %d", i, len(raw), b.ByteLength)
		}
		starts[i] = add(raw)
	}

	var views []map[string]any
	if err := mskfDecodeField(g.doc, "bufferViews", &views); err != nil {
		return nil, err
	}
	for i, v := range views {
		refs := []map[string]any{v}
		// EXT_meshopt_compression names the buffer of the compressed bytes in the view's extension.
		exts, _ := v["extensions"].(map[string]any)
		for _, ext := range exts {
			if e, ok := ext.(map[string]any); ok && e["buffer"] != nil {
				refs = append(refs, e)
			}
		}
		for _, ref := range refs {
			buffer, _ := ref["buffer"].(float64)
			offset, _ := ref["byteOffset"].(float64)
			if buffer < 0 || int(buffer) >= len(starts) {
				return nil, fmt.Errorf("bufferView %d names buffer %v of %d", i, ref["buffer"], len(starts))
			}
			ref["buffer"], ref["byteOffset"] = 0, int(offset)+starts[int(buffer)]
		}
	}

	// The output may be in another directory, so its images come along.
	var images []map[string]any
	if err := mskfDecodeField(g.doc, "images", &images); err != nil {
		return nil, err
	}
	for i, img := range images {
		uri, _ := img["uri"].(string)
		if uri == "" || strings.HasPrefix(uri, "data:") {
			continue
		}
		raw, err := mskfReadURI(uri, dir)
		if err != nil {
			return nil, fmt.Errorf("image %d: %w", i, err)
		}
		if _, ok := img["mimeType"]; !ok {
			img["mimeType"] = http.DetectContentType(raw)
		}
		delete(img, "uri")
		img["bufferView"] = len(views)
		views = append(views, map[string]any{"buffer": 0, "byteOffset": add(raw), "byteLength": len(raw)})
	}

	if len(bin) == 0 {
		return mskfPackGLB(g)
	}
	for name, v := range map[string]any{"buffers": []map[string]any{{"byteLength": len(bin)}}, "bufferViews": views, "images": images} {
		if name == "images" && images == nil || name == "bufferViews" && views == nil {
			continue
		}
		enc, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		g.doc[name] = enc
	}
	g.bin, g.hasBin = bin, true
	return mskfPackGLB(g)
}

// mskfDecodeField decodes the top-level property name of doc into v, leaving v as it is when doc has none.
func mskfDecodeField(doc map[string]json.RawMessage, name string, v any) error {
	raw, ok := doc[name]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

// mskfReadURI returns what uri holds: a base64 data URI's bytes or the file it names under dir.
func mskfReadURI(uri, dir string) ([]byte, error) {
	if strings.HasPrefix(uri, "data:") {
		_, payload, ok := strings.Cut(uri, ";base64,")
		if !ok {
			return nil, errors.New("data uri is not base64")
		}
		return base64.StdEncoding.DecodeString(payload)
	}
	if u, err := url.PathUnescape(uri); err == nil {
		uri = u
	}
	return os.ReadFile(filepath.Join(dir, filepath.FromSlash(uri)))
}
