package animimport

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// Godot: the scene importer's .import beside the model (a ConfigFile). Per-animation options live in [params] _subresources under "animations", keyed by the animation's name; settings/loop_mode is 0 None, 1 Linear or 2 Pingpong (editor/import/3d/resource_importer_scene.cpp, ResourceImporterScene::get_internal_import_options). import_script/path names an EditorScenePostImport script run on the imported scene (https://docs.godotengine.org/en/stable/classes/class_editorscenepostimport.html).

// godotKV is one entry of a Godot dictionary literal, the key and value as written.
type godotKV struct{ key, value string }

// EncodeGodotImport returns the scene .import for s: existing, Godot's own file when there is one, with only each analyzed clip's settings/loop_mode and, when script is set and existing names none, import_script/path changed, so its uid, remap and other options survive; without one, a minimal file Godot completes on import.
func EncodeGodotImport(existing []byte, s ImportSettings, script string) ([]byte, error) {
	set := func(sub string) (string, error) {
		top, err := parseGodotDict(sub)
		if err != nil {
			return "", fmt.Errorf("_subresources: %w", err)
		}
		anims, err := parseGodotDict(godotGet(top, "animations", "{}"))
		if err != nil {
			return "", fmt.Errorf("_subresources animations: %w", err)
		}
		for _, c := range s.Clips {
			if c.Import == nil || c.Name == "" {
				continue
			}
			opts, err := parseGodotDict(godotGet(anims, c.Name, "{}"))
			if err != nil {
				return "", fmt.Errorf("_subresources animation %q: %w", c.Name, err)
			}
			mode := "0"
			if c.Import.Loop {
				mode = "1"
			}
			anims = godotSet(anims, c.Name, formatGodotDict(godotSet(opts, "settings/loop_mode", mode)))
		}
		return formatGodotDict(godotSet(top, "animations", formatGodotDict(anims))), nil
	}
	if len(bytes.TrimSpace(existing)) == 0 {
		sub, err := set("{}")
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		b.WriteString("[remap]\n\nimporter=\"scene\"\nimporter_version=1\n\n[params]\n\n")
		if script != "" {
			fmt.Fprintf(&b, "import_script/path=%s\n", godotStr(script))
		}
		fmt.Fprintf(&b, "_subresources=%s\n", sub)
		return []byte(b.String()), nil
	}

	lines := strings.Split(strings.ReplaceAll(string(existing), "\r\n", "\n"), "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "[params]" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		lines = append(lines, "[params]", "")
		start = len(lines)
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			end = i
			break
		}
	}
	params := lines[start:end]
	var out []string
	sub, scriptSet := "{}", false
	for i := 0; i < len(params); i++ {
		l := params[i]
		switch {
		case strings.HasPrefix(l, "_subresources="):
			val := strings.TrimPrefix(l, "_subresources=")
			for !godotBalanced(val) {
				i++
				if i >= len(params) {
					return nil, errors.New("_subresources does not close")
				}
				val += "\n" + params[i]
			}
			sub = val
		case strings.HasPrefix(l, "import_script/path="):
			if v := strings.TrimPrefix(l, "import_script/path="); v != `""` || script == "" {
				out, scriptSet = append(out, l), true
			}
		default:
			out = append(out, l)
		}
	}
	// Trailing blank lines go, but the one Godot writes after the section header stays.
	for len(out) > 1 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	if script != "" && !scriptSet {
		out = append(out, "import_script/path="+godotStr(script))
	}
	merged, err := set(sub)
	if err != nil {
		return nil, err
	}
	out = append(out, "_subresources="+merged, "")
	result := append(append(append([]string{}, lines[:start]...), out...), lines[end:]...)
	text := strings.Join(result, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return []byte(text), nil
}

// godotBalanced reports whether every bracket and string opened in s is closed.
func godotBalanced(s string) bool {
	depth, inStr := 0, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inStr && c == '\\':
			i++
		case c == '"':
			inStr = !inStr
		case inStr:
		case c == '{' || c == '[' || c == '(':
			depth++
		case c == '}' || c == ']' || c == ')':
			depth--
		}
	}
	return depth == 0 && !inStr
}

// parseGodotDict splits a dictionary literal whose keys are strings into its entries, leaving each value as written.
func parseGodotDict(s string) ([]godotKV, error) {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, fmt.Errorf("not a dictionary: %.40q", s)
	}
	body := s[1 : len(s)-1]
	var kvs []godotKV
	i := 0
	skip := func() {
		for i < len(body) && strings.ContainsRune(" \t\r\n", rune(body[i])) {
			i++
		}
	}
	for {
		skip()
		if i >= len(body) {
			return kvs, nil
		}
		if body[i] != '"' {
			return nil, fmt.Errorf("key at %d is not a string", i)
		}
		k := i
		for i++; i < len(body) && body[i] != '"'; i++ {
			if body[i] == '\\' {
				i++
			}
		}
		if i >= len(body) {
			return nil, errors.New("unterminated key")
		}
		i++
		key := body[k:i]
		skip()
		if i >= len(body) || body[i] != ':' {
			return nil, fmt.Errorf("no ':' after key %s", key)
		}
		i++
		skip()
		v := i
		depth, inStr := 0, false
		for ; i < len(body); i++ {
			c := body[i]
			if inStr {
				if c == '\\' {
					i++
				} else if c == '"' {
					inStr = false
				}
				continue
			}
			if c == '"' {
				inStr = true
			} else if c == '{' || c == '[' || c == '(' {
				depth++
			} else if c == '}' || c == ']' || c == ')' {
				depth--
			} else if c == ',' && depth == 0 {
				break
			}
		}
		kvs = append(kvs, godotKV{key: key, value: strings.TrimSpace(body[v:i])})
		if i < len(body) {
			i++
		}
	}
}

// godotGet is the value of the string key name, or def.
func godotGet(kvs []godotKV, name, def string) string {
	for _, kv := range kvs {
		if kv.key == godotStr(name) {
			return kv.value
		}
	}
	return def
}

// godotSet sets the string key name to value, in place or at the end.
func godotSet(kvs []godotKV, name, value string) []godotKV {
	key := godotStr(name)
	for i, kv := range kvs {
		if kv.key == key {
			kvs[i].value = value
			return kvs
		}
	}
	return append(kvs, godotKV{key: key, value: value})
}

// formatGodotDict writes entries as Godot writes a dictionary into a .import.
func formatGodotDict(kvs []godotKV) string {
	if len(kvs) == 0 {
		return "{}"
	}
	parts := make([]string, len(kvs))
	for i, kv := range kvs {
		parts[i] = kv.key + ": " + kv.value
	}
	return "{\n" + strings.Join(parts, ",\n") + "\n}"
}
