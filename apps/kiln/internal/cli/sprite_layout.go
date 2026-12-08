package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// pixelArtOpts are the parsed -pixel-art flags of kiln sprite.
type pixelArtOpts struct {
	oversample int
	filter     string
	colors     int          // -palette N, else 0
	palette    []color.RGBA // -palette file, else nil
	dither     bool
	outline    *color.RGBA
}

// parsePixelArt checks the -pixel-art flags: nil without -pixel-art, when the options that need it must not be set.
func parsePixelArt(fs *flag.FlagSet, on bool, oversample int, filter, paletteArg string, dither bool, outlineArg string) (*pixelArtOpts, error) {
	if !on {
		var need []string
		fs.Visit(func(f *flag.Flag) {
			if slices.Contains([]string{"oversample", "filter", "palette", "dither", "outline"}, f.Name) {
				need = append(need, "-"+f.Name)
			}
		})
		if len(need) > 0 {
			return nil, usagef("%s needs -pixel-art", strings.Join(need, ", "))
		}
		return nil, nil
	}
	if oversample < 1 || oversample > 8 {
		return nil, usagef("-oversample must be between 1 and 8, got %d", oversample)
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter != "area" && filter != "nearest" {
		return nil, usagef("-filter must be area or nearest, got %q", filter)
	}
	pa := &pixelArtOpts{oversample: oversample, filter: filter, dither: dither}
	if p := strings.TrimSpace(paletteArg); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			if n < 2 || n > media.MaxPalette {
				return nil, usagef("-palette must be a colour count from 2 to %d or a .hex or .png file, got %d", media.MaxPalette, n)
			}
			pa.colors = n
		} else {
			pal, err := media.ReadPalette(p)
			if err != nil {
				return nil, usagef("-palette: %v", err)
			}
			pa.palette = pal
		}
	}
	if dither && pa.colors == 0 && pa.palette == nil {
		return nil, usagef("-dither needs -palette, the colours it dithers between")
	}
	if outlineArg != "" {
		c, err := parseNamedHexColor("-outline", outlineArg)
		if err != nil {
			return nil, err
		}
		pa.outline = &c
	}
	return pa, nil
}

// apply runs the pixel-art passes after the cells were shrunk and given hard alpha: the palette (one for the whole sheet, so every direction and frame share it), then the outline of each cell. It returns what the atlas records.
func (pa *pixelArtOpts) apply(grid *image.RGBA, cell size) *spritePixelArt {
	rec := &spritePixelArt{Oversample: pa.oversample, Filter: pa.filter, Dither: pa.dither}
	pal := pa.palette
	if pa.colors > 0 {
		pal = media.MedianCut(grid, pa.colors)
	}
	if len(pal) > 0 {
		media.Quantize(grid, pal, pa.dither)
		for _, c := range pal {
			rec.Palette = append(rec.Palette, media.HexColor(c))
		}
	}
	if pa.outline != nil {
		for y := 0; y < grid.Rect.Dy(); y += cell.H {
			for x := 0; x < grid.Rect.Dx(); x += cell.W {
				media.Outline(grid, image.Rect(x, y, x+cell.W, y+cell.H), *pa.outline)
			}
		}
		rec.Outline = media.HexColor(*pa.outline)
	}
	return rec
}

// layoutSprites lays the cells of grid, whose frames atlas lists at their grid places, out on the sheet it returns, and sets each frame's place and trim and the sheet's size in atlas. Without trim the sheet is the grid and trim is each cell's opaque bounding box; with it each frame is cropped to that box (a 1x1 pixel for an empty frame) and the frames are packed in order into rows as wide as the grid. pot rounds the sheet's sides up to powers of two.
func layoutSprites(grid *image.RGBA, atlas *spriteAtlas, trim, pot bool) *image.RGBA {
	type placed struct{ src, dst image.Rectangle }
	parts := make([]placed, len(atlas.Frames))
	rowW := grid.Rect.Dx()
	if pot {
		rowW = nextPow2(rowW)
	}
	x, y, rowH, usedW := 0, 0, 0, 0
	for i := range atlas.Frames {
		f := &atlas.Frames[i]
		cell := image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)
		f.Trim = alphaTrimRect(grid.SubImage(cell).(*image.RGBA))
		if !trim {
			parts[i] = placed{cell, cell}
			continue
		}
		box := image.Rect(0, 0, 1, 1)
		if f.Trim != nil {
			box = image.Rect(f.Trim[0], f.Trim[1], f.Trim[0]+f.Trim[2], f.Trim[1]+f.Trim[3])
		}
		f.Trim = []int{box.Min.X, box.Min.Y, box.Dx(), box.Dy()}
		if x > 0 && x+box.Dx() > rowW {
			x, y, rowH = 0, y+rowH, 0
		}
		dst := image.Rect(x, y, x+box.Dx(), y+box.Dy())
		parts[i] = placed{box.Add(cell.Min), dst}
		f.X, f.Y, f.W, f.H = dst.Min.X, dst.Min.Y, dst.Dx(), dst.Dy()
		x += box.Dx()
		rowH = max(rowH, box.Dy())
		usedW = max(usedW, x)
	}
	w, h := grid.Rect.Dx(), grid.Rect.Dy()
	if trim {
		w, h = max(usedW, 1), max(y+rowH, 1)
	}
	if pot {
		w, h = nextPow2(w), nextPow2(h)
	}
	atlas.Width, atlas.Height = w, h
	if !trim && !pot {
		return grid
	}
	sheet := image.NewRGBA(image.Rect(0, 0, w, h))
	for _, p := range parts {
		for row := 0; row < p.src.Dy(); row++ {
			s := grid.PixOffset(p.src.Min.X, p.src.Min.Y+row)
			d := sheet.PixOffset(p.dst.Min.X, p.dst.Min.Y+row)
			copy(sheet.Pix[d:d+4*p.src.Dx()], grid.Pix[s:s+4*p.src.Dx()])
		}
	}
	return sheet
}

// nextPow2 returns the smallest power of two at least n (1 for n <= 1).
func nextPow2(n int) int {
	p := 1
	for p < n {
		p *= 2
	}
	return p
}

// texturePackerAtlas writes atlas as TexturePacker's JSON Hash, the frames in the atlas's order: frame is the packed rectangle, spriteSourceSize its place in the cell (sourceSize) when trimmed, and pivot the ground anchor as a fraction of the cell. An animated sheet also gets each frame's duration and one Aseprite frame tag per direction in meta.frameTags, which NSGo Game's sprite.LoadAtlas turns into animations.
func texturePackerAtlas(a *spriteAtlas) ([]byte, error) {
	type xy struct {
		X int `json:"x"`
		Y int `json:"y"`
	}
	type rect struct {
		X int `json:"x"`
		Y int `json:"y"`
		W int `json:"w"`
		H int `json:"h"`
	}
	type wh struct {
		W int `json:"w"`
		H int `json:"h"`
	}
	type pivot struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	type frame struct {
		Frame            rect  `json:"frame"`
		Rotated          bool  `json:"rotated"`
		Trimmed          bool  `json:"trimmed"`
		SpriteSourceSize rect  `json:"spriteSourceSize"`
		SourceSize       wh    `json:"sourceSize"`
		Pivot            pivot `json:"pivot"`
		Duration         int   `json:"duration,omitempty"`
	}
	type tag struct {
		Name      string `json:"name"`
		From      int    `json:"from"`
		To        int    `json:"to"`
		Direction string `json:"direction"`
	}
	type meta struct {
		App       string `json:"app"`
		Version   string `json:"version"`
		Image     string `json:"image"`
		Format    string `json:"format"`
		Size      wh     `json:"size"`
		Scale     string `json:"scale"`
		FrameTags []tag  `json:"frameTags,omitempty"`
	}
	duration := 0
	if a.FPS > 0 && a.FramesPerDir > 1 {
		duration = int(math.Round(1000 / float64(a.FPS)))
	}
	var buf bytes.Buffer
	buf.WriteString("{\n  \"frames\": {")
	var tags []tag
	for i, f := range a.Frames {
		tf := frame{
			Frame:            rect{f.X, f.Y, f.W, f.H},
			SpriteSourceSize: rect{0, 0, a.CellWidth, a.CellHeight},
			SourceSize:       wh{a.CellWidth, a.CellHeight},
			Pivot:            pivot{f.PivotX, f.PivotY},
			Duration:         duration,
		}
		if a.Trimmed {
			tf.Trimmed = true
			tf.SpriteSourceSize = rect{f.Trim[0], f.Trim[1], f.Trim[2], f.Trim[3]}
		}
		name, _ := json.Marshal(f.Name)
		body, err := json.Marshal(tf)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString("\n    ")
		buf.Write(name)
		buf.WriteString(": ")
		buf.Write(body)
		if duration > 0 && (len(tags) == 0 || tags[len(tags)-1].Name != f.Direction) {
			tags = append(tags, tag{Name: f.Direction, From: i, Direction: "forward"})
		}
		if len(tags) > 0 {
			tags[len(tags)-1].To = i
		}
	}
	buf.WriteString("\n  },\n  \"meta\": ")
	m, err := json.MarshalIndent(meta{App: "kiln", Version: "1", Image: a.Image, Format: "RGBA8888", Size: wh{a.Width, a.Height}, Scale: "1", FrameTags: tags}, "  ", "  ")
	if err != nil {
		return nil, err
	}
	buf.Write(m)
	buf.WriteString("\n}")
	return buf.Bytes(), nil
}
