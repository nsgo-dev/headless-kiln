package formspec

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"go.yaml.in/yaml/v3"
)

// AngleUnits warns, with radians-expected on the value's line, about each angle of the authoring file data that is in radians and looks written in degrees: a rot with a component of more than a full turn, and in a sculpt or CAD file, an angle or startAngle that is a whole multiple of 5 from 15 up. format is sculpt, cad or assembly. A file that is not YAML has none.
func AngleUnits(file string, data []byte, format string) []diag.Diagnostic {
	var root yaml.Node
	if yaml.Unmarshal(data, &root) != nil {
		return nil
	}
	var ds []diag.Diagnostic
	warn := func(n *yaml.Node, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRadiansExpected, Stage: diag.StageLint, File: file, Line: n.Line, Column: n.Column, Message: msg, Fix: fix})
	}
	var walk func(n *yaml.Node, angles bool)
	walk = func(n *yaml.Node, angles bool) {
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				switch k.Value {
				case "rot":
					if deg, rad, ok := degrees(v); ok {
						fix := "write rot: " + rad + ", the same in radians"
						if format == "cad" {
							fix = "write rotDeg: " + deg
						}
						warn(k, "rot: "+deg+" is more than a full turn; rot is in radians", fix)
					}
				case "angle", "startAngle":
					if a, err := strconv.ParseFloat(v.Value, 64); angles && v.Kind == yaml.ScalarNode && err == nil && math.Abs(a) >= 15 && math.Mod(a, 5) == 0 {
						warn(k, fmt.Sprintf("%s: %s is %.1f turns; %s is in radians", k.Value, v.Value, math.Abs(a)/(2*math.Pi), k.Value), "write "+k.Value+"Deg: "+v.Value)
					}
				}
				walk(v, angles && !degreeKeys[k.Value])
			}
			return
		}
		for _, c := range n.Content {
			walk(c, angles)
		}
	}
	walk(&root, format != "assembly")
	return ds
}

// degreeKeys are the keys of a sculpt or CAD file under which an angle is in degrees: textures and modifier steps.
var degreeKeys = map[string]bool{"bake": true, "detail": true, "graph": true, "layers": true, "material": true, "materials": true, "modifiers": true, "texture": true, "textures": true}

// degrees reads the rotation n, a list of three numbers, and returns it as written and converted from degrees to radians when one of them is more than a full turn in radians; ok is false for any other.
func degrees(n *yaml.Node) (deg, rad string, ok bool) {
	if n.Kind != yaml.SequenceNode || len(n.Content) != 3 {
		return "", "", false
	}
	var in, out []string
	for _, e := range n.Content {
		v, err := strconv.ParseFloat(e.Value, 64)
		if err != nil {
			return "", "", false
		}
		ok = ok || math.Abs(v) > 2*math.Pi+1e-3
		in = append(in, e.Value)
		out = append(out, strconv.FormatFloat(math.Round(v*math.Pi/180*1e4)/1e4, 'f', -1, 64))
	}
	return "[" + strings.Join(in, ", ") + "]", "[" + strings.Join(out, ", ") + "]", ok
}
