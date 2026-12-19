// Package layersprite turns a layered Photoshop .psd or OpenRaster .ora document (Krita, GIMP, MyPaint) into trimmed sprites placed on its canvas, as Unity's 2D PSD Importer, Spine's PhotoshopToSpine and Godot's PSD importers do, for kiln psd, kiln texatlas and kiln rig2d.
package layersprite

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ora"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/psd"
)

// Node is a layer or a group of the document, whichever format it came from.
type Node struct {
	Name   string
	Group  bool
	Hidden bool
	// Opacity is 0 to 255.
	Opacity uint8
	// Blend names the blend mode in lower snake case, such as normal, multiply or pass_through.
	Blend string
	// Image holds a layer's pixels, non-premultiplied, in canvas coordinates; nil for a group or an empty layer.
	Image *image.NRGBA
	// Children of a group run bottom to top.
	Children []*Node
	// Skip says why the layer's pixels are not imported, such as an adjustment layer's.
	Skip string
	// Notes are what the reader could not apply to the layer, such as its effects.
	Notes []string
}

// Document is a layered image.
type Document struct {
	// Format is psd or ora.
	Format        string
	Width, Height int
	// Depth and ColorMode are a .psd file's bits per channel and colour mode.
	Depth     int
	ColorMode string
	// Layers run bottom to top.
	Layers []*Node
	// Composite is the flattened image saved with the document, nil when it has none.
	Composite *image.NRGBA
	Warnings  []string
}

// Supported reports whether path names a document ReadFile reads, by its extension.
func Supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".psd", ".ora":
		return true
	}
	return false
}

// ReadFile reads a .psd or .ora document.
func ReadFile(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc *Document
	switch strings.ToLower(filepath.Ext(path)) {
	case ".psd":
		f, err := psd.Decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		doc = FromPSD(f)
	case ".ora":
		f, err := ora.Decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		doc = FromORA(f)
	default:
		return nil, fmt.Errorf("%s: not a .psd or .ora file", path)
	}
	return doc, nil
}

// FromPSD builds the group tree from a .psd file's flat records, which run bottom to top with a divider below each group's layers and the group's own record above them.
func FromPSD(f *psd.File) *Document {
	doc := &Document{Format: "psd", Width: f.Width, Height: f.Height, Depth: f.Depth, ColorMode: f.ColorMode.String(), Composite: f.Composite, Warnings: append([]string(nil), f.Warnings...)}
	stack := [][]*Node{nil}
	top := func() *[]*Node { return &stack[len(stack)-1] }
	for _, l := range f.Layers {
		switch l.Section {
		case psd.SectionDivider:
			stack = append(stack, nil)
		case psd.SectionOpen, psd.SectionClosed:
			var children []*Node
			if len(stack) > 1 {
				children = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			} else {
				doc.Warnings = append(doc.Warnings, fmt.Sprintf("group %q has no end marker below it; read as an empty group", l.Name))
			}
			*top() = append(*top(), &Node{Name: l.Name, Group: true, Hidden: l.Hidden, Opacity: l.Opacity, Blend: psd.BlendName(l.BlendKey), Children: children})
		default:
			n := &Node{Name: l.Name, Hidden: l.Hidden, Opacity: uint8((int(l.Opacity)*int(l.FillOpacity) + 127) / 255), Blend: psd.BlendName(l.BlendKey), Image: l.Image}
			switch l.Kind {
			case psd.KindAdjustment:
				n.Skip = "adjustment or fill layer"
			case psd.KindSmartObject:
				n.Notes = append(n.Notes, "smart object: its embedded document is not read; imported the pixels Photoshop rendered for it")
			case psd.KindText:
				n.Notes = append(n.Notes, "text layer: imported the pixels Photoshop rendered for it")
			}
			if l.Effects {
				n.Notes = append(n.Notes, "layer effects are not applied")
			}
			if l.Mask {
				n.Notes = append(n.Notes, "its layer mask is not applied")
			}
			if l.Clipping {
				n.Notes = append(n.Notes, "its clipping mask is not applied")
			}
			*top() = append(*top(), n)
		}
	}
	for len(stack) > 1 {
		open := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		*top() = append(*top(), open...)
		doc.Warnings = append(doc.Warnings, "a group's end marker has no group record above it; its layers are read ungrouped")
	}
	doc.Layers = stack[0]
	return doc
}

// FromORA builds the tree from an .ora file's stacks, turning their top-to-bottom order around.
func FromORA(f *ora.File) *Document {
	doc := &Document{Format: "ora", Width: f.Width, Height: f.Height, Composite: f.Merged, Warnings: append([]string(nil), f.Warnings...)}
	doc.Layers = oraNodes(f.Root.Children)
	return doc
}

func oraNodes(in []ora.Node) []*Node {
	out := make([]*Node, 0, len(in))
	for i := len(in) - 1; i >= 0; i-- {
		o := in[i]
		n := &Node{Name: o.Name, Group: o.Stack, Hidden: o.Hidden, Opacity: uint8(math.Round(o.Opacity * 255)), Blend: oraBlend(o.CompositeOp), Image: o.Image}
		if o.Stack {
			n.Children = oraNodes(o.Children)
		}
		out = append(out, n)
	}
	return out
}

// oraBlend names an OpenRaster compositing operator as BlendName names Photoshop's: svg:src-over is normal, svg:color-dodge color_dodge.
func oraBlend(op string) string {
	op = strings.TrimPrefix(op, "svg:")
	if op == "src-over" || op == "" {
		return "normal"
	}
	return strings.ReplaceAll(op, "-", "_")
}
