package cli

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/collision"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/quakemap"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepagoda"
)

// defineMapScale adds -map-scale, the metres one .map unit spans, to a command that reads or writes .map files.
func defineMapScale(fs *flag.FlagSet, v *float64) {
	fs.Float64Var(v, "map-scale", scenepagoda.DefaultMapScale, "`metres` one unit of a .map spans; the default, 1/32, stands Quake's 56-unit player 1.75 m tall and TrenchBroom's 16-unit grid at half a metre, as func_godot imports them")
}

// mapScaleOptions checks -map-scale for the file it applies to and returns the options a .map is read with; it refuses -map-scale for any other file.
func mapScaleOptions(fs *flag.FlagSet, file string, scale float64) (scenepagoda.MapOptions, error) {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "map-scale" })
	if !isMap(file) {
		if set {
			return scenepagoda.MapOptions{}, usagef("-map-scale applies only to a .map")
		}
		return scenepagoda.MapOptions{}, nil
	}
	o := scenepagoda.MapOptions{Scale: scale}
	if scale == 0 || o.Check() != nil {
		return o, usagef("-map-scale must be positive metres per unit, got %v", scale)
	}
	return o, nil
}

func printMapReport(a *app, r *scenepagoda.MapReport) {
	fmt.Fprintf(a.stdout, "  map %s at %g m per unit: %d entities, %d brush entities, %d brushes, %d faces, %d triangles, %d materials, %d lights, %d point entities, %.3g x %.3g x %.3g m\n", r.Format, r.Scale, r.Entities, r.BrushEntities, r.Brushes, r.Faces, r.Triangles, r.Materials, r.Lights, len(r.Points), r.Size[0], r.Size[1], r.Size[2])
	for _, d := range r.Dropped {
		fmt.Fprintf(a.stdout, "  left out %s on line %d: %s\n", d.Kind, d.Line, d.Detail)
	}
}

// mapImportYAML is the object kiln import writes for a converted .map: an object named after the map placing the whole level (at the offset and scale of the other models import stages) with a child per entity. A brush entity draws its node of the .glb (modelNode), and a point entity is a marker in the group kiln_<kind> turned by its yaw, or a scene light; each carries its entity's key/value pairs as properties, which kiln export -o <file>.map writes back. used holds the object IDs the scene already takes.
func mapImportYAML(rep *scenepagoda.MapReport, id, offset, model, materialRef string, used map[string]bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "      - id: %s\n%s        children:\n", id, offset)
	used[id] = true
	uniq := func(n string) string {
		out := n
		for k := 2; used[out]; k++ {
			out = fmt.Sprintf("%s_%d", n, k)
		}
		used[out] = true
		return out
	}
	const in = "            "
	props := func(ps []scenepagoda.MapProperty) {
		b.WriteString(in + "properties:\n")
		for _, p := range ps {
			fmt.Fprintf(&b, "%s  %q: %q\n", in, p.Key, p.Value)
		}
	}
	for _, n := range rep.Nodes {
		fmt.Fprintf(&b, "          - id: %s\n%smodel: %q\n%smodelNode: %q\n", uniq(n.Name), in, model, in, n.Name)
		b.WriteString(strings.ReplaceAll(materialRef, "        ", in))
		props(n.Properties)
	}
	num := func(v float64) string { return strconv.FormatFloat(math.Round(v*1e6)/1e6+0, 'g', -1, 64) }
	for _, p := range rep.Points {
		fmt.Fprintf(&b, "          - id: %s\n", uniq(p.Name))
		for k, key := range []string{"x", `"y"`, "posZ"} {
			if p.Position[k] != 0 {
				fmt.Fprintf(&b, "%s%s: %s\n", in, key, num(p.Position[k]))
			}
		}
		if l := p.Light; l != nil {
			if l.RotX != 0 {
				fmt.Fprintf(&b, "%srotX: %s\n", in, num(l.RotX))
			}
			if l.RotY != 0 {
				fmt.Fprintf(&b, "%srotY: %s\n", in, num(l.RotY))
			}
			fmt.Fprintf(&b, "%slight:\n%s  kind: %s\n%s  color: %q\n%s  intensity: %s\n", in, in, l.Kind, in, l.Color, in, num(l.Intensity))
			if l.Range > 0 {
				fmt.Fprintf(&b, "%s  range: %s\n", in, num(l.Range))
			}
			if l.Kind == "spot" {
				fmt.Fprintf(&b, "%s  innerCone: %s\n%s  outerCone: %s\n", in, num(l.InnerCone), in, num(l.OuterCone))
			}
		} else if p.Yaw != 0 {
			fmt.Fprintf(&b, "%srotY: %s\n", in, num(p.Yaw))
		}
		fmt.Fprintf(&b, "%sgroups: [%q]\n", in, "kiln_"+p.Kind)
		props(p.Properties)
	}
	return b.String()
}

// mapSceneObjects returns the objects of a scene that carry a classname property, as kiln import writes a .map's entities, in document order.
func mapSceneObjects(doc *sceneformat.SceneDoc) []scenepagoda.MapObject {
	var out []scenepagoda.MapObject
	var walk func(objs []sceneformat.ObjectDoc)
	walk = func(objs []sceneformat.ObjectDoc) {
		for i := range objs {
			o := &objs[i]
			if _, ok := o.Properties["classname"]; ok && o.ID != "" {
				mo := scenepagoda.MapObject{ID: o.ID, Properties: []scenepagoda.MapProperty{{Key: "classname", Value: mapPropString(o.Properties["classname"])}}}
				keys := make([]string, 0, len(o.Properties))
				for k := range o.Properties {
					if k != "classname" {
						keys = append(keys, k)
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					mo.Properties = append(mo.Properties, scenepagoda.MapProperty{Key: k, Value: mapPropString(o.Properties[k])})
				}
				out = append(out, mo)
			}
			walk(o.Children)
		}
	}
	if doc != nil {
		for _, l := range doc.Layers {
			walk(l.Objects)
		}
	}
	return out
}

// mapPropString writes a property value as a .map value: strings as they are, numbers in their shortest form, lists space-separated.
func mapPropString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = mapPropString(e)
		}
		return strings.Join(parts, " ")
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// exportMapFlags are the flags kiln export takes with a .map output.
var exportMapFlags = []string{"o", "json", "only", "map-scale", "decompose"}

type exportMapOptions struct {
	set       map[string]bool
	scenePath string
	out       string
	only      []string
	scale     float64
	decompose bool
	asJSON    bool
}

// runExportMap writes a scene as a Valve 220 .map: every visible drawable as convex brushes, entities from the objects that carry classname properties.
func runExportMap(a *app, o exportMapOptions) error {
	for name := range o.set {
		if !slices.Contains(exportMapFlags, name) {
			return usagef("-%s does not apply to a .map output", name)
		}
	}
	if o.scale <= 0 || math.IsNaN(o.scale) || math.IsInf(o.scale, 0) {
		return usagef("-map-scale must be positive metres per unit, got %v", o.scale)
	}
	sc, ds, err := sceneclothedit1.Load(o.scenePath, scenecore2.LoadOptions{})
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return err
	}
	if err != nil && !diag.HasErrors(ds) {
		return err
	}
	doc := exportResult{result: result{Version: jsonVersion, Command: "export", Diagnostics: ds}, Scene: o.scenePath, Format: "map", Only: o.only}
	if diag.HasErrors(ds) || sc.Built == nil {
		return a.finish(o.asJSON, &doc, &doc.result)
	}
	restoreVis, err := scenecore6.ApplyVisibility(sc.Built, o.only, nil)
	if err != nil {
		return usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
	}
	defer restoreVis()
	opts := scenepagoda.MapExportOptions{Scale: o.scale, Objects: mapSceneObjects(sc.Doc)}
	if o.decompose {
		opts.Decompose = decomposeMapMesh
	}
	data, rep, err := scenepagoda.ExportMap(sc.Built, opts)
	doc.Map = &rep
	if err != nil {
		var me *scenepagoda.MapMeshError
		if errors.As(err, &me) && !o.decompose && (errors.Is(err, quakemap.ErrNotConvex) || errors.Is(err, quakemap.ErrOpenBrush)) {
			err = fmt.Errorf("%w: a brush is one closed convex solid; split the object into convex pieces, or pass -decompose to split it by voxel-guided convex decomposition, which approximates its shape", err)
		}
		doc.Error = err.Error()
		return a.finish(o.asJSON, &doc, &doc.result)
	}
	if err := mediaexr.WriteFile(o.out, data); err != nil {
		return err
	}
	doc.File, doc.Bytes = o.out, len(data)
	if !o.asJSON {
		fmt.Fprintf(a.stdout, "%s (%d bytes): %d entities, %d brushes, %d faces\n", o.out, len(data), rep.Entities, rep.Brushes, rep.Faces)
		if len(rep.Decomposed) > 0 {
			fmt.Fprintf(a.stdout, "  decomposed %s into %d brushes\n", strings.Join(rep.Decomposed, ", "), rep.Pieces)
		}
		for _, s := range rep.Skipped {
			fmt.Fprintf(a.stdout, "  skipped %s: %s\n", s.Target, s.Detail)
		}
	}
	return a.finish(o.asJSON, &doc, &doc.result)
}

// decomposeMapMesh splits a mesh that is not convex with kiln collision's voxel-guided convex decomposition, each hull a convex mesh in the texture of the mesh's first triangle.
func decomposeMapMesh(tris []quakemap.Tri) ([][]quakemap.Tri, error) {
	in := make([][3]cadcore.Vec3, len(tris))
	for i, t := range tris {
		for k, p := range t.P {
			in[i][k] = cadcore.Vec3{X: p[0], Y: p[1], Z: p[2]}
		}
	}
	shapes, err := collision.Fit(in, collision.Mode{Kind: "decompose", Pieces: collision.MaxPieces})
	if err != nil {
		return nil, err
	}
	out := make([][]quakemap.Tri, 0, len(shapes))
	for _, s := range shapes {
		piece := make([]quakemap.Tri, len(s.Tris))
		for i, t := range s.Tris {
			piece[i].Texture = tris[0].Texture
			for k, vi := range t {
				v := s.Verts[vi]
				piece[i].P[k] = quakemap.Vec3{v.X, v.Y, v.Z}
			}
		}
		out = append(out, piece)
	}
	return out, nil
}
