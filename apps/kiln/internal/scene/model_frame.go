package scene

import (
	"fmt"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// ModelFrame is how a model file's coordinates map into a scene's metres with Y up: Scale converts the file's unit to metres and ZUp turns a Z-up file upright. kiln reads and writes STL, which carries no unit and which slicers and CAD tools read as millimetres with Z up, that way by default, and every other mesh format as metres with Y up, as glTF defines them.
type ModelFrame struct {
	Scale float64
	ZUp   bool
}

// MeshFrame returns the frame of a mesh file of ext (".stl", ".obj", ".glb", ...) in unit (m, cm, mm or in) with up axis up (y or z); an empty unit or up takes the format's default, millimetres and Z for STL and metres and Y for the others.
func MeshFrame(ext, unit, up string) (ModelFrame, error) {
	stl := strings.EqualFold(ext, ".stl")
	if unit == "" {
		unit = "m"
		if stl {
			unit = "mm"
		}
	}
	perMetre, err := unitScale(unit)
	if err != nil {
		return ModelFrame{}, err
	}
	f := ModelFrame{Scale: 1 / perMetre, ZUp: stl}
	switch up {
	case "":
	case "y":
		f.ZUp = false
	case "z":
		f.ZUp = true
	default:
		return ModelFrame{}, fmt.Errorf("scene: unknown up axis %q (want y or z)", up)
	}
	return f, nil
}

// ObjectYAML is the transform lines of a scene object placing a model file of frame f, its scale multiplied by extra, at indent; empty for a metre, Y-up file at extra 1. The rotation turns +Z up into +Y and +Y into -Z, undoing the axis swap a Z-up export makes.
func (f ModelFrame) ObjectYAML(indent string, extra float64) string {
	var b strings.Builder
	if f.ZUp {
		fmt.Fprintf(&b, "%srotX: %.9g\n", indent, -math.Pi/2)
	}
	if s := f.Scale * extra; math.Abs(s-1) > 1e-9 {
		fmt.Fprintf(&b, "%sscaleX: %.6g\n%sscaleY: %.6g\n%sscaleZ: %.6g\n", indent, s, indent, s, indent, s)
	}
	return b.String()
}

// WrapModelYAML is a one-object scene named name whose object id draws the model file base, slash-separated relative to the scene, in the default frame of its format.
func WrapModelYAML(name, id, base string) []byte {
	f, _ := MeshFrame(path.Ext(base), "", "")
	return fmt.Appendf(nil, "version: 4\nname: %s\nlayers:\n  - name: main\n    objects:\n      - id: %s\n%s        model: %q\n", name, id, f.ObjectYAML("        ", 1), base)
}

// MaterialNames names, by Part.MaterialID, the materials sc's objects take from a material file, after the file: materials/body.material.yaml is body. A model's own glTF materials, whose names the built scene does not keep, are left out, including those a materialOverlay object keeps under its file's shading.
func MaterialNames(sc *Scene) map[uint32]string {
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
