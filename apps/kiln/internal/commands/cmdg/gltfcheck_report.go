package cmdg

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// gltfIssuesURI is where the Khronos glTF-Validator lists its issue codes, which gltfcheck reports.
const gltfIssuesURI = "https://github.com/KhronosGroup/glTF-Validator/blob/main/ISSUES.md"

// gltfcheckRun returns gltfcheck's reports as a -report run: a message's JSON pointer becomes a line in a .gltf and a logical location naming the nearest named node, mesh, material or other object.
func gltfcheckRun(paths []string, reps []gltfvalidate.Report) *clireport.Run {
	run := &clireport.Run{Command: "gltfcheck", Inputs: paths, Describe: describeGltfIssue}
	for i, rep := range reps {
		doc := readGltfJSON(paths[i])
		for _, m := range rep.Issues.Messages {
			f := clireport.Finding{Rule: m.Code, Severity: gltfSeverity(m.Severity), Message: m.Message, File: paths[i], Offset: m.Offset, Category: "gltf"}
			if m.Pointer != "" {
				if doc.text != nil {
					f.Line, f.Column = loaderr.FindField(doc.text, pointerField(m.Pointer))
				}
				l := clireport.Logical{Name: doc.nameAt(m.Pointer), FullyQualifiedName: m.Pointer, Kind: "element"}
				if l.Name != "" {
					l.Kind = "object"
				}
				f.Logical = []clireport.Logical{l}
			}
			run.Findings = append(run.Findings, f)
		}
	}
	return run
}

func describeGltfIssue(code string) clireport.Rule {
	r := clireport.Rule{Short: clireport.Humanize(code), HelpURI: gltfIssuesURI}
	if text, ok := gltfvalidate.Describe(code); ok {
		r.Full = "glTF-Validator issue " + code + ": " + text
	}
	return r
}

func gltfSeverity(s gltfvalidate.Severity) string {
	switch s {
	case gltfvalidate.SeverityError:
		return diag.Error
	case gltfvalidate.SeverityWarning:
		return diag.Warning
	}
	return diag.Info
}

// pointerField turns a JSON pointer, /meshes/0/primitives/1, into a loaderr field path, meshes[0].primitives[1].
func pointerField(pointer string) string {
	var b strings.Builder
	for _, seg := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		seg = strings.NewReplacer("~1", "/", "~0", "~").Replace(seg)
		if _, err := strconv.Atoi(seg); err == nil {
			b.WriteString("[" + seg + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(seg)
	}
	return b.String()
}

// gltfJSON is the JSON of a checked file: text is the file itself when it is a .gltf, so pointers resolve to lines, and nil for a .glb, whose JSON chunk has no lines a reader can open.
type gltfJSON struct {
	text []byte
	root any
}

func readGltfJSON(path string) gltfJSON {
	data, err := os.ReadFile(path)
	if err != nil {
		return gltfJSON{}
	}
	doc := gltfJSON{text: data}
	if bytes.HasPrefix(data, []byte("glTF")) {
		doc.text = nil
		// the first chunk of a GLB is its JSON: 12 bytes of header, then the chunk's length and type
		if len(data) < 20 {
			return doc
		}
		n := int(binary.LittleEndian.Uint32(data[12:16]))
		if binary.LittleEndian.Uint32(data[16:20]) != 0x4E4F534A || 20+n > len(data) {
			return doc
		}
		data = data[20 : 20+n]
	}
	if json.Unmarshal(data, &doc.root) != nil {
		doc.root = nil
	}
	return doc
}

// nameAt returns the name of the deepest object along pointer that has one, such as the node /nodes/3/mesh is in.
func (d gltfJSON) nameAt(pointer string) string {
	name := ""
	v := d.root
	for _, seg := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		seg = strings.NewReplacer("~1", "/", "~0", "~").Replace(seg)
		switch x := v.(type) {
		case map[string]any:
			v = x[seg]
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(x) {
				return name
			}
			v = x[i]
		default:
			return name
		}
		if obj, ok := v.(map[string]any); ok {
			if s, ok := obj["name"].(string); ok && s != "" {
				name = s
			}
		}
	}
	return name
}
