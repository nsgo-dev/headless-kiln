package mediastoreshots

import (
	"errors"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Layout geometry. Fractions without a noted base are of the canvas's short side.
const (
	// marginFrac is the safe text margin on every side.
	marginFrac = 0.06
	// gapFrac separates the caption band from the frame, and the caption from the subtitle.
	gapFrac = 0.03
	// bandPortrait and bandLandscape are the caption band's height, as a fraction of the canvas height.
	bandPortrait  = 0.19
	bandLandscape = 0.24
	// captionShare is the caption's part of the band when there is a subtitle.
	captionShare = 0.64
	// The caption and subtitle em sizes shrink from max toward min to fit.
	captionMax, captionMin   = 0.08, 0.032
	subtitleMax, subtitleMin = 0.046, 0.024
	captionLines             = 3
	subtitleLines            = 2
	// bezelPhone and bezelTablet are the bezel's width as a fraction of the screen's short side, and radiusPhone and radiusTablet the body's corner radius as one of its short side.
	bezelPhone, bezelTablet   = 0.035, 0.05
	radiusPhone, radiusTablet = 0.13, 0.06
	// frameRadius rounds a frame shown without a device, as a fraction of its short side.
	frameRadius = 0.025
)

// Bezel colours: the body, the thin lighter rim around it and the camera dot.
var (
	bezelBody   = color.RGBA{R: 13, G: 15, B: 19, A: 255}
	bezelRim    = color.RGBA{R: 74, G: 80, B: 92, A: 255}
	bezelCamera = color.RGBA{R: 38, G: 42, B: 51, A: 255}
)

// Layout is where a screenshot's parts go on its w×h canvas.
type Layout struct {
	W, H int
	// Safe is inset by the text margin; Band is the top of it the caption and subtitle share, and CaptionBox and SubtitleBox their boxes in it, empty when the shot has no such text.
	Safe, Band, CaptionBox, SubtitleBox image.Rectangle
	// Region is the rest of Safe below the band, which the device or frame is fitted into.
	Region image.Rectangle
	// CaptionMax, CaptionMin, SubtitleMax and SubtitleMin are the em sizes the text shrinks between.
	CaptionMax, CaptionMin, SubtitleMax, SubtitleMin float64
}

// PlanLayout lays a w×h canvas out for a caption and a subtitle, either of which may be absent: the caption band at the top of the safe area, the frame below it.
func PlanLayout(w, h int, caption, subtitle bool) Layout {
	s := float64(min(w, h))
	m := int(math.Round(marginFrac * s))
	gap := int(math.Round(gapFrac * s))
	l := Layout{W: w, H: h, Safe: image.Rect(m, m, w-m, h-m),
		CaptionMax: math.Round(captionMax * s), CaptionMin: math.Round(captionMin * s),
		SubtitleMax: math.Round(subtitleMax * s), SubtitleMin: math.Round(subtitleMin * s)}
	if !caption && !subtitle {
		l.Region = l.Safe
		return l
	}
	frac := bandPortrait
	if w > h {
		frac = bandLandscape
	}
	bh := int(math.Round(frac * float64(h)))
	l.Band = image.Rect(l.Safe.Min.X, l.Safe.Min.Y, l.Safe.Max.X, l.Safe.Min.Y+bh)
	l.Region = image.Rect(l.Safe.Min.X, l.Band.Max.Y+gap, l.Safe.Max.X, l.Safe.Max.Y)
	switch {
	case caption && subtitle:
		ch := int(math.Round(captionShare * float64(bh)))
		l.CaptionBox = image.Rect(l.Band.Min.X, l.Band.Min.Y, l.Band.Max.X, l.Band.Min.Y+ch)
		l.SubtitleBox = image.Rect(l.Band.Min.X, min(l.CaptionBox.Max.Y+gap/2, l.Band.Max.Y), l.Band.Max.X, l.Band.Max.Y)
	case caption:
		l.CaptionBox = l.Band
	default:
		l.SubtitleBox = l.Band
	}
	return l
}

// Text is a laid-out caption or subtitle: its fit and the bounds of its drawn pixels on the canvas, empty when there is no text.
type Text struct {
	Fit    localize.Fit
	Bounds image.Rectangle
}

// Composed is one laid-out screenshot.
type Composed struct {
	Img    *image.RGBA
	Layout Layout
	// Caption and Subtitle are the drawn text.
	Caption, Subtitle Text
	// Body bounds the device, bezel included, or the bare frame; Screen is where the frame is drawn.
	Body, Screen image.Rectangle
}

// Compose lays frame out on a canvas of t's size under caption and subtitle, drawn with chain in sh's colours over sh's background, inside a bezel of t's shape when sh.Device is set. frame is opaque and premultiplied.
func Compose(t Target, frame *image.RGBA, sh Shot, caption, subtitle string, chain *localize.Chain) (Composed, error) {
	if frame.Rect.Empty() {
		return Composed{}, errors.New("the frame is empty")
	}
	w, h := t.Size()
	l := PlanLayout(w, h, caption != "", subtitle != "")
	img := sh.Background.Opaque(w, h)
	c := Composed{Img: img, Layout: l}
	k, radius := 0.0, frameRadius
	if sh.Device {
		k, radius = bezelPhone, radiusPhone
		if t.Bezel == BezelTablet {
			k, radius = bezelTablet, radiusTablet
		}
	}
	body, screen, bezel := fitBody(l.Region, frame.Rect.Dx(), frame.Rect.Dy(), k)
	c.Body, c.Screen = body, screen
	if sh.Device {
		rb := radius * float64(min(body.Dx(), body.Dy()))
		rim := max(1, int(math.Round(0.12*float64(bezel))))
		fillRound(img, body, rb, bezelRim)
		fillRound(img, body.Inset(rim), rb-float64(rim), bezelBody)
		drawScreen(img, screen, max(0, rb-float64(bezel)), frame)
		if bezel >= 6 {
			r := 0.28 * float64(bezel)
			cx, cy := float64(body.Min.X+body.Max.X)/2, float64(body.Min.Y)+float64(bezel)/2
			if body.Dx() > body.Dy() {
				cx, cy = float64(body.Min.X)+float64(bezel)/2, float64(body.Min.Y+body.Max.Y)/2
			}
			fillDisc(img, cx, cy, r, bezelCamera)
		}
	} else {
		drawScreen(img, screen, radius*float64(min(screen.Dx(), screen.Dy())), frame)
	}
	var err error
	if c.Caption, err = drawText(img, chain, caption, l.CaptionBox, l.CaptionMin, l.CaptionMax, captionLines, textVAlign(l.SubtitleBox.Empty(), localize.VAlignBottom), sh.Color); err != nil {
		return Composed{}, err
	}
	if c.Subtitle, err = drawText(img, chain, subtitle, l.SubtitleBox, l.SubtitleMin, l.SubtitleMax, subtitleLines, textVAlign(l.CaptionBox.Empty(), localize.VAlignTop), sh.SubColor); err != nil {
		return Composed{}, err
	}
	return c, nil
}

// fitBody fits the largest device into region whose screen has the frame's fw:fh aspect and whose bezel is k of the screen's short side, centred; k 0 is the bare frame. It returns the body, the screen and the bezel width in pixels.
func fitBody(region image.Rectangle, fw, fh int, k float64) (image.Rectangle, image.Rectangle, int) {
	fa := float64(fw) / float64(fh)
	m := math.Min(fa, 1)
	sh := math.Min(float64(region.Dx())/(fa+2*k*m), float64(region.Dy())/(1+2*k*m))
	bezel := int(math.Round(k * m * sh))
	sw, shh := max(1, int(math.Floor(fa*sh))), max(1, int(math.Floor(sh)))
	bw, bh := min(sw+2*bezel, region.Dx()), min(shh+2*bezel, region.Dy())
	sw, shh = bw-2*bezel, bh-2*bezel
	x0 := region.Min.X + (region.Dx()-bw)/2
	y0 := region.Min.Y + (region.Dy()-bh)/2
	body := image.Rect(x0, y0, x0+bw, y0+bh)
	return body, image.Rect(x0+bezel, y0+bezel, x0+bezel+sw, y0+bezel+shh), bezel
}

// drawScreen resamples frame to screen and draws it with its corners rounded by radius.
func drawScreen(img *image.RGBA, screen image.Rectangle, radius float64, frame *image.RGBA) {
	layer := image.NewRGBA(image.Rect(0, 0, screen.Dx(), screen.Dy()))
	mediatexdelight.ResampleRGBA(layer, layer.Rect, frame, frame.Rect)
	for y := screen.Min.Y; y < screen.Max.Y; y++ {
		for x := screen.Min.X; x < screen.Max.X; x++ {
			a := roundCoverage(screen, radius, x, y)
			if a == 0 {
				continue
			}
			src := layer.Pix[layer.PixOffset(x-screen.Min.X, y-screen.Min.Y):]
			blend(img, x, y, src[0], src[1], src[2], a)
		}
	}
}

// fillRound fills r with its corners rounded by radius in c, antialiased.
func fillRound(img *image.RGBA, r image.Rectangle, radius float64, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a := roundCoverage(r, radius, x, y); a > 0 {
				blend(img, x, y, c.R, c.G, c.B, a)
			}
		}
	}
}

// fillDisc fills the disc of radius r around (cx, cy) in c, antialiased.
func fillDisc(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	for y := int(math.Floor(cy - r - 1)); y <= int(math.Ceil(cy+r+1)); y++ {
		for x := int(math.Floor(cx - r - 1)); x <= int(math.Ceil(cx+r+1)); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) - r
			if a := math.Min(1, math.Max(0, 0.5-d)); a > 0 && image.Pt(x, y).In(img.Rect) {
				blend(img, x, y, c.R, c.G, c.B, a)
			}
		}
	}
}

// roundCoverage is how much of pixel (x, y) lies inside r with its corners rounded by radius, from the signed distance of the pixel's centre.
func roundCoverage(r image.Rectangle, radius float64, x, y int) float64 {
	hw, hh := float64(r.Dx())/2, float64(r.Dy())/2
	radius = math.Max(0, math.Min(radius, math.Min(hw, hh)))
	qx := math.Abs(float64(x)+0.5-(float64(r.Min.X)+hw)) - (hw - radius)
	qy := math.Abs(float64(y)+0.5-(float64(r.Min.Y)+hh)) - (hh - radius)
	d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - radius
	return math.Min(1, math.Max(0, 0.5-d))
}

// blend mixes the opaque colour (r, g, b) over the opaque pixel (x, y) by a.
func blend(img *image.RGBA, x, y int, r, g, b uint8, a float64) {
	p := img.Pix[img.PixOffset(x, y):]
	for i, v := range [3]uint8{r, g, b} {
		p[i] = uint8(math.Round(float64(p[i]) + (float64(v)-float64(p[i]))*a))
	}
	p[3] = 255
}

// textVAlign centres text alone in the band and otherwise pushes it to the other text's side, so the caption and subtitle read as one block.
func textVAlign(alone bool, paired string) string {
	if alone {
		return localize.VAlignMiddle
	}
	return paired
}

// drawText fits text into box between minSize and maxSize em pixels in at most lines lines, centred horizontally and placed vertically by valign, and paints it in c. Text that does not fit even at minSize is drawn at minSize, cut to the box, with Fit.Overflow set.
func drawText(img *image.RGBA, chain *localize.Chain, text string, box image.Rectangle, minSize, maxSize float64, lines int, valign string, c color.RGBA) (Text, error) {
	if text == "" || box.Empty() {
		return Text{}, nil
	}
	fit, err := localize.Layout(chain, text, localize.Style{Width: float64(box.Dx()), Height: float64(box.Dy()), MinSize: minSize, MaxSize: maxSize, Align: localize.AlignCenter, VAlign: valign, MaxLines: lines, LineSpacing: 1})
	if err != nil {
		return Text{}, err
	}
	mask := localize.Coverage(chain, fit, box.Dx(), box.Dy(), 0, 0)
	// The canvas is opaque, so its premultiplied pixels are also straight ones.
	localize.Paint(&image.NRGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}, mask, box.Min, color.NRGBA(c))
	return Text{Fit: fit, Bounds: alphaBounds(mask).Add(box.Min)}, nil
}

// alphaBounds bounds m's pixels that are not fully transparent.
func alphaBounds(m *image.Alpha) image.Rectangle {
	var r image.Rectangle
	b := m.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if m.Pix[m.PixOffset(x, y)] != 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}
