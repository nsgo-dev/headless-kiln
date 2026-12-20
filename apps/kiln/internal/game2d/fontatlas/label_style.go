package fontatlas

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/text"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultLabelColor is the text colour a label style gets when none is given.
const DefaultLabelColor = "#ffffff"

// LabelStyleReport describes a written NSGo Game label style and the font NSGo Game loaded with it.
type LabelStyleReport struct {
	File  string  `json:"file"`
	Font  string  `json:"font"`
	Size  float32 `json:"size"`
	Color string  `json:"color"`
	// LineHeight and Base are the line metrics NSGo Game read from the .fnt, which a label style has no fields for.
	LineHeight float32 `json:"lineHeight"`
	Base       float32 `json:"base"`
	// SampleText is laid out with the style's effects by NSGo Game's text.Font; SampleWidth is its measured width in points at the style's size.
	SampleText  string  `json:"sampleText"`
	SampleWidth float32 `json:"sampleWidth"`
}

// LabelStyleName is the label style name a .labelstyle.yaml path gives.
func LabelStyleName(path string) (string, bool) {
	base := filepath.Base(path)
	for _, ext := range []string{".labelstyle.yaml", ".labelstyle.yml"} {
		if name, ok := strings.CutSuffix(base, ext); ok && name != "" {
			return name, true
		}
	}
	return "", false
}

// LabelStyle is an NSGo Game label style drawing text in the atlas's font: its family, as the .fnt's face names it, at the size the atlas was baked at, so a label draws its glyphs one atlas pixel to a point, in color. NSGo Game v0.7.0's LabelStyle names a font family, not a font file, and has no line height or letter spacing (pkg/resource/label_style.go:13), so those stay in the .fnt the game loads beside it (https://github.com/nsgo-dev/nsgo-game/issues/4221).
func (a *Atlas) LabelStyle(name, color string) (*resource.LabelStyle, error) {
	s := &resource.LabelStyle{Header: resource.NewHeader(resource.KindLabelStyle), Name: name, Font: bmString(a.Family), Size: float32(math.Round(a.EmSize)), Color: color}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}

// WriteLabelStyle writes the atlas's label style to path, a <name>.labelstyle.yaml, after NSGo Game parses it back and loads the font from page, the atlas PNG, and fnt, its BMFont file: the font's face and size must be the style's, and sample is laid out with the style's effects. An empty sample lays out the atlas's first glyphs.
func WriteLabelStyle(path string, a *Atlas, page, fnt []byte, color, sample string) (LabelStyleReport, error) {
	var rep LabelStyleReport
	name, ok := LabelStyleName(path)
	if !ok {
		return rep, fmt.Errorf("label style file %q must be named <name>.labelstyle.yaml", path)
	}
	style, err := a.LabelStyle(name, color)
	if err != nil {
		return rep, err
	}
	data, err := resource.Encode(style)
	if err != nil {
		return rep, fmt.Errorf("encode label style: %w", err)
	}
	parsed, err := resource.ParseAs[*resource.LabelStyle](data)
	if err != nil {
		return rep, fmt.Errorf("NSGo Game rejects the label style: %w", err)
	}
	font, err := text.LoadBMFontImage(core.ImageSource{Data: page}, fnt)
	if err != nil {
		return rep, fmt.Errorf("NSGo Game cannot load the font: %w", err)
	}
	if font.Face != parsed.Font || font.Size != parsed.Size {
		return rep, fmt.Errorf("NSGo Game reads the font as %q at %g, but the label style names %q at %g", font.Face, font.Size, parsed.Font, parsed.Size)
	}
	if sample == "" {
		var b strings.Builder
		for _, g := range a.Glyphs {
			if g.Plane != nil && b.Len() < 24 {
				b.WriteRune(g.Unicode)
			}
		}
		sample = b.String()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return rep, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return rep, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return rep, err
	}
	size := font.Measure(sample, text.Options{Effects: parsed.Effects(), Scale: parsed.Size / font.Size})
	return LabelStyleReport{File: path, Font: parsed.Font, Size: parsed.Size, Color: parsed.Color, LineHeight: font.LineHeight, Base: font.Base, SampleText: sample, SampleWidth: float32(size.Width)}, nil
}
