package pathexport

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// nsgoScene is an NSGo Game scene with one object per path, each a path3d (sceneformat.Path3DDoc) in Kiln's own axes and metres: points with handles relative to them and tilts in degrees. The path's attributes are string properties and its per-point width, scale, look-at targets and data lists in the pointData property, indexed like the points.
func nsgoScene(set *Set) ([]byte, error) {
	ids := uniqueNames(set, idPart)
	objs := make([]sceneformat.ObjectDoc, len(set.Paths))
	for i := range set.Paths {
		p := &set.Paths[i]
		tilts := nsgoTilts(p)
		doc := &sceneformat.Path3DDoc{Closed: p.Closed}
		for k, pt := range p.Points {
			doc.Points = append(doc.Points, sceneformat.Path3DPoint{P: vec32Of(pt.Pos), In: vec32Of(pt.In), Out: vec32Of(pt.Out), Tilt: float32(round6(tilts[k]))})
		}
		props := map[string]any{}
		for _, k := range p.AttrKeys() {
			props[k] = p.Attrs[k]
		}
		data := map[string]any{}
		list := func(get func(Point) float64) []any {
			out := make([]any, len(p.Points))
			for k, pt := range p.Points {
				out[k] = round6(get(pt))
			}
			return out
		}
		if p.HasWidth() {
			data["width"] = list(func(pt Point) float64 { return pt.Width })
		}
		data["scale"] = list(scaleOf)
		if p.HasTarget() {
			targets := make([]any, len(p.Points))
			for k, pt := range p.Points {
				t := targetOf(pt)
				targets[k] = []any{round6(t[0]), round6(t[1]), round6(t[2])}
			}
			data["target"] = targets
		}
		for _, key := range p.DataKeys() {
			data[key] = list(func(pt Point) float64 { return pt.Data[key] })
		}
		props["pointData"] = data
		objs[i] = sceneformat.ObjectDoc{ID: ids[i], Path3D: doc, Properties: props}
	}
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    set.Name,
		Layers:  []sceneformat.LayerDoc{{Name: "paths", Objects: objs}},
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("pathexport: nsgo scene: %w", err)
	}
	return data, nil
}

func vec32Of(v [3]float64) [3]float32 {
	return [3]float32{float32(round6(v[0])), float32(round6(v[1])), float32(round6(v[2]))}
}

// idPart replaces every character but ASCII letters, digits, '_' and '-' with '_', as kiln wfc names scene objects.
func idPart(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "path"
	}
	return string(b)
}
