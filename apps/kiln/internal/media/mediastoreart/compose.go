package mediastoreart

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaappicon"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// subjectThreshold is the alpha above which a pixel counts as the subject's.
const subjectThreshold = 8

// KeyArt is one view and aspect's render.
type KeyArt struct {
	Plan Plan
	// Subject is the subject alone on transparency, from the plan's camera; it locates the subject and, without Scene, is what assets show.
	Subject *image.RGBA
	// Scene is the whole scene from the same camera, opaque, or nil to show Subject over the background.
	Scene *image.RGBA
}

// Inputs is what Build lays out.
type Inputs struct {
	// Art holds a render for every view and aspect the specs use.
	Art map[ArtKey]*KeyArt
	// Background fills assets when the key art has no Scene.
	Background mediaappicon.Background
	// Logo is the trimmed logo, premultiplied, or nil for none.
	Logo *image.RGBA
	// LogoShadow draws a soft shadow under the logo on key art.
	LogoShadow bool
}

// Asset is one laid-out image.
type Asset struct {
	Spec Spec
	Img  *image.RGBA
	// SubjectRect and LogoRect bound the visible subject and logo pixels; empty when the asset shows neither.
	SubjectRect, LogoRect image.Rectangle
	// Data is the encoded file once Encode has run.
	Data []byte
}

// ErrEmpty is returned when a key art render shows no subject.
var ErrEmpty = errors.New("the subject render has no visible pixel")

// Build lays every spec out from in.
func Build(in Inputs, specs []Spec) ([]Asset, error) {
	if in.Background.Kind == mediaappicon.None {
		for _, a := range in.Art {
			if a.Scene == nil {
				return nil, errors.New("storeart: assets are opaque, so key art without a scene needs a background")
			}
		}
	}
	bounds := map[ArtKey]image.Rectangle{}
	for k, a := range in.Art {
		b := mediatexdelight.AlphaBounds(a.Subject, subjectThreshold)
		if b.Empty() {
			return nil, fmt.Errorf("view %d %s key art: %w", k.View, k.Aspect, ErrEmpty)
		}
		if a.Scene != nil && a.Scene.Rect != a.Subject.Rect {
			return nil, fmt.Errorf("storeart: view %d %s scene and subject renders differ in size", k.View, k.Aspect)
		}
		bounds[k] = b
	}
	out := make([]Asset, 0, len(specs))
	for _, sp := range specs {
		as := Asset{Spec: sp}
		if sp.Aspect == "" {
			as.Img = image.NewRGBA(image.Rect(0, 0, sp.W, sp.H))
		} else {
			k := ArtKey{View: sp.View, Aspect: sp.Aspect}
			art, ok := in.Art[k]
			if !ok {
				return nil, fmt.Errorf("storeart: no view %d %s key art for %s", sp.View, sp.Aspect, sp.Key)
			}
			as.Img, as.SubjectRect = cut(sp, art, bounds[k], in.Background)
		}
		if in.Logo != nil && !sp.Logo.Empty() {
			as.LogoRect = placeLogo(as.Img, sp.Logo.Px(sp.W, sp.H), in.Logo, in.LogoShadow && sp.Aspect != "", sp.LogoRule == LogoOnly)
		}
		out = append(out, as)
	}
	return out, nil
}

// cut reframes art for sp: the subject, bounded by sb in the render, is scaled to fit sp's subject box and centred in it, and the window of the render that maps onto the asset is resampled to its size. A transparent asset shows the subject alone, inside its badge frame for a badge. The fit leaves a render pixel around sb, which is how far the bilinear filter spreads the subject's edge when the render is enlarged.
func cut(sp Spec, art *KeyArt, sb image.Rectangle, bg mediaappicon.Background) (*image.RGBA, image.Rectangle) {
	box := sp.Subject.Px(sp.W, sp.H)
	k := math.Min(float64(box.Dx())/float64(sb.Dx()+2), float64(box.Dy())/float64(sb.Dy()+2))
	scx, scy := float64(sb.Min.X+sb.Max.X)/2, float64(sb.Min.Y+sb.Max.Y)/2
	bcx, bcy := float64(box.Min.X+box.Max.X)/2, float64(box.Min.Y+box.Max.Y)/2
	ox, oy := scx-bcx/k, scy-bcy/k
	win := image.Rect(int(math.Round(ox)), int(math.Round(oy)), int(math.Round(ox+float64(sp.W)/k)), int(math.Round(oy+float64(sp.H)/k)))

	subject := image.NewRGBA(image.Rect(0, 0, sp.W, sp.H))
	mediatexdelight.ResampleRGBA(subject, subject.Rect, window(art.Subject, win, false), image.Rect(0, 0, win.Dx(), win.Dy()))
	var img *image.RGBA
	switch {
	case sp.Badge > 0:
		img = badgeFrame(sp.W, sp.H, sp.Badge)
		mediatexdelight.CompositeOver(img, subject)
	case sp.Transparent:
		img = subject
	case art.Scene != nil:
		img = image.NewRGBA(subject.Rect)
		mediatexdelight.ResampleRGBA(img, img.Rect, window(art.Scene, win, true), image.Rect(0, 0, win.Dx(), win.Dy()))
	default:
		img = bg.Opaque(sp.W, sp.H)
		mediatexdelight.CompositeOver(img, subject)
	}
	if sp.Dim > 0 && sp.Dim < 1 {
		dim(img, sp.Dim)
	}
	if sp.Fade {
		fadeEdges(img)
	}
	return img, mediatexdelight.AlphaBounds(subject, subjectThreshold)
}

// window copies r of src into a new image at the origin; pixels outside src repeat its edge when clamp is set and are transparent otherwise.
func window(src *image.RGBA, r image.Rectangle, clamp bool) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	b := src.Rect
	for y := range r.Dy() {
		sy := r.Min.Y + y
		if !clamp && (sy < b.Min.Y || sy >= b.Max.Y) {
			continue
		}
		sy = min(max(sy, b.Min.Y), b.Max.Y-1)
		for x := range r.Dx() {
			sx := r.Min.X + x
			if !clamp && (sx < b.Min.X || sx >= b.Max.X) {
				continue
			}
			sx = min(max(sx, b.Min.X), b.Max.X-1)
			copy(out.Pix[out.PixOffset(x, y):out.PixOffset(x, y)+4], src.Pix[src.PixOffset(sx, sy):src.PixOffset(sx, sy)+4])
		}
	}
	return out
}

// dim scales img's colour by f, keeping alpha.
func dim(img *image.RGBA, f float64) {
	for i := 0; i < len(img.Pix); i += 4 {
		for c := range 3 {
			img.Pix[i+c] = uint8(math.Round(float64(img.Pix[i+c]) * f))
		}
	}
}

// placeLogo fits logo into box on dst, keeping its aspect and centring it; exact makes the logo span the box's full width or height, as Steam's library logo must. It returns the logo's visible bounds.
func placeLogo(dst *image.RGBA, box image.Rectangle, logo *image.RGBA, shadow, exact bool) image.Rectangle {
	lw, lh := float64(logo.Rect.Dx()), float64(logo.Rect.Dy())
	var ext mediatexdelight.ShadowExtent
	fit := box
	if shadow {
		e := max(1, int(math.Round(0.03*float64(box.Dy()))))
		ext = mediatexdelight.ShadowExtent{OffX: max(1, e/2), OffY: max(1, e*2/3), Blur: e}
		fit = image.Rect(box.Min.X+ext.Blur, box.Min.Y+ext.Blur, box.Max.X-ext.Blur-ext.OffX, box.Max.Y-ext.Blur-ext.OffY)
	}
	s := math.Min(float64(fit.Dx())/lw, float64(fit.Dy())/lh)
	dw, dh := int(math.Floor(lw*s)), int(math.Floor(lh*s))
	if exact {
		if float64(fit.Dx())/lw <= float64(fit.Dy())/lh {
			dw = fit.Dx()
		} else {
			dh = fit.Dy()
		}
	}
	dw, dh = max(1, min(dw, fit.Dx())), max(1, min(dh, fit.Dy()))
	at := image.Pt(fit.Min.X+(fit.Dx()-dw)/2, fit.Min.Y+(fit.Dy()-dh)/2)
	layer := image.NewRGBA(dst.Rect)
	mediatexdelight.ResampleRGBA(layer, image.Rectangle{Min: at, Max: at.Add(image.Pt(dw, dh))}, logo, logo.Rect)
	placed := mediatexdelight.AlphaBounds(layer, subjectThreshold)
	if shadow {
		layer = mediatexdelight.IconDropShadow(layer, ext)
	}
	mediatexdelight.CompositeOver(dst, layer)
	return placed
}
