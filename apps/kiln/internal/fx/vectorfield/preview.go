package vectorfield

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// PreviewAxes are the slices Preview draws, named by the axis they face along.
var PreviewAxes = []string{"y", "z", "x"}

// Preview draws the middle slice of g across axis, "y" seen from above (X right, Z down), "z" from the front (X right, Y up) or "x" from the side (-Z right, Y up), shaded by speed with an arrow of the in-plane velocity per cell, or per few cells on large grids, its length relative to maxMag.
func Preview(g *Grid, axis string, maxMag float64) (*image.NRGBA, error) {
	// u and v are the grid axes along image right and image down, with their directions.
	var u, v, w int
	var uFlip, vFlip bool
	switch axis {
	case "y":
		u, v, w = 0, 2, 1
	case "z":
		u, v, w, vFlip = 0, 1, 2, true
	case "x":
		u, v, w, uFlip, vFlip = 2, 1, 0, true, true
	default:
		return nil, fmt.Errorf("preview axis must be x, y or z, got %q", axis)
	}
	nu, nv := g.Dims[u], g.Dims[v]
	px := max(2, min(32, 512/max(nu, nv)))
	img := image.NewNRGBA(image.Rect(0, 0, nu*px, nv*px))
	cell := func(cu, cv int) [3]float32 {
		if uFlip {
			cu = nu - 1 - cu
		}
		if vFlip {
			cv = nv - 1 - cv
		}
		var c [3]int
		c[u], c[v], c[w] = cu, cv, g.Dims[w]/2
		return g.Vel[g.Index(c[0], c[1], c[2])]
	}
	norm := max(maxMag, 1e-9)
	for cv := range nv {
		for cu := range nu {
			s := cell(cu, cv)
			col := ramp(math.Sqrt(float64(s[0]*s[0]+s[1]*s[1]+s[2]*s[2])) / norm)
			for y := cv * px; y < (cv+1)*px; y++ {
				for x := cu * px; x < (cu+1)*px; x++ {
					img.SetNRGBA(x, y, col)
				}
			}
		}
	}
	// Arrows sit at least 12 pixels apart, every step-th cell.
	step := max(1, (12+px-1)/px)
	white := color.NRGBA{255, 255, 255, 255}
	for cv := step / 2; cv < nv; cv += step {
		for cu := step / 2; cu < nu; cu += step {
			s := cell(cu, cv)
			du, dv := float64(s[u]), float64(s[v])
			if uFlip {
				du = -du
			}
			if vFlip {
				dv = -dv
			}
			l := 0.9 * float64(step*px) / norm
			x0, y0 := (float64(cu)+0.5)*float64(px), (float64(cv)+0.5)*float64(px)
			x1, y1 := x0+du*l, y0+dv*l
			line(img, x0, y0, x1, y1, white)
			if n := math.Hypot(x1-x0, y1-y0); n > 3 {
				hx, hy := (x0-x1)/n*min(4, n/2), (y0-y1)/n*min(4, n/2)
				line(img, x1, y1, x1+hx-hy*0.6, y1+hy+hx*0.6, white)
				line(img, x1, y1, x1+hx+hy*0.6, y1+hy-hx*0.6, white)
			}
		}
	}
	return img, nil
}

// ramp maps 0-1 to a dark blue through teal to yellow.
func ramp(t float64) color.NRGBA {
	t = min(max(t, 0), 1)
	stops := [][3]float64{{20, 24, 60}, {30, 110, 140}, {90, 180, 110}, {245, 220, 70}}
	f := t * float64(len(stops)-1)
	i := min(int(f), len(stops)-2)
	f -= float64(i)
	var c [3]uint8
	for a := range 3 {
		c[a] = uint8(math.Round(stops[i][a] + (stops[i+1][a]-stops[i][a])*f))
	}
	return color.NRGBA{c[0], c[1], c[2], 255}
}

// line draws a one-pixel line by stepping along its longer side.
func line(img *image.NRGBA, x0, y0, x1, y1 float64, c color.NRGBA) {
	n := int(math.Ceil(max(math.Abs(x1-x0), math.Abs(y1-y0))))
	for s := 0; s <= n; s++ {
		t := 0.0
		if n > 0 {
			t = float64(s) / float64(n)
		}
		img.SetNRGBA(int(math.Floor(x0+(x1-x0)*t)), int(math.Floor(y0+(y1-y0)*t)), c)
	}
}
