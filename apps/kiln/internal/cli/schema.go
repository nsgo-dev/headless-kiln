package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// formatNames are the authoring formats kiln schema and kiln spec describe, in the order they list them.
var formatNames = []string{"cad", "sculpt", "assembly", "scene"}

const formatArgs = "[cad|sculpt|assembly|scene]"

// schemaCommand writes the JSON Schema of one authoring format: the scene format (NSGo Game's built-in scene schema) by default, or one of kiln's own formats.
var schemaCommand = &command{
	name:    "schema",
	args:    formatArgs,
	summary: "Write the JSON Schema of an authoring format to stdout: the scene format (NSGo Game sceneformat, the default) or kiln's *.cad.yaml, *.sculpt.yaml or *.assembly.yaml",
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
	}
	return nil, fmt.Errorf("no kiln format %q", name)
}

// formatSchema returns the JSON Schema of the format name as indented JSON.
func formatSchema(name string) ([]byte, error) {
	if name == "scene" {
		return sceneSchema()
	}
	f, err := kilnFormat(name)
	if err != nil {
		return nil, err
	}
	return formspec.JSONSchema(f)
}

// formatSpec returns the language reference of the format name.
func formatSpec(name string) (string, error) {
	if name == "scene" {
		return sceneSpec()
	}
	f, err := kilnFormat(name)
	if err != nil {
		return "", err
	}
	return formspec.Spec(f), nil
}

// specIndex lists the formats, one line each.
func specIndex() (string, error) {
	var b strings.Builder
	b.WriteString("kiln spec <format> prints a format's reference; kiln schema <format> its JSON Schema.\n")
	for _, name := range formatNames {
		var title string
		if name == "scene" {
			title = sceneSpecTitle
		} else {
			f, err := kilnFormat(name)
			if err != nil {
				return "", err
			}
			title = f.Title
		}
		fmt.Fprintf(&b, "%s: %s\n", name, strings.TrimPrefix(title, "kiln "+name+": "))
	}
	return b.String(), nil
}

// sceneSchema returns sceneformat's scene schema with no project components, as indented JSON.
func sceneSchema() ([]byte, error) {
	s, err := sceneformat.SceneSchema(nil)
	if err != nil {
		return nil, err
	}
	return s.Marshal()
}

const sceneSpecTitle = "kiln scene: *.scene.yaml, NSGo Game scenes (version 4) of objects, cameras, lights, materials and models; check with kiln check <file>, render with kiln render <file>"

// sceneSpec renders NSGo Game's scene schema as a reference in the same notation as kiln's own formats: the scene's keys, then each definition's, every key with its type, without descriptions.
func sceneSpec() (string, error) {
	data, err := sceneSchema()
	if err != nil {
		return "", err
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(sceneSpecTitle + "\n")
	b.WriteString("Axes: +Y up, +Z toward the default camera. Lengths m, rot* and angles rad unless named *Deg. Types: s string, b bool, i integer, n number, [t] list, {name:t} mapping. ! required. Full descriptions: kiln schema scene.\n")
	writeSchemaObject(&b, "Scene", root)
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
