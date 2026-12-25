package blend

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/mrjoshuak/go-openexr/exr"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendimg"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/psd"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Images as materials use them: a file, packed or beside the .blend; an image sequence, one file per frame; a tiled (UDIM) image, one file or generated picture per tile; or an image Blender generates. This file was written from the Blender manual (Image Editor, UDIM, Image Texture node) and the Python API, and from files Blender 5.2 saved, read through their SDNA catalogue, without reference to Blender's source code.

// Image is an image a material uses: its path as Blender stores it (// for the .blend's directory) and, for a packed image, its file's bytes.
type Image struct {
	Name string
	// Path is the image's file: for a sequence the file of one of its frames, for a tiled image the tiles' file with the tile number replaced by <UDIM> or <UVTILE>.
	Path   string
	Packed []byte
	// ColorSpace is the colour space Blender reads the image's pixels in, such as sRGB or Non-Color; AlphaMode is how it reads its alpha: straight, premul, channel_packed or none.
	ColorSpace string
	AlphaMode  string
	// Source is how Blender makes the image: file, sequence, generated or tiled.
	Source string
	// Tiles are a tiled image's tile numbers, 1001 for the UV square and 1001 + u + 10v for the square u, v units on.
	Tiles []int
	// Generated says how Blender draws a generated image, or a tile of a tiled image that has no file.
	Generated *Generated
	// Tile and Frame are the tile of a tiled image (TileImage) or the frame of a sequence (FrameImage) this image stands for, 0 when it stands for neither.
	Tile, Frame int
	block       *Block
	v           Value
}

// Block returns the image's data-block, which identifies it across the materials that use it.
func (img *Image) Block() *Block { return img.block }

// Key names the picture the image stands for: its data-block's name, with the tile or frame it is of.
func (img *Image) Key() string {
	k := img.Name
	if img.block != nil {
		k = img.v.IDName()
	}
	switch {
	case img.Tile != 0:
		k += "#tile" + strconv.Itoa(img.Tile)
	case img.Frame != 0 || img.Source == "sequence":
		k += "#frame" + strconv.Itoa(img.Frame)
	}
	return k
}

// imageSources are Image.Source by the image's source field: Blender's Single Image, Image Sequence, Movie, Generated, Viewer and UDIM Tiles.
var imageSources = []string{1: "file", 2: "sequence", 3: "movie", 4: "generated", 5: "viewer", 6: "tiled"}

// ReadImage reads the image data-block v views, or returns nil and why it cannot: the image is a movie or a render result, or has neither a file nor packed data.
func ReadImage(v Value) (*Image, string) {
	// An image of a library is named by a path relative to the library.
	img := &Image{Name: v.IDName(), Path: v.f.mainPath(v.String("filepath", "name")), block: v.Block(), v: v, ColorSpace: "sRGB", AlphaMode: "straight", Source: "file"}
	if cs := v.Sub("colorspace_settings").String("name"); cs != "" {
		img.ColorSpace = cs
	}
	if a := v.Int("alpha_mode"); a >= 0 && a < 4 {
		// IMA_ALPHA_STRAIGHT, IMA_ALPHA_PREMUL, IMA_ALPHA_CHANNEL_PACKED, IMA_ALPHA_IGNORE.
		img.AlphaMode = []string{"straight", "premul", "channel_packed", "none"}[a]
	}
	if s := int(v.Int("source")); s > 0 && s < len(imageSources) {
		img.Source = imageSources[s]
	}
	switch img.Source {
	case "movie":
		return nil, "it is a movie, which kiln does not decode"
	case "viewer":
		return nil, "it is a render result or viewer, which Blender makes only while it renders"
	case "generated":
		img.Generated = readGenerated(v, generatedFrom(v, 1001))
		return img, ""
	case "tiled":
		for _, t := range v.List("tiles") {
			img.Tiles = append(img.Tiles, int(t.Int("tile_number")))
		}
		if len(img.Tiles) == 0 {
			img.Tiles = []int{1001}
		}
		return img, ""
	}
	img.Packed = packedData(v, -1)
	if img.Packed == nil && img.Path == "" {
		return nil, "the image has no file"
	}
	return img, ""
}

// packedData returns the bytes of the image's packed file, of tile when it is not negative, nil when it has none.
func packedData(v Value, tile int) []byte {
	pf := Value{}
	for _, ip := range v.List("packedfiles") {
		if p := ip.Get("packedfile"); p.Valid() && (tile < 0 || int(ip.Int("tile_number")) == tile) {
			pf = p
			break
		}
	}
	if !pf.Valid() && tile < 0 {
		pf = v.Get("packedfile")
	}
	if !pf.Valid() {
		return nil
	}
	b := pf.Deref("data")
	if b == nil {
		return nil
	}
	n := int(pf.Int("size"))
	if n <= 0 || n > len(b.Data) {
		n = len(b.Data)
	}
	return b.Data[:n]
}

// generatedFrom returns the struct that holds the generation settings of tile n of image v: the tile itself in files from Blender 4.0 on, whose tiles each carry their own, else the image.
func generatedFrom(v Value, n int) Value {
	for _, t := range v.List("tiles") {
		if t.Has("gen_x") && int(t.Int("tile_number")) == n {
			return t
		}
	}
	return v
}

// readGenerated reads the generation settings g holds for image v.
func readGenerated(v, g Value) *Generated {
	const genFloat = 1 // IMA_GEN_FLOAT
	out := &Generated{Width: int(g.Int("gen_x")), Height: int(g.Int("gen_y")), Float: g.Int("gen_flag")&genFloat != 0, Kind: "blank"}
	if k := g.Int("gen_type"); k == 1 || k == 2 {
		out.Kind = []string{"", "uv_grid", "color_grid"}[k]
	}
	copy(out.Color[:], float32s(g.Floats("gen_color")))
	if out.Width <= 0 || out.Height <= 0 {
		// A file from before tiles carried their settings keeps them on the image.
		out.Width, out.Height = int(v.Int("gen_x")), int(v.Int("gen_y"))
	}
	return out
}

func float32s(v []float64) []float32 {
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(x)
	}
	return out
}

// TileImage returns tile n of a tiled image as an image of its own: its packed file, else its file with the tile number in place of <UDIM> or <UVTILE>, else, for a tile Blender generates, how it draws it; nil when the image has no such tile or the tile has none of these.
func (img *Image) TileImage(n int) *Image {
	if img.Source != "tiled" || n < 1001 {
		return nil
	}
	found := false
	for _, t := range img.Tiles {
		found = found || t == n
	}
	if !found {
		return nil
	}
	out := *img
	out.Source, out.Tiles, out.Tile = "file", nil, n
	out.Packed = packedData(img.v, n)
	u, v := (n-1001)%10, (n-1001)/10
	out.Path = strings.ReplaceAll(img.Path, "<UDIM>", strconv.Itoa(n))
	out.Path = strings.ReplaceAll(out.Path, "<UVTILE>", "u"+strconv.Itoa(u+1)+"_v"+strconv.Itoa(v+1))
	if out.Packed == nil && img.Path == "" {
		// A tile with no file is one Blender generates (gen_flag IMA_GEN_TILE), or one left empty.
		const genTile = 2
		g := generatedFrom(img.v, n)
		if !g.Has("tile_number") || g.Int("gen_flag")&genTile == 0 {
			return nil
		}
		out.Source, out.Generated = "generated", readGenerated(img.v, g)
	}
	out.Name = img.Name + "." + strconv.Itoa(n)
	if out.Path != "" && out.Path != img.Path {
		out.Name = path.Base(strings.ReplaceAll(out.Path, "\\", "/"))
	}
	return &out
}

// FrameImage returns frame n of an image sequence as an image of its own: its path with n in place of the last run of digits in its file name, padded to as many digits.
func (img *Image) FrameImage(n int) *Image {
	if img.Source != "sequence" {
		return img
	}
	out := *img
	out.Frame = n
	dir, file := path.Split(strings.ReplaceAll(img.Path, "\\", "/"))
	end := strings.LastIndexFunc(file, func(r rune) bool { return r < 128 && isDigit(byte(r)) }) + 1
	if end == 0 {
		return &out
	}
	start := end
	for start > 0 && isDigit(file[start-1]) {
		start--
	}
	num := strconv.Itoa(max(n, 0))
	if n < 0 {
		num = "-" + strconv.Itoa(-n)
	}
	for len(num) < end-start {
		num = "0" + num
	}
	out.Path = dir + file[:start] + num + file[end:]
	out.Name = file[:start] + num + file[end:]
	return &out
}

// SequenceFrame returns the frame of an image sequence an image user (an Image Texture node's) shows at the scene's frame: counted from the user's start frame, wrapped round its frame count when it cycles and held at its first and last frames when it does not, then moved by its offset; 0 when the user has no frames. This was read off what Cycles draws at each scene frame for users of different settings.
func SequenceFrame(iuser Value, frame int) int {
	n := int(iuser.Int("frames"))
	if n <= 0 {
		return 0
	}
	f := frame - int(iuser.Int("sfra")) + 1
	if iuser.Int("cycl") != 0 {
		f = ((f-1)%n+n)%n + 1
	} else {
		f = min(max(f, 0), n)
	}
	return f + int(iuser.Int("offset"))
}

// ErrImageUnread is wrapped by Image.Picture's error for an image file that cannot be read, which Blender samples as zero in a texture of a modifier or a geometry node.
var ErrImageUnread = errors.New("its file cannot be read")

// Picture returns the image's picture: a generated one, its packed file or its file read through open, decoded by DecodeImage. A file open cannot read is an error wrapping ErrImageUnread; a file with no open to read it, a generated picture too large to draw and one that does not decode are other errors.
func (img *Image) Picture(open func(path string) ([]byte, error)) (image.Image, error) {
	if g := img.Generated; g != nil {
		pix := g.Pixels()
		if pix == nil {
			return nil, fmt.Errorf("the generated image %s is %dx%d, too large to sample", img.Name, g.Width, g.Height)
		}
		return pix, nil
	}
	data := img.Packed
	if data == nil {
		if open == nil {
			return nil, fmt.Errorf("the image %s is a file, which cannot be read here", img.Name)
		}
		var err error
		if data, err = open(img.Path); err != nil {
			return nil, fmt.Errorf("the image %s (%s): %w: %v", img.Name, img.Path, ErrImageUnread, err)
		}
	}
	pix, err := DecodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("the image %s: %w", img.Name, err)
	}
	return pix, nil
}

// DecodeImage decodes an image file: PNG, JPEG, JPEG 2000, BMP, TIFF and WebP through the image package, a Photoshop document's merged composite (formats/psd), DDS (its first level) and TGA through NSGo Game's decoders, a Radiance HDR image through NSGo Game as a FloatImage of linear values, an OpenEXR image through go-openexr (any compression, scanline or tiled, its first part) as a FloatImage of the values it stores, its alpha and negative values kept, and DPX, Cineon, SGI IRIS and AVIF files as Blender reads them (formats/blendimg), DPX and Cineon deeper than 8 bits a channel as a FloatImage.
func DecodeImage(data []byte) (image.Image, error) {
	// blendimg goes first: the AVIF decoder it uses also registers with the image package, which would give AVIF's chroma interpolated where Blender takes the nearest sample.
	if p, ok, err := blendimg.Decode(data); ok {
		switch {
		case err != nil:
			return nil, err
		case p.Image != nil:
			return p.Image, nil
		}
		return &FloatImage{W: p.W, H: p.H, Pix: p.Float}, nil
	}
	if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		return img, nil
	}
	switch {
	case bytes.HasPrefix(data, []byte("8BPS")):
		f, err := psd.Decode(data)
		if err != nil {
			return nil, err
		}
		if f.Composite == nil {
			return nil, errors.New("the Photoshop document has no merged composite; save it with Maximize Compatibility on")
		}
		return f.Composite, nil
	case bytes.HasPrefix(data, []byte("DDS ")):
		d, err := render3d.DecodeDDSBytes(data)
		if err != nil {
			return nil, err
		}
		return d.DecodeRGBA(0, 0)
	}
	if bytes.HasPrefix(data, []byte{0x76, 0x2f, 0x31, 0x01}) {
		// An OpenEXR image keeps its alpha and its values' signs (NSGo Game's DecodeHDR, below, drops and clamps them); one with infinite or not-a-number samples is left to DecodeHDR, which clamps them.
		f, err := exr.Decode(bytes.NewReader(data), int64(len(data)))
		if err == nil && !slices.ContainsFunc(f.Pix, func(v float32) bool { return math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) }) {
			return &FloatImage{W: f.Rect.Dx(), H: f.Rect.Dy(), Pix: f.Pix}, nil
		}
	}
	if hdr, err := render3d.DecodeHDR(bytes.NewReader(data)); err == nil {
		fi := &FloatImage{W: hdr.Width, H: hdr.Height, Pix: make([]float32, hdr.Width*hdr.Height*4)}
		for i, c := range hdr.RGB {
			fi.Pix[i*4], fi.Pix[i*4+1], fi.Pix[i*4+2], fi.Pix[i*4+3] = c[0], c[1], c[2], 1
		}
		return fi, nil
	}
	// TGA has no signature, so it is tried last.
	if img, err := render3d.DecodeTGABytes(data); err == nil {
		return img, nil
	}
	return nil, errors.New("not a PNG, JPEG, JPEG 2000, BMP, TIFF, WebP, PSD, DDS, TGA, Radiance HDR, OpenEXR, DPX, Cineon, IRIS or AVIF image kiln decodes")
}

// StoredColor returns pixel x, y of pix, in its bounds' coordinates, as its file stores it, 16 bits a channel: the colour of a decoder's straight image as it is, and that of a decoder's premultiplied one (image.RGBA, image.RGBA64), such as a TIFF of associated alpha, without its alpha divided out, since Blender reads what a file stores as the image's alpha mode says rather than as the decoder does.
func StoredColor(pix image.Image, x, y int) color.NRGBA64 {
	switch p := pix.(type) {
	case *image.NRGBA:
		// Converted by hand: the colour model drops the colour where the alpha is zero, which Blender keeps.
		c := p.NRGBAAt(x, y)
		return color.NRGBA64{R: uint16(c.R) * 0x101, G: uint16(c.G) * 0x101, B: uint16(c.B) * 0x101, A: uint16(c.A) * 0x101}
	case *image.NRGBA64:
		return p.NRGBA64At(x, y)
	case *image.RGBA, *image.RGBA64:
		r, g, b, a := pix.At(x, y).RGBA()
		return color.NRGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)}
	}
	return color.NRGBA64Model.Convert(pix.At(x, y)).(color.NRGBA64)
}

// UnpremultiplyByte divides alpha a out of the byte c, rounding to the nearest byte within 255, as Blender divides the alpha out of an 8-bit image stored premultiplied: a colour where the alpha is zero comes out full.
func UnpremultiplyByte(c, a uint32) uint32 {
	switch {
	case a == 0 && c == 0:
		return 0
	case a == 0:
		return 255
	}
	return min((c*255+a/2)/a, 255)
}
