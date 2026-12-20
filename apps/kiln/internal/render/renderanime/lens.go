package renderanime

import (
	"image"
)

// SetLensFrame sets the frame index the scene's environment.lens film grain is drawn for, so a rendered sequence gets moving, reproducible grain; it is 0 until set.
func (s *Session) SetLensFrame(frame int) { s.lensFrame = frame }

// applyLens draws img, the session's output region, through the scene's environment.lens chain (distortion, chromatic aberration, vignette, film grain) with NSGo Game's CPU reference of the chain a game draws over the screen, Environment.LensChain and postfx.Chain.Reference (nsgo-game v0.7.0 pkg/scenemodel/lens.go:126-129), so it stays deterministic on every device. It returns img unchanged when the scene enables no lens pass.
//
// The chain runs over the whole W x H frame, so a cropped -region is vignetted about the frame's centre rather than its own; distortion and chromatic aberration there read transparent pixels outside the region.
func (s *Session) applyLens(img *image.RGBA) (*image.RGBA, error) {
	chain, uniforms := s.built.Environment.LensChain(s.lensFrame)
	if chain == nil {
		return img, nil
	}
	full := image.Rect(0, 0, s.opts.W, s.opts.H)
	r := s.opts.Region
	if r == full {
		return chain.Reference(img, s.opts.W, s.opts.H, uniforms)
	}
	canvas := image.NewRGBA(full)
	for y := range r.Dy() {
		src := img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y):][:r.Dx()*4]
		copy(canvas.Pix[canvas.PixOffset(r.Min.X, r.Min.Y+y):], src)
	}
	applied, err := chain.Reference(canvas, s.opts.W, s.opts.H, uniforms)
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		copy(out.Pix[y*out.Stride:][:r.Dx()*4], applied.Pix[applied.PixOffset(r.Min.X, r.Min.Y+y):])
	}
	return out, nil
}
