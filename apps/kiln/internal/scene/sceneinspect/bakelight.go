package sceneinspect

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LightmapStaticObjects returns the ids of the objects in visible layers of sc that set lightmap: {static: true}, the objects kiln bake lightmaps; it is empty, not nil, when there are none.
func LightmapStaticObjects(sc *sceneclothedit1.Scene) map[string]bool {
	out := map[string]bool{}
	if sc == nil || sc.Doc == nil {
		return out
	}
	for li := range sc.Doc.Layers {
		l := &sc.Doc.Layers[li]
		if l.Visible != nil && !*l.Visible {
			continue
		}
		sceneformat.WalkObjects(l.Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if o.Lightmap != nil && o.Lightmap.Static {
				out[o.ID] = true
			}
			return true
		})
	}
	return out
}

// BakeNoLightDiagnostic reports a built scene with lightmapped objects that nothing lights in kiln bake, whose lightmaps would be black: no visible light with bake: static or mixed, no ambient light or sky, and no lightmapped surface that emits light. It names the visible lights the bake leaves out. kiln check gives it as a warning and kiln bake as an error.
func BakeNoLightDiagnostic(s *sceneclothedit1.Scene) (diag.Diagnostic, bool) {
	if s == nil || s.Built == nil {
		return diag.Diagnostic{}, false
	}
	static := LightmapStaticObjects(s)
	lightmapped := false
	for _, d := range s.Built.Drawables {
		if d == nil || d.Node == nil || !static[d.Object] || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		lightmapped = true
		for i := range d.Parts {
			if e := d.Parts[i].Material.Emissive; e.X > 0 || e.Y > 0 || e.Z > 0 {
				return diag.Diagnostic{}, false
			}
		}
	}
	if !lightmapped || bakeSkyLights(&s.Built.Environment) {
		return diag.Diagnostic{}, false
	}
	// left are the lights that bake: static would add, and others those it cannot: a model's own and hemisphere lights.
	var left, others []string
	first := ""
	for _, l := range s.Built.Lights {
		if l == nil || l.Node == nil || !l.Node.EffectiveVisible() || !l.Node.EffectiveEnabled() || !(l.Doc.EffectiveIntensity() > 0) {
			continue
		}
		switch {
		case l.Doc.Kind == sceneformat.LightHemisphere:
			others = append(others, fmt.Sprintf("%q", l.Object))
		case l.Doc.Bake == sceneformat.LightBakeStatic || l.Doc.Bake == sceneformat.LightBakeMixed:
			return diag.Diagnostic{}, false
		case l.ModelNode != "":
			others = append(others, fmt.Sprintf("%q", l.Object+"/"+l.ModelNode))
		default:
			if first == "" {
				first = l.Object
			}
			left = append(left, fmt.Sprintf("%q", l.Object))
		}
	}
	d := diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeBakeNoLight, Stage: diag.StageScene, File: s.Path,
		Message: "nothing lights kiln bake, so its lightmaps would be black: the scene has no visible light with bake: static and an intensity above 0, no ambient light or sky, and no lightmapped object with an emissive material",
		Fix:     "add a light with bake: static, or an environment section with an ambientIntensity above 0 or a sky",
	}
	if all := append(left, others...); len(all) > 0 {
		d.Message += "; it leaves out " + strings.Join(all, ", ")
	}
	if len(left) > 0 {
		d.Fix = fmt.Sprintf("add bake: static under light: of %s, or an environment section with an ambientIntensity above 0 or a sky", strings.Join(left, ", "))
		d.Object = first
		d.Field, d.Line, d.Column = s.Locate(first, "light")
	}
	return d, true
}

// bakeSkyLights reports whether NSGo Game's lightmap baker takes light from env: its ambient light, and a sky of the kinds the baker samples, one color of which is not black.
func bakeSkyLights(env *scenemodel.Environment) bool {
	if !env.Present {
		return false
	}
	lit := func(c math3d.Vec3) bool { return c.X > 0 || c.Y > 0 || c.Z > 0 }
	if lit(env.Ambient.Color.Scale(env.Ambient.Intensity)) {
		return true
	}
	if env.Doc.Sky == nil {
		return false
	}
	switch env.SkyKind {
	case sceneformat.SkyColor:
		return lit(env.SkyColor)
	case sceneformat.SkyGradient, sceneformat.SkyHDR, sceneformat.SkyProcedural, sceneformat.SkyPhysical:
		return true
	}
	return false
}
