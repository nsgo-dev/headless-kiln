package mediatexdelight

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
)

// Texture array sheet layouts: how slices sit in the sliced sheet Unity (Texture Shape 2D Array, Columns and Rows) and Godot (Texture2DArray, slices/horizontal and slices/vertical) cut into array layers, row by row from the top left.
const (
	TexArrayLayoutColumns = "columns"
	TexArrayLayoutRows    = "rows"
	TexArrayLayoutGrid    = "grid"
)

// TexArrayLayouts lists the sheet layouts in the order -layout documents them.
var TexArrayLayouts = []string{TexArrayLayoutColumns, TexArrayLayoutRows, TexArrayLayoutGrid}

// TexArrayGrid returns the columns and rows of a sheet holding n slices in layout. Every cell is a slice, since both engines import each cell as a layer: grid picks the factor pair of n closest to square, with at least as many columns as rows.
func TexArrayGrid(layout string, n int) (cols, rows int, err error) {
	if n < 1 {
		return 0, 0, fmt.Errorf("texture array: need at least one layer")
	}
	switch layout {
	case TexArrayLayoutColumns:
		return n, 1, nil
	case TexArrayLayoutRows:
		return 1, n, nil
	case TexArrayLayoutGrid:
		rows = 1
		for r := 1; r*r <= n; r++ {
			if n%r == 0 {
				rows = r
			}
		}
		return n / rows, rows, nil
	}
	return 0, 0, fmt.Errorf("texture array: layout %q must be one of columns, rows, grid", layout)
}

// TexArrayChannels names the pixel layout of a decoded image that a sheet keeps bit for bit: gray8, gray16, rgb8, rgba8, rgb16 or rgba16. A paletted image counts as rgba8, the form PackTexArray stores it in.
func TexArrayChannels(img image.Image) (string, error) {
	switch img.(type) {
	case *image.Gray:
		return "gray8", nil
	case *image.Gray16:
		return "gray16", nil
	case *image.RGBA:
		return "rgb8", nil
	case *image.NRGBA, *image.Paletted:
		return "rgba8", nil
	case *image.RGBA64:
		return "rgb16", nil
	case *image.NRGBA64:
		return "rgba16", nil
	}
	return "", fmt.Errorf("texture array: unsupported image type %T", img)
}

// PackTexArray stacks equal-size layers of one channel layout into a cols x rows sheet without padding, layer i in cell (i%cols, i/cols), and copies their pixels unchanged.
func PackTexArray(layers []image.Image, cols, rows int) (image.Image, error) {
	if len(layers) == 0 || cols < 1 || rows < 1 || cols*rows != len(layers) {
		return nil, fmt.Errorf("texture array: %d layers do not fill a %dx%d sheet", len(layers), cols, rows)
	}
	size := layers[0].Bounds().Size()
	channels, err := TexArrayChannels(layers[0])
	if err != nil {
		return nil, err
	}
	for i, l := range layers {
		if s := l.Bounds().Size(); s != size {
			return nil, fmt.Errorf("texture array: layer %d is %dx%d, want %dx%d like layer 0", i, s.X, s.Y, size.X, size.Y)
		}
		c, err := TexArrayChannels(l)
		if err != nil {
			return nil, err
		}
		if c != channels {
			return nil, fmt.Errorf("texture array: layer %d is %s, want %s like layer 0", i, c, channels)
		}
	}
	rect := image.Rect(0, 0, size.X*cols, size.Y*rows)
	var sheet draw.Image
	switch channels {
	case "gray8":
		sheet = image.NewGray(rect)
	case "gray16":
		sheet = image.NewGray16(rect)
	case "rgb8":
		sheet = image.NewRGBA(rect)
	case "rgba8":
		sheet = image.NewNRGBA(rect)
	case "rgb16":
		sheet = image.NewRGBA64(rect)
	default:
		sheet = image.NewNRGBA64(rect)
	}
	for i, l := range layers {
		if p, ok := l.(*image.Paletted); ok {
			l = palettedNRGBA(p)
		}
		cell := image.Rect(0, 0, size.X, size.Y).Add(image.Pt(i%cols*size.X, i/cols*size.Y))
		copyPix(sheet, cell, l)
	}
	return sheet, nil
}

// TexArrayLayer returns slice i of a cols x rows sheet as an image of the sheet's own type.
func TexArrayLayer(sheet image.Image, cols, rows, i int) (image.Image, error) {
	b := sheet.Bounds()
	if cols < 1 || rows < 1 || i < 0 || i >= cols*rows || b.Dx()%cols != 0 || b.Dy()%rows != 0 {
		return nil, fmt.Errorf("texture array: no slice %d in a %dx%d sheet of %dx%d pixels", i, cols, rows, b.Dx(), b.Dy())
	}
	w, h := b.Dx()/cols, b.Dy()/rows
	cell := image.Rect(0, 0, w, h).Add(b.Min).Add(image.Pt(i%cols*w, i/cols*h))
	s, ok := sheet.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, fmt.Errorf("texture array: unsupported sheet type %T", sheet)
	}
	return s.SubImage(cell), nil
}

// palettedNRGBA expands a paletted image to non-premultiplied RGBA, exactly as its palette stores each color.
func palettedNRGBA(p *image.Paletted) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, p.Rect.Dx(), p.Rect.Dy()))
	for y := 0; y < p.Rect.Dy(); y++ {
		for x := 0; x < p.Rect.Dx(); x++ {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(p.At(p.Rect.Min.X+x, p.Rect.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}

// copyPix copies src's pixel rows into cell of dst; both have the same concrete type, which PackTexArray guarantees.
func copyPix(dst draw.Image, cell image.Rectangle, src image.Image) {
	dp, bpp := pixOf(dst)
	sp, _ := pixOf(src)
	sb := src.Bounds()
	n := cell.Dx() * bpp
	for y := 0; y < cell.Dy(); y++ {
		so := pixOffset(src, sb.Min.X, sb.Min.Y+y)
		do := pixOffset(dst, cell.Min.X, cell.Min.Y+y)
		copy(dp[do:do+n], sp[so:so+n])
	}
}

// pixOf returns the pixel buffer and bytes per pixel of one of the image types TexArrayChannels accepts.
func pixOf(img image.Image) ([]byte, int) {
	switch m := img.(type) {
	case *image.Gray:
		return m.Pix, 1
	case *image.Gray16:
		return m.Pix, 2
	case *image.RGBA:
		return m.Pix, 4
	case *image.NRGBA:
		return m.Pix, 4
	case *image.RGBA64:
		return m.Pix, 8
	case *image.NRGBA64:
		return m.Pix, 8
	}
	panic(fmt.Sprintf("texture array: unsupported image type %T", img))
}

// pixOffset is the index of pixel (x, y) in the buffer of one of the image types pixOf accepts.
func pixOffset(img image.Image, x, y int) int {
	switch m := img.(type) {
	case *image.Gray:
		return m.PixOffset(x, y)
	case *image.Gray16:
		return m.PixOffset(x, y)
	case *image.RGBA:
		return m.PixOffset(x, y)
	case *image.NRGBA:
		return m.PixOffset(x, y)
	case *image.RGBA64:
		return m.PixOffset(x, y)
	case *image.NRGBA64:
		return m.PixOffset(x, y)
	}
	panic(fmt.Sprintf("texture array: unsupported image type %T", img))
}

// TexArrayOpaque reports whether every layer is fully opaque.
func TexArrayOpaque(layers []image.Image) bool {
	return !slices.ContainsFunc(layers, func(l image.Image) bool {
		o, ok := l.(interface{ Opaque() bool })
		return !ok || !o.Opaque()
	})
}
