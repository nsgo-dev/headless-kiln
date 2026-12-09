package scene

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// pathtraceListMax is how many object ids a path tracer diagnostic names before it counts the rest.
const pathtraceListMax = 5

// PathtraceDiagnostics warns about what -renderer pathtrace draws differently from the rasterizer in s as it stands (after visibility, -camera and -studio changes): NSGo Game's lightbake.RenderCamera shades every surface as Lambertian diffuse from baseColor scaled by 1 - metallic plus emission, so metallic, transmissive, clearcoat, anisotropic and alpha-masked or blended surfaces render wrong, depth of field is ignored, and area lights and lights with bake: off light nothing. allCameras checks every camera's depth of field instead of only the active camera's. Each finding is one warning naming the objects it affects, in Built order.
func PathtraceDiagnostics(s *Scene, allCameras bool) []diag.Diagnostic {
	if s == nil || s.Built == nil {
		return nil
	}
	b := s.Built
	type finding struct {
		field, message, fix string
		ids                 []string
		seen                map[string]bool
	}
	findings := []*finding{
		{field: "metallic", message: "metallic surfaces have no specular reflection under -renderer pathtrace and lose that share of their diffuse color, so a fully metallic surface renders black", fix: "use the raster renderer for metals, or lower metallic"},
		{field: "transmission", message: "transmission is not traced under -renderer pathtrace, so transmissive surfaces render as opaque diffuse", fix: "use the raster renderer for glass and other transmissive materials"},
		{field: "clearcoat", message: "clearcoat is not traced under -renderer pathtrace, so coated surfaces render without their coat", fix: "use the raster renderer for clearcoat materials"},
		{field: "anisotropy", message: "anisotropy is not traced under -renderer pathtrace, so anisotropic surfaces render as plain diffuse", fix: "use the raster renderer for anisotropic materials"},
		{field: "alpha", message: "alpha is ignored under -renderer pathtrace, so alpha-masked, alpha-blended and alpha-hashed surfaces render fully opaque", fix: "use the raster renderer for cutouts and transparent surfaces"},
		{field: "dof", message: "depth of field is not modeled under -renderer pathtrace, so the render stays sharp at every distance", fix: "use the raster renderer for depth of field, or remove the camera's dof"},
		{field: "light.kind", message: "area lights are not traced under -renderer pathtrace, so they light nothing", fix: "use the raster renderer, or replace each area light with a spot or point light, or an emissive surface"},
		{field: "light.bake", message: "lights with bake: off are left out of -renderer pathtrace, so they light nothing", fix: "remove bake: off, or use the raster renderer"},
	}
	const (
		fMetallic = iota
		fTransmission
		fClearcoat
		fAnisotropy
		fAlpha
		fDOF
		fAreaLight
		fBakeOff
	)
	add := func(i int, id string) {
		f := findings[i]
		if f.seen == nil {
			f.seen = map[string]bool{}
		}
		if f.seen[id] {
			return
		}
		f.seen[id] = true
		f.ids = append(f.ids, id)
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Material
			if m.Metallic > 0 {
				add(fMetallic, d.Object)
			}
			if m.Transmission > 0 {
				add(fTransmission, d.Object)
			}
			if m.Clearcoat > 0 {
				add(fClearcoat, d.Object)
			}
			if m.Anisotropy.Strength != 0 {
				add(fAnisotropy, d.Object)
			}
			if m.AlphaMode != render3d.AlphaOpaque || m.AlphaHash {
				add(fAlpha, d.Object)
			}
		}
	}
	active, _ := b.ActiveCameraObject()
	for _, c := range b.Cameras {
		if c == nil || c.Doc.DOF == nil || c.Doc.DOF.MaxBlur <= 0 {
			continue
		}
		if allCameras || c == active {
			add(fDOF, c.Object)
		}
	}
	for _, l := range b.Lights {
		if l == nil || l.Node == nil || !l.Node.EffectiveVisible() || !l.Node.EffectiveEnabled() {
			continue
		}
		switch {
		case l.Doc.Bake == "off":
			add(fBakeOff, lightName(l))
		case l.Doc.Kind == sceneformat.LightArea:
			add(fAreaLight, lightName(l))
		}
	}
	var ds []diag.Diagnostic
	for _, f := range findings {
		if len(f.ids) == 0 {
			continue
		}
		d := diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeUnrenderedField,
			Stage:    diag.StageRender,
			File:     s.Path,
			Field:    f.field,
			Message:  f.message + ": " + quoteIDs(f.ids),
			Fix:      f.fix,
		}
		if len(f.ids) == 1 {
			d.Object = f.ids[0]
		}
		ds = append(ds, d)
	}
	return ds
}

// lightName names l in a diagnostic: its object id, with the glTF node for a light imported from a model.
func lightName(l *scenemodel.Light) string {
	if l.ModelNode != "" {
		return l.Object + "/" + l.ModelNode
	}
	return l.Object
}

// quoteIDs quotes the first pathtraceListMax ids and counts the rest.
func quoteIDs(ids []string) string {
	n := min(len(ids), pathtraceListMax)
	q := make([]string, n)
	for i := range n {
		q[i] = fmt.Sprintf("%q", ids[i])
	}
	s := strings.Join(q, ", ")
	if rest := len(ids) - n; rest > 0 {
		s += fmt.Sprintf(" and %d more", rest)
	}
	return s
}
