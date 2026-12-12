package hairgen

import (
	"image"
	"math"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// silhouette is what a view sees of the hair: drawn orthographically at the view's own pixels with the scalp and the body in front of it where they are nearer, the hair's pixels left showing.
func (h *Hair) silhouette(sp Spec, back bool) media.Mask {
	v := h.front
	if back {
		v = h.back
	}
	fv, bv := h.front, h.back
	s := (fv.bottom - fv.top) / (bv.bottom - bv.top)
	project := func(p V3) (float64, float64, float64) {
		x, y := sp.Frame.Pixel(p[0], p[1])
		if back {
			return h.backCX - (x-fv.cx)/s, bv.top + (y-fv.top)/s, -p[2]
		}
		return x, y, p[2]
	}
	w, hh := v.w, v.h
	depth := make([]float64, w*hh)
	for i := range depth {
		depth[i] = math.Inf(-1)
	}
	isHair := make([]bool, w*hh)
	draw := func(t Tri, hair bool) {
		var xs, ys, zs [3]float64
		for k, p := range t {
			xs[k], ys[k], zs[k] = project(p)
		}
		x0, x1 := int(math.Floor(min(xs[0], xs[1], xs[2]))), int(math.Ceil(max(xs[0], xs[1], xs[2])))
		y0, y1 := int(math.Floor(min(ys[0], ys[1], ys[2]))), int(math.Ceil(max(ys[0], ys[1], ys[2])))
		area := (xs[1]-xs[0])*(ys[2]-ys[0]) - (xs[2]-xs[0])*(ys[1]-ys[0])
		if math.Abs(area) < 1e-12 {
			return
		}
		for y := max(y0, 0); y <= min(y1, hh-1); y++ {
			for x := max(x0, 0); x <= min(x1, w-1); x++ {
				px, py := float64(x)+0.5, float64(y)+0.5
				b1 := ((px-xs[0])*(ys[2]-ys[0]) - (xs[2]-xs[0])*(py-ys[0])) / area
				b2 := ((xs[1]-xs[0])*(py-ys[0]) - (px-xs[0])*(ys[1]-ys[0])) / area
				b0 := 1 - b1 - b2
				if b0 < 0 || b1 < 0 || b2 < 0 {
					continue
				}
				z := b0*zs[0] + b1*zs[1] + b2*zs[2]
				i := y*w + x
				if z > depth[i] {
					depth[i], isHair[i] = z, hair
				}
			}
		}
	}
	for _, t := range sp.Scalp {
		draw(t, false)
	}
	for _, t := range sp.Body {
		draw(t, false)
	}
	for _, m := range h.meshes() {
		for _, t := range m.Tris {
			draw(Tri{m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]}, true)
		}
	}
	return media.Mask{W: w, H: hh, Bits: isHair}
}

// meshes are every hair mesh, the pin's included.
func (h *Hair) meshes() []*Mesh {
	out := []*Mesh{&h.Cap, &h.Pin}
	for i := range h.Clumps {
		out = append(out, &h.Clumps[i].Mesh)
	}
	return out
}

// Score measures the hair's silhouette against each view's, seen past sp.Scalp and sp.Body, into Report.
func (h *Hair) Score(sp Spec) {
	for k, v := range []*view{h.front, h.back} {
		got := h.silhouette(sp, k == 1)
		c := media.CompareMasks(got, media.Mask{W: v.w, H: v.h, Bits: v.hair}, 0)
		if k == 0 {
			h.Report.FrontIoU = round4(c.IoU)
		} else {
			h.Report.BackIoU = round4(c.IoU)
		}
	}
}

// Overlays draw each view's hair over the hair Build made, as media.DrawSilhouetteOverlay shows them.
func (h *Hair) Overlays(sp Spec) (front, back *image.RGBA) {
	out := [2]*image.RGBA{}
	for k, img := range []image.Image{sp.Front, sp.Back} {
		v := h.front
		if k == 1 {
			v = h.back
		}
		got := h.silhouette(sp, k == 1)
		ref := media.Mask{W: v.w, H: v.h, Bits: v.hair}
		c := media.CompareMasks(got, ref, 8)
		out[k] = media.DrawSilhouetteOverlay(img, img.Bounds(), got, ref, c)
	}
	return out[0], out[1]
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }
