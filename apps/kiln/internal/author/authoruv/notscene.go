package authoruv

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
)

// notSceneFiles are the files a scene command is most often handed by mistake, with what to do instead.
var notSceneFiles = []struct{ suffix, what, fix string }{
	{".cutscene.yaml", "a cutscene", "pass it with -anim and the scene its scene field names as the argument"},
	{".animation.yaml", "an animation clip", "play it from an animation track of a cutscene passed with -anim, and pass the scene as the argument"},
	{".material.yaml", "a material", "name it in an object's material: in a scene and pass the scene"},
	{".texture.yaml", "a texture", "make its maps and material with kiln texture <file> -o <dir>, or name it in an assembly material's texture:"},
}

// sceneCommandFormats are the formats kiln check and the scene commands read themselves, which NotSceneMessage never names.
var sceneCommandFormats = map[string]bool{"scene": true, "cad": true, "sculpt": true, "assembly": true}

// formatFile is one of kiln's own formats whose title names its file suffix, such as *.pose.yaml, with what the title says the file is and how to use it.
type formatFile struct{ name, suffix, about string }

// formatFiles lists the kiln formats kiln spec titles with a *.<kind>.yaml file, other than the ones scene commands read.
var formatFiles = sync.OnceValue(func() []formatFile {
	var out []formatFile
	for _, name := range formatNames {
		if sceneCommandFormats[name] || IsGameFormat(name) {
			continue
		}
		title, err := formatTitle(name)
		if err != nil {
			continue
		}
		// A title reads "kiln <name>: *.<kind>.yaml[ or ...], <what it is>; <how to use it>".
		_, rest, ok := strings.Cut(title, ": *")
		if !ok {
			continue
		}
		glob, about, _ := strings.Cut(rest, ", ")
		for strings.HasPrefix(about, ".") { // more extensions, as in "*.captions.yaml, .json or .csv, ..."
			_, about, _ = strings.Cut(about, ", ")
		}
		suffix, _, _ := strings.Cut(glob, " ")
		if !strings.HasPrefix(suffix, ".") || !strings.HasSuffix(suffix, ".yaml") {
			continue
		}
		out = append(out, formatFile{name: name, suffix: suffix, about: about})
	}
	return out
})

// NotSceneMessage returns why path is no scene when its name says it is another of kiln's or NSGo Game's authoring files, or a STEP file, which kiln writes but does not read: read as a scene, it would fail with every key unknown or as undecodable YAML, which hides the mistake. ok is false for any other path.
func NotSceneMessage(path string) (msg string, ok bool) {
	lower := strings.ToLower(path)
	switch filepath.Ext(lower) {
	case ".step", ".stp":
		return fmt.Sprintf("%q is a STEP file, which kiln writes but does not read: check the *.cad.yaml or model it was exported from", path), true
	case ".yml":
		lower = strings.TrimSuffix(lower, ".yml") + ".yaml"
	case ".yaml":
	default:
		return "", false
	}
	for _, f := range notSceneFiles {
		if strings.HasSuffix(lower, f.suffix) {
			return fmt.Sprintf("%q is %s, not a scene: %s", path, f.what, f.fix), true
		}
	}
	for _, f := range formatFiles() {
		if strings.HasSuffix(lower, f.suffix) {
			return fmt.Sprintf("%q is a *%s file, not a scene: %s; kiln spec %s lists its keys", path, f.suffix, f.about, f.name), true
		}
	}
	return "", false
}
