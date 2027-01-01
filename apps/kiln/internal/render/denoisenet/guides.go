// Package denoisenet denoises path-traced pictures with a small neural network trained on kiln's own renders. The network chooses, for each pixel and at several sizes, the weights to average its neighbors with, so it can only mix light the picture has and never paints detail of its own. Its weights ship in the package; train/README.md tells how they are made.
package denoisenet

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

// guideChannels is the number of values Guides holds for a pixel.
const guideChannels = 19

// Guides is a noisy picture as the network sees it: its light in two parts, how noisy each is, and what the surfaces look like. Each buffer has a value per pixel, row by row.
type Guides struct {
	W, H int
	// Diffuse is the light diffuse lobes scatter, and Rest all other light; together they are the picture.
	Diffuse, Rest []math3d.Vec3
	// Albedo and Reflectance are the colors those two are tinted by.
	Albedo, Reflectance, Normal []math3d.Vec3
	// DiffuseDev and RestDev are the standard deviations of the luminance of Diffuse and Rest.
	DiffuseDev, RestDev, Distance, Coverage []float32
}

// FromCamera returns the guides of ci, rendered with [lightbake.PassDenoise], or nil without them.
func FromCamera(ci *lightbake.CameraImage) *Guides {
	if ci == nil || ci.Passes == nil || ci.Passes.Denoise == nil {
		return nil
	}
	p := ci.Passes.Denoise
	g := &Guides{
		W: ci.Width, H: ci.Height, Diffuse: p.Diffuse, Rest: make([]math3d.Vec3, len(ci.Pix)), Albedo: p.Albedo, Reflectance: p.Reflectance, Normal: p.Normal,
		DiffuseDev: make([]float32, len(ci.Pix)), RestDev: make([]float32, len(ci.Pix)), Distance: p.Distance, Coverage: p.Coverage,
	}
	for i, c := range ci.Pix {
		r := c.Sub(p.Diffuse[i])
		g.Rest[i] = math3d.Vec3{X: max(r.X, 0), Y: max(r.Y, 0), Z: max(r.Z, 0)}
		g.DiffuseDev[i] = float32(math.Sqrt(float64(p.DiffuseVariance[i])))
		g.RestDev[i] = float32(math.Sqrt(float64(p.RestVariance[i])))
	}
	return g
}

// Write writes g for the training scripts: "KDG1", the width, the height and the number of channels as little-endian uint32, then the channels one after another as half floats.
func (g *Guides) Write(w io.Writer) error {
	b := bufio.NewWriter(w)
	head := append([]byte("KDG1"), make([]byte, 12)...)
	binary.LittleEndian.PutUint32(head[4:], uint32(g.W))
	binary.LittleEndian.PutUint32(head[8:], uint32(g.H))
	binary.LittleEndian.PutUint32(head[12:], guideChannels)
	if _, err := b.Write(head); err != nil {
		return err
	}
	put := func(v float32) {
		h := halfFromFloat(v)
		b.WriteByte(byte(h))
		b.WriteByte(byte(h >> 8))
	}
	for _, v := range [][]math3d.Vec3{g.Diffuse, g.Rest, g.Albedo, g.Reflectance, g.Normal} {
		for ch := range 3 {
			for _, c := range v {
				put([3]float32{c.X, c.Y, c.Z}[ch])
			}
		}
	}
	for _, v := range [][]float32{g.DiffuseDev, g.RestDev, g.Distance, g.Coverage} {
		for _, c := range v {
			put(c)
		}
	}
	if err := b.Flush(); err != nil {
		return fmt.Errorf("write denoiser guides: %w", err)
	}
	return nil
}

// halfFromFloat rounds v to the nearest half float, and to the largest one beyond their range.
func halfFromFloat(v float32) uint16 {
	b := math.Float32bits(v)
	sign := uint16(b >> 16 & 0x8000)
	a := math.Abs(float64(v))
	switch {
	case !(a < 65504):
		return sign | 0x7bff
	case a < 1.0/(1<<14):
		return sign | uint16(math.RoundToEven(a*(1<<24)))
	}
	e := int(b>>23&0xff) - 127
	m := uint16(math.RoundToEven(math.Ldexp(a, 10-e)))
	return sign | uint16(e+14)<<10 + m
}

// floatFromHalf is the float32 of a finite half float.
func floatFromHalf(h uint16) float32 {
	e, m := int(h>>10&31), float64(h&1023)
	v := math.Ldexp(m, -24)
	if e > 0 {
		v = math.Ldexp(1024+m, e-25)
	}
	if h&0x8000 != 0 {
		v = -v
	}
	return float32(v)
}

// DenoiseImage returns ci, rendered with [lightbake.PassDenoise], without its noise, computed on g or, when g is nil or the picture is over its limits, on the CPU. A positive maxLuminance first scales brighter pixels down to it.
func DenoiseImage(g *GPU, ci *lightbake.CameraImage, maxLuminance float32) (*lightbake.CameraImage, error) {
	guides := FromCamera(ci)
	if guides == nil {
		return nil, errors.New("denoise: the picture was rendered without guides")
	}
	if maxLuminance > 0 {
		guides.clamp(maxLuminance)
	}
	out := *ci
	if g != nil {
		pix, err := g.Denoise(guides)
		if err == nil {
			out.Pix = pix
			return &out, nil
		}
		if !errors.Is(err, ErrGPULimit) {
			return nil, err
		}
	}
	out.Pix = Denoise(guides)
	return &out, nil
}

// clamp scales down the light of every pixel brighter than limit.
func (g *Guides) clamp(limit float32) {
	g.Diffuse = slices.Clone(g.Diffuse)
	for i, d := range g.Diffuse {
		if l := luminance(d.Add(g.Rest[i])); l > limit {
			k := limit / l
			g.Diffuse[i], g.Rest[i] = d.Scale(k), g.Rest[i].Scale(k)
			g.DiffuseDev[i] *= k
			g.RestDev[i] *= k
		}
	}
}
