package scenetemple

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// pathtraceListMax is how many object ids a path tracer diagnostic names before it counts the rest.
const pathtraceListMax = 5

// PathtraceDiagnostics reports authored effects outside the path tracer's supported material and focus ranges.
func PathtraceDiagnostics(s *sceneclothedit1.Scene, allCameras bool) []diag.Diagnostic {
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
		{field: "anisotropy", message: "anisotropy requires an opaque PBR surface", fix: "use a lit opaque PBR material"},
		{field: "dof", message: "the focus plane is on or behind the near clip plane", fix: "move the focus plane beyond the near clip plane"},
	}
	const (
		fAnisotropy = iota
		fDOF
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
			p := &d.Parts[pi]
			if m := p.Material; m.Anisotropy.Strength != 0 && (m.Unlit || m.Shader != nil || m.Transmission > 0 || m.Shading == scenemodel.MaterialToon) {
				add(fAnisotropy, d.Object)
			}
		}
	}
	active, _ := b.ActiveCameraObject()
	for _, c := range b.Cameras {
		if c == nil || c.Doc.DOF == nil || c.Doc.DOF.MaxBlur <= 0 {
			continue
		}
		if dof, ok := c.DepthOfField(c.SceneCamera(1), 1); ok && dof.FocusDistance <= dof.Near && (allCameras || c == active) {
			add(fDOF, c.Object)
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
