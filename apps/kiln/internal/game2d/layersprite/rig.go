package layersprite

import (
	"image"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// Canvas returns s's pixels on a transparent image the size of the canvas.
func (r *Result) Canvas(s Sprite) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, r.Width, r.Height))
	for y := s.Image.Rect.Min.Y; y < s.Image.Rect.Max.Y; y++ {
		so, do := s.Image.PixOffset(s.Image.Rect.Min.X, y), out.PixOffset(s.Image.Rect.Min.X, y)
		copy(out.Pix[do:do+4*s.Image.Rect.Dx()], s.Image.Pix[so:so+4*s.Image.Rect.Dx()])
	}
	return out
}

// RigParts are the sprites kiln rig2d meshes, in draw order: those outside any skin and those of the topmost skin, each named by its Part.
func (r *Result) RigParts() []Sprite {
	skin := ""
	for _, s := range r.Sprites {
		if s.Skin != "" {
			skin = s.Skin
		}
	}
	var out []Sprite
	for _, s := range r.Sprites {
		if s.Skin == "" || s.Skin == skin {
			s.Name = s.Part
			out = append(out, s)
		}
	}
	return out
}

// Parts returns the RigParts as kiln rig2d's parts, each part's pixels on the whole canvas.
func (r *Result) Parts() []rig2d.Part {
	var out []rig2d.Part
	for _, s := range r.RigParts() {
		out = append(out, rig2d.Part{Name: s.Name, Image: r.Canvas(s)})
	}
	return out
}

// Skeleton is a kiln rig2d skeleton for the RigParts: a root bone standing at the bottom centre of the canvas and, in draw order, a bone per part from the centre of its pixels up to their top, the only bone moving it.
func (r *Result) Skeleton() *rig2d.Skeleton {
	parts := r.RigParts()
	taken := map[string]bool{}
	for _, p := range parts {
		taken[p.Name] = true
	}
	root := "root"
	for i := 2; taken[root]; i++ {
		root = "root_" + strconv.Itoa(i)
	}
	w, h := float64(r.Width), float64(r.Height)
	sk := &rig2d.Skeleton{
		Bones: []rig2d.SkeletonBone{{Name: root, Head: [2]float64{w / 2, h}, Tail: [2]float64{w / 2, h - max(1, h/4)}}},
		Parts: map[string]rig2d.SkeletonPart{},
	}
	for _, p := range parts {
		cx, cy := float64(p.X)+float64(p.W)/2, float64(p.Y)+float64(p.H)/2
		// A part is at least a pixel tall, so the tail is at least half a pixel from the head.
		sk.Bones = append(sk.Bones, rig2d.SkeletonBone{Name: p.Name, Parent: root, Head: [2]float64{cx, cy}, Tail: [2]float64{cx, float64(p.Y)}})
		sk.Parts[p.Name] = rig2d.SkeletonPart{Bones: []string{p.Name}, Bone: p.Name}
	}
	return sk
}
