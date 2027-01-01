// Package sceneglass finds the glass of a sculpt document and fills in what its author left unsaid about it.
package sceneglass

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Complete is doc with what an author leaves unsaid about glass, or doc itself without any. A material whose name says glass and which sets no key that says it looks otherwise transmits light; one a primitive names need not be declared. A primitive's own color becomes a glass of that color, which is in it and not on it. named are the materials that are glass by their name alone, in the file's words, when other things are beside them: [Opaque] takes that back. Glass beside other materials gets a separate group, so that it is a closed solid and not a pane let into the others' skin: each run of ungrouped glass primitives with the cuts that follow it.
func Complete(doc *scenesculpt.SculptDoc) (done *scenesculpt.SculptDoc, named []string) {
	d := *doc
	d.Materials = slices.Clone(doc.Materials)
	d.Primitives = slices.Clone(doc.Primitives)
	d.Groups = slices.Clone(doc.Groups)
	at := map[string]int{}
	glass := func(m *scenesculpt.SculptMaterial) bool { return m.Transmission != nil && *m.Transmission > 0 }
	add := func(m scenesculpt.SculptMaterial) {
		if kind, ok := glassvolume.Named(m.Name); ok && m.Transmission == nil && bareMaterial(&m) {
			m.Transmission, m.IOR, m.Roughness = new(1.0), cmp.Or(m.IOR, &kind.IOR), cmp.Or(m.Roughness, &kind.Roughness)
		}
		if glass(&m) && strings.TrimSpace(m.Color) == "" {
			m.Color = glassvolume.Clear
		}
		at[strings.TrimSpace(m.Name)] = len(d.Materials)
		d.Materials = append(d.Materials, m)
	}
	d.Materials = d.Materials[:0]
	any := false
	byName := map[string]bool{}
	for _, m := range doc.Materials {
		add(m)
		byName[strings.TrimSpace(m.Name)] = m.Transmission == nil && m.IOR == nil && m.ColorDepth == nil && glass(&d.Materials[len(d.Materials)-1])
		any = any || glass(&d.Materials[len(d.Materials)-1])
	}
	of := make([]int, len(d.Primitives))
	others := false
	for i := range d.Primitives {
		p := &d.Primitives[i]
		of[i] = -1
		name := strings.TrimSpace(p.Material)
		if _, ok := at[name]; !ok && name != "" {
			if _, ok := glassvolume.Named(name); ok {
				add(scenesculpt.SculptMaterial{Name: name})
				any, byName[name] = true, true
			}
		}
		if m, ok := at[name]; ok && glass(&d.Materials[m]) {
			of[i] = m
			if byName[name] && !slices.Contains(named, name) {
				named = append(named, name)
			}
			color := strings.ToLower(strings.TrimSpace(p.Color))
			if color != "" && !paints(p) {
				own := name + "_" + strings.TrimPrefix(color, "#")
				if _, ok := at[own]; !ok {
					m := d.Materials[m]
					m.Name, m.Color = own, color
					add(m)
				}
				p.Material, p.Color, of[i] = own, "", at[own]
			}
		} else if adds(p) {
			others = true
		}
	}
	if !any {
		return doc, nil
	}
	if !others {
		return &d, nil
	}
	run, last := "", -1
	for i := range d.Primitives {
		p := &d.Primitives[i]
		switch {
		case strings.TrimSpace(p.Group) != "" || paints(p):
		case adds(p) && of[i] < 0:
			run = ""
		case adds(p):
			if run == "" || of[i] != last {
				run, last = freeGroup(d.Groups, d.Materials[of[i]].Name), of[i]
				d.Groups = append(d.Groups, scenesculpt.SculptGroup{Name: run, Surface: "separate"})
			}
			p.Group = run
		case run != "" && opOf(p) == "subtract":
			p.Group = run
		}
	}
	return &d, named
}

// Opaque is doc with the materials names names, which are no glass for all their names say.
func Opaque(doc *scenesculpt.SculptDoc, names []string) *scenesculpt.SculptDoc {
	d := *doc
	d.Materials = slices.Clone(doc.Materials)
	for _, name := range names {
		if i := slices.IndexFunc(d.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == name }); i >= 0 {
			d.Materials[i].Transmission = new(0.0)
		} else {
			d.Materials = append(d.Materials, scenesculpt.SculptMaterial{Name: name, Color: glassvolume.Clear, Transmission: new(0.0)})
		}
	}
	return &d
}

// bareMaterial reports whether m says nothing of its look but its color, roughness and how it bends light.
func bareMaterial(m *scenesculpt.SculptMaterial) bool {
	return m.Metallic == nil && m.AODarken == nil && m.CurvatureRoughness == nil && m.Surface == "" && m.SurfaceScale == nil && m.SurfaceRelief == nil && m.Variation == nil && len(m.Coats) == 0 && m.Fur == nil &&
		m.Alpha == nil && !m.DoubleSided && !m.Unlit && m.Emissive == "" && m.EmissiveStrength == nil && m.Clearcoat == nil && m.ClearcoatRoughness == nil && m.Sheen == nil && m.Subsurface == nil && m.Gradient == nil && m.Glow == nil
}

func opOf(p *scenesculpt.SculptPrimitive) string { return strings.ToLower(strings.TrimSpace(p.Op)) }

func paints(p *scenesculpt.SculptPrimitive) bool { return opOf(p) == "paint" }

// adds reports whether p adds to the sculpt's solid.
func adds(p *scenesculpt.SculptPrimitive) bool { return opOf(p) == "" || opOf(p) == "union" }

func freeGroup(groups []scenesculpt.SculptGroup, name string) string {
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			try += "-" + strconv.Itoa(n)
		}
		if !slices.ContainsFunc(groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == try }) {
			return try
		}
	}
}
