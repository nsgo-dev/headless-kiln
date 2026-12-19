// Package oratest writes small OpenRaster .ora archives for tests with archive/zip: the stored mimetype first, stack.xml, a PNG per layer and mergedimage.png.
package oratest

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"strconv"
	"strings"
)

// Node is a layer, or a stack when Stack is set.
type Node struct {
	Name  string
	Stack bool
	// Children run top to bottom, as stack.xml lists them.
	Children []Node
	X, Y     int
	// Opacity is written when it is not 1; zero means 1.
	Opacity float64
	Hidden  bool
	// Op is the composite-op attribute, left out when empty.
	Op    string
	Image image.Image
}

// Encode writes a w x h archive whose top-level stack holds root, top to bottom, and mergedimage.png when merged is set.
func Encode(w, h int, root []Node, merged image.Image) ([]byte, error) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	mt, err := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	if err != nil {
		return nil, err
	}
	mt.Write([]byte("image/openraster"))
	var x strings.Builder
	fmt.Fprintf(&x, "<?xml version='1.0' encoding='UTF-8'?>\n<image version=\"0.0.3\" w=\"%d\" h=\"%d\">\n<stack>\n", w, h)
	n := 0
	var pngs []struct {
		name string
		img  image.Image
	}
	var write func(nodes []Node)
	write = func(nodes []Node) {
		for _, nd := range nodes {
			attrs := fmt.Sprintf(" name=%s", quote(nd.Name))
			if nd.X != 0 || nd.Y != 0 {
				attrs += fmt.Sprintf(" x=\"%d\" y=\"%d\"", nd.X, nd.Y)
			}
			if nd.Opacity != 0 && nd.Opacity != 1 {
				attrs += " opacity=\"" + strconv.FormatFloat(nd.Opacity, 'f', -1, 64) + "\""
			}
			if nd.Hidden {
				attrs += " visibility=\"hidden\""
			} else {
				attrs += " visibility=\"visible\""
			}
			if nd.Op != "" {
				attrs += " composite-op=" + quote(nd.Op)
			}
			if nd.Stack {
				fmt.Fprintf(&x, "<stack%s>\n", attrs)
				write(nd.Children)
				x.WriteString("</stack>\n")
				continue
			}
			src := fmt.Sprintf("data/layer%03d.png", n)
			n++
			pngs = append(pngs, struct {
				name string
				img  image.Image
			}{src, nd.Image})
			fmt.Fprintf(&x, "<layer%s src=%s/>\n", attrs, quote(src))
		}
	}
	write(root)
	x.WriteString("</stack>\n</image>\n")
	sx, err := zw.Create("stack.xml")
	if err != nil {
		return nil, err
	}
	sx.Write([]byte(x.String()))
	if merged != nil {
		pngs = append(pngs, struct {
			name string
			img  image.Image
		}{"mergedimage.png", merged})
	}
	for _, p := range pngs {
		fw, err := zw.Create(p.name)
		if err != nil {
			return nil, err
		}
		if err := png.Encode(fw, p.img); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func quote(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return "\"" + b.String() + "\""
}
