package geonodes

import (
	"fmt"
	"slices"
	"strings"
)

// Nodes describes the node types word names: every type with its sockets when it is "", those whose name or sockets hold word, or the one it is the name of with its settings and choices. found is false when there is none.
func Nodes(word string) (text string, found bool) {
	var b strings.Builder
	if t := typeIndex()[plain(word)]; word != "" && t != nil && t.runs {
		t.describe(&b)
		return b.String(), true
	}
	for _, t := range byLabel() {
		if word == "" {
			if b.Len() > 0 {
				b.WriteString(", ")
			}
			b.WriteString(t.Label)
			continue
		}
		if !strings.Contains(plain(t.Label), plain(word)) && !strings.Contains(plain(t.ID), plain(word)) {
			continue
		}
		fmt.Fprintf(&b, "%s: %s -> %s\n", t.Label, strings.Join(socketNames(t.In), ", "), strings.Join(socketNames(t.Out), ", "))
	}
	if word == "" {
		b.WriteByte('\n')
	}
	return b.String(), b.Len() > 0
}

// byLabel lists the node types kiln evaluates by label.
func byLabel() []*nodeType {
	var out []*nodeType
	for _, t := range sortedTypes() {
		if t.runs {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b *nodeType) int { return strings.Compare(a.Label, b.Label) })
	return out
}

func socketNames(ss []socketSpec) []string {
	var out []string
	for _, s := range ss {
		if !slices.Contains(out, s.Name) {
			out = append(out, s.Name)
		}
	}
	return out
}

func (t *nodeType) describe(b *strings.Builder) {
	fmt.Fprintf(b, "%s\n", t.Label)
	for _, p := range t.Props {
		fmt.Fprintf(b, "  %s: ", p.Name)
		if names := p.names(); len(names) > 0 {
			if p.Type == "flags" {
				b.WriteString("any of ")
			}
			b.WriteString(strings.Join(names, ", "))
		} else {
			b.WriteString(strings.ToLower(p.Type))
		}
		fmt.Fprintf(b, " (default %v)\n", p.Default)
	}
	for _, l := range itemLists[t.ID] {
		what := "{name: type}"
		if l.typed != "" {
			what = "[name, ...]"
		}
		if t.ID == "GeometryNodeIndexSwitch" {
			what = "how many choices"
		}
		fmt.Fprintf(b, "  %s: %s, %s\n", l.key, what, l.doc)
	}
	if z, ok := zoneOf[t.ID]; ok {
		fmt.Fprintf(b, "  zone: <name of its %s node, which lists the items>\n", catalogue()[z.out].Label)
	}
	if k := named[t.ID]; k != "" {
		fmt.Fprintf(b, "  %s: <value>\n", k)
	}
	switch t.ID {
	case "GeometryNodeGroup":
		b.WriteString("  group: <name from groups>\n")
	case "NodeReroute":
		b.WriteString("  socket: <type>\n")
	case "ShaderNodeValToRGB":
		b.WriteString("  ramp: {stops: [[<position 0 to 1>, <color>], ...]}\n")
	case "ShaderNodeFloatCurve":
		b.WriteString("  curves: [[x, y], ...]\n")
	case "ShaderNodeVectorCurve", "ShaderNodeRGBCurve":
		fmt.Fprintf(b, "  curves: {%s: [[x, y], ...]}\n", strings.Join(curveNames[t.ID], ", "))
	}
	list := func(head string, ss []socketSpec) {
		if len(ss) == 0 {
			return
		}
		fmt.Fprintf(b, "  %s:\n", head)
		for _, s := range ss {
			if s.Never {
				continue
			}
			fmt.Fprintf(b, "    %s", s.Name)
			if s.ID != s.Name {
				fmt.Fprintf(b, " (or %s)", s.ID)
			}
			fmt.Fprintf(b, ": %s", kindName(typeOf(s.Type)))
			if len(s.Menu) > 0 {
				var names []string
				for _, m := range s.Menu {
					names = append(names, fmt.Sprint(m[0]))
				}
				fmt.Fprintf(b, " of %s", strings.Join(names, ", "))
			}
			if s.Multi {
				b.WriteString(", any number")
			}
			if s.Default != nil {
				fmt.Fprintf(b, " = %v", s.Default)
			}
			if i, ok := t.implicit[s.ID]; ok && implicitName(i) != "" {
				fmt.Fprintf(b, ", reads the %s by itself", strings.ReplaceAll(implicitName(i), "_", " "))
			}
			b.WriteString(when(s.When))
			b.WriteByte('\n')
		}
	}
	list("in", t.In)
	list("out", t.Out)
}

// when says which settings a socket is there with.
func when(any []map[string][]any) string {
	if len(any) != 1 || len(any[0]) == 0 {
		return ""
	}
	var names []string
	for name := range any[0] {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []string
	for _, name := range names {
		var vals []string
		for _, v := range any[0][name] {
			vals = append(vals, fmt.Sprint(v))
		}
		out = append(out, name+" "+strings.Join(vals, " or "))
	}
	return ", with " + strings.Join(out, " and ")
}
