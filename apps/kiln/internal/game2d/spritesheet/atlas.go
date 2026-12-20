package spritesheet

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
)

// Atlas formats: Kiln's own JSON, which lists every frame with its direction, clip and subject, and TexturePacker's JSON Hash with Aseprite frame tags and slices, which NSGo Game's sprite.LoadAtlas and most engines read.
const (
	FormatKiln          = "kiln"
	FormatTexturePacker = "texturepacker"
)

// Frame is one frame of the atlas in Kiln's format.
type Frame struct {
	Name string `json:"name"`
	// Subject is the -subjects entry the frame shows, "" for a sprite of one subject.
	Subject string `json:"subject,omitempty"`
	// Clip is the name of the -anim clip the frame belongs to, "" for one unnamed clip or a static sprite.
	Clip      string  `json:"clip,omitempty"`
	Direction string  `json:"direction"`
	DirIndex  int     `json:"dirIndex"`
	AngleDeg  float64 `json:"angleDeg"`
	Frame     int     `json:"frame"`
	X         int     `json:"x"`
	Y         int     `json:"y"`
	W         int     `json:"w"`
	H         int     `json:"h"`
	PivotX    float64 `json:"pivotX"`
	PivotY    float64 `json:"pivotY"`
	Trim      []int   `json:"trim,omitempty"`
	// FlipX says the frame was not rendered: it draws the pixels of the frame Source mirrored left to right (-mirror), as NSGo Game's sprite.Frame.FlipX does. Like that frame's, its other fields are Source's and describe the stored, unmirrored picture: its pivot, points and boxes, which a mirrored draw carries across.
	FlipX  bool   `json:"flipX,omitempty"`
	Source string `json:"source,omitempty"`
	// Points are the -points projected into the frame, [x, y] in pixels of the untrimmed cell from its top left.
	Points map[string][2]float64 `json:"points,omitempty"`
	// Boxes are the -hitboxes, [x, y, w, h] in pixels of the untrimmed cell.
	Boxes map[string][4]float64 `json:"boxes,omitempty"`
	// Phase and Invulnerable are what kiln framedata -sprite wrote: startup, active or recovery, and whether the frame is in an invulnerability window.
	Phase        string `json:"phase,omitempty"`
	Invulnerable bool   `json:"invulnerable,omitempty"`
	// Duration is how long the frame shows in milliseconds when it has a time of its own, as an Aseprite frame has; 0 plays it for 1/fps.
	Duration int `json:"duration,omitempty"`

	// source is the index of the frame a FlipX frame draws, -1 for a rendered frame.
	source int
	// tag is the animation the frame belongs to, "" for a frame of a static sprite.
	tag string
	// loop is whether that animation loops.
	loop bool
}

// MaskChannels is the channel layout of the -mask-map sheet, recorded in the atlas JSON as maskChannels: R is the metallic pass, G the roughness pass, B the material id (the index + 1 of the material among those of its scene file, 0 where nothing is drawn, 255 from index 254 up) and A the beauty sheet's alpha.
var MaskChannels = Channels{R: "metallic", G: "roughness", B: "material-id", A: "alpha"}

// Channels names what each channel of a companion sheet holds.
type Channels struct {
	R string `json:"r"`
	G string `json:"g"`
	B string `json:"b"`
	A string `json:"a"`
}

// Atlas is the atlas JSON in Kiln's format. MotionRange is the offset, as a fraction of the cell, at the edge of the motion atlas's encoding (motionvec.Encode).
type Atlas struct {
	Version       int       `json:"version"`
	Image         string    `json:"image"`
	NormalAtlas   string    `json:"normalAtlas,omitempty"`
	DepthAtlas    string    `json:"depthAtlas,omitempty"`
	EmissionAtlas string    `json:"emissionAtlas,omitempty"`
	MaskAtlas     string    `json:"maskAtlas,omitempty"`
	MaskChannels  *Channels `json:"maskChannels,omitempty"`
	MotionAtlas   string    `json:"motionAtlas,omitempty"`
	MotionRange   float64   `json:"motionRange,omitempty"`
	Width         int       `json:"width"`
	Height        int       `json:"height"`
	CellWidth     int       `json:"cellWidth"`
	CellHeight    int       `json:"cellHeight"`
	Directions    int       `json:"directions"`
	FramesPerDir  int       `json:"framesPerDir"`
	FPS           int       `json:"fps,omitempty"`
	Loop          bool      `json:"loop,omitempty"`
	Ortho         bool      `json:"ortho"`
	Elevation     float64   `json:"elevation"`
	// Trimmed says each frame was cropped to its opaque pixels and packed: x, y, w and h are the packed rectangle and trim its place [x, y, w, h] in the cellWidth x cellHeight cell; without it every frame is a whole cell of the grid.
	Trimmed bool `json:"trimmed,omitempty"`
	// PowerOfTwo says width and height were rounded up to powers of two (-pot).
	PowerOfTwo bool      `json:"pot,omitempty"`
	PixelArt   *PixelArt `json:"pixelArt,omitempty"`
	// Fit records the -fit framing: each subject at one scale for all its directions and frames, with its ground anchor (each frame's pivot) at the same pixel of every cell.
	Fit *FitInfo `json:"fit,omitempty"`
	// Mirror says the directions on the right of the front were not rendered but mirror those on its left (-mirror): their frames have flipX.
	Mirror bool `json:"mirror,omitempty"`
	// Clips are the -anim clips, in the order their frames are listed; empty for a static sprite.
	Clips []ClipInfo `json:"clips,omitempty"`
	// Subjects are the -subjects, in the order their frames are listed; empty for a sprite of one subject.
	Subjects []SubjectInfo `json:"subjects,omitempty"`
	// Points and Hitboxes name the -points and -hitboxes in the order given.
	Points   []string      `json:"points,omitempty"`
	Hitboxes []string      `json:"hitboxes,omitempty"`
	Impostor *ImpostorInfo `json:"impostor,omitempty"`
	// Tags, Slices and Layers carry an Aseprite file's frame tags, slices and layers as drawn (kiln aseprite import): Tags replace the tags clips make, and Slices join those points make.
	Tags   []TagInfo   `json:"tags,omitempty"`
	Slices []SliceInfo `json:"slices,omitempty"`
	Layers []LayerInfo `json:"layers,omitempty"`
	Renderer
	Frames []Frame `json:"frames"`
}

// TagInfo is an Aseprite frame tag over the atlas's frames From to To, numbered from 0: its direction (forward, reverse, pingpong or pingpong_reverse), how many times it plays (0 when unspecified, which loops), and its colour (#rrggbbaa) and user data text.
type TagInfo struct {
	Name      string `json:"name"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	Direction string `json:"direction"`
	Repeat    int    `json:"repeat,omitempty"`
	Color     string `json:"color,omitempty"`
	Data      string `json:"data,omitempty"`
}

// SliceInfo is an Aseprite slice: a named rectangle in the untrimmed cell that each key sets from its frame on.
type SliceInfo struct {
	Name  string     `json:"name"`
	Color string     `json:"color,omitempty"`
	Data  string     `json:"data,omitempty"`
	Keys  []SliceKey `json:"keys"`
}

// SliceKey is a slice from Frame on: Bounds [x, y, w, h] in pixels of the untrimmed cell (0 by 0 hides it), and its 9-slice Center [x, y, w, h] and Pivot [x, y], relative to the bounds, when it has them.
type SliceKey struct {
	Frame  int     `json:"frame"`
	Bounds [4]int  `json:"bounds"`
	Center *[4]int `json:"center,omitempty"`
	Pivot  *[2]int `json:"pivot,omitempty"`
}

// LayerInfo is an Aseprite layer as the file drew it: the group it is in, its opacity (0-255) and blend mode named as Aseprite's JSON export names them, and its colour and user data text.
type LayerInfo struct {
	Name      string `json:"name"`
	Group     string `json:"group,omitempty"`
	Opacity   int    `json:"opacity"`
	BlendMode string `json:"blendMode"`
	Color     string `json:"color,omitempty"`
	Data      string `json:"data,omitempty"`
}

// Renderer is what rendered the sheet: Device is cpu (NSGo's software GPU, pixels bit-exact per GOARCH) or gpu (the hardware renderer, whose pixels depend on the GPU and driver), DeviceBackend and DeviceAdapter the GPU's API and name. A pipeline that caches or diffs sheets compares them before the pixels.
type Renderer struct {
	Device        string `json:"device,omitempty"`
	DeviceBackend string `json:"deviceBackend,omitempty"`
	DeviceAdapter string `json:"deviceAdapter,omitempty"`
	GOARCH        string `json:"goarch,omitempty"`
}

// ClipInfo is one -anim clip in the atlas.
type ClipInfo struct {
	Name   string `json:"name,omitempty"`
	Frames int    `json:"frames"`
	Loop   bool   `json:"loop,omitempty"`
	// FrameData is what kiln framedata -sprite wrote for the clip.
	FrameData *ClipFrameData `json:"frameData,omitempty"`
}

// ClipFrameData is a clip's frame data counted in the atlas's frames, numbered from 1 as Frame.Frame is: the startup, active and recovery frame counts and the active and invulnerable windows as [first, last] frames.
type ClipFrameData struct {
	Startup      int      `json:"startup"`
	Active       int      `json:"active"`
	Recovery     int      `json:"recovery"`
	Windows      [][2]int `json:"activeWindows"`
	Invulnerable [][2]int `json:"invulnerable"`
}

// SubjectInfo is one -subjects entry in the atlas, with the scale -fit drew it at.
type SubjectInfo struct {
	ID             string  `json:"id"`
	PixelsPerMetre float64 `json:"pixelsPerMetre,omitempty"`
}

// FitInfo is the -fit framing in the atlas: the margin in pixels kept clear around the subject in every cell, and the scale, in pixels of a cell per metre, shared by every frame (0 when each subject has its own, which Subjects lists).
type FitInfo struct {
	Margin         int     `json:"margin"`
	PixelsPerMetre float64 `json:"pixelsPerMetre,omitempty"`
}

// Rendered reports whether f has pixels of its own on the sheet, rather than mirroring another frame's.
func (f *Frame) Rendered() bool { return !f.FlipX }

// Layout lays the cells of grid, whose rendered frames a lists at their grid places, out on the sheet it returns, and sets each frame's place and trim and the sheet's size in a. Without trim the sheet is the grid and trim is each cell's opaque bounding box; with it each frame is cropped to that box (a 1x1 pixel for an empty frame) and the frames are packed in order into rows as wide as the grid. pot rounds the sheet's sides up to powers of two. A mirrored frame takes the place and trim of the frame it mirrors.
func Layout(grid *image.RGBA, a *Atlas, trim, pot bool) *image.RGBA {
	sheet, _ := layoutSheets(grid, a, trim, pot)
	return sheet
}

// layoutSheets runs Layout on grid and packs the companion grids (normal, depth, emission, mask, motion; nil ones stay nil) using the exact same packed rectangles and sheet dimensions, in their order.
func layoutSheets(grid *image.RGBA, a *Atlas, trim, pot bool, companions ...*image.RGBA) (sheet *image.RGBA, packed []*image.RGBA) {
	type placed struct{ src, dst image.Rectangle }
	parts := make([]placed, 0, len(a.Frames))
	rowW := grid.Rect.Dx()
	if pot {
		rowW = NextPow2(rowW)
	}
	x, y, rowH, usedW := 0, 0, 0, 0
	for i := range a.Frames {
		f := &a.Frames[i]
		if !f.Rendered() {
			continue
		}
		cell := image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)
		f.Trim = AlphaTrimRect(grid.SubImage(cell).(*image.RGBA))
		if !trim {
			parts = append(parts, placed{cell, cell})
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
		parts = append(parts, placed{box.Add(cell.Min), dst})
		f.X, f.Y, f.W, f.H = dst.Min.X, dst.Min.Y, dst.Dx(), dst.Dy()
		x += box.Dx()
		rowH = max(rowH, box.Dy())
		usedW = max(usedW, x)
	}
	for i := range a.Frames {
		if f := &a.Frames[i]; !f.Rendered() {
			src := a.Frames[f.source]
			f.X, f.Y, f.W, f.H, f.Trim = src.X, src.Y, src.W, src.H, src.Trim
		}
	}
	w, h := grid.Rect.Dx(), grid.Rect.Dy()
	if trim {
		w, h = max(usedW, 1), max(y+rowH, 1)
	}
	if pot {
		w, h = NextPow2(w), NextPow2(h)
	}
	a.Width, a.Height = w, h
	if !trim && !pot {
		return grid, companions
	}
	pack := func(src *image.RGBA) *image.RGBA {
		if src == nil {
			return nil
		}
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for _, p := range parts {
			for row := 0; row < p.src.Dy(); row++ {
				s := src.PixOffset(p.src.Min.X, p.src.Min.Y+row)
				d := out.PixOffset(p.dst.Min.X, p.dst.Min.Y+row)
				copy(out.Pix[d:d+4*p.src.Dx()], src.Pix[s:s+4*p.src.Dx()])
			}
		}
		return out
	}
	packed = make([]*image.RGBA, len(companions))
	for i, c := range companions {
		packed[i] = pack(c)
	}
	return pack(grid), packed
}

// NextPow2 returns the smallest power of two at least n (1 for n <= 1).
func NextPow2(n int) int {
	p := 1
	for p < n {
		p *= 2
	}
	return p
}

// AlphaTrimRect returns the bounding box [x, y, w, h] of img's pixels with any alpha, relative to img's top left, or nil when every pixel is transparent.
func AlphaTrimRect(img *image.RGBA) []int {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := range h {
		row := y * img.Stride
		for x := range w {
			if img.Pix[row+x*4+3] > 0 {
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil
	}
	return []int{minX, minY, maxX - minX + 1, maxY - minY + 1}
}

// Encode returns a's JSON in format.
func Encode(a *Atlas, format string) ([]byte, error) {
	if format == FormatTexturePacker {
		return texturePacker(a)
	}
	return json.MarshalIndent(a, "", "  ")
}

// texturePacker writes a as TexturePacker's JSON Hash, the frames in the atlas's order: frame is the packed rectangle, spriteSourceSize its place in the cell (sourceSize) when trimmed, pivot the ground anchor as a fraction of the cell, shapes the -hitboxes as rectangles in -hitboxes order, and flipX marks a -mirror frame, whose other fields describe the stored picture, which sprite.LoadAtlas mirrors with the frame. An animated sheet also gets each frame's duration and one Aseprite frame tag per clip and direction in meta.frameTags, which NSGo Game's sprite.LoadAtlas turns into animations, playing once unless the clip loops. Each -points entry is an Aseprite slice in meta.slices with a key on every frame, whose bounds plus pivot is the point, which sprite.LoadAtlas turns into the frame's named point; a frame without the point gets a key without a pivot, which ends the one before. A frame with a Duration of its own lists it, and an atlas with Tags, Slices and Layers (kiln aseprite import) writes them as Aseprite's JSON export does: its Tags in place of the clips' tags, its Slices after the points' and its Layers in meta.layers.
func texturePacker(a *Atlas) ([]byte, error) {
	type xy struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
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
	type frame struct {
		Frame            rect   `json:"frame"`
		Rotated          bool   `json:"rotated"`
		Trimmed          bool   `json:"trimmed"`
		SpriteSourceSize rect   `json:"spriteSourceSize"`
		SourceSize       wh     `json:"sourceSize"`
		Pivot            xy     `json:"pivot"`
		Duration         int    `json:"duration,omitempty"`
		FlipX            bool   `json:"flipX,omitempty"`
		Shapes           [][]xy `json:"shapes,omitempty"`
	}
	type tag struct {
		Name      string `json:"name"`
		From      int    `json:"from"`
		To        int    `json:"to"`
		Direction string `json:"direction"`
		Color     string `json:"color,omitempty"`
		Repeat    string `json:"repeat,omitempty"`
		Data      string `json:"data,omitempty"`
	}
	type fbounds struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
		W float64 `json:"w"`
		H float64 `json:"h"`
	}
	type key struct {
		Frame  int      `json:"frame"`
		Bounds fbounds  `json:"bounds"`
		Center *fbounds `json:"center,omitempty"`
		Pivot  *xy      `json:"pivot,omitempty"`
	}
	type slice struct {
		Name  string `json:"name"`
		Color string `json:"color"`
		Data  string `json:"data,omitempty"`
		Keys  []key  `json:"keys"`
	}
	type layer struct {
		Name      string `json:"name"`
		Group     string `json:"group,omitempty"`
		Opacity   int    `json:"opacity"`
		BlendMode string `json:"blendMode"`
		Color     string `json:"color,omitempty"`
		Data      string `json:"data,omitempty"`
	}
	type meta struct {
		App           string        `json:"app"`
		Version       string        `json:"version"`
		Image         string        `json:"image"`
		NormalAtlas   string        `json:"normalAtlas,omitempty"`
		DepthAtlas    string        `json:"depthAtlas,omitempty"`
		EmissionAtlas string        `json:"emissionAtlas,omitempty"`
		MaskAtlas     string        `json:"maskAtlas,omitempty"`
		MaskChannels  *Channels     `json:"maskChannels,omitempty"`
		MotionAtlas   string        `json:"motionAtlas,omitempty"`
		MotionRange   float64       `json:"motionRange,omitempty"`
		Format        string        `json:"format"`
		Size          wh            `json:"size"`
		Scale         string        `json:"scale"`
		FrameTags     []tag         `json:"frameTags,omitempty"`
		Layers        []layer       `json:"layers,omitempty"`
		Slices        []slice       `json:"slices,omitempty"`
		Impostor      *ImpostorInfo `json:"impostor,omitempty"`
		Renderer
	}
	duration := 0
	if a.FPS > 0 {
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
			Pivot:            xy{f.PivotX, f.PivotY},
			FlipX:            f.FlipX,
		}
		switch {
		case f.Duration > 0:
			tf.Duration = f.Duration
		case f.tag != "":
			tf.Duration = duration
		}
		if a.Trimmed {
			tf.Trimmed = true
			tf.SpriteSourceSize = rect{f.Trim[0], f.Trim[1], f.Trim[2], f.Trim[3]}
		}
		for _, id := range a.Hitboxes {
			if b, ok := f.Boxes[id]; ok {
				x0, y0, x1, y1 := b[0], b[1], b[0]+b[2], b[1]+b[3]
				// Clockwise on screen, as sprite.Frame.Shapes are.
				tf.Shapes = append(tf.Shapes, []xy{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}})
			}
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
		if f.tag != "" && duration > 0 && len(a.Tags) == 0 {
			if len(tags) == 0 || tags[len(tags)-1].Name != f.tag || tags[len(tags)-1].To != i-1 {
				t := tag{Name: f.tag, From: i, Direction: "forward"}
				if !f.loop {
					t.Repeat = "1"
				}
				tags = append(tags, t)
			}
			tags[len(tags)-1].To = i
		}
	}
	if len(a.Tags) > 0 {
		tags = tags[:0]
		for _, t := range a.Tags {
			tt := tag{Name: t.Name, From: t.From, To: t.To, Direction: t.Direction, Color: t.Color, Data: t.Data}
			if t.Repeat > 0 {
				tt.Repeat = strconv.Itoa(t.Repeat)
			}
			tags = append(tags, tt)
		}
	}
	var layers []layer
	for _, l := range a.Layers {
		layers = append(layers, layer(l))
	}
	var slices []slice
	for _, name := range a.Points {
		s := slice{Name: name, Color: "#0000ffff"}
		open := false
		for i, f := range a.Frames {
			p, ok := f.Points[name]
			switch {
			case ok:
				bx, by := math.Floor(p[0]), math.Floor(p[1])
				s.Keys = append(s.Keys, key{Frame: i, Bounds: fbounds{bx, by, 1, 1}, Pivot: &xy{round4(p[0] - bx), round4(p[1] - by)}})
				open = true
			case open:
				s.Keys = append(s.Keys, key{Frame: i})
				open = false
			}
		}
		if len(s.Keys) > 0 {
			slices = append(slices, s)
		}
	}
	for _, si := range a.Slices {
		s := slice{Name: si.Name, Color: si.Color, Data: si.Data}
		if s.Color == "" {
			s.Color = "#0000ffff"
		}
		for _, k := range si.Keys {
			b := k.Bounds
			tk := key{Frame: k.Frame, Bounds: fbounds{float64(b[0]), float64(b[1]), float64(b[2]), float64(b[3])}}
			if c := k.Center; c != nil {
				tk.Center = &fbounds{float64(c[0]), float64(c[1]), float64(c[2]), float64(c[3])}
			}
			if p := k.Pivot; p != nil {
				tk.Pivot = &xy{float64(p[0]), float64(p[1])}
			}
			s.Keys = append(s.Keys, tk)
		}
		slices = append(slices, s)
	}
	buf.WriteString("\n  },\n  \"meta\": ")
	m, err := json.MarshalIndent(meta{App: "kiln", Version: "1", Image: a.Image, NormalAtlas: a.NormalAtlas, DepthAtlas: a.DepthAtlas, EmissionAtlas: a.EmissionAtlas, MaskAtlas: a.MaskAtlas, MaskChannels: a.MaskChannels, MotionAtlas: a.MotionAtlas, MotionRange: a.MotionRange, Format: "RGBA8888", Size: wh{a.Width, a.Height}, Scale: "1", FrameTags: tags, Layers: layers, Slices: slices, Impostor: a.Impostor, Renderer: a.Renderer}, "  ", "  ")
	if err != nil {
		return nil, err
	}
	buf.Write(m)
	buf.WriteString("\n}")
	return buf.Bytes(), nil
}

// DirectionName names direction index of total evenly spaced ones.
func DirectionName(index, total int) string {
	switch total {
	case 1:
		return "front"
	case 2:
		return []string{"front", "back"}[index]
	case 4:
		return []string{"S", "W", "N", "E"}[index]
	case 8:
		return []string{"S", "SW", "W", "NW", "N", "NE", "E", "SE"}[index]
	default:
		return fmt.Sprintf("dir_%02d", index)
	}
}

// frameName names a frame by its non-empty parts joined with "_", and its 1-based number n when n > 0.
func frameName(n int, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	if n > 0 {
		kept = append(kept, fmt.Sprintf("%04d", n))
	}
	return strings.Join(kept, "_")
}

func round4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
