// Package mediaappicon lays a rendered subject out as an app's icon set for every platform NSGo's icon config names (project.Icons in github.com/nsgo-dev/nsgo/project): the shared square PNG, a macOS tile and its .icns, watchOS, Windows, Linux, the Android adaptive layers with their monochrome and legacy bitmap, and an Apple TV .brandassets folder. It backs kiln appicon.
package mediaappicon

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Output sizes in pixels, as NSGo v0.7.0's nsgo command reads them (cmd/nsgo/icon.go).
const (
	// MasterSize is the shared PNG's, the macOS tile's and watchOS's edge: NSGo scales every Apple icon from 1024.
	MasterSize = 1024
	// WindowsSize is the largest size NSGo writes into a Windows .ico (windowsIconSizes).
	WindowsSize = 256
	// LinuxSize is the size NSGo installs a Linux icon at (writeLinuxIcon).
	LinuxSize = 512
	// AndroidLayer is an adaptive icon layer's edge: 108 dp at xxxhdpi (adaptiveLayerSize).
	AndroidLayer = 432
	// AndroidViewport is the 72 dp of a layer a launcher shows.
	AndroidViewport = 288
	// AndroidSafe is the diameter of the 66 dp circle no launcher mask cuts into.
	AndroidSafe = 264
	// AndroidLegacy is a legacy launcher bitmap's edge, apk.IconSize.
	AndroidLegacy = 192
)

// Safe areas, as fractions of the canvas, that the subject (with its outline and shadow) is fitted into before -pad.
const (
	// squareSafe keeps the subject of the full-bleed PNG clear of the rounded corners iOS and launchers cut.
	squareSafe = 0.8
	// macTile is the macOS Big Sur grid: an 824 px tile with 185.4 px corners centred on 1024.
	macTile       = 824.0 / 1024
	macTileRadius = 185.4 / 1024
	// watchSafe is the circle within watchOS's circular mask that the subject stays inside.
	watchSafe = 0.8
	// tvSafeW and tvSafeH are the part of an Apple TV image the subject fills, leaving room for the focus parallax.
	tvSafeW = 0.8
	tvSafeH = 0.75
)

// Options configures a set.
type Options struct {
	// Pad is the fractional margin, on each side, between the subject and each output's safe area, in [0, 0.45].
	Pad float64
	// Background fills the opaque layers.
	Background Background
}

// Set is one subject laid out for every platform.
type Set struct {
	// PNG is the shared square fallback (icon.png): the background with the subject.
	PNG *image.RGBA
	// MacOS is the macOS tile on a transparent 1024 canvas, also written as the .icns.
	MacOS *image.RGBA
	// WatchOS is an opaque square whose subject stays inside the watch's circle.
	WatchOS *image.RGBA
	// Windows is the subject alone on transparency.
	Windows *image.RGBA
	// Linux is the macOS tile at Linux's size.
	Linux *image.RGBA
	// Foreground, Background and Monochrome are the Android adaptive layers; Legacy is the bitmap older launchers show.
	Foreground, Background, Monochrome, Legacy *image.RGBA
	// TV are the Apple TV .brandassets images by their path inside the folder.
	TV []TVImage
}

// TVImage is one image of the Apple TV brand assets.
type TVImage struct {
	Path string
	Img  *image.RGBA
}

// subject is the composed item, with outline and shadow, and its silhouette without the shadow, on the same square canvas.
type subject struct {
	item, silhouette *image.RGBA
	// box is the region of the canvas, centred on the canvas centre, that holds every visible pixel of item.
	box image.Rectangle
}

// ErrEmpty is returned when the render has no visible pixel.
var ErrEmpty = errors.New("the render has no visible pixel")

// Compose frames raw, a transparent render, with kiln icon's outline and drop shadow at the given options, for Build to lay out; icon's Size is the canvas edge it works at.
func Compose(raw *image.RGBA, icon mediatexdelight.IconOptions) (item, silhouette *image.RGBA) {
	icon.Trim = true
	icon.Pad = 0.12
	icon.Rarity = mediatexdelight.IconRarityNone
	item, _ = mediatexdelight.ComposeIcon(raw, icon)
	icon.DropShadow = false
	silhouette, _ = mediatexdelight.ComposeIcon(raw, icon)
	return item, silhouette
}

// Build lays out item and silhouette, as Compose returns them, as every platform's icon.
func Build(item, silhouette *image.RGBA, opts Options) (*Set, error) {
	if item.Bounds() != silhouette.Bounds() || item.Bounds().Min != (image.Point{}) {
		return nil, errors.New("appicon: item and silhouette must share a canvas at the origin")
	}
	sub := subject{item: item, silhouette: silhouette}
	b := mediatexdelight.AlphaBounds(item, 0)
	if b.Empty() {
		return nil, ErrEmpty
	}
	// Centre the box on the canvas so the subject keeps its place and its shadow falls to the right and down.
	cx, cy := item.Bounds().Dx()/2, item.Bounds().Dy()/2
	hx := max(cx-b.Min.X, b.Max.X-cx)
	hy := max(cy-b.Min.Y, b.Max.Y-cy)
	sub.box = image.Rect(cx-hx, cy-hy, cx+hx, cy+hy).Intersect(item.Bounds())

	pad := min(max(opts.Pad, 0), 0.45)
	bg := opts.Background
	s := &Set{}

	s.PNG = bg.Fill(MasterSize, MasterSize)
	over(s.PNG, sub.place(MasterSize, MasterSize, rectFrame(squareSafe*MasterSize, squareSafe*MasterSize), pad, false))

	s.MacOS = tile(MasterSize, bg, sub, pad)
	s.Linux = tile(LinuxSize, bg, sub, pad)

	s.WatchOS = bg.Opaque(MasterSize, MasterSize)
	over(s.WatchOS, sub.place(MasterSize, MasterSize, circleFrame(watchSafe*MasterSize), pad, false))

	s.Windows = sub.place(WindowsSize, WindowsSize, rectFrame(WindowsSize, WindowsSize), pad, false)

	safe := circleFrame(AndroidSafe)
	s.Foreground = sub.place(AndroidLayer, AndroidLayer, safe, pad, false)
	s.Monochrome = sub.place(AndroidLayer, AndroidLayer, safe, pad, true)
	s.Background = bg.Opaque(AndroidLayer, AndroidLayer)
	s.Legacy = legacy(s.Background, s.Foreground)

	for _, t := range tvImages {
		for _, scale := range t.scales {
			w, h := t.w*scale, t.h*scale
			front := sub.place(w, h, rectFrame(tvSafeW*float64(w), tvSafeH*float64(h)), pad, false)
			suffix := fmt.Sprintf("@%dx.png", scale)
			if t.stack {
				dir := t.dir + ".imagestack/"
				s.TV = append(s.TV,
					TVImage{dir + "Front.imagestacklayer/Content.imageset/front" + suffix, front},
					TVImage{dir + "Back.imagestacklayer/Content.imageset/back" + suffix, bg.Opaque(w, h)})
				continue
			}
			shelf := bg.Opaque(w, h)
			over(shelf, front)
			s.TV = append(s.TV, TVImage{t.dir + ".imageset/shelf" + suffix, shelf})
		}
	}
	return s, nil
}

// tvImage is one of the image sets an Apple TV's brand assets hold, as NSGo's writeTVBrandAssets lays them out.
type tvImage struct {
	dir    string
	idiom  string
	role   string
	w, h   int
	scales []int
	stack  bool
}

var tvImages = []tvImage{
	{dir: "App Icon - App Store", idiom: "tv-marketing", role: "primary-app-icon", w: 1280, h: 768, scales: []int{1}, stack: true},
	{dir: "App Icon", idiom: "tv", role: "primary-app-icon", w: 400, h: 240, scales: []int{1, 2}, stack: true},
	{dir: "Top Shelf Image Wide", idiom: "tv", role: "top-shelf-image-wide", w: 2320, h: 720, scales: []int{1, 2}},
	{dir: "Top Shelf Image", idiom: "tv", role: "top-shelf-image", w: 1920, h: 720, scales: []int{1, 2}},
}

// frame is a safe area centred on its canvas: a w×h rectangle, or a circle of diameter w.
type frame struct {
	w, h   float64
	circle bool
}

func rectFrame(w, h float64) frame { return frame{w: w, h: h} }
func circleFrame(d float64) frame  { return frame{w: d, h: d, circle: true} }

// place draws the subject, or its white silhouette, scaled to fit f shrunk by pad and centred on a transparent w×h canvas.
func (s subject) place(w, h int, f frame, pad float64, mono bool) *image.RGBA {
	k := 1 - 2*pad
	bw, bh := float64(s.box.Dx()), float64(s.box.Dy())
	// Leave a pixel for rounding the destination rectangle.
	fw, fh := f.w*k-2, f.h*k-2
	var scale float64
	if f.circle {
		scale = fw / math.Hypot(bw, bh)
	} else {
		scale = math.Min(fw/bw, fh/bh)
	}
	dw := max(1, min(w, int(math.Floor(bw*scale))))
	dh := max(1, min(h, int(math.Floor(bh*scale))))
	dx, dy := (w-dw)/2, (h-dh)/2
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	src := s.item
	if mono {
		src = s.silhouette
	}
	mediatexdelight.ResampleRGBA(dst, image.Rect(dx, dy, dx+dw, dy+dh), src, s.box)
	if mono {
		for i := 0; i < len(dst.Pix); i += 4 {
			a := dst.Pix[i+3]
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2] = a, a, a
		}
	}
	return dst
}

// tile draws the macOS grid's rounded tile of the background on a transparent edge×edge canvas with the subject inside it; with no background the subject stands alone at the tile's size.
func tile(edge int, bg Background, sub subject, pad float64) *image.RGBA {
	e := float64(edge)
	out := image.NewRGBA(image.Rect(0, 0, edge, edge))
	if bg.Kind != None {
		size := int(math.Round(macTile * e))
		at := (edge - size) / 2
		fill := bg.Fill(size, size)
		mask := roundedRectMask(size, macTileRadius*e)
		for y := range size {
			for x := range size {
				m := mask[y*size+x]
				if m == 0 {
					continue
				}
				so := fill.PixOffset(x, y)
				do := out.PixOffset(at+x, at+y)
				for c := range 4 {
					out.Pix[do+c] = uint8((uint32(fill.Pix[so+c])*uint32(m) + 127) / 255)
				}
			}
		}
	}
	over(out, sub.place(edge, edge, rectFrame(squareSafe*macTile*e, squareSafe*macTile*e), pad, false))
	return out
}

// legacy is the launcher bitmap older Android versions show: the adaptive layers within the 72 dp viewport, in a circle.
func legacy(bg, fg *image.RGBA) *image.RGBA {
	full := image.NewRGBA(bg.Rect)
	copy(full.Pix, bg.Pix)
	over(full, fg)
	inset := (AndroidLayer - AndroidViewport) / 2
	out := image.NewRGBA(image.Rect(0, 0, AndroidLegacy, AndroidLegacy))
	mediatexdelight.ResampleRGBA(out, out.Rect, full, image.Rect(inset, inset, inset+AndroidViewport, inset+AndroidViewport))
	applyMask(out, maskImage(Circle, AndroidLegacy))
	return out
}

// over composites src over dst in place.
func over(dst, src *image.RGBA) { mediatexdelight.CompositeOver(dst, src) }

// applyMask multiplies img's premultiplied pixels by mask, one byte per pixel.
func applyMask(img *image.RGBA, mask []uint8) {
	for i, m := range mask {
		if m == 255 {
			continue
		}
		for c := range 4 {
			img.Pix[i*4+c] = uint8((uint32(img.Pix[i*4+c])*uint32(m) + 127) / 255)
		}
	}
}

// roundedRectMask is the coverage of a size×size square with corners of radius r, supersampled 4×4.
func roundedRectMask(size int, r float64) []uint8 {
	s := float64(size)
	return coverage(size, func(x, y float64) bool {
		cx := math.Max(math.Max(r-x, x-(s-r)), 0)
		cy := math.Max(math.Max(r-y, y-(s-r)), 0)
		return cx*cx+cy*cy <= r*r
	})
}

// coverage samples inside at 4×4 points per pixel of a size×size grid.
func coverage(size int, inside func(x, y float64) bool) []uint8 {
	out := make([]uint8, size*size)
	for y := range size {
		for x := range size {
			n := 0
			for sy := range 4 {
				for sx := range 4 {
					if inside(float64(x)+(float64(sx)+0.5)/4, float64(y)+(float64(sy)+0.5)/4) {
						n++
					}
				}
			}
			out[y*size+x] = uint8((n*255 + 8) / 16)
		}
	}
	return out
}

// white is the backdrop of layers that must be opaque when there is no background, as NSGo lays transparent iOS art on white.
var white = color.RGBA{R: 255, G: 255, B: 255, A: 255}
