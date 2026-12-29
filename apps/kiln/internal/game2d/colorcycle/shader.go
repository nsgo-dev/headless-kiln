package colorcycle

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/shadertemplate"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

var templates = shadertemplate.Must(shadertemplate.New("").Funcs(shadertemplate.FuncMap{"f": wgslFloat}).ParseFS(templateFS, "templates/*.tmpl"))

// wgslFloat writes v as a float literal both WGSL and GLSL read, always with a decimal point.
func wgslFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 32)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

// ShaderRange is a range as the shaders embed it.
type ShaderRange struct {
	Start, End, Len int
	Rate            float64
	// Mode is 0 forward, 1 reverse and 2 ping-pong.
	Mode int
}

// ShaderParams is what a generated shader embeds: the ranges, whether they blend, and the names of the textures it reads, for its comments.
type ShaderParams struct {
	Ranges      []ShaderRange
	Blend       bool
	PaletteSize int
	LoopSeconds float64
	IndexFile   string
	PaletteFile string
}

// Params returns the shader parameters of c, whose loop is LoopSeconds(limit), naming its textures indexFile and paletteFile.
func (c Cycle) Params(limit int, indexFile, paletteFile string) ShaderParams {
	p := ShaderParams{Blend: c.Blend, PaletteSize: len(c.Palette), LoopSeconds: c.LoopSeconds(limit), IndexFile: indexFile, PaletteFile: paletteFile}
	for _, r := range c.Ranges {
		p.Ranges = append(p.Ranges, ShaderRange{Start: r.Start, End: r.End, Len: r.Len(), Rate: r.Rate.Float(), Mode: int(r.Dir)})
	}
	return p
}

// WGSL returns an NSGo Game custom material that cycles p on the GPU: it reads each texel's palette index from the cycle_index texture, looks the cycled colour up in the cycle_palette texture at cycle_offset + cycle_speed * the scene time (frame.time), and draws it unlit, discarding colours less than half opaque.
func WGSL(p ShaderParams) ([]byte, error) { return execute("colorcycle.wgsl.tmpl", p) }

// Godot returns a Godot 4 canvas_item shader that cycles p on the GPU, reading palette indices from the node's texture and colours from the cycle_palette uniform.
func Godot(p ShaderParams) ([]byte, error) { return execute("colorcycle.gdshader.tmpl", p) }

func execute(name string, p ShaderParams) ([]byte, error) {
	var b bytes.Buffer
	if err := templates.ExecuteTemplate(&b, name, p); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// IndexTexture returns img's palette indices as an opaque grey image whose red, green and blue are each pixel's index, for the shaders' cycle_index.
func IndexTexture(img *image.Paletted) *image.NRGBA {
	b := img.Rect
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			i := img.Pix[img.PixOffset(b.Min.X+x, b.Min.Y+y)]
			p := out.Pix[out.PixOffset(x, y):][:4]
			p[0], p[1], p[2], p[3] = i, i, i, 255
		}
	}
	return out
}

// PaletteTexture returns pal as one row of pixels, for the shaders' cycle_palette.
func PaletteTexture(pal []color.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, len(pal), 1))
	for i, c := range pal {
		out.SetNRGBA(i, 0, c)
	}
	return out
}
