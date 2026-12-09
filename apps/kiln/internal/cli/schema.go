package cli

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/jsonschema"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// formatNames are the authoring formats kiln schema and kiln spec describe, in the order they list them: kiln's own, then NSGo Game's.
var formatNames = []string{"cad", "sculpt", "assembly", "reference", "scene", "material", "animation", "cutscene"}

const formatArgs = "[cad|sculpt|assembly|reference|scene|material|animation|cutscene]"

// schemaCommand writes the JSON Schema of one authoring format: the scene format (NSGo Game's built-in scene schema) by default, or another of NSGo Game's or kiln's formats.
var schemaCommand = &command{
	name:    "schema",
	args:    formatArgs,
	summary: "Write the JSON Schema of an authoring format to stdout: NSGo Game's scene (the default), material, animation or cutscene files, or kiln's *.cad.yaml, *.sculpt.yaml, *.assembly.yaml or *.reference.yaml",
	define:  defineSchema,
}

// specCommand prints the language reference of one authoring format.
var specCommand = &command{
	name:    "spec",
	args:    formatArgs,
	summary: "Print a compact language reference of an authoring format, generated from its parser's tables: every key, type, default and unit, and an example; without a format, list the formats",
	define:  defineSpec,
}

func defineSchema(a *app, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		name, err := formatArg("schema", args, "scene")
		if err != nil {
			return err
		}
		data, err := formatSchema(name)
		if err != nil {
			return err
		}
		_, err = a.stdout.Write(data)
		return err
	}
}

func defineSpec(a *app, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		name, err := formatArg("spec", args, "")
		if err != nil {
			return err
		}
		var text string
		if name == "" {
			text, err = specIndex()
		} else {
			text, err = formatSpec(name)
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(a.stdout, text)
		return err
	}
}

// formatArg returns the format args name, or def when there is none.
func formatArg(cmd string, args []string, def string) (string, error) {
	switch {
	case len(args) == 0:
		return def, nil
	case len(args) > 1:
		return "", usagef("%s takes at most one format, got %d arguments", cmd, len(args))
	case !slices.Contains(formatNames, args[0]):
		return "", usagef("%s: unknown format %q (want %s)", cmd, args[0], strings.Join(formatNames, ", "))
	}
	return args[0], nil
}

// kilnFormat returns the description of one of kiln's own formats.
func kilnFormat(name string) (*formspec.Format, error) {
	switch name {
	case "cad":
		return cad.Format(), nil
	case "sculpt":
		return scene.SculptFormat()
	case "assembly":
		return scene.AssemblyFormat()
	case "reference":
		return scene.ReferenceFormat()
	}
	return nil, fmt.Errorf("no kiln format %q", name)
}

// gameFormat is one of NSGo Game's formats, described from the JSON Schema of the Go type its loader decodes.
type gameFormat struct {
	// root names the file's own object in the reference.
	root  string
	title string
	// notes are the conventions the reference states before the keys, one line each.
	notes   []string
	example string
	schema  func() (*jsonschema.Schema, error)
}

const gameTypes = "Types: s string, b bool, i integer, n number, [t] list, {name:t} mapping. ! required."

// gameFormats are NSGo Game's formats kiln reads, by name.
var gameFormats = map[string]gameFormat{
	"scene": {
		root:  "Scene",
		title: "kiln scene: *.scene.yaml, NSGo Game scenes (version 4) of objects, cameras, lights, materials and models; check with kiln check <file>, render with kiln render <file>",
		notes: []string{"Axes: +Y up, +Z toward the default camera. Lengths m, rot* and angles rad unless named *Deg. " + gameTypes + " Full descriptions: kiln schema scene."},
		schema: func() (*jsonschema.Schema, error) {
			return sceneformat.SceneSchema(nil)
		},
	},
	"material": {
		root:  "Material",
		title: "kiln material: *.material.yaml, NSGo Game surface materials a scene object names with material: <path>; preview with kiln material <file>",
		notes: []string{
			"Colours are CSS colours such as '#rrggbb'; factors run 0..1. " + gameTypes + " Full descriptions: kiln schema material.",
			"The raster renderers draw every key. -renderer pathtrace shades the rasterizer's metallic-roughness model from baseColor, texture, procedural, metallic, roughness, clearcoat, clearcoatRoughness, transmission, ior, emissive, opacity, alpha, doubleSided, uv and the normal, orm, metallic, roughness and emissive maps; it ignores the other keys, including anisotropy, vertexColors, unlit, blend, filter, repeat, triplanar uv, shading, toon, outline, rim, backlight and shader.",
		},
		example: `type: material
version: 1
name: Glass
baseColor: '#dfe8ee'
roughness: 0.05
transmission: 0.9
ior: 1.5
`,
		schema: func() (*jsonschema.Schema, error) {
			return resourceSchema(resource.KindMaterial, reflect.TypeFor[resource.Material]())
		},
	},
	"animation": {
		root:  "Animation",
		title: "kiln animation: *.animation.yaml, NSGo Game keyframe clips a cutscene's animation track plays; check with kiln check <scene> -anim <cutscene>",
		notes: []string{"Times and length s. Values are the scene's own transform fields (x, y, posZ, rotX..rotZ rad, scaleX..scaleZ) or 3D property paths (light.*, camera.*, material.*, morph.*). " + gameTypes + " Full descriptions: kiln schema animation."},
		example: `type: animation
version: 1
name: Spin
length: 2
loop: true
tracks:
  - target: wheel
    property: rotZ
    keys: [{time: 0, value: 0}, {time: 2, value: -6.2831855}]
`,
		schema: func() (*jsonschema.Schema, error) {
			return resourceSchema(resource.KindAnimation, reflect.TypeFor[resource.Animation]())
		},
	},
	"cutscene": {
		root:  "Cutscene",
		title: "kiln cutscene: *.cutscene.yaml, NSGo Game timeline cutscenes of camera, animation and property tracks over a scene; render with kiln frames <scene> -anim <file>",
		notes: []string{"Durations are Go duration strings such as 1.5s or 250ms. " + gameTypes + " Full descriptions: kiln schema cutscene."},
		example: `version: 2
kind: timeline
scene: bike.scene.yaml
length: 2s
tracks:
  - id: spin
    kind: animation
    target: bike
    clips:
      - {start: 0s, duration: 2s, animation: spin.animation.yaml}
`,
		schema: cutsceneSchema,
	},
}

// gameDocs are the doc comments of NSGo Game's resource and cutscene packages, by package and then by Go type or "Type.Field", for the descriptions of the material, animation and cutscene schemas. TestGameDocs regenerates it from the NSGo Game version go.mod names.
//
//go:embed gamedocs.json
var gameDocsJSON []byte

var gameDocs = sync.OnceValues(func() (map[string]map[string]string, error) {
	var docs map[string]map[string]string
	err := json.Unmarshal(gameDocsJSON, &docs)
	return docs, err
})

// resourceSchema returns the JSON Schema of one kind of NSGo Game resource file, as resource.Schema writes each of its arms: the kind's struct, with type and version fixed to the kind and the current version.
func resourceSchema(kind resource.Kind, t reflect.Type) (*jsonschema.Schema, error) {
	docs, err := gameDocs()
	if err != nil {
		return nil, err
	}
	s, err := jsonschema.Reflect(t, jsonschema.Options{Docs: docs["resource"]})
	if err != nil {
		return nil, err
	}
	typ, ver := s.Property("type"), s.Property("version")
	if typ == nil || ver == nil {
		return nil, fmt.Errorf("resource %s schema has no type or version", kind)
	}
	typ.Const, typ.Types, typ.Minimum, typ.Maximum = string(kind), []jsonschema.Type{jsonschema.TypeString}, nil, nil
	ver.Const, ver.Minimum, ver.Maximum = int64(resource.CurrentVersion), nil, nil
	for _, k := range []string{"type", "version"} {
		if !slices.Contains(s.Required, k) {
			s.Required = append(s.Required, k)
		}
	}
	return s, nil
}

// cutsceneSchema returns the JSON Schema of the cutscene files cutscene.Parse reads.
func cutsceneSchema() (*jsonschema.Schema, error) {
	docs, err := gameDocs()
	if err != nil {
		return nil, err
	}
	return jsonschema.Reflect(reflect.TypeFor[cutscene.Cutscene](), jsonschema.Options{
		Docs: docs["cutscene"],
		Types: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[cutscene.Duration](): {Types: []jsonschema.Type{jsonschema.TypeString}, Description: "A Go duration string such as \"1.5s\" or \"250ms\"."},
		},
	})
}

// formatSchema returns the JSON Schema of the format name as indented JSON.
func formatSchema(name string) ([]byte, error) {
	if g, ok := gameFormats[name]; ok {
		s, err := g.schema()
		if err != nil {
			return nil, err
		}
		return s.Marshal()
	}
	f, err := kilnFormat(name)
	if err != nil {
		return nil, err
	}
	return formspec.JSONSchema(f)
}

// formatSpec returns the language reference of the format name.
func formatSpec(name string) (string, error) {
	if g, ok := gameFormats[name]; ok {
		return gameSpec(name, g)
	}
	f, err := kilnFormat(name)
	if err != nil {
		return "", err
	}
	return formspec.Spec(f), nil
}

// formatTitle returns the first line of the format name's reference.
func formatTitle(name string) (string, error) {
	if g, ok := gameFormats[name]; ok {
		return g.title, nil
	}
	f, err := kilnFormat(name)
	if err != nil {
		return "", err
	}
	return f.Title, nil
}

// specIndex lists the formats, one line each.
func specIndex() (string, error) {
	var b strings.Builder
	b.WriteString("kiln spec <format> prints a format's reference; kiln schema <format> its JSON Schema.\n")
	for _, name := range formatNames {
		title, err := formatTitle(name)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s: %s\n", name, strings.TrimPrefix(title, "kiln "+name+": "))
	}
	return b.String(), nil
}

// gameSpec renders the JSON Schema of an NSGo Game format as a reference in the same notation as kiln's own formats: the file's keys, then each definition's, every key with its type, without descriptions.
func gameSpec(name string, g gameFormat) (string, error) {
	data, err := formatSchema(name)
	if err != nil {
		return "", err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(g.title + "\n")
	for _, n := range g.notes {
		b.WriteString(n + "\n")
	}
	writeSchemaObject(&b, g.root, root)
	defs, _ := root["definitions"].(map[string]any)
	names := make([]string, 0, len(defs))
	for k := range defs {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, n := range names {
		if d, ok := defs[n].(map[string]any); ok {
			writeSchemaObject(&b, strings.TrimSuffix(n, "Doc"), d)
		}
	}
	if g.example != "" {
		b.WriteString("Example:\n" + g.example)
	}
	return b.String(), nil
}

func writeSchemaObject(b *strings.Builder, name string, s map[string]any) {
	props, _ := s["properties"].(map[string]any)
	if len(props) == 0 {
		fmt.Fprintf(b, "%s: %s\n", name, schemaLabel(s))
		return
	}
	req := map[string]bool{}
	if r, ok := s["required"].([]any); ok {
		for _, x := range r {
			req[x.(string)] = true
		}
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	fmt.Fprintf(b, "%s: ", name)
	for i, k := range keys {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(k)
		if req[k] {
			b.WriteByte('!')
		}
		b.WriteByte(':')
		p, _ := props[k].(map[string]any)
		b.WriteString(schemaLabel(p))
	}
	b.WriteByte('\n')
}

// schemaLabel is the reference's short name for the JSON Schema s.
func schemaLabel(s map[string]any) string {
	if ref, ok := s["$ref"].(string); ok {
		return strings.TrimSuffix(ref[strings.LastIndex(ref, "/")+1:], "Doc")
	}
	if c, ok := s["const"]; ok {
		return fmt.Sprint(c)
	}
	if e, ok := s["enum"].([]any); ok {
		vs := make([]string, len(e))
		for i, v := range e {
			vs[i] = fmt.Sprint(v)
		}
		return strings.Join(vs, "|")
	}
	for _, k := range []string{"anyOf", "oneOf"} {
		if alts, ok := s[k].([]any); ok {
			ls := make([]string, len(alts))
			for i, a := range alts {
				am, _ := a.(map[string]any)
				ls[i] = schemaLabel(am)
			}
			return strings.Join(ls, "|")
		}
	}
	switch t := s["type"].(type) {
	case string:
		switch t {
		case "string":
			return "s"
		case "number":
			return "n"
		case "integer":
			return "i"
		case "boolean":
			return "b"
		case "array":
			items, _ := s["items"].(map[string]any)
			return "[" + schemaLabel(items) + "]"
		case "object":
			if ap, ok := s["additionalProperties"].(map[string]any); ok {
				return "{name:" + schemaLabel(ap) + "}"
			}
			if props, ok := s["properties"].(map[string]any); ok && len(props) > 0 {
				var b strings.Builder
				writeSchemaObject(&b, "", s)
				return "{" + strings.TrimSuffix(strings.TrimPrefix(b.String(), ": "), "\n") + "}"
			}
			return "{}"
		}
		return t
	case []any:
		ls := make([]string, len(t))
		for i, x := range t {
			ls[i] = schemaLabel(map[string]any{"type": x})
		}
		return strings.Join(ls, "|")
	}
	return "any"
}
