package spritesheet

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
)

// AsepriteOptions chooses what FromAseprite packs and how.
type AsepriteOptions struct {
	// Image is the sheet's path the atlas refers to, relative to the atlas.
	Image string
	// Name prefixes every frame's name.
	Name string
	// AllLayers draws every image and tilemap layer, hidden ones too; Layers, when set, draws only the layers named and those in the groups named; neither draws what Aseprite shows.
	AllLayers bool
	Layers    []string
	// SplitLayers packs each drawn layer's frames on their own, layer after layer, instead of one composite per frame.
	SplitLayers bool
	Trim, POT   bool
	// PivotX and PivotY are every frame's anchor as a fraction of the canvas from its top left.
	PivotX, PivotY float64
}

// FromAseprite flattens every frame of f as Aseprite draws it, or each drawn layer's frames with SplitLayers, and packs them with Layout into the atlas and non-premultiplied sheet it returns. Frames are named <Name>_<NNNN>, or <Name>_<layer>_<NNNN> split, and keep their durations; the file's tags become the atlas's Tags and clips (<tag>_<layer> split, looping when they repeat without end), its slices its Slices with a key per split layer's copy of a frame, and its layers its Layers.
func FromAseprite(f *aseprite.File, o AsepriteOptions) (*Atlas, *image.NRGBA, error) {
	if len(f.Frames) == 0 {
		return nil, nil, errors.New("aseprite: the file has no frames")
	}
	draw, err := AsepriteDrawn(f, o)
	if err != nil {
		return nil, nil, err
	}
	type pass struct {
		layer string
		draw  []bool
	}
	passes := []pass{{"", draw}}
	if o.SplitLayers {
		passes = nil
		for i, on := range draw {
			if on {
				only := make([]bool, len(draw))
				only[i] = true
				passes = append(passes, pass{f.Layers[i].Name, only})
			}
		}
	}
	if !slices.Contains(draw, true) {
		return nil, nil, errors.New("aseprite: no layer to draw; the file's layers are " + layerNames(f))
	}
	n := len(f.Frames)
	cw, ch := f.Width, f.Height
	total := len(passes) * n
	cols := int(math.Ceil(math.Sqrt(float64(total))))
	rows := (total + cols - 1) / cols
	grid := image.NewRGBA(image.Rect(0, 0, cols*cw, rows*ch))
	at := &Atlas{
		Version:      1,
		Image:        o.Image,
		CellWidth:    cw,
		CellHeight:   ch,
		Directions:   1,
		FramesPerDir: n,
		Trimmed:      o.Trim,
		PowerOfTwo:   o.POT,
	}
	if d := f.Frames[0].Duration; d > 0 && !slices.ContainsFunc(f.Frames, func(fr aseprite.Frame) bool { return fr.Duration != d }) {
		at.FPS = max(1, int(math.Round(1000/float64(d))))
	}
	sliceKeys := make([][]SliceKey, len(f.Slices))
	for pi, p := range passes {
		base := pi * n
		for fi := range f.Frames {
			img, err := f.Render(fi, p.draw)
			if err != nil {
				return nil, nil, err
			}
			i := base + fi
			x, y := (i%cols)*cw, (i/cols)*ch
			// The grid carries the non-premultiplied bytes unchanged: packing copies bytes and reads only alpha.
			for row := range ch {
				copy(grid.Pix[grid.PixOffset(x, y+row):], img.Pix[row*img.Stride:row*img.Stride+4*cw])
			}
			at.Frames = append(at.Frames, Frame{
				Name:      frameName(fi+1, o.Name, p.layer),
				Direction: DirectionName(0, 1),
				Frame:     fi + 1,
				X:         x,
				Y:         y,
				W:         cw,
				H:         ch,
				PivotX:    round4(o.PivotX),
				PivotY:    round4(o.PivotY),
				Duration:  f.Frames[fi].Duration,
				source:    -1,
			})
		}
		for _, t := range f.Tags {
			ti := TagInfo{Name: frameName(0, t.Name, p.layer), From: base + t.From, To: base + t.To, Direction: t.Dir.String(), Repeat: t.Repeat, Color: hexColor(t.UserData.Color), Data: t.UserData.Text}
			at.Tags = append(at.Tags, ti)
			at.Clips = append(at.Clips, ClipInfo{Name: ti.Name, Frames: ti.To - ti.From + 1, Loop: t.Repeat == 0})
		}
		for si, s := range f.Slices {
			for _, k := range s.Keys {
				sk := SliceKey{Frame: base + k.Frame, Bounds: rect4(k.Bounds)}
				if k.Center != nil {
					c := rect4(*k.Center)
					sk.Center = &c
				}
				if k.Pivot != nil {
					sk.Pivot = &[2]int{k.Pivot.X, k.Pivot.Y}
				}
				sliceKeys[si] = append(sliceKeys[si], sk)
			}
		}
	}
	for i := range at.Frames {
		for _, t := range at.Tags {
			if i >= t.From && i <= t.To {
				at.Frames[i].Clip = t.Name
				break
			}
		}
	}
	for si, s := range f.Slices {
		at.Slices = append(at.Slices, SliceInfo{Name: s.Name, Color: hexColor(s.UserData.Color), Data: s.UserData.Text, Keys: sliceKeys[si]})
	}
	parents := f.Parents()
	for i, l := range f.Layers {
		li := LayerInfo{Name: l.Name, Opacity: int(l.Opacity), BlendMode: l.BlendMode.String(), Color: hexColor(l.UserData.Color), Data: l.UserData.Text}
		if f.Flags&aseprite.FlagLayerOpacity == 0 {
			li.Opacity = 255
		}
		if p := parents[i]; p >= 0 {
			li.Group = f.Layers[p].Name
		}
		at.Layers = append(at.Layers, li)
	}
	sheet, _, _, _ := layoutSheets(grid, nil, nil, nil, at, o.Trim, o.POT)
	return at, &image.NRGBA{Pix: sheet.Pix, Stride: sheet.Stride, Rect: sheet.Rect}, nil
}

// AsepriteDrawn reports, for each of f's layers, whether FromAseprite draws it with o.
func AsepriteDrawn(f *aseprite.File, o AsepriteOptions) ([]bool, error) {
	switch {
	case len(o.Layers) > 0:
		parents := f.Parents()
		named := make([]bool, len(f.Layers))
		for _, name := range o.Layers {
			found := false
			for i, l := range f.Layers {
				if l.Name == name {
					named[i], found = true, true
				}
			}
			if !found {
				return nil, fmt.Errorf("aseprite: no layer is named %q; the file's layers are %s", name, layerNames(f))
			}
		}
		draw := make([]bool, len(f.Layers))
		for i := range f.Layers {
			for p := i; p >= 0 && !draw[i]; p = parents[p] {
				draw[i] = named[p]
			}
			draw[i] = draw[i] && f.Layers[i].Type != aseprite.LayerGroup
		}
		return draw, nil
	case o.AllLayers:
		draw := make([]bool, len(f.Layers))
		for i := range draw {
			draw[i] = f.Drawable(i)
		}
		return draw, nil
	}
	return f.VisibleLayers(), nil
}

func layerNames(f *aseprite.File) string {
	var names []string
	for _, l := range f.Layers {
		names = append(names, strconv.Quote(l.Name))
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func rect4(r image.Rectangle) [4]int { return [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()} }

func hexColor(c *color.NRGBA) string {
	if c == nil {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// parseHexColor reads #rrggbbaa or #rrggbb, nil for "" or anything else.
func parseHexColor(s string) *color.NRGBA {
	s, ok := strings.CutPrefix(s, "#")
	if !ok || len(s) != 6 && len(s) != 8 {
		return nil
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return nil
	}
	if len(s) == 6 {
		v = v<<8 | 0xff
	}
	return &color.NRGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}
}

// ToAseprite rebuilds the frames of atlas a from sheet as an RGBA Aseprite file of one layer: every frame is a cel of its untrimmed cell (a -mirror frame mirrored), trimmed to its opaque pixels and linked to an earlier frame with the same picture, showing for its duration, or 1/fps, or 100 ms. Tags are the atlas's own or one per run of a clip's frames, named as kiln sprite names them and played once unless the clip loops; slices are the atlas's own, its points as one-pixel slices pivoted on their pixel and its hitboxes as slices of their bounds. A sprite of at most 256 colours gets them as its palette.
func ToAseprite(a *Atlas, sheet *image.NRGBA) (*aseprite.File, error) {
	if len(a.Frames) == 0 {
		return nil, errors.New("aseprite: the atlas lists no frames")
	}
	if len(a.Frames) > 0xFFFF {
		return nil, fmt.Errorf("aseprite: %d frames, more than an Aseprite file holds", len(a.Frames))
	}
	cw, ch := a.CellWidth, a.CellHeight
	if cw <= 0 || ch <= 0 {
		for _, f := range a.Frames {
			cw, ch = max(cw, f.W), max(ch, f.H)
		}
	}
	if cw < 1 || ch < 1 || cw > 0xFFFF || ch > 0xFFFF {
		return nil, fmt.Errorf("aseprite: cell of %dx%d pixels", cw, ch)
	}
	layerName := "sprite"
	if len(a.Layers) == 1 {
		layerName = a.Layers[0].Name
	}
	out := &aseprite.File{
		Width: cw, Height: ch, Mode: aseprite.ModeRGBA, Flags: aseprite.FlagLayerOpacity,
		Layers: []aseprite.Layer{{Name: layerName, Flags: aseprite.LayerVisible | aseprite.LayerEditable, Opacity: 255}},
	}
	type celKey struct {
		r   image.Rectangle
		pix string
	}
	seen := map[celKey]int{}
	var palette []color.NRGBA
	colours := map[color.NRGBA]bool{}
	for i, f := range a.Frames {
		src := image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)
		if !src.In(sheet.Rect) {
			return nil, fmt.Errorf("aseprite: frame %q %v lies outside the %dx%d sheet", f.Name, src, sheet.Rect.Dx(), sheet.Rect.Dy())
		}
		cell := image.NewNRGBA(image.Rect(0, 0, cw, ch))
		off := image.Point{}
		if a.Trimmed && len(f.Trim) == 4 {
			off = image.Pt(f.Trim[0], f.Trim[1])
		}
		dst := src.Sub(src.Min).Add(off).Intersect(cell.Rect)
		for y := dst.Min.Y; y < dst.Max.Y; y++ {
			s := sheet.PixOffset(src.Min.X+dst.Min.X-off.X, src.Min.Y+y-off.Y)
			copy(cell.Pix[cell.PixOffset(dst.Min.X, y):cell.PixOffset(dst.Max.X, y)], sheet.Pix[s:])
		}
		if f.FlipX {
			for y := range ch {
				row := cell.Pix[y*cell.Stride : y*cell.Stride+4*cw]
				for l, r := 0, cw-1; l < r; l, r = l+1, r-1 {
					var t [4]byte
					copy(t[:], row[4*l:4*l+4])
					copy(row[4*l:4*l+4], row[4*r:4*r+4])
					copy(row[4*r:4*r+4], t[:])
				}
			}
		}
		fr := aseprite.Frame{Duration: frameDuration(a, f)}
		if t := AlphaTrimRect((*image.RGBA)(cell)); t != nil { // AlphaTrimRect reads only alpha, the same in either layout
			box := image.Rect(t[0], t[1], t[0]+t[2], t[1]+t[3])
			pix := make([]byte, 0, 4*box.Dx()*box.Dy())
			for y := box.Min.Y; y < box.Max.Y; y++ {
				row := cell.Pix[cell.PixOffset(box.Min.X, y):cell.PixOffset(box.Max.X, y)]
				pix = append(pix, row...)
				for p := 0; p < len(row); p += 4 {
					c := color.NRGBA{row[p], row[p+1], row[p+2], row[p+3]}
					if c.A > 0 && !colours[c] && len(colours) <= 256 {
						colours[c] = true
						palette = append(palette, c)
					}
				}
			}
			key := celKey{box, string(pix)}
			if first, ok := seen[key]; ok {
				fr.Cels = []aseprite.Cel{{Layer: 0, X: box.Min.X, Y: box.Min.Y, Opacity: 255, Link: first}}
			} else {
				seen[key] = i
				fr.Cels = []aseprite.Cel{{Layer: 0, X: box.Min.X, Y: box.Min.Y, Opacity: 255, Link: -1, W: box.Dx(), H: box.Dy(), Pix: pix}}
			}
		}
		out.Frames = append(out.Frames, fr)
	}
	if len(palette) <= 256 {
		out.Palette = palette
	}
	tags := a.Tags
	if len(tags) == 0 {
		tags = a.clipTags()
	}
	for _, t := range tags {
		dir, ok := aseprite.ParseDirection(t.Direction)
		if !ok {
			return nil, fmt.Errorf("aseprite: tag %q plays %q, want forward, reverse, pingpong or pingpong_reverse", t.Name, t.Direction)
		}
		if t.From < 0 || t.From > t.To || t.To >= len(a.Frames) {
			return nil, fmt.Errorf("aseprite: tag %q spans frames %d to %d of %d", t.Name, t.From, t.To, len(a.Frames))
		}
		out.Tags = append(out.Tags, aseprite.Tag{Name: t.Name, From: t.From, To: t.To, Dir: dir, Repeat: min(max(t.Repeat, 0), 0xFFFF), UserData: aseprite.UserData{Text: t.Data, Color: parseHexColor(t.Color)}})
	}
	for _, s := range append(slices.Clone(a.Slices), a.pointSlices()...) {
		as := aseprite.Slice{Name: s.Name, UserData: aseprite.UserData{Text: s.Data, Color: parseHexColor(s.Color)}}
		for _, k := range s.Keys {
			if k.Frame < 0 || k.Frame >= len(a.Frames) {
				return nil, fmt.Errorf("aseprite: slice %q has a key on frame %d of %d", s.Name, k.Frame, len(a.Frames))
			}
			b := k.Bounds
			ak := aseprite.SliceKey{Frame: k.Frame, Bounds: image.Rect(b[0], b[1], b[0]+max(b[2], 0), b[1]+max(b[3], 0))}
			if c := k.Center; c != nil {
				r := image.Rect(c[0], c[1], c[0]+max(c[2], 0), c[1]+max(c[3], 0))
				ak.Center = &r
			}
			if p := k.Pivot; p != nil {
				ak.Pivot = &image.Point{p[0], p[1]}
			}
			as.Keys = append(as.Keys, ak)
		}
		slices.SortStableFunc(as.Keys, func(x, y aseprite.SliceKey) int { return x.Frame - y.Frame })
		out.Slices = append(out.Slices, as)
	}
	return out, nil
}

// frameDuration is how long f shows in milliseconds: its own duration, else 1/fps of the atlas, else Aseprite's default of 100.
func frameDuration(a *Atlas, f Frame) int {
	switch {
	case f.Duration > 0:
		return min(f.Duration, 0xFFFF)
	case a.FPS > 0:
		return max(1, int(math.Round(1000/float64(a.FPS))))
	}
	return 100
}

// clipTags are the tags kiln sprite writes for an atlas's clips: one per run of frames of the same subject, clip and, on a sheet of several directions, direction, played once unless its clip loops.
func (a *Atlas) clipTags() []TagInfo {
	loops := map[string]bool{}
	for _, c := range a.Clips {
		loops[c.Name] = c.Loop
	}
	var tags []TagInfo
	for i, f := range a.Frames {
		if f.Clip == "" {
			continue
		}
		dir := ""
		if a.Directions > 1 {
			dir = f.Direction
		}
		name := frameName(0, f.Subject, f.Clip, dir)
		if n := len(tags); n > 0 && tags[n-1].Name == name && tags[n-1].To == i-1 {
			tags[n-1].To = i
			continue
		}
		t := TagInfo{Name: name, From: i, To: i, Direction: "forward"}
		if !loops[f.Clip] {
			t.Repeat = 1
		}
		tags = append(tags, t)
	}
	return tags
}

// pointSlices are an atlas's points as one-pixel slices pivoted on the pixel that holds them, and its hitboxes as slices of their bounds, keyed on every frame that has them and hidden on the first that does not.
func (a *Atlas) pointSlices() []SliceInfo {
	var out []SliceInfo
	add := func(name string, key func(f *Frame) (SliceKey, bool)) {
		s := SliceInfo{Name: name, Color: "#0000ffff"}
		open := false
		for i := range a.Frames {
			k, ok := key(&a.Frames[i])
			switch {
			case ok:
				k.Frame = i
				s.Keys = append(s.Keys, k)
				open = true
			case open:
				s.Keys = append(s.Keys, SliceKey{Frame: i})
				open = false
			}
		}
		if len(s.Keys) > 0 {
			out = append(out, s)
		}
	}
	for _, name := range a.Points {
		add(name, func(f *Frame) (SliceKey, bool) {
			p, ok := f.Points[name]
			x, y := int(math.Floor(p[0])), int(math.Floor(p[1]))
			return SliceKey{Bounds: [4]int{x, y, 1, 1}, Pivot: &[2]int{0, 0}}, ok
		})
	}
	for _, name := range a.Hitboxes {
		add(name, func(f *Frame) (SliceKey, bool) {
			b, ok := f.Boxes[name]
			x, y := int(math.Floor(b[0])), int(math.Floor(b[1]))
			return SliceKey{Bounds: [4]int{x, y, int(math.Ceil(b[0]+b[2])) - x, int(math.Ceil(b[1]+b[3])) - y}}, ok
		})
	}
	return out
}

// DecodeAtlas reads an atlas in Kiln's format or as a TexturePacker JSON Hash or Array (kiln sprite's, kiln spriteslice's, kiln aseprite import's or Aseprite's own export), keeping its frames in the file's order: a TexturePacker frame's rectangle, trim, pivot, duration and flipX, and meta's image, frame tags, slices and layers. Rotated frames are refused.
func DecodeAtlas(data []byte) (*Atlas, error) {
	var probe struct {
		Frames json.RawMessage `json:"frames"`
		Meta   json.RawMessage `json:"meta"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("atlas: %w", err)
	}
	frames := bytes.TrimSpace(probe.Frames)
	if len(frames) == 0 {
		return nil, errors.New("atlas: no frames")
	}
	if frames[0] == '[' && probe.Meta == nil {
		var a Atlas
		if err := json.Unmarshal(data, &a); err != nil {
			return nil, fmt.Errorf("atlas: %w", err)
		}
		return &a, nil
	}
	type rect struct{ X, Y, W, H int }
	type fxy struct{ X, Y float64 }
	type frect struct{ X, Y, W, H float64 }
	type tpFrame struct {
		Filename         string `json:"filename"`
		Frame            rect   `json:"frame"`
		Rotated          bool   `json:"rotated"`
		Trimmed          bool   `json:"trimmed"`
		SpriteSourceSize rect   `json:"spriteSourceSize"`
		SourceSize       struct {
			W, H int
		} `json:"sourceSize"`
		Pivot    *fxy `json:"pivot"`
		Duration int  `json:"duration"`
		FlipX    bool `json:"flipX"`
	}
	var list []tpFrame
	if frames[0] == '[' {
		if err := json.Unmarshal(frames, &list); err != nil {
			return nil, fmt.Errorf("atlas frames: %w", err)
		}
	} else {
		// A JSON Hash's frames are read in the file's order, which is the frames' order.
		dec := json.NewDecoder(bytes.NewReader(frames))
		if _, err := dec.Token(); err != nil {
			return nil, fmt.Errorf("atlas frames: %w", err)
		}
		for dec.More() {
			tok, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("atlas frames: %w", err)
			}
			var f tpFrame
			if err := dec.Decode(&f); err != nil {
				return nil, fmt.Errorf("atlas frame %v: %w", tok, err)
			}
			f.Filename, _ = tok.(string)
			list = append(list, f)
		}
	}
	var meta struct {
		Image string `json:"image"`
		Size  struct {
			W, H int
		} `json:"size"`
		FrameTags []struct {
			Name      string          `json:"name"`
			From      int             `json:"from"`
			To        int             `json:"to"`
			Direction string          `json:"direction"`
			Color     string          `json:"color"`
			Repeat    json.RawMessage `json:"repeat"`
			Data      string          `json:"data"`
		} `json:"frameTags"`
		Slices []struct {
			Name  string `json:"name"`
			Color string `json:"color"`
			Data  string `json:"data"`
			Keys  []struct {
				Frame  int    `json:"frame"`
				Bounds frect  `json:"bounds"`
				Center *frect `json:"center"`
				Pivot  *fxy   `json:"pivot"`
			} `json:"keys"`
		} `json:"slices"`
		Layers []LayerInfo `json:"layers"`
	}
	if probe.Meta != nil {
		if err := json.Unmarshal(probe.Meta, &meta); err != nil {
			return nil, fmt.Errorf("atlas meta: %w", err)
		}
	}
	a := &Atlas{Version: 1, Image: meta.Image, Width: meta.Size.W, Height: meta.Size.H, Directions: 1, FramesPerDir: len(list), Layers: meta.Layers}
	for i, f := range list {
		if f.Rotated {
			return nil, fmt.Errorf("atlas frame %q is rotated; pack the sheet without rotation", f.Filename)
		}
		fr := Frame{Name: f.Filename, Direction: DirectionName(0, 1), Frame: i + 1, X: f.Frame.X, Y: f.Frame.Y, W: f.Frame.W, H: f.Frame.H, Duration: f.Duration, FlipX: f.FlipX, source: -1}
		if f.Pivot != nil {
			fr.PivotX, fr.PivotY = f.Pivot.X, f.Pivot.Y
		}
		if f.Trimmed {
			a.Trimmed = true
			fr.Trim = []int{f.SpriteSourceSize.X, f.SpriteSourceSize.Y, f.SpriteSourceSize.W, f.SpriteSourceSize.H}
		}
		a.CellWidth, a.CellHeight = max(a.CellWidth, f.SourceSize.W, f.Frame.W), max(a.CellHeight, f.SourceSize.H, f.Frame.H)
		a.Frames = append(a.Frames, fr)
	}
	for _, t := range meta.FrameTags {
		ti := TagInfo{Name: t.Name, From: t.From, To: t.To, Direction: t.Direction, Color: t.Color, Data: t.Data}
		if ti.Direction == "" {
			ti.Direction = "forward"
		}
		if r := strings.Trim(string(t.Repeat), `"`); r != "" {
			n, err := strconv.Atoi(r)
			if err != nil {
				return nil, fmt.Errorf("atlas tag %q repeats %s times", t.Name, t.Repeat)
			}
			ti.Repeat = n
		}
		a.Tags = append(a.Tags, ti)
	}
	round := func(v float64) int { return int(math.Round(v)) }
	for _, s := range meta.Slices {
		si := SliceInfo{Name: s.Name, Color: s.Color, Data: s.Data}
		for _, k := range s.Keys {
			b := k.Bounds
			sk := SliceKey{Frame: k.Frame, Bounds: [4]int{round(b.X), round(b.Y), round(b.W), round(b.H)}}
			if c := k.Center; c != nil {
				sk.Center = &[4]int{round(c.X), round(c.Y), round(c.W), round(c.H)}
			}
			if p := k.Pivot; p != nil {
				sk.Pivot = &[2]int{round(p.X), round(p.Y)}
			}
			si.Keys = append(si.Keys, sk)
		}
		a.Slices = append(a.Slices, si)
	}
	return a, nil
}
