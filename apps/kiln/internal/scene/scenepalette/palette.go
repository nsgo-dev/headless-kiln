package scenepalette

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"go.yaml.in/yaml/v3"
)

// Palette is a style's fixed set of sRGB colours, read from a .hex file.
type Palette struct {
	Path   string
	Colors [][3]uint8
}

// ParsePalette reads a .hex palette, one RRGGBB (or #RRGGBB) per line as Lospec and kiln sprite -palette write them; blank lines and lines starting with ; or // are skipped.
func ParsePalette(path string, raw []byte) (*Palette, error) {
	p := &Palette{Path: path}
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		c, err := sceneproctex.ParseHexColorRGB(line)
		if err != nil || len(strings.TrimPrefix(line, "#")) != 6 {
			return nil, fmt.Errorf("%s:%d: %q is not an RRGGBB colour", path, i+1, line)
		}
		p.Colors = append(p.Colors, [3]uint8{uint8(math.Round(c[0] * 255)), uint8(math.Round(c[1] * 255)), uint8(math.Round(c[2] * 255))})
	}
	if len(p.Colors) == 0 {
		return nil, fmt.Errorf("%s: the palette has no colours", path)
	}
	return p, nil
}

// Nearest returns the palette colour closest to c by the redmean-weighted sRGB distance, and whether c is that colour exactly.
func (p *Palette) Nearest(c [3]uint8) ([3]uint8, bool) {
	best, bestD := p.Colors[0], math.Inf(1)
	for _, q := range p.Colors {
		rm := (float64(c[0]) + float64(q[0])) / 2
		dr, dg, db := float64(c[0])-float64(q[0]), float64(c[1])-float64(q[1]), float64(c[2])-float64(q[2])
		d := (2+rm/256)*dr*dr + 4*dg*dg + (2+(255-rm)/256)*db*db
		if d < bestD {
			best, bestD = q, d
		}
	}
	return best, best == c
}

var hexColorValue = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// PaletteRef returns the path a Kiln YAML file's top-level palette key names, "" when it sets none.
func PaletteRef(raw []byte) string {
	var root yaml.Node
	if yaml.Unmarshal(raw, &root) != nil || len(root.Content) == 0 {
		return ""
	}
	top := root.Content[0]
	for k := 0; k+1 < len(top.Content); k += 2 {
		if top.Content[k].Value == "palette" && top.Content[k+1].Kind == yaml.ScalarNode {
			return top.Content[k+1].Value
		}
	}
	return ""
}

// LintPalette reports every colour the YAML file at path writes, any '#rgb' or '#rrggbb' string value, that is not a colour of p, as a palette-color error on its line whose fix names the nearest palette colour. Built-in preset colours are not written in the file and are not checked.
func LintPalette(path string, raw []byte, p *Palette) []diag.Diagnostic {
	var root yaml.Node
	if yaml.Unmarshal(raw, &root) != nil {
		return nil
	}
	var ds []diag.Diagnostic
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			if n.Tag == "!!str" && hexColorValue.MatchString(n.Value) {
				f, _ := sceneproctex.ParseHexColorRGB(n.Value)
				c := [3]uint8{uint8(math.Round(f[0] * 255)), uint8(math.Round(f[1] * 255)), uint8(math.Round(f[2] * 255))}
				if q, ok := p.Nearest(c); !ok {
					ds = append(ds, diag.Diagnostic{
						Severity: diag.Error,
						Code:     diag.CodePaletteColor,
						Stage:    diag.StageLint,
						File:     path,
						Line:     n.Line,
						Column:   n.Column,
						Message:  fmt.Sprintf("colour %s is not in the palette %s", n.Value, p.Path),
						Fix:      fmt.Sprintf("use '#%02x%02x%02x', the palette's nearest colour, or add the colour to the palette", q[0], q[1], q[2]),
					})
				}
			}
			return
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&root)
	return ds
}
