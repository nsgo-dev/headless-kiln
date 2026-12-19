// Package rig2danimtest draws a side-view humanoid as layered parts with its skeleton, the fixture kiln rig2d -clips is tested and demonstrated on.
package rig2danimtest

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// shape is a capsule from a to b, its radius ra at a and rb at b, in the hero's unit canvas (64 x 96).
type shape struct {
	a, b   [2]float64
	ra, rb float64
}

// part is a layer of the hero: its shapes and fill colour; eye draws an eye on the head.
type part struct {
	name   string
	shapes []shape
	fill   color.NRGBA
	eye    bool
}

// The hero's colours; the limbs on its far side, its right, are darker.
var (
	skin    = color.NRGBA{236, 188, 150, 255}
	shirt   = color.NRGBA{70, 120, 200, 255}
	sleeveF = color.NRGBA{52, 92, 160, 255}
	pants   = color.NRGBA{60, 60, 82, 255}
	pantsF  = color.NRGBA{42, 42, 60, 255}
	hair    = color.NRGBA{120, 64, 36, 255}
	cape    = color.NRGBA{190, 48, 56, 255}
)

func capsule(ax, ay, bx, by, ra, rb float64) shape {
	return shape{[2]float64{ax, ay}, [2]float64{bx, by}, ra, rb}
}

// parts are the hero's layers, back to front, facing right.
var parts = []part{
	{name: "cape", fill: cape, shapes: []shape{capsule(29, 30, 22, 46, 4, 5.5), capsule(22, 46, 18, 60, 5.5, 6.5)}},
	{name: "arm_far", fill: sleeveF, shapes: []shape{capsule(31, 32, 30, 45, 3.6, 3.2), capsule(30, 45, 31, 57, 3.1, 2.8), capsule(31, 57, 32, 62, 3, 3)}},
	{name: "leg_far", fill: pantsF, shapes: []shape{capsule(31, 53, 31, 71, 5, 4.2), capsule(31, 71, 30, 88, 4, 3.4), capsule(30, 89, 37, 90.5, 3, 2.5)}},
	{name: "hair", fill: hair, shapes: []shape{capsule(26, 12, 20, 19, 4.5, 4), capsule(20, 19, 16, 27, 4, 3.2), capsule(16, 27, 14, 34, 3.2, 2)}},
	{name: "torso", fill: shirt, shapes: []shape{capsule(32, 50, 32, 33, 8, 8.5), capsule(32, 33, 33, 27, 4, 3)}},
	{name: "head", fill: skin, eye: true, shapes: []shape{capsule(33, 16, 34, 14, 10, 10), capsule(34, 13, 35, 13, 9, 9)}},
	{name: "leg_near", fill: pants, shapes: []shape{capsule(33, 53, 34, 71, 5.2, 4.4), capsule(34, 71, 33, 88, 4.2, 3.5), capsule(33, 89, 41, 90.5, 3.2, 2.6)}},
	{name: "arm_near", fill: shirt, shapes: []shape{capsule(33, 32, 34, 45, 3.8, 3.4), capsule(34, 45, 35, 57, 3.3, 3)}},
	{name: "hand_near", fill: skin, shapes: []shape{capsule(35, 58, 36, 62, 3.2, 3.2)}},
}

// Skeleton is the hero's skeleton file at scale 1, its bones named as Blender and Spine users often name them.
const Skeleton = `bones:
  - {name: hips, head: [32, 52], tail: [32, 44]}
  - {name: spine, parent: hips, head: [32, 44], tail: [32, 31]}
  - {name: neck, parent: spine, head: [32, 31], tail: [33, 25]}
  - {name: head, parent: neck, head: [33, 25], tail: [34, 6]}
  - {name: hair1, parent: head, head: [26, 12], tail: [20, 19]}
  - {name: hair2, parent: hair1, head: [20, 19], tail: [16, 27]}
  - {name: hair3, parent: hair2, head: [16, 27], tail: [14, 34]}
  - {name: cape1, parent: spine, head: [29, 30], tail: [22, 46]}
  - {name: cape2, parent: cape1, head: [22, 46], tail: [18, 60]}
  - {name: upper_arm.L, parent: spine, head: [33, 32], tail: [34, 45]}
  - {name: forearm.L, parent: upper_arm.L, head: [34, 45], tail: [35, 57]}
  - {name: hand.L, parent: forearm.L, head: [35, 57], tail: [36, 62]}
  - {name: upper_arm.R, parent: spine, head: [31, 32], tail: [30, 45]}
  - {name: forearm.R, parent: upper_arm.R, head: [30, 45], tail: [31, 57]}
  - {name: hand.R, parent: forearm.R, head: [31, 57], tail: [32, 62]}
  - {name: thigh.L, parent: hips, head: [33, 53], tail: [34, 71]}
  - {name: shin.L, parent: thigh.L, head: [34, 71], tail: [33, 89]}
  - {name: foot.L, parent: shin.L, head: [33, 89], tail: [41, 90]}
  - {name: thigh.R, parent: hips, head: [31, 53], tail: [31, 71]}
  - {name: shin.R, parent: thigh.R, head: [31, 71], tail: [30, 89]}
  - {name: foot.R, parent: shin.R, head: [30, 89], tail: [37, 90]}
parts:
  cape: {bones: [cape1, cape2, spine]}
  arm_far: {bones: [upper_arm.R, forearm.R, hand.R]}
  leg_far: {bones: [thigh.R, shin.R, foot.R]}
  hair: {bones: [hair1, hair2, hair3, head]}
  torso: {bones: [hips, spine, neck]}
  head: {bones: [head, neck]}
  leg_near: {bones: [thigh.L, shin.L, foot.L]}
  arm_near: {bones: [upper_arm.L, forearm.L]}
  hand_near: {bones: [hand.L]}
`

// W and H are the hero's canvas at scale 1.
const (
	W = 64
	H = 96
)

// Parts draws the hero's layers at scale times the unit canvas, back to front, with a darker one-pixel rim.
func Parts(scale float64) []rig2d.Part {
	w, h := int(math.Ceil(W*scale)), int(math.Ceil(H*scale))
	var out []rig2d.Part
	for _, p := range parts {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		rim := color.NRGBA{uint8(float64(p.fill.R) * 0.55), uint8(float64(p.fill.G) * 0.55), uint8(float64(p.fill.B) * 0.55), 255}
		for y := range h {
			for x := range w {
				q := [2]float64{(float64(x) + 0.5) / scale, (float64(y) + 0.5) / scale}
				d := math.Inf(1)
				for _, s := range p.shapes {
					d = min(d, s.dist(q))
				}
				switch {
				case d <= -1/scale:
					img.SetNRGBA(x, y, p.fill)
				case d <= 0:
					img.SetNRGBA(x, y, rim)
				}
				if p.eye && math.Hypot(q[0]-39.5, q[1]-14) < 1.6 {
					img.SetNRGBA(x, y, color.NRGBA{30, 30, 40, 255})
				}
			}
		}
		out = append(out, rig2d.Part{Name: p.name, Image: img})
	}
	return out
}

// dist is the signed distance from q to the capsule, negative inside.
func (s shape) dist(q [2]float64) float64 {
	dx, dy := s.b[0]-s.a[0], s.b[1]-s.a[1]
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = min(max(((q[0]-s.a[0])*dx+(q[1]-s.a[1])*dy)/l2, 0), 1)
	}
	return math.Hypot(q[0]-s.a[0]-t*dx, q[1]-s.a[1]-t*dy) - (s.ra + (s.rb-s.ra)*t)
}

// SkeletonYAML is the hero's skeleton file at scale times the unit canvas.
func SkeletonYAML(scale float64) string {
	if scale == 1 {
		return Skeleton
	}
	var b strings.Builder
	for _, line := range strings.SplitAfter(Skeleton, "\n") {
		hi, ti := strings.Index(line, "head: ["), strings.Index(line, "tail: [")
		if hi < 0 || ti < 0 {
			b.WriteString(line)
			continue
		}
		var hx, hy, tx, ty float64
		fmt.Sscanf(line[hi:], "head: [%g, %g]", &hx, &hy)
		fmt.Sscanf(line[ti:], "tail: [%g, %g]", &tx, &ty)
		fmt.Fprintf(&b, "%shead: [%g, %g], tail: [%g, %g]}\n", line[:hi], hx*scale, hy*scale, tx*scale, ty*scale)
	}
	return b.String()
}

// Rig builds the hero at scale with rig2d's default options.
func Rig(scale float64) (*rig2d.Rig, *rig2d.Skeleton, error) {
	sk, err := rig2d.ParseSkeleton([]byte(SkeletonYAML(scale)))
	if err != nil {
		return nil, nil, err
	}
	r, err := rig2d.Build(Parts(scale), sk, rig2d.DefaultOptions())
	return r, sk, err
}

// Aseprite encodes the hero at scale as an Aseprite file, a layer per part.
func Aseprite(scale float64) ([]byte, error) {
	ps := Parts(scale)
	b := ps[0].Image.Bounds()
	f := &aseprite.File{Width: b.Dx(), Height: b.Dy(), Mode: aseprite.ModeRGBA, Flags: aseprite.FlagLayerOpacity, Frames: []aseprite.Frame{{Duration: 100}}}
	for i, p := range ps {
		f.Layers = append(f.Layers, aseprite.Layer{Name: p.Name, Flags: aseprite.LayerEditable | aseprite.LayerVisible, Opacity: 255})
		f.Frames[0].Cels = append(f.Frames[0].Cels, aseprite.Cel{Layer: i, Opacity: 255, Link: -1, W: b.Dx(), H: b.Dy(), Pix: p.Image.Pix})
	}
	return aseprite.Encode(f)
}
