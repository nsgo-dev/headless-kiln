package blendmod

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Wave flags.
const (
	waveInvert  = 1
	waveX       = 2
	waveY       = 4
	waveCyclic  = 8
	waveNormal  = 16
	waveNormalX = 32
	waveNormalY = 64
	waveNormalZ = 128
)

// Wave is the Wave modifier at the scene's current frame, as Blender's evaluated meshes show it. At time t, the frame less the time offset, a vertex's distance d from the start (its signed X or Y distance with one motion axis on, its distance in the XY plane with both, from the start position or the start object in the object's space) sits x = d - speed·t from the wave's centre. The wave lifts it by height·(exp(-n²x²) - exp(-n²w²)) for |x| < w, n the narrowness and w the width; a cyclic wave repeats every 2w behind its front (x ≤ w). Past its lifetime the height falls by the square root of the time since over the damping time, and a falloff radius scales it by one less the vertex's distance over the radius. The lift goes along the object's Z axis, or along the vertex's normal limited to the chosen axes, times its vertex group weight and its texture's intensity, sampled as blend.ModifierTexture does at the positions it moves.
func Wave(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	if flag&(waveX|waveY) == 0 {
		return m, nil
	}
	frame := 0.0
	if md.Scene != nil {
		frame = md.Scene.Frame
	}
	t := frame - v.Float("timeoffs")
	height, width, narrow, speed := v.Float("height"), v.Float("width"), v.Float("narrow"), v.Float("speed")
	if life := v.Float("lifetime"); life > 0 && t > life {
		damp := v.Float("damp")
		if since := t - life; damp > 0 && since < damp {
			height *= 1 - math.Sqrt(since/damp)
		} else {
			height = 0
		}
	}
	if height == 0 || width <= 0 {
		return m, nil
	}
	start := [2]float64{v.Float("startx"), v.Float("starty")}
	if c := md.Objects["objectcenter"]; c != nil {
		inv, _ := o.World.Inverse()
		p := inv.Point([3]float64{c.World[12], c.World[13], c.World[14]})
		start = [2]float64{p[0], p[1]}
	}
	radius := v.Float("falloff")
	weights := groupWeights(o, m, v.String("defgrp_name"), flag&waveInvert != 0)
	floor := math.Exp(-narrow * narrow * width * width)
	normalAxes := [3]bool{flag&waveNormalX != 0, flag&waveNormalY != 0, flag&waveNormalZ != 0}
	var texErr error
	out := movedBy(m, func(ps [][3]float32) func(int, [3]float64) [3]float64 {
		tex, err := blend.ModifierTexture(o, m, md, ps)
		if err != nil {
			texErr = err
		}
		var normals [][3]float32
		if flag&waveNormal != 0 {
			moved := *m
			moved.Positions = ps
			normals = moved.VertexNormals()
		}
		return func(vi int, p [3]float64) [3]float64 {
			dx, dy := p[0]-start[0], p[1]-start[1]
			var d, along float64
			switch {
			case flag&waveX != 0 && flag&waveY != 0:
				d = math.Hypot(dx, dy)
				along = d
			case flag&waveX != 0:
				d, along = dx, math.Abs(dx)
			default:
				d, along = dy, math.Abs(dy)
			}
			x := d - speed*t
			if flag&waveCyclic != 0 && x <= width {
				x -= 2 * width * math.Floor((x+width)/(2*width))
			}
			if math.Abs(x) >= width {
				return p
			}
			lift := height * (math.Exp(-narrow*narrow*x*x) - floor) * weightAt(weights, vi)
			if tex != nil {
				lift *= float64(tex[vi].Intensity)
			}
			if radius > 0 {
				lift *= max(0, 1-along/radius)
			}
			if normals == nil {
				p[2] += lift
				return p
			}
			n := normals[vi]
			for k := range 3 {
				if normalAxes[k] {
					p[k] += lift * float64(n[k])
				}
			}
			return p
		}
	})
	if texErr != nil {
		return nil, texErr
	}
	return out, nil
}
