// Package ora reads OpenRaster .ora files, as Krita, MyPaint and GIMP write them, with the standard library only: a zip archive whose stack.xml lists the layers, each a PNG placed at an offset with an opacity, visibility and compositing operator, inside nested stacks that act as groups.
package ora

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
)

// Limits on what a file may make Decode allocate.
const (
	// MaxSide is the longest side, in pixels, of the canvas and of any layer.
	MaxSide = 30000
	// MaxPixels caps the pixels of every layer and the merged image together.
	MaxPixels = 1 << 27
	// maxXML is the largest stack.xml Decode reads.
	maxXML = 16 << 20
	// maxDepth is the deepest nesting of stacks Decode follows.
	maxDepth = 64
)

// Node is a layer or a stack.
type Node struct {
	Name string
	// Stack says the node is a group; its Children run top to bottom, as stack.xml lists them.
	Stack    bool
	Children []Node
	// Src is a layer's PNG inside the archive; X and Y its offset on the canvas.
	Src  string
	X, Y int
	// Opacity is 0 to 1.
	Opacity float64
	Hidden  bool
	// CompositeOp is the compositing operator, such as "svg:src-over" (the default) or "svg:multiply".
	CompositeOp string
	// Image holds a layer's pixels, non-premultiplied, with Bounds at (X, Y); nil for a stack or a layer without pixels.
	Image *image.NRGBA
}

// File is a decoded document.
type File struct {
	Width, Height int
	// Root is the image's top-level stack.
	Root Node
	// Merged is mergedimage.png, the flattened document, when the archive has one.
	Merged *image.NRGBA
	// Warnings name what Decode read past, such as an unreadable merged image.
	Warnings []string
}

func formatErr(format string, args ...any) error {
	return fmt.Errorf("ora: "+format, args...)
}

type xmlImage struct {
	W     string   `xml:"w,attr"`
	H     string   `xml:"h,attr"`
	Stack xmlStack `xml:"stack"`
}

type xmlStack struct {
	Name        string    `xml:"name,attr"`
	X           string    `xml:"x,attr"`
	Y           string    `xml:"y,attr"`
	Opacity     string    `xml:"opacity,attr"`
	Visibility  string    `xml:"visibility,attr"`
	CompositeOp string    `xml:"composite-op,attr"`
	Items       []xmlItem `xml:",any"`
}

// xmlItem is a child of a stack: a layer, a nested stack or something else, which Decode ignores.
type xmlItem struct {
	XMLName xml.Name
	xmlStack
	Src string `xml:"src,attr"`
}

type decoder struct {
	files  map[string]*zip.File
	pixels int
}

// Decode parses an .ora archive.
func Decode(data []byte) (*File, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, formatErr("not an OpenRaster archive: %v", err)
	}
	d := &decoder{files: map[string]*zip.File{}}
	for _, f := range zr.File {
		d.files[path.Clean(f.Name)] = f
	}
	if mt, ok := d.files["mimetype"]; ok {
		b, err := d.read(mt, 64)
		if err == nil && strings.TrimSpace(string(b)) != "image/openraster" {
			return nil, formatErr("mimetype is %q, not image/openraster", strings.TrimSpace(string(b)))
		}
	}
	sx, ok := d.files["stack.xml"]
	if !ok {
		return nil, formatErr("the archive has no stack.xml")
	}
	raw, err := d.read(sx, maxXML)
	if err != nil {
		return nil, formatErr("stack.xml: %v", err)
	}
	var doc xmlImage
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, formatErr("stack.xml: %v", err)
	}
	w, werr := strconv.Atoi(strings.TrimSpace(doc.W))
	h, herr := strconv.Atoi(strings.TrimSpace(doc.H))
	if werr != nil || herr != nil || w < 1 || h < 1 || w > MaxSide || h > MaxSide {
		return nil, formatErr("image size %qx%q is outside 1 to %d pixels a side", doc.W, doc.H, MaxSide)
	}
	f := &File{Width: w, Height: h}
	root, err := d.stack(doc.Stack, 0, 0, 0)
	if err != nil {
		return nil, err
	}
	f.Root = root
	if m, ok := d.files["mergedimage.png"]; ok {
		img, err := d.png(m, 0, 0)
		if err != nil {
			f.Warnings = append(f.Warnings, "mergedimage.png is unreadable: "+err.Error())
		} else {
			f.Merged = img
		}
	}
	return f, nil
}

// read returns a file's bytes, refusing more than limit.
func (d *decoder) read(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s is larger than %d bytes", f.Name, limit)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", f.Name, limit)
	}
	return b, nil
}

// attrs reads the attributes a layer and a stack share.
func attrs(s xmlStack, n *Node) error {
	n.Name = s.Name
	n.Opacity = 1
	if v := strings.TrimSpace(s.Opacity); v != "" {
		o, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(o) {
			return formatErr("%q: opacity %q is not a number", s.Name, s.Opacity)
		}
		n.Opacity = min(1, max(0, o))
	}
	n.Hidden = strings.TrimSpace(s.Visibility) == "hidden"
	n.CompositeOp = strings.TrimSpace(s.CompositeOp)
	if n.CompositeOp == "" {
		n.CompositeOp = "svg:src-over"
	}
	for _, c := range []struct {
		v   string
		dst *int
	}{{s.X, &n.X}, {s.Y, &n.Y}} {
		if c.v == "" {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(c.v), 64)
		if err != nil || math.IsNaN(v) || math.Abs(v) > 1<<24 {
			return formatErr("%q: offset %q is not a pixel position", s.Name, c.v)
		}
		*c.dst = int(math.Round(v))
	}
	return nil
}

func (d *decoder) stack(s xmlStack, ox, oy, depth int) (Node, error) {
	if depth > maxDepth {
		return Node{}, formatErr("stacks nest deeper than %d", maxDepth)
	}
	n := Node{Stack: true}
	if err := attrs(s, &n); err != nil {
		return n, err
	}
	// A stack's own offset moves its children.
	ox, oy = ox+n.X, oy+n.Y
	for _, it := range s.Items {
		switch it.XMLName.Local {
		case "stack":
			c, err := d.stack(it.xmlStack, ox, oy, depth+1)
			if err != nil {
				return n, err
			}
			n.Children = append(n.Children, c)
		case "layer":
			var c Node
			if err := attrs(it.xmlStack, &c); err != nil {
				return n, err
			}
			c.X += ox
			c.Y += oy
			c.Src = it.Src
			if it.Src != "" {
				zf, ok := d.files[path.Clean(it.Src)]
				if !ok {
					return n, formatErr("layer %q: the archive has no %s", c.Name, it.Src)
				}
				img, err := d.png(zf, c.X, c.Y)
				if err != nil {
					return n, formatErr("layer %q: %v", c.Name, err)
				}
				c.Image = img
			}
			n.Children = append(n.Children, c)
		}
	}
	return n, nil
}

// png decodes an archive PNG placed at (x, y), checking its size before decoding.
func (d *decoder) png(f *zip.File, x, y int) (*image.NRGBA, error) {
	const limit = 1 << 30
	data, err := d.read(f, limit)
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width > MaxSide || cfg.Height > MaxSide {
		return nil, fmt.Errorf("%s is %dx%d, over %d pixels a side", f.Name, cfg.Width, cfg.Height, MaxSide)
	}
	n := cfg.Width * cfg.Height
	if n > MaxPixels-d.pixels {
		return nil, fmt.Errorf("the layers hold more than %d pixels", MaxPixels)
	}
	d.pixels += n
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return toNRGBA(img, x, y), nil
}

// toNRGBA returns img's pixels non-premultiplied with their top left at (x, y).
func toNRGBA(img image.Image, x, y int) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(x, y, x+b.Dx(), y+b.Dy()))
	for py := range b.Dy() {
		for px := range b.Dx() {
			var c color.NRGBA
			switch m := img.(type) {
			case *image.NRGBA:
				o := m.PixOffset(b.Min.X+px, b.Min.Y+py)
				c = color.NRGBA{m.Pix[o], m.Pix[o+1], m.Pix[o+2], m.Pix[o+3]}
			case *image.NRGBA64:
				v := m.NRGBA64At(b.Min.X+px, b.Min.Y+py)
				c = color.NRGBA{to8(v.R), to8(v.G), to8(v.B), to8(v.A)}
			default:
				c = color.NRGBAModel.Convert(img.At(b.Min.X+px, b.Min.Y+py)).(color.NRGBA)
			}
			o := out.PixOffset(x+px, y+py)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = c.R, c.G, c.B, c.A
		}
	}
	return out
}

func to8(v uint16) uint8 { return uint8((uint32(v)*255 + 32767) / 65535) }
