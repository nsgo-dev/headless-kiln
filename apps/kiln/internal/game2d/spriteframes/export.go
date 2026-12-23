package spriteframes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// AtlasOptions controls WriteAtlas.
type AtlasOptions struct {
	// Format is one of mediasprite's atlas formats, as kiln texatlas -atlas-format takes them.
	Format string
	// Name is the base name of the atlas files and the stem of the frame names, <name>_000 on.
	Name    string
	MaxSize int
	Pad     int
	// Pow2 rounds the atlas's sides up to powers of two, for engines and GPUs that need them; without it the atlas is the tightest rectangle MaxRects finds.
	Pow2 bool
	// Loop says whether the animation repeats; it plays once otherwise.
	Loop bool
}

// Atlas is what WriteAtlas wrote.
type Atlas struct {
	Image    string `json:"image"`
	MetaFile string `json:"metaFile"`
	Format   string `json:"format"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	// Timed says whether the metadata carries the frame times: phaser (TexturePacker JSON Hash with Aseprite frame tags, which NSGo Game's sprite.LoadAtlas plays), godot (SpriteFrames) and json do; the other formats hold the frames only.
	Timed      bool                           `json:"timed"`
	Efficiency float64                        `json:"efficiency"`
	Aliases    int                            `json:"aliases,omitempty"`
	Frames     []mediasprite.SpriteAtlasEntry `json:"frames"`
}

// FrameName is the atlas name of frame i of n.
func FrameName(name string, i, n int) string {
	digits := max(3, len(strconv.Itoa(n-1)))
	return fmt.Sprintf("%s_%0*d", name, digits, i)
}

// WriteAtlas packs res's frames with mediasprite's MaxRects packer into a tight, nearly square rectangle (packSquare; power-of-two sides with opts.Pow2), each trimmed with its offset kept and pixel-identical frames stored once, and writes <name>.png and the metadata of opts.Format to dir, with each frame's time and pivot where the format has a place for them.
func WriteAtlas(res *Result, dir string, opts AtlasOptions) (*Atlas, error) {
	format, err := mediasprite.ParseSpriteAtlasFormat(opts.Format)
	if err != nil {
		return nil, err
	}
	inputs := make([]mediasprite.SpriteAtlasInput, len(res.Frames))
	for i, f := range res.Frames {
		inputs[i] = mediasprite.SpriteAtlasInput{Name: FrameName(opts.Name, i, len(res.Frames)), Image: f.Image}
	}
	po := mediasprite.DefaultSpriteAtlasOptions()
	po.Alias = true
	if opts.MaxSize > 0 {
		po.MaxSize = opts.MaxSize
	}
	po.Pad, po.Pow2 = opts.Pad, opts.Pow2
	packed, err := packSquare(inputs, po)
	if err != nil {
		return nil, err
	}
	imageFile := opts.Name + ".png"
	meta, ext, err := mediasprite.EncodeSpriteAtlasMetadata(packed, format, imageFile)
	if err != nil {
		return nil, err
	}
	durations := make(map[string]int, len(res.Frames))
	for i, f := range res.Frames {
		durations[inputs[i].Name] = f.DurationMs
	}
	timed := true
	switch format {
	case mediasprite.SpriteAtlasFormatPhaser:
		meta, err = timePhaser(meta, durations, res.Report.Anchor.Pivot, opts.Name, len(res.Frames), opts.Loop)
	case mediasprite.SpriteAtlasFormatJSON:
		meta, err = timeJSON(meta, durations, res.Report.Anchor.Pivot, opts.Loop)
	case mediasprite.SpriteAtlasFormatGodot:
		meta, err = timeGodot(meta, res.Frames, opts.Loop)
	default:
		timed = false
	}
	if err != nil {
		return nil, err
	}
	at := &Atlas{Image: filepath.Join(dir, imageFile), MetaFile: filepath.Join(dir, opts.Name+ext), Format: format, Width: packed.Width, Height: packed.Height, Timed: timed, Efficiency: packed.Efficiency, Aliases: packed.Aliases, Frames: packed.Entries}
	if err := mediaexr.WritePNG(at.Image, packed.Image); err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(at.MetaFile, meta); err != nil {
		return nil, err
	}
	return at, nil
}

// packSquare packs inputs as nearly square as MaxRects allows. Without Pow2 the packer keeps the smallest area it finds within MaxSize on a side, which for a run of equal frames is often a strip one frame wide, as tall as every frame together; so the side limit starts at the square root of the frames' area and grows by a sixteenth until they fit, and the packer's tightest rectangle within it is kept. With Pow2 the packer already compares square-ish power-of-two sizes.
func packSquare(inputs []mediasprite.SpriteAtlasInput, po mediasprite.SpriteAtlasOptions) (*mediasprite.SpriteAtlasResult, error) {
	if po.Pow2 {
		return mediasprite.PackSpriteAtlas(inputs, po)
	}
	limit := po.MaxSize
	area, side := 0, 0
	for _, in := range inputs {
		b := in.Image.Bounds()
		area += (b.Dx() + po.Pad) * (b.Dy() + po.Pad)
		side = max(side, b.Dx(), b.Dy())
	}
	s := max(mediasprite.MinSpriteAtlasMaxSize, side, int(math.Ceil(math.Sqrt(float64(area)))))
	for s < limit {
		po.MaxSize = s
		if res, err := mediasprite.PackSpriteAtlas(inputs, po); err == nil {
			return res, nil
		}
		s += max(4, s/16)
	}
	po.MaxSize = limit
	return mediasprite.PackSpriteAtlas(inputs, po)
}

// timePhaser adds TexturePacker's per-frame duration and pivot and one Aseprite frame tag over every frame to a phaser (JSON Hash) atlas, which NSGo Game's sprite.LoadAtlas turns into an animation, looping unless the tag repeats once.
func timePhaser(meta []byte, durations map[string]int, pivot *[2]float64, name string, n int, loop bool) ([]byte, error) {
	var doc struct {
		Frames map[string]map[string]json.RawMessage `json:"frames"`
		Meta   map[string]json.RawMessage            `json:"meta"`
	}
	if err := json.Unmarshal(meta, &doc); err != nil {
		return nil, err
	}
	for k, f := range doc.Frames {
		f["duration"] = rawJSON(durations[k])
		if pivot != nil {
			f["pivot"] = rawJSON(map[string]float64{"x": pivot[0], "y": pivot[1]})
		}
	}
	tag := map[string]any{"name": name, "from": 0, "to": n - 1, "direction": "forward"}
	if !loop {
		tag["repeat"] = "1"
	}
	doc.Meta["frameTags"] = rawJSON([]any{tag})
	return indent(doc)
}

// timeJSON adds each sprite's duration and pivot, and whether the animation loops, to Kiln's own atlas JSON.
func timeJSON(meta []byte, durations map[string]int, pivot *[2]float64, loop bool) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(meta, &doc); err != nil {
		return nil, err
	}
	var sprites []map[string]json.RawMessage
	if err := json.Unmarshal(doc["sprites"], &sprites); err != nil {
		return nil, err
	}
	for _, s := range sprites {
		var name string
		if err := json.Unmarshal(s["name"], &name); err != nil {
			return nil, err
		}
		s["duration"] = rawJSON(durations[name])
		if pivot != nil {
			s["pivot"] = rawJSON(pivot)
		}
	}
	doc["sprites"] = rawJSON(sprites)
	doc["loop"] = rawJSON(loop)
	return indent(doc)
}

// timeGodot sets a SpriteFrames resource's speed to the shortest frame's rate and each frame's relative duration to its multiple of it, in frame order, and its loop flag.
func timeGodot(meta []byte, frames []Frame, loop bool) ([]byte, error) {
	base := frames[0].DurationMs
	for _, f := range frames {
		base = min(base, f.DurationMs)
	}
	old := []byte(`"duration": 1.0,`)
	if c := bytes.Count(meta, old); c != len(frames) {
		return nil, fmt.Errorf("godot atlas lists %d frame durations for %d frames", c, len(frames))
	}
	var out bytes.Buffer
	rest := meta
	for _, f := range frames {
		i := bytes.Index(rest, old)
		out.Write(rest[:i])
		fmt.Fprintf(&out, `"duration": %s,`, godotFloat(float64(f.DurationMs)/float64(base)))
		rest = rest[i+len(old):]
	}
	out.Write(rest)
	b := bytes.Replace(out.Bytes(), []byte(`"speed": 5.0`), fmt.Appendf(nil, `"speed": %s`, godotFloat(1000/float64(base))), 1)
	if !loop {
		b = bytes.Replace(b, []byte(`"loop": true`), []byte(`"loop": false`), 1)
	}
	return b, nil
}

func godotFloat(v float64) string {
	s := strconv.FormatFloat(math.Round(v*1e4)/1e4, 'f', -1, 64)
	if !bytes.ContainsAny([]byte(s), ".e") {
		s += ".0"
	}
	return s
}

func rawJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v) // values built here always marshal
	return b
}

func indent(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// PreviewScale is the whole factor WriteGIF enlarges frames h pixels high by, so a pixel-art flipbook shows at least 128 pixels high.
func PreviewScale(h int) int { return max(1, (128+h-1)/max(1, h)) }

// WriteGIF writes res's frames as a GIF with their times, over a grey checkerboard that shows their transparency, enlarged by PreviewScale with nearest-neighbour sampling, looping when loop is set.
func WriteGIF(path string, res *Result, loop bool) error {
	w, h := res.Report.Size[0], res.Report.Size[1]
	s := PreviewScale(h)
	frames := make([]*image.RGBA, len(res.Frames))
	delays := make([]int, len(res.Frames))
	elapsed := 0
	for i, f := range res.Frames {
		img := image.NewRGBA(image.Rect(0, 0, w*s, h*s))
		for y := range h * s {
			for x := range w * s {
				bg := uint32(0x3a)
				if (x/8+y/8)%2 == 1 {
					bg = 0x2a
				}
				p := f.Image.NRGBAAt(x/s, y/s)
				a := uint32(p.A)
				mix := func(c uint8) uint8 { return uint8((uint32(c)*a + bg*(255-a) + 127) / 255) }
				img.SetRGBA(x, y, color.RGBA{mix(p.R), mix(p.G), mix(p.B), 255})
			}
		}
		frames[i] = img
		// Hundredths are rounded on the running total, so the GIF keeps the flipbook's length.
		delays[i] = max(mediaflash.MinGIFDelay, (elapsed+f.DurationMs+5)/10-(elapsed+5)/10)
		elapsed += f.DurationMs
	}
	return mediacore.WriteGIFDelays(path, frames, delays, loop)
}

// Aseprite returns res's frames as an RGBA .aseprite sprite: one layer, each frame a cel trimmed to its pixels with its time, and a tag named name over all of them that repeats forever, or plays once without loop.
func Aseprite(res *Result, name string, loop bool) *aseprite.File {
	w, h := res.Report.Size[0], res.Report.Size[1]
	f := &aseprite.File{Width: w, Height: h, Mode: aseprite.ModeRGBA, Flags: aseprite.FlagLayerOpacity, Layers: []aseprite.Layer{{Name: name, Flags: aseprite.LayerVisible | aseprite.LayerEditable, Opacity: 255}}}
	for _, fr := range res.Frames {
		af := aseprite.Frame{Duration: min(fr.DurationMs, 0xFFFF)}
		if b := alphaBounds(fr.Image); !b.Empty() {
			c := crop(fr.Image, b)
			af.Cels = []aseprite.Cel{{Layer: 0, X: b.Min.X, Y: b.Min.Y, Opacity: 255, Link: -1, W: b.Dx(), H: b.Dy(), Pix: c.Pix}}
		}
		f.Frames = append(f.Frames, af)
	}
	repeat := 0
	if !loop {
		repeat = 1
	}
	f.Tags = []aseprite.Tag{{Name: name, From: 0, To: len(f.Frames) - 1, Dir: aseprite.Forward, Repeat: repeat}}
	return f
}

// WriteAseprite encodes Aseprite's sprite to path.
func WriteAseprite(path string, res *Result, name string, loop bool) error {
	data, err := aseprite.Encode(Aseprite(res, name, loop))
	if err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}
