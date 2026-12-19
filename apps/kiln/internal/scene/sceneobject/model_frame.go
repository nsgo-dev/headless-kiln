package sceneobject

import (
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// MaterialNames names, by Part.MaterialID, the materials sc's objects take from a material file, after the file: materials/body.material.yaml is body. A model's own glTF materials, whose names the built scene does not keep, are left out, including those a materialOverlay object keeps under its file's shading.
func MaterialNames(sc *sceneclothedit1.Scene) map[uint32]string {
	if sc == nil || sc.Doc == nil || sc.Built == nil {
		return nil
	}
	files := map[string]string{}
	var walk func(objs []sceneformat.ObjectDoc)
	walk = func(objs []sceneformat.ObjectDoc) {
		for i := range objs {
			if objs[i].Material != "" && !objs[i].MaterialOverlay {
				files[objs[i].ID] = objs[i].Material
			}
			walk(objs[i].Children)
		}
	}
	for _, l := range sc.Doc.Layers {
		walk(l.Objects)
	}
	names := map[uint32]string{}
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		file, ok := files[d.Object]
		if !ok {
			continue
		}
		name := path.Base(file)
		for _, ext := range []string{".yaml", ".yml"} {
			name = strings.TrimSuffix(name, ext)
		}
		name = strings.TrimSuffix(name, ".material")
		for _, p := range d.Parts {
			names[p.MaterialID] = name
		}
	}
	return names
}
