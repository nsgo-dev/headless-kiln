package mediasprite

import (
	"encoding/xml"
	"fmt"
	"image"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// formatSpriteScale writes an atlas variant's scale as metadata records it: "1" for an atlas of one scale.
func formatSpriteScale(s float64) string {
	if s == 0 {
		s = 1
	}
	return strconv.FormatFloat(s, 'f', -1, 64)
}

// LibGDXAtlasPage is one page of a libGDX text atlas in the format libGDX 1.9.12+ and Spine 4 runtimes read.
type LibGDXAtlasPage struct {
	Image         string
	Width, Height int
	Regions       []LibGDXAtlasRegion
}

// LibGDXAtlasRegion is one region of a page: Bounds [x, y, w, h] from the page's top left with w and h the region's own size even when Rotate stores it turned 90 degrees counter-clockwise; Offsets [x, y, w, h] place it in its untrimmed w x h original, y from the bottom, when Trimmed; Index numbers an animation's frames when Indexed.
type LibGDXAtlasRegion struct {
	Name    string
	Bounds  [4]int
	Rotate  bool
	Trimmed bool
	Offsets [4]int
	Indexed bool
	Index   int
}

// EncodeLibGDXAtlas writes pages as a libGDX text atlas, a blank line between pages.
func EncodeLibGDXAtlas(pages []LibGDXAtlasPage) []byte {
	var b strings.Builder
	for i, p := range pages {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%s\nsize:%d,%d\nfilter:Linear,Linear\n", p.Image, p.Width, p.Height)
		for _, r := range p.Regions {
			fmt.Fprintf(&b, "%s\nbounds:%d,%d,%d,%d\n", r.Name, r.Bounds[0], r.Bounds[1], r.Bounds[2], r.Bounds[3])
			if r.Trimmed {
				fmt.Fprintf(&b, "offsets:%d,%d,%d,%d\n", r.Offsets[0], r.Offsets[1], r.Offsets[2], r.Offsets[3])
			}
			if r.Rotate {
				b.WriteString("rotate:90\n")
			}
			if r.Indexed {
				fmt.Fprintf(&b, "index:%d\n", r.Index)
			}
		}
	}
	return []byte(b.String())
}

// encodeSpriteLibGDXAtlas writes the pages as a libGDX or Spine atlas. libGDX's packer names a frame ending in _<n> by the rest with index n, so TextureAtlas.findRegions returns an animation's frames in order; Spine looks attachments up by their whole name.
func encodeSpriteLibGDXAtlas(pages []*SpriteAtlasResult, imageFiles []string, indexed bool) ([]byte, error) {
	type key struct {
		name  string
		index int
	}
	seen := make(map[key]string)
	out := make([]LibGDXAtlasPage, len(pages))
	for i, p := range pages {
		lp := LibGDXAtlasPage{Image: imageFiles[i], Width: p.Width, Height: p.Height}
		for _, e := range p.Entries {
			r := LibGDXAtlasRegion{
				Name:   e.Name,
				Bounds: [4]int{e.Frame.X, e.Frame.Y, e.Frame.W, e.Frame.H},
				Rotate: e.Rotated,
			}
			if e.Trimmed {
				ss := e.SpriteSourceSize
				r.Trimmed = true
				r.Offsets = [4]int{ss.X, e.SourceSize.H - ss.Y - ss.H, e.SourceSize.W, e.SourceSize.H}
			}
			k := key{name: e.Name, index: -1}
			if indexed {
				if cut := strings.LastIndexByte(e.Name, '_'); cut > 0 && cut < len(e.Name)-1 {
					if n, err := strconv.Atoi(e.Name[cut+1:]); err == nil && n >= 0 && strings.Trim(e.Name[cut+1:], "0123456789") == "" {
						r.Name, r.Indexed, r.Index = e.Name[:cut], true, n
						k = key{name: r.Name, index: n}
					}
				}
			}
			if other, dup := seen[k]; dup {
				return nil, fmt.Errorf("libgdx atlas: frames %q and %q are both region %q index %d; rename one", other, e.Name, k.name, k.index)
			}
			seen[k] = e.Name
			lp.Regions = append(lp.Regions, r)
		}
		out[i] = lp
	}
	return EncodeLibGDXAtlas(out), nil
}

// nsgoAtlasFrame is one frame as NSGo Game's sprite.LoadAtlas reads it (packedFrame in nsgo-game v0.7.0 pkg/sprite/atlas.go:291): TexturePacker's JSON (Array) frame, named by filename, with its pivot as a fraction of the untrimmed picture. nsgo-game's pkg/sprite exports no encoder for this JSON, so kiln writes its own.
type nsgoAtlasFrame struct {
	Filename         string     `json:"filename"`
	Frame            SpriteRect `json:"frame"`
	Rotated          bool       `json:"rotated"`
	Trimmed          bool       `json:"trimmed"`
	SpriteSourceSize SpriteRect `json:"spriteSourceSize"`
	SourceSize       SpriteSize `json:"sourceSize"`
	Pivot            nsgoPivot  `json:"pivot"`
}

type nsgoPivot struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type nsgoAtlasManifest struct {
	Frames []nsgoAtlasFrame `json:"frames"`
	Meta   phaserMeta       `json:"meta"`
}

// encodeNSGoAtlas writes the atlas JSON NSGo Game's sprite.LoadAtlas loads: TexturePacker's JSON (Array) with each frame's filename, its trim offset and untrimmed size, and a pivot at the centre of the untrimmed picture, the point -format unity pivots on, which sprite.NewSprite puts the sprite's origin at. meta.scale is the variant's scale, which LoadAtlas divides the rectangles by. LoadAtlas holds one image, so each page of a multipack atlas is a file of its own.
func encodeNSGoAtlas(res *SpriteAtlasResult, imageFile string) ([]byte, error) {
	frames := make([]nsgoAtlasFrame, len(res.Entries))
	for i, e := range res.Entries {
		frames[i] = nsgoAtlasFrame{
			Filename:         e.Name,
			Frame:            e.Frame,
			Trimmed:          e.Trimmed,
			SpriteSourceSize: e.SpriteSourceSize,
			SourceSize:       e.SourceSize,
			Pivot:            nsgoPivot{X: 0.5, Y: 0.5},
		}
	}
	return marshalIndentedJSON(nsgoAtlasManifest{
		Frames: frames,
		Meta: phaserMeta{
			App:     "kiln",
			Version: "1.0",
			Image:   imageFile,
			Format:  "RGBA8888",
			Size:    SpriteSize{W: res.Width, H: res.Height},
			Scale:   formatSpriteScale(res.Scale),
		},
	})
}

// encodeStarlingXML writes a Starling (Sparrow) texture atlas: a rotated SubTexture's width and height are its region on the sheet, which Starling turns back counter-clockwise, and frameX and frameY are the negated trim offsets.
func encodeStarlingXML(res *SpriteAtlasResult, imageFile string) []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	fmt.Fprintf(&b, "<TextureAtlas imagePath=\"%s\">\n", xmlAttr(imageFile))
	for _, e := range res.Entries {
		r := e.Footprint()
		fmt.Fprintf(&b, "    <SubTexture name=\"%s\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\"", xmlAttr(e.Name), r.X, r.Y, r.W, r.H)
		if e.Trimmed {
			fmt.Fprintf(&b, " frameX=\"%d\" frameY=\"%d\" frameWidth=\"%d\" frameHeight=\"%d\"", -e.SpriteSourceSize.X, -e.SpriteSourceSize.Y, e.SourceSize.W, e.SourceSize.H)
		}
		if e.Rotated {
			b.WriteString(" rotated=\"true\"")
		}
		b.WriteString("/>\n")
	}
	b.WriteString("</TextureAtlas>\n")
	return []byte(b.String())
}

// encodeCocos2dPlist writes a cocos2d plist in format 3: textureRect's size is the sprite's own even when textureRotated stores it turned clockwise, and spriteOffset is the trimmed rectangle's centre from the untrimmed one's with y up.
func encodeCocos2dPlist(res *SpriteAtlasResult, imageFile string) []byte {
	// cocos2d draws an alias with its sprite's frame, offset included, so only an alias trimmed alike is listed as one; the others get a frame of their own over the shared rectangle.
	byName := make(map[string]SpriteAtlasEntry, len(res.Entries))
	for _, e := range res.Entries {
		byName[e.Name] = e
	}
	aliases := make(map[string][]string)
	listed := func(e SpriteAtlasEntry) bool {
		p, ok := byName[e.AliasOf]
		return e.AliasOf != "" && ok && p.SpriteSourceSize == e.SpriteSourceSize && p.SourceSize == e.SourceSize
	}
	for _, e := range res.Entries {
		if listed(e) {
			aliases[e.AliasOf] = append(aliases[e.AliasOf], e.Name)
		}
	}
	str := func(b *strings.Builder, indent, k, v string) {
		fmt.Fprintf(b, "%s<key>%s</key>\n%s<string>%s</string>\n", indent, xmlAttr(k), indent, xmlAttr(v))
	}
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n    <key>frames</key>\n    <dict>\n")
	for _, e := range res.Entries {
		if listed(e) {
			continue
		}
		const in = "            "
		fmt.Fprintf(&b, "        <key>%s</key>\n        <dict>\n", xmlAttr(e.Name))
		b.WriteString(in + "<key>aliases</key>\n")
		if names := aliases[e.Name]; len(names) > 0 {
			b.WriteString(in + "<array>\n")
			for _, n := range names {
				fmt.Fprintf(&b, "%s    <string>%s</string>\n", in, xmlAttr(n))
			}
			b.WriteString(in + "</array>\n")
		} else {
			b.WriteString(in + "<array/>\n")
		}
		ss := e.SpriteSourceSize
		offX := float64(ss.X) + float64(ss.W)/2 - float64(e.SourceSize.W)/2
		offY := float64(e.SourceSize.H)/2 - (float64(ss.Y) + float64(ss.H)/2)
		str(&b, in, "spriteOffset", "{"+num(offX)+","+num(offY)+"}")
		str(&b, in, "spriteSize", fmt.Sprintf("{%d,%d}", e.Frame.W, e.Frame.H))
		str(&b, in, "spriteSourceSize", fmt.Sprintf("{%d,%d}", e.SourceSize.W, e.SourceSize.H))
		str(&b, in, "textureRect", fmt.Sprintf("{{%d,%d},{%d,%d}}", e.Frame.X, e.Frame.Y, e.Frame.W, e.Frame.H))
		b.WriteString(in + "<key>textureRotated</key>\n")
		if e.Rotated {
			b.WriteString(in + "<true/>\n")
		} else {
			b.WriteString(in + "<false/>\n")
		}
		if len(e.Vertices) > 0 {
			// Format 3's polygon strings, which cocos2d-x reads as whole numbers: vertices in pixels of the untrimmed source (y down), verticesUV in pixels of the sheet.
			ints := func(n int, at func(i int) int) string {
				parts := make([]string, n)
				for i := range parts {
					parts[i] = strconv.Itoa(at(i))
				}
				return strings.Join(parts, " ")
			}
			str(&b, in, "triangles", ints(3*len(e.Triangles), func(i int) int { return e.Triangles[i/3][i%3] }))
			str(&b, in, "vertices", ints(2*len(e.Vertices), func(i int) int { return e.Vertices[i/2][i%2] }))
			str(&b, in, "verticesUV", ints(2*len(e.VerticesUV), func(i int) int { return e.VerticesUV[i/2][i%2] }))
		}
		b.WriteString("        </dict>\n")
	}
	b.WriteString("    </dict>\n    <key>metadata</key>\n    <dict>\n")
	const in = "        "
	b.WriteString(in + "<key>format</key>\n" + in + "<integer>3</integer>\n")
	str(&b, in, "pixelFormat", "RGBA8888")
	b.WriteString(in + "<key>premultiplyAlpha</key>\n" + in + "<false/>\n")
	str(&b, in, "realTextureFileName", imageFile)
	str(&b, in, "size", fmt.Sprintf("{%d,%d}", res.Width, res.Height))
	str(&b, in, "textureFileName", imageFile)
	b.WriteString("    </dict>\n</dict>\n</plist>\n")
	return []byte(b.String())
}

func xmlAttr(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// ScaleSpriteImage resamples a sprite by scale to round(w*scale) x round(h*scale) pixels (at least 1) for an atlas variant, with ResizeTextureNRGBA's area-averaging filter on premultiplied colour so transparent pixels do not darken the edges; scale 1 returns a copy.
func ScaleSpriteImage(img image.Image, scale float64) *image.NRGBA {
	src := toNRGBANormalized(img)
	w, h := src.Rect.Dx(), src.Rect.Dy()
	tw := max(1, int(math.Round(float64(w)*scale)))
	th := max(1, int(math.Round(float64(h)*scale)))
	if tw == w && th == h {
		return src
	}
	pm := image.NewRGBA(src.Rect)
	draw.Draw(pm, pm.Rect, src, image.Point{}, draw.Src)
	// ResizeTextureNRGBA filters each channel alike, so premultiplied bytes pass through it as they are.
	scaled := mediatexpack.ResizeTextureNRGBA(&image.NRGBA{Pix: pm.Pix, Stride: pm.Stride, Rect: pm.Rect}, tw, th)
	// Rounding can leave a colour a step above its alpha, which premultiplied colour cannot be.
	for i := 0; i < len(scaled.Pix); i += 4 {
		a := scaled.Pix[i+3]
		scaled.Pix[i], scaled.Pix[i+1], scaled.Pix[i+2] = min(scaled.Pix[i], a), min(scaled.Pix[i+1], a), min(scaled.Pix[i+2], a)
	}
	out := image.NewNRGBA(scaled.Rect)
	draw.Draw(out, out.Rect, &image.RGBA{Pix: scaled.Pix, Stride: scaled.Stride, Rect: scaled.Rect}, image.Point{}, draw.Src)
	return out
}
