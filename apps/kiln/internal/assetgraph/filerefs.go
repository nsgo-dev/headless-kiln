package assetgraph

import (
	"bufio"
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FileRef is one value a file may use to name another file.
type FileRef struct {
	// Value is the path as the file writes it.
	Value string
	// Line is the 1-based line that holds it, 0 when unknown (glTF).
	Line int
	// Field is the YAML key, glTF array (buffer or image) or OBJ/MTL statement that holds it.
	Field string
}

// FileRefs returns what the file at p, whose content is data, may reference as files, in the order it writes them: every YAML string value with a file extension, glTF buffer and image uris and OBJ/MTL material libraries and texture maps. The CLI's build cache follows them to key a model on everything it reads, so they over-approximate.
func FileRefs(p string, data []byte) []FileRef {
	var refs []FileRef
	switch strings.ToLower(filepath.Ext(p)) {
	case ".yaml", ".yml":
		var root yaml.Node
		if yaml.Unmarshal(data, &root) != nil {
			return nil
		}
		var walk func(n *yaml.Node, key string)
		walk = func(n *yaml.Node, key string) {
			switch n.Kind {
			case yaml.MappingNode:
				for i := 1; i < len(n.Content); i += 2 {
					walk(n.Content[i], n.Content[i-1].Value)
				}
			case yaml.DocumentNode, yaml.SequenceNode:
				for _, c := range n.Content {
					walk(c, key)
				}
			case yaml.ScalarNode:
				if n.Tag == "!!str" && looksLikeFile(n.Value) {
					refs = append(refs, FileRef{Value: n.Value, Line: n.Line, Field: key})
				}
			}
		}
		walk(&root, "")
	case ".gltf":
		var doc struct {
			Buffers []struct{ URI string } `json:"buffers"`
			Images  []struct{ URI string } `json:"images"`
		}
		if json.Unmarshal(data, &doc) != nil {
			return nil
		}
		for _, b := range doc.Buffers {
			if b.URI != "" && !strings.HasPrefix(b.URI, "data:") {
				refs = append(refs, FileRef{Value: b.URI, Field: "buffer"})
			}
		}
		for _, im := range doc.Images {
			if im.URI != "" && !strings.HasPrefix(im.URI, "data:") {
				refs = append(refs, FileRef{Value: im.URI, Field: "image"})
			}
		}
	case ".obj", ".mtl":
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		line := 0
		for sc.Scan() {
			line++
			f := strings.Fields(sc.Text())
			if len(f) < 2 {
				continue
			}
			switch k := strings.ToLower(f[0]); {
			case k == "mtllib", strings.HasPrefix(k, "map_"), k == "bump", k == "disp", k == "decal", k == "norm", k == "refl":
				refs = append(refs, FileRef{Value: f[len(f)-1], Line: line, Field: k})
			}
		}
	}
	return refs
}

// looksLikeFile reports whether a YAML string value may name a file: one line with a file extension and no URL scheme.
func looksLikeFile(s string) bool {
	if s == "" || len(s) > 1024 || strings.ContainsAny(s, "\n\r") || strings.Contains(s, "://") || strings.HasPrefix(s, "data:") {
		return false
	}
	ext := filepath.Ext(s)
	return len(ext) >= 2 && len(ext) <= 8 && !strings.ContainsAny(ext, " /\\")
}
