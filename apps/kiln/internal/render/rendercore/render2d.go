package rendercore

import (
	"image"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/softraster"
	"github.com/nsgo-dev/nsgo/core"
)

// Options2D configures Frame2D.
type Options2D struct {
	// W and H are the output size in pixels; SS renders at W*SS x H*SS and box-averages each SSxSS block, as Session does.
	W, H, SS int
	// Transparent leaves the background at alpha 0: the scene's backgroundColor is not painted and nothing clears the frame.
	Transparent bool
}

// Frame2D draws the built 2D scene b at its current pose into a core.Drawing and rasterizes it with softraster.RenderOps, NSGo Game's deterministic software canvas rasterizer (the one behind its golden tests), which needs no window or GPU. It does not use sceneformat.RenderBuilt, which rasterizes with softraster.Rasterize, the screenshot rasterizer that skips vertices and so polygon2d and line2d objects. The scene's virtual viewport (virtualWidth x virtualHeight) is scaled uniformly to fit the output and centred, letterboxed in the background color, as `game capture` frames a shot; a scene without a virtual size draws in output pixels. The background is the scene's backgroundColor, else ClearColor, or alpha 0 with Transparent. The second result is the background the frame was cleared to, which an empty frame consists of.
func Frame2D(b *sceneformat.BuiltScene, o Options2D) (*image.RGBA, core.Color) {
	ss := max(o.SS, 1)
	w, h := o.W*ss, o.H*ss
	bg := ClearColor
	if b.HasBackground {
		bg = b.BackgroundColor
	}
	if o.Transparent {
		bg = core.Transparent
		if b.HasBackground {
			b.HasBackground = false
			defer func() { b.HasBackground = true }()
		}
	}
	var d core.Drawing
	var vw, vh float32
	if b.Doc != nil {
		vw, vh = b.Doc.VirtualWidth, b.Doc.VirtualHeight
	}
	if vw > 0 && vh > 0 {
		scale := min(float64(w)/float64(vw), float64(h)/float64(vh))
		ox := (float64(w) - float64(vw)*scale) * 0.5
		oy := (float64(h) - float64(vh)*scale) * 0.5
		d.Save().Translate(float32(ox), float32(oy)).Scale(float32(scale), float32(scale))
		b.Draw(&d)
		d.Restore()
	} else {
		b.Draw(&d)
	}
	return RasterDrawing(&d, o.W, o.H, ss, bg), bg
}

// RasterDrawing rasterizes d, drawn in pixels of a w*ss x h*ss frame, with the softraster rasterizer Frame2D uses, over bg, and box-averages each ss x ss block down to w x h. It draws art made in code, such as a face's parts, at the resolution it is used at.
func RasterDrawing(d *core.Drawing, w, h, ss int, bg core.Color) *image.RGBA {
	ss = max(ss, 1)
	img := softraster.RenderOps(w*ss, h*ss, d, softraster.Options{Background: Rgba8(bg)})
	return Downsample(img, ss)
}

// Blank2D reports whether every pixel of img is bg, the background Frame2D cleared it to: the frame drew nothing.
func Blank2D(img *image.RGBA, bg core.Color) bool {
	return Uniform(img, Rgba8(bg))
}
